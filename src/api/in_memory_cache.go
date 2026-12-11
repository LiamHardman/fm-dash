package main

import (
	"container/list"
	"reflect"
	"sync"
	"time"
)

// CacheItem represents an item in the cache with expiration
type CacheItem struct {
	Value      interface{}
	Expiration time.Time
	HasExpiry  bool
	Size       int64 // Size in bytes (estimated)
	LastAccess time.Time
}

// LRUNode for doubly linked list
type LRUNode struct {
	Key   string
	Value *CacheItem
	Elem  *list.Element
}

// InMemoryCache represents an LRU cache with size limits
type InMemoryCache struct {
	items       map[string]*LRUNode
	lruList     *list.List
	mutex       sync.RWMutex
	cleanup     *time.Ticker
	done        chan bool
	maxSize     int64 // Maximum size in bytes
	currentSize int64 // Current size in bytes
	maxItems    int   // Maximum number of items
}

// Global in-memory cache
var memCache *InMemoryCache

// Default cache expiration times and limits
const (
	defaultExpiration = 90 * time.Second // Further reduced for aggressive cleanup
	noExpiration      = 0
	// Increase cache capacity to better retain percentile-calculated datasets and avoid frequent recomputation
	defaultMaxSize  = 128 * 1024 * 1024 // 128MB max size
	defaultMaxItems = 1500              // Allow more items before eviction
)

// InitInMemoryCache initializes the in-memory cache system
func InitInMemoryCache() {
	memCache = &InMemoryCache{
		items:    make(map[string]*LRUNode),
		lruList:  list.New(),
		done:     make(chan bool),
		maxSize:  defaultMaxSize,
		maxItems: defaultMaxItems,
	}

	// Start cleanup goroutine every 3 minutes (more frequent for better memory management)
	memCache.cleanup = time.NewTicker(3 * time.Minute)
	go memCache.cleanupExpired()

	LogDebug("Enhanced in-memory cache system initialized with aggressive LRU eviction (max size: %d MB, max items: %d)",
		defaultMaxSize/(1024*1024), defaultMaxItems)
}

func (c *InMemoryCache) cleanupExpired() {
	for {
		select {
		case <-c.cleanup.C:
			c.deleteExpired()
			c.enforceSizeLimits()
		case <-c.done:
			return
		}
	}
}

func (c *InMemoryCache) deleteExpired() {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	now := time.Now()
	toDelete := make([]string, 0)

	for key, node := range c.items {
		if node.Value.HasExpiry && now.After(node.Value.Expiration) {
			toDelete = append(toDelete, key)
		}
	}

	for _, key := range toDelete {
		c.removeLRU(key)
	}

	if len(toDelete) > 0 {
		LogDebug("Expired %d cache items", len(toDelete))
	}
}

// enforceSizeLimits removes LRU items when cache exceeds limits
func (c *InMemoryCache) enforceSizeLimits() {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	removedCount := 0
	removedSize := int64(0)

	// Remove items if over size or count limits
	for (c.currentSize > c.maxSize || len(c.items) > c.maxItems) && c.lruList.Len() > 0 {
		// Remove least recently used item
		oldest := c.lruList.Back()
		if oldest != nil {
			node := oldest.Value.(*LRUNode)
			removedSize += node.Value.Size
			removedCount++
			c.removeLRU(node.Key)
		} else {
			break
		}
	}

	if removedCount > 0 {
		LogDebug("LRU evicted %d items (%.2f MB) to enforce cache limits",
			removedCount, float64(removedSize)/(1024*1024))
	}
}

// removeLRU removes an item from both map and LRU list (must be called with lock held)
func (c *InMemoryCache) removeLRU(key string) {
	if node, exists := c.items[key]; exists {
		c.currentSize -= node.Value.Size
		c.lruList.Remove(node.Elem)
		delete(c.items, key)
	}
}

// moveToFront moves an item to front of LRU list (must be called with lock held)
func (c *InMemoryCache) moveToFront(node *LRUNode) {
	c.lruList.MoveToFront(node.Elem)
	node.Value.LastAccess = time.Now()
}

// cacheSizer is implemented by cached values that count their own heap footprint.
type cacheSizer interface {
	Size() int64
}

