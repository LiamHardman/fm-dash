package main

import (
	"sync"
)

// PositionMatchCache caches position matching results for better performance
type PositionMatchCache struct {
	cache map[string]bool
	mutex sync.RWMutex
}

// Global position match cache
var positionMatchCache = &PositionMatchCache{
	cache: make(map[string]bool),
}

// ClearPositionMatchCache clears the position matching cache
func ClearPositionMatchCache() {
	positionMatchCache.mutex.Lock()
	positionMatchCache.cache = make(map[string]bool)
	positionMatchCache.mutex.Unlock()
}
