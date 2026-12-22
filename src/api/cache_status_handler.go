package main

import (
	"encoding/json"
	"net/http"
)

// cacheStatusHandler returns cache statistics and status
func cacheStatusHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		WriteErrorResponse(w, r, "method_not_allowed", "Only GET method is allowed", nil, http.StatusMethodNotAllowed)
		return
	}

	cacheCount, totalItems := getMemCacheStats()

	status := map[string]interface{}{
		"memory_cache": map[string]interface{}{
			"items_count": cacheCount,
			"total_items": totalItems,
			"status":      "active",
		},
		"persistent_cache": map[string]interface{}{
			"version": cacheVersion,
			"types":   []string{"percentiles", "bargain_hunter", "search", "nation_ratings"},
		},
		"cache_config": map[string]interface{}{
			"default_ttl":      "5m",
			"cleanup_interval": "10m",
			"invalidation":     "automatic",
		},
	}

	w.Header().Set("Content-Type", "application/json")
	setCORSHeaders(w, r)
	if err := json.NewEncoder(w).Encode(status); err != nil {
		WriteErrorResponse(w, r, "response_encoding_failed", "Error encoding cache status", nil, http.StatusInternalServerError)
	}
}