// estimateSize returns the heap bytes a cached value holds, or -1 when it cannot be counted
// (the value is then not cached). Values that implement cacheSizer count themselves; a few
// common shapes have fast cases; anything else is walked (reflectHeapBytes).
func estimateSize(value interface{}) int64 {
	switch v := value.(type) {
	case cacheSizer:
		return v.Size()
	case string:
		return allocBytes(len(v)) + 16 // + the boxed string header
	case []byte:
		return allocBytes(cap(v)) + 24 // + the boxed slice header
	default:
		return reflectHeapBytes(value)
	}
}

func getFromMemCache(key string) (interface{}, bool) {
	if memCache == nil {
		return nil, false
	}

	memCache.mutex.Lock()
	defer memCache.mutex.Unlock()

	node, found := memCache.items[key]
	if !found {
		return nil, false
	}

	if node.Value.HasExpiry && time.Now().After(node.Value.Expiration) {
		// Expired item - remove it
		memCache.removeLRU(key)
		return nil, false
	}

	// Move to front of LRU list
	memCache.moveToFront(node)
	return node.Value.Value, true
}

// setInMemCache caches value under key. Values whose size cannot be counted, or that would take
// more than a quarter of the cache, are not cached.
func setInMemCache(key string, value interface{}, expiration time.Duration) {
	if memCache == nil {
		LogWarn("Warning: Memory cache not initialized, cannot set key: %s", sanitizeForLogging(key))
		return
	}

	memCache.mutex.Lock()
	defer memCache.mutex.Unlock()

	// Calculate estimated size
	estimatedSize := estimateSize(value)

	if estimatedSize < 0 {
		return
	}
	if estimatedSize > memCache.maxSize/4 {
		LogWarn("Item too large for cache (%.2f MB), skipping: %s",
			float64(estimatedSize)/(1024*1024), sanitizeForLogging(key))
		return
	}

	item := &CacheItem{
		Value:      value,
		Size:       estimatedSize,
		LastAccess: time.Now(),
	}

	if expiration == noExpiration {
		item.HasExpiry = false
	} else {
		item.HasExpiry = true
		if expiration == 0 {
			expiration = defaultExpiration
		}
		item.Expiration = time.Now().Add(expiration)
	}

	// If key already exists, remove old version first
	if _, exists := memCache.items[key]; exists {
		memCache.removeLRU(key)
	}

	// Create new LRU node
	elem := memCache.lruList.PushFront(&LRUNode{Key: key, Value: item})
	node := &LRUNode{
		Key:   key,
		Value: item,
		Elem:  elem,
	}
	elem.Value = node
	memCache.items[key] = node
	memCache.currentSize += estimatedSize

	// Enforce size limits after adding
	if memCache.currentSize > memCache.maxSize || len(memCache.items) > memCache.maxItems {
		go func() {
			time.Sleep(10 * time.Millisecond) // Brief delay to avoid blocking
			memCache.enforceSizeLimits()
		}()
	}
}

func deleteFromMemCache(key string) {
	if memCache == nil {
		return
	}

	memCache.mutex.Lock()
	defer memCache.mutex.Unlock()
	memCache.removeLRU(key)
}

func getMemCacheStats() (itemCount, totalCount int) {
	if memCache == nil {
		return 0, 0
	}

	memCache.mutex.RLock()
	defer memCache.mutex.RUnlock()
	count := len(memCache.items)
	return count, count
}

// GetMemCacheDetailedStats returns detailed cache statistics
func GetMemCacheDetailedStats() map[string]interface{} {
	if memCache == nil {
		return map[string]interface{}{
			"initialized": false,
		}
	}

	memCache.mutex.RLock()
	defer memCache.mutex.RUnlock()

	return map[string]interface{}{
		"initialized":   true,
		"item_count":    len(memCache.items),
		"max_items":     memCache.maxItems,
		"current_size":  memCache.currentSize,
		"max_size":      memCache.maxSize,
		"size_mb":       float64(memCache.currentSize) / (1024 * 1024),
		"max_size_mb":   float64(memCache.maxSize) / (1024 * 1024),
		"usage_percent": float64(memCache.currentSize) / float64(memCache.maxSize) * 100,
	}
}

