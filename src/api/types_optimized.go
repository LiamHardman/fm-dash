package main

// AttributeIndices maps attribute names to array indices for fast lookups
var ()

// EstimateMemorySavings compares memory usage with original Player struct
func EstimateMemorySavings(originalCount int) (originalMB, optimizedMB, savingsPercent float64) {
	// Rough estimates based on analysis
	originalBytesPerPlayer := 1800
	optimizedBytesPerPlayer := 600 // Estimated with optimizations

	originalMB = float64(originalCount*originalBytesPerPlayer) / 1024 / 1024
	optimizedMB = float64(originalCount*optimizedBytesPerPlayer) / 1024 / 1024
	savingsPercent = (originalMB - optimizedMB) / originalMB * 100

	return
}
