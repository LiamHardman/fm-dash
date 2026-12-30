package main

import (
	"context"
	"fmt"
	"slices"
	"time"
)

// HybridSearchService combines fast index-based search with parallel processing for large result sets
type HybridSearchService struct {
	fastSearch *FastSearchService
}

// NewHybridSearchService creates a new hybrid search service
func NewHybridSearchService() *HybridSearchService {
	return &HybridSearchService{
		fastSearch: NewFastSearchService(),
	}
}

// Search performs optimized search using the best strategy based on dataset size and query.
// Results are in the order of SearchIndex.FastSearch, with at most maxPerType of each type.
func (hss *HybridSearchService) Search(ctx context.Context, datasetID, query string, maxPerType int) ([]SearchResult, error) {
	searchStart := time.Now()

	// For most searches, use the fast index-based search
	results, err := hss.fastSearch.Search(ctx, datasetID, query, maxPerType)
	searchTime := time.Since(searchStart)

	logInfo(ctx, "Hybrid search completed",
		"dataset_id", datasetID,
		"query", query,
		"results_count", len(results),
		"search_time_ms", searchTime.Milliseconds(),
		"search_method", "fast_index")

	if err != nil {
		return nil, err
	}

	// If we have too few results and the query is very specific,
	// fall back to parallel search for comprehensive coverage
	if len(results) < maxPerType/4 && len(query) >= 4 {
		return hss.comprehensiveSearch(datasetID, query, results, maxPerType)
	}

	return results, nil
}

// comprehensiveSearch replaces the players in results, which matched by name only, with those
// who match by any field. Results already hold every matching team, league and nation.
func (hss *HybridSearchService) comprehensiveSearch(datasetID, query string, results []SearchResult, maxPerType int) ([]SearchResult, error) {
	// Get player data
	players, _, err := GetPlayerData(datasetID)
	if err != nil {
		return nil, fmt.Errorf("load dataset %s: %w", datasetID, err)
	}

	// Use parallel search for comprehensive results
	searchFields := []string{"name", "club", "position", "nationality", "division"}
	matches := ParallelSearchPlayers(players, query, searchFields)

	results = slices.DeleteFunc(results, func(r SearchResult) bool { return r.Type == "player" })
	return append(results, topPlayerResults(players, slices.Values(matches), maxPerType)...), nil
}

// Helper formatting functions
func formatPlayerDescriptionFromPtr(player *Player) string {
	return player.Club() + " • " + player.Division() + " (" + formatOverall(player.Overall()) + " OVR)"
}

func formatPlayerURLFromPtr(player *Player) string {
	return "/dataset/?search=" + player.Name
}

// InvalidateIndex invalidates the search index for a dataset
func (hss *HybridSearchService) InvalidateIndex(datasetID string) {
	hss.fastSearch.InvalidateIndex(datasetID)
}

// Global hybrid search service instance
var globalHybridSearchService = NewHybridSearchService()

// GetHybridSearchService returns the global hybrid search service
func GetHybridSearchService() *HybridSearchService {
	return globalHybridSearchService
}
