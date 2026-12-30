package main

import (
	"container/list"
	"os"
	"strconv"
	"strings"
	"sync"
	"unsafe"
)

// defaultDatasetCacheMaxBytes is the default DATASET_CACHE_MAX_BYTES: 640 MiB.
const defaultDatasetCacheMaxBytes = 640 << 20

// datasetCache is the one owner of resident Datasets: a byte-bounded LRU of published,
// read-only Datasets, shared by reference. The newest Dataset is always admitted (evicting
// others as needed), so one Dataset larger than the bound is held alone rather than thrashing.
// A bound of 0 disables caching: every read then loads a request-scoped Dataset.
var datasetCache = newDatasetLRU(datasetCacheMaxBytesFromEnv())

type datasetLRU struct {
	mu       sync.Mutex
	maxBytes int64
	bytes    int64
	order    *list.List // front = most recently used; values are *datasetCacheEntry
	entries  map[string]*list.Element
}

type datasetCacheEntry struct {
	ds   *Dataset
	size int64
}

func newDatasetLRU(maxBytes int64) *datasetLRU {
	return &datasetLRU{maxBytes: maxBytes, order: list.New(), entries: make(map[string]*list.Element)}
}

// datasetCacheMaxBytesFromEnv reads DATASET_CACHE_MAX_BYTES (bytes; 0 disables caching) and
// warns about the retired DISABLE_IN_MEMORY_DATASET_CACHE.
func datasetCacheMaxBytesFromEnv() int64 {
	if v := os.Getenv("DISABLE_IN_MEMORY_DATASET_CACHE"); v != "" {
		LogWarn("DISABLE_IN_MEMORY_DATASET_CACHE is retired and ignored; the Dataset cache is bounded by DATASET_CACHE_MAX_BYTES (default %d bytes, 0 disables it)", defaultDatasetCacheMaxBytes)
	}
	v := strings.TrimSpace(os.Getenv("DATASET_CACHE_MAX_BYTES"))
	if v == "" {
		return defaultDatasetCacheMaxBytes
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 0 {
		LogWarn("Invalid DATASET_CACHE_MAX_BYTES %q; using the default of %d bytes", v, defaultDatasetCacheMaxBytes)
		return defaultDatasetCacheMaxBytes
	}
	return n
}

// get returns the cached Dataset and marks it most recently used.
func (c *datasetLRU) get(id string) *Dataset {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.entries[id]
	if !ok {
		return nil
	}
	c.order.MoveToFront(el)
	return el.Value.(*datasetCacheEntry).ds
}

// peek returns the cached Dataset without changing the LRU order.
func (c *datasetLRU) peek(id string) *Dataset {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.entries[id]; ok {
		return el.Value.(*datasetCacheEntry).ds
	}
	return nil
}

// put publishes ds as the cached version of its Dataset (replacing any other version) and
// evicts least recently used Datasets until the bound holds again, never ds itself.
func (c *datasetLRU) put(ds *Dataset) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.maxBytes == 0 {
		return
	}
	c.putLocked(ds)
}

// putIfAbsent caches ds unless a version of its Dataset is already cached, and returns the
// cached version.
func (c *datasetLRU) putIfAbsent(ds *Dataset) *Dataset {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.entries[ds.ID]; ok {
		c.order.MoveToFront(el)
		return el.Value.(*datasetCacheEntry).ds
	}
	if c.maxBytes > 0 {
		c.putLocked(ds)
	}
	return ds
}

// replace swaps in next only while old is still the cached version (a newer publication wins).
func (c *datasetLRU) replace(old, next *Dataset) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.entries[old.ID]; ok && el.Value.(*datasetCacheEntry).ds == old {
		c.putLocked(next)
	}
}

func (c *datasetLRU) putLocked(ds *Dataset) {
	size := ds.Size()
	if el, ok := c.entries[ds.ID]; ok {
		e := el.Value.(*datasetCacheEntry)
		c.bytes += size - e.size
		e.ds, e.size = ds, size
		c.order.MoveToFront(el)
	} else {
		c.entries[ds.ID] = c.order.PushFront(&datasetCacheEntry{ds: ds, size: size})
		c.bytes += size
	}
	for c.bytes > c.maxBytes && c.order.Len() > 1 {
		c.removeLocked(c.order.Back())
	}
}

func (c *datasetLRU) removeLocked(el *list.Element) {
	e := el.Value.(*datasetCacheEntry)
	c.order.Remove(el)
	delete(c.entries, e.ds.ID)
	c.bytes -= e.size
}

// snapshot returns the cached Datasets, most recently used first.
func (c *datasetLRU) snapshot() []*Dataset {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]*Dataset, 0, c.order.Len())
	for el := c.order.Front(); el != nil; el = el.Next() {
		out = append(out, el.Value.(*datasetCacheEntry).ds)
	}
	return out
}