// StopMemCache stops the in-memory cache system
func StopMemCache() {
	if memCache != nil && memCache.cleanup != nil {
		memCache.cleanup.Stop()
		close(memCache.done)
	}
}

// unsizedCacheTypes records the value types reflectHeapBytes could not count, so each is logged
// once.
var unsizedCacheTypes sync.Map

// reflectHeapBytes counts the heap a value holds by walking it: strings, slices, maps and
// pointed-to values, each shared allocation once. Pointers and interfaces inside unexported
// fields (such as protobuf's internal message state) are not followed. It returns -1 for values
// holding a channel or a function, which cannot be counted.
func reflectHeapBytes(value any) int64 {
	if value == nil {
		return 0
	}
	v := reflect.ValueOf(value)
	n, ok := heapBytesOf(v, make(map[uintptr]bool), true)
	if v.Kind() != reflect.Pointer && v.Kind() != reflect.Map && v.Kind() != reflect.Slice {
		n += allocBytes(int(v.Type().Size())) // the boxed value itself
	}
	if !ok {
		if _, logged := unsizedCacheTypes.LoadOrStore(v.Type(), true); !logged {
			LogWarn("memCache cannot count the size of %s values; they are not cached", v.Type())
		}
		return -1
	}
	return n
}

// heapBytesOf returns the heap bytes v references, beyond v's own inline bytes (which whatever
// holds v counts).
func heapBytesOf(v reflect.Value, seen map[uintptr]bool, follow bool) (int64, bool) {
	switch v.Kind() {
	case reflect.String:
		return allocBytes(v.Len()), true
	case reflect.Slice:
		if v.IsNil() || seen[v.Pointer()] {
			return 0, true
		}
		seen[v.Pointer()] = true
		b := allocBytes(v.Cap() * int(v.Type().Elem().Size()))
		if k := v.Type().Elem().Kind(); k <= reflect.Complex128 && k != reflect.Invalid {
			return b, true // scalars: nothing further
		}
		for i := range v.Len() {
			n, ok := heapBytesOf(v.Index(i), seen, follow)
			if !ok {
				return 0, false
			}
			b += n
		}
		return b, true
	case reflect.Array:
		var b int64
		for i := range v.Len() {
			n, ok := heapBytesOf(v.Index(i), seen, follow)
			if !ok {
				return 0, false
			}
			b += n
		}
		return b, true
	case reflect.Map:
		if v.IsNil() || seen[v.Pointer()] {
			return 0, true
		}
		seen[v.Pointer()] = true
		t := v.Type()
		b := mapBytes(v.Len(), int64(t.Key().Size()+t.Elem().Size()))
		for it := v.MapRange(); it.Next(); {
			kn, ok := heapBytesOf(it.Key(), seen, follow)
			if !ok {
				return 0, false
			}
			vn, ok := heapBytesOf(it.Value(), seen, follow)
			if !ok {
				return 0, false
			}
			b += kn + vn
		}
		return b, true
	case reflect.Pointer:
		if v.IsNil() || !follow || seen[v.Pointer()] {
			return 0, true
		}
		seen[v.Pointer()] = true
		n, ok := heapBytesOf(v.Elem(), seen, follow)
		return allocBytes(int(v.Type().Elem().Size())) + n, ok
	case reflect.Interface:
		if v.IsNil() || !follow {
			return 0, true
		}
		e := v.Elem()
		n, ok := heapBytesOf(e, seen, follow)
		if k := e.Kind(); k != reflect.Pointer && k != reflect.Map && k != reflect.Slice {
			n += allocBytes(int(e.Type().Size())) // boxed
		}
		return n, ok
	case reflect.Struct:
		var b int64
		t := v.Type()
		for i := range v.NumField() {
			n, ok := heapBytesOf(v.Field(i), seen, follow && t.Field(i).IsExported())
			if !ok {
				return 0, false
			}
			b += n
		}
		return b, true
	case reflect.Chan, reflect.Func, reflect.UnsafePointer:
		if !follow || v.IsNil() {
			return 0, true
		}
		return 0, false
	default: // bools and numbers
		return 0, true
	}
}
