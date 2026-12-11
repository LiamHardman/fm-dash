package main

import (
	"sync"
)

// AdvancedMemoryOptimizer provides aggressive memory optimization
type AdvancedMemoryOptimizer struct {
	useOptimizedStructs bool
	useBitPacking       bool
	useStringPooling    bool
	useMemoryMapping    bool

	// String pools for common values
	clubPool        *StringPool
	positionPool    *StringPool
	nationalityPool *StringPool

	// Conversion stats
	conversions struct {
		regular   int64
		optimized int64
		byteSaved int64
		mu        sync.RWMutex
	}
}

// StringPool manages a pool of frequently used strings
type StringPool struct {
	pool map[string]string
	mu   sync.RWMutex
}

// NewStringPool creates a new string pool
func NewStringPool() *StringPool {
	return &StringPool{
		pool: make(map[string]string),
	}
}

// Intern returns an interned version of the string
func (sp *StringPool) Intern(s string) string {
	if s == "" {
		return ""
	}

	sp.mu.RLock()
	if interned, exists := sp.pool[s]; exists {
		sp.mu.RUnlock()
		return interned
	}
	sp.mu.RUnlock()

	sp.mu.Lock()
	defer sp.mu.Unlock()

	// Double-check after acquiring write lock
	if interned, exists := sp.pool[s]; exists {
		return interned
	}

	// Store the string in the pool
	sp.pool[s] = s
	return s
}

// GlobalAdvancedOptimizer is the global instance
var GlobalAdvancedOptimizer = &AdvancedMemoryOptimizer{
	useOptimizedStructs: true,
	useBitPacking:       true,
	useStringPooling:    true,
	useMemoryMapping:    false, // Enable for very large datasets

	clubPool:        NewStringPool(),
	positionPool:    NewStringPool(),
	nationalityPool: NewStringPool(),
}

// GetOptimizationStats returns optimization statistics
func (amo *AdvancedMemoryOptimizer) GetOptimizationStats() map[string]interface{} {
	amo.conversions.mu.RLock()
	defer amo.conversions.mu.RUnlock()

	stats := map[string]interface{}{
		"regular_players_processed": amo.conversions.regular,
		"optimized_players_created": amo.conversions.optimized,
		"total_bytes_saved":         amo.conversions.byteSaved,
		"total_mb_saved":            float64(amo.conversions.byteSaved) / 1024 / 1024,
		"use_optimized_structs":     amo.useOptimizedStructs,
		"use_bit_packing":           amo.useBitPacking,
		"use_string_pooling":        amo.useStringPooling,
		"use_memory_mapping":        amo.useMemoryMapping,
	}

	if amo.conversions.regular > 0 {
		stats["avg_bytes_saved_per_player"] = amo.conversions.byteSaved / amo.conversions.regular
		stats["memory_reduction_percent"] = float64(amo.conversions.byteSaved) / (float64(amo.conversions.regular) * 65536) * 100 // Assume 64KB per player
	}

	// String pool stats
	amo.clubPool.mu.RLock()
	stats["club_pool_size"] = len(amo.clubPool.pool)
	amo.clubPool.mu.RUnlock()

	amo.positionPool.mu.RLock()
	stats["position_pool_size"] = len(amo.positionPool.pool)
	amo.positionPool.mu.RUnlock()

	amo.nationalityPool.mu.RLock()
	stats["nationality_pool_size"] = len(amo.nationalityPool.pool)
	amo.nationalityPool.mu.RUnlock()

	return stats
}