// ---- Sizes ----
//
// Dataset sizes are counted when a Dataset is published: array and slice capacities and string
// lengths (the per-player stores count themselves: Player.dataSizeBytes), every allocation
// rounded up by the allocator's worst size-class waste. What players share is counted once per
// Dataset, even where Datasets share it too, which keeps the count at or above the real heap
// (TestDatasetSizeIsNotBelowRealHeap checks both bounds).

const stringHeaderBytes = int64(unsafe.Sizeof(""))

// pessimisticMapBytes bounds a map's storage from its entry count alone: a table at twice the
// smallest power of two that holds n entries at 7/8 load.
func pessimisticMapBytes(n int, slot int64) int64 {
	if n == 0 {
		return 0
	}
	slots := int64(8)
	for slots < int64(n)*8/7+1 {
		slots <<= 1
	}
	if n > 8 {
		slots <<= 1
	}
	return 128 + allocBytes(int(slots/8*(8+8*slot)))
}

// mapBytes bounds a map's storage from its entry count (for the reflective memCache sizer, which
// has no typed map to read).
func mapBytes(n int, slot int64) int64 { return pessimisticMapBytes(n, slot) }

// allocBytes bounds the heap an allocation of n bytes takes: Go's size classes waste at most
// 1/8 of an allocation, and every class is a multiple of 8 bytes.
func allocBytes(n int) int64 {
	if n == 0 {
		return 0
	}
	return int64((n + n/8 + 7) &^ 7)
}

func stringSliceBytes(s []string) int64 {
	b := allocBytes(cap(s) * int(stringHeaderBytes))
	for _, v := range s {
		b += allocBytes(len(v))
	}
	return b
}

// sharedSizer counts what a Dataset's players share (player.go), each value once.
type sharedSizer struct {
	seen  map[any]struct{}
	bytes int64
}

// first reports whether handle has not been counted yet. The pool entry behind a handle (key,
// weak pointer, cleanup) is counted here.
func (s *sharedSizer) first(handle any) bool {
	if _, ok := s.seen[handle]; ok {
		return false
	}
	s.seen[handle] = struct{}{}
	s.bytes += sharedEntryBytes
	return true
}

const sharedEntryBytes = 200

func (s *sharedSizer) text(handles ...shared[string]) {
	for _, h := range handles {
		if h != (shared[string]{}) && s.first(h) {
			s.strings(h.value())
		}
	}
}

func (s *sharedSizer) strings(values ...string) {
	s.bytes += int64(len(values)) * stringHeaderBytes
	for _, v := range values {
		s.bytes += allocBytes(len(v))
	}
}

func (s *sharedSizer) player(p *Player) {
	s.text(p.age, p.transferValue, p.wage, p.bestRole, p.inf, p.contractEnd, p.clubJoinDate)
	if v := p.club.value(); v != (sharedClub{}) && s.first(p.club) {
		s.strings(v.name, v.division, v.basedIn)
	}
	if v := p.nation.value(); v != (sharedNation{}) && s.first(p.nation) {
		s.strings(v.name, v.iso, v.fifa)
	}
	if v := p.character.value(); v != (sharedCharacter{}) && s.first(p.character) {
		s.strings(v.personality, v.mediaHandling)
	}
	if v := p.loan.value(); v != (sharedLoan{}) && s.first(p.loan) {
		s.strings(v.club, v.division, v.end)
	}
	if v := p.positions; v != nil && s.first(v) {
		// Twice: the pool key spells the lists out too.
		s.bytes += 2 * (allocBytes(len(v.text)) + stringSliceBytes(v.parsed) + stringSliceBytes(v.short) + stringSliceBytes(v.groups))
	}
	if v := p.otherNations; v != nil && s.first(v) {
		s.bytes += 2 * stringSliceBytes(v.names)
	}
}

// sizeBytes bounds the heap that only this player holds, beyond its own struct.
func (p *Player) sizeBytes() int64 {
	b := allocBytes(len(p.Name)) + p.dataSizeBytes()
	if p.wideNums != nil {
		b += allocBytes(24) + allocBytes(int(unsafe.Sizeof(wideNum{}))*cap(*p.wideNums))
	}
	return b
}

// computeDatasetSize bounds the heap a Dataset holds: its player array and everything the
// players reference.
func computeDatasetSize(ds *Dataset) int64 {
	b := int64(unsafe.Sizeof(*ds)) + int64(cap(ds.Players))*int64(unsafe.Sizeof(Player{}))
	common := sharedSizer{seen: map[any]struct{}{}}
	for i := range ds.Players {
		b += ds.Players[i].sizeBytes()
		common.player(&ds.Players[i])
	}
	return b + common.bytes
}
