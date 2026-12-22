package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
)

// Cache version - increment when calculation logic changes
const cacheVersion = "1.1"

// cacheHandler reads (GET) and clears (DELETE) stored cache entries. Entries are only written by the
// server itself: clients are not trusted to say what a calculation returned.
func cacheHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ctx, span := StartSpan(ctx, "api.cache.operation")
	defer span.End()

	cacheType, cacheKey, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, "/api/cache/"), "/")
	if !ok {
		WriteErrorResponse(w, r, "invalid_cache_endpoint", "Invalid cache endpoint format", nil, http.StatusBadRequest)
		return
	}
	SetSpanAttributes(ctx,
		attribute.String("cache.type", cacheType),
		attribute.String("http.method", r.Method),
	)
	prefix, ok := cacheEntryPrefixes[cacheType]
	if !ok {
		WriteErrorResponse(w, r, "unknown_cache_type", "Unknown cache type", nil, http.StatusBadRequest)
		return
	}
	entryID := prefix + cacheKey

	switch r.Method {
	case http.MethodGet:
		data, err := storage.Retrieve(entryID)
		if err != nil {
			RecordCacheOperation(ctx, cacheType, "get", "miss")
			WriteErrorResponse(w, r, "cache_not_found", "Cache not found", nil, http.StatusNotFound)
			return
		}
		RecordCacheOperation(ctx, cacheType, "get", "hit")
		content := data.CacheData
		if content == "" {
			content = data.CurrencySymbol // where entries used to be kept
		}
		w.Header().Set("Content-Type", "application/json")
		setCORSHeaders(w, r)
		if _, err := w.Write([]byte(content)); err != nil {
			logError(ctx, "Error writing cache response", "error", err, "cache_type", cacheType)
		}

	case http.MethodDelete:
		outcome := "success"
		if err := storage.Delete(entryID); err != nil {
			outcome = "error"
			logError(ctx, "Error deleting cache entry", "error", err, "cache_type", cacheType, "cache_key", cacheKey)
		}
		RecordCacheOperation(ctx, cacheType, "delete", outcome)
		w.Header().Set("Content-Type", "application/json")
		setCORSHeaders(w, r)
		if err := json.NewEncoder(w).Encode(map[string]string{"status": "deleted"}); err != nil {
			logError(ctx, "Error encoding cache deletion response", "error", err, "cache_type", cacheType)
		}

	default:
		WriteErrorResponse(w, r, "method_not_allowed", "Method not allowed", nil, http.StatusMethodNotAllowed)
	}
}

// cacheEntryPrefixes maps each cache type in a /api/cache/ path to the prefix of its entries in
// storage.
var cacheEntryPrefixes = map[string]string{
	"percentiles":    "cache_percentiles_",
	"bargain-hunter": "cache_bargain_hunter_",
	"search":         "cache_search_",
}

// PercentilesCacheKey represents the cache key for percentiles calculation
type PercentilesCacheKey struct {
	DatasetID      string `json:"datasetId"`
	PlayerName     string `json:"playerName"`
	DivisionFilter string `json:"divisionFilter"`
	TargetDivision string `json:"targetDivision"`
	PlayerCount    int    `json:"playerCount"`
	DataHash       string `json:"dataHash"`
}

// PercentilesCacheData represents cached percentiles data
type PercentilesCacheData struct {
	Version     string                        `json:"version"`
	GeneratedAt time.Time                     `json:"generatedAt"`
	CacheKey    PercentilesCacheKey           `json:"cacheKey"`
	Percentiles map[string]map[string]float64 `json:"percentiles"`
}

// generatePercentilesCacheKey generates a cache key for percentiles calculation
func generatePercentilesCacheKey(ctx context.Context, datasetID, playerName, divisionFilter, targetDivision string, players []Player) string {
	logDebug(ctx, "Generating percentiles cache key", "dataset_id", datasetID, "player_name", playerName, "player_count", len(players))
	start := time.Now()

	// Create a simple hash based on key parameters and dataset state
	playerCount := len(players)

	// Create a small hash from player data to detect changes
	samplePlayerData := ""
	if len(players) > 0 {
		// Sample first 10 players' names and overalls
		sampleSize := 10
		if len(players) < sampleSize {
			sampleSize = len(players)
		}
		for i := 0; i < sampleSize; i++ {
			samplePlayerData += fmt.Sprintf("%s:%d;", players[i].Name, players[i].Overall)
		}
	}

	// Simple hash function
	cacheInput := fmt.Sprintf("%s:%s:%s:%s:%d:%s",
		datasetID, playerName, divisionFilter, targetDivision, playerCount, samplePlayerData)

	hash := 0
	for i := 0; i < len(cacheInput); i++ {
		char := int(cacheInput[i])
		hash = ((hash << 5) - hash) + char
		hash &= hash // Convert to 32-bit integer
	}

	cacheKey := fmt.Sprintf("percentiles_%s", fmt.Sprintf("%016x", uint64(hash))[:12])

	logDebug(ctx, "Generated percentiles cache key", "cache_key", cacheKey, "duration_ms", time.Since(start).Milliseconds())
	return cacheKey
}

// savePercentilesToCache saves percentiles calculation to cache
func savePercentilesToCache(ctx context.Context, cacheKey, datasetID, playerName, divisionFilter, targetDivision string, players []Player, percentiles map[string]map[string]float64) {
	logInfo(ctx, "Starting percentiles cache save", "cache_key", cacheKey, "dataset_id", datasetID, "player_count", len(players))
	start := time.Now()

	cacheData := PercentilesCacheData{
		Version:     cacheVersion,
		GeneratedAt: time.Now(),
		CacheKey: PercentilesCacheKey{
			DatasetID:      datasetID,
			PlayerName:     playerName,
			DivisionFilter: divisionFilter,
			TargetDivision: targetDivision,
			PlayerCount:    len(players),
			DataHash:       generateDataHash(ctx, players),
		},
		Percentiles: percentiles,
	}

	// Use the existing storage interface through a custom cache storage path
	// We'll create a separate cache dataset ID for this
	cacheDatasetID := fmt.Sprintf("cache_percentiles_%s", cacheKey)

	// Create a cache DatasetData using the dedicated cache field
	cacheDataset := DatasetData{
		Players:   []Player{}, // Empty since we're storing cache data separately
		CacheData: "",         // We'll encode our cache data here as JSON
	}

	// Encode our cache data as JSON and store it in the cache data field
	cacheJSON, err := json.Marshal(cacheData)
	if err != nil {
		logError(ctx, "Error marshaling percentiles cache data", "error", err, "cache_key", cacheKey)
		return
	}

	cacheDataset.CacheData = string(cacheJSON)

	if err := storage.Store(cacheDatasetID, cacheDataset); err != nil {
		logError(ctx, "Error storing percentiles cache", "error", err, "cache_key", cacheKey, "cache_dataset_id", cacheDatasetID)
		return
	}

	logDebug(ctx, "Percentiles cached successfully", "cache_key", cacheKey, "duration_ms", time.Since(start).Milliseconds())
}

// loadPercentilesFromCache loads percentiles calculation from cache
func loadPercentilesFromCache(ctx context.Context, cacheKey, datasetID, playerName, divisionFilter, targetDivision string, players []Player) (map[string]map[string]float64, bool) {
	logInfo(ctx, "Starting percentiles cache load", "cache_key", cacheKey, "dataset_id", datasetID, "player_count", len(players))
	start := time.Now()

	cacheDatasetID := fmt.Sprintf("cache_percentiles_%s", cacheKey)

	dummyData, err := storage.Retrieve(cacheDatasetID)
	if err != nil {
		logDebug(ctx, "Percentiles cache miss", "cache_key", cacheKey, "error", err.Error())
		return nil, false
	}

	// Decode our cache data from the cache data field
	var cacheData PercentilesCacheData
	cacheSource := dummyData.CacheData
	if cacheSource == "" {
		// Fallback to currency symbol for backward compatibility
		cacheSource = dummyData.CurrencySymbol
	}
	if err := json.Unmarshal([]byte(cacheSource), &cacheData); err != nil {
		logError(ctx, "Error unmarshaling percentiles cache data", "error", err, "cache_key", cacheKey)
		return nil, false
	}

	// Validate cache data
	if cacheData.Version != cacheVersion {
		logDebug(ctx, "Percentiles cache version mismatch, recalculating", "cache_version", cacheData.Version, "expected_version", cacheVersion)
		return nil, false
	}

	if cacheData.CacheKey.DatasetID != datasetID ||
		cacheData.CacheKey.PlayerName != playerName ||
		cacheData.CacheKey.DivisionFilter != divisionFilter ||
		cacheData.CacheKey.TargetDivision != targetDivision {
		logDebug(ctx, "Percentiles cache key mismatch, recalculating", "cache_key", cacheKey)
		return nil, false
	}

	if cacheData.CacheKey.PlayerCount != len(players) {
		logDebug(ctx, "Player count changed, recalculating percentiles",
			"cached_count", cacheData.CacheKey.PlayerCount,
			"current_count", len(players))
		return nil, false
	}

	if cacheData.CacheKey.DataHash != generateDataHash(ctx, players) {
		logDebug(ctx, "Dataset hash changed, recalculating percentiles", "cache_key", cacheKey)
		return nil, false
	}

	logDebug(ctx, "Loaded percentiles from cache",
		"cache_key", cacheKey,
		"generated_at", cacheData.GeneratedAt.Format(time.RFC3339),
		"duration_ms", time.Since(start).Milliseconds())
	return cacheData.Percentiles, true
}

// generateDataHash creates a simple hash from player data to detect changes
func generateDataHash(ctx context.Context, players []Player) string {
	logDebug(ctx, "Generating data hash", "player_count", len(players))
	start := time.Now()

	if len(players) == 0 {
		logDebug(ctx, "Empty player list, returning empty hash", "duration_ms", time.Since(start).Milliseconds())
		return ""
	}

	// Sample first and last 5 players for efficiency
	sampleData := ""
	sampleSize := 5

	// First 5 players
	for i := 0; i < sampleSize && i < len(players); i++ {
		sampleData += fmt.Sprintf("%s:%d:%s;", players[i].Name, players[i].Overall, players[i].Club)
	}

	// Last 5 players (if dataset is large enough)
	if len(players) > sampleSize*2 {
		for i := len(players) - sampleSize; i < len(players); i++ {
			sampleData += fmt.Sprintf("%s:%d:%s;", players[i].Name, players[i].Overall, players[i].Club)
		}
	}

	// Simple hash
	hash := 0
	for i := 0; i < len(sampleData); i++ {
		char := int(sampleData[i])
		hash = ((hash << 5) - hash) + char
		hash &= hash
	}

	hashResult := fmt.Sprintf("%016x", uint64(hash))[:8]
	logDebug(ctx, "Generated data hash", "hash", hashResult, "duration_ms", time.Since(start).Milliseconds())
	return hashResult
}

// PlayerPercentilesCacheKey represents the cache key for player percentiles calculation
type PlayerPercentilesCacheKey struct {
	DatasetID       string `json:"datasetId"`
	PlayerUID       string `json:"playerUID"`
	CompareDivision string `json:"compareDivision"`
	ComparePosition string `json:"comparePosition"`
	PlayerCount     int    `json:"playerCount"`
	DataHash        string `json:"dataHash"`
}

// PlayerPercentilesCacheData represents cached player percentiles data
type PlayerPercentilesCacheData struct {
	Version     string                    `json:"version"`
	GeneratedAt time.Time                 `json:"generatedAt"`
	CacheKey    PlayerPercentilesCacheKey `json:"cacheKey"`
	Percentiles map[string]interface{}    `json:"percentiles"`
}

// generatePlayerPercentilesCacheKey generates a cache key for player percentiles calculation
func generatePlayerPercentilesCacheKey(ctx context.Context, datasetID, playerUID, compareDivision, comparePosition string, players []Player) string {
	logDebug(ctx, "Generating player percentiles cache key", "dataset_id", datasetID, "player_uid", playerUID, "player_count", len(players))
	start := time.Now()

	// Create a simple hash based on key parameters and dataset state
	playerCount := len(players)

	// Create a small hash from player data to detect changes
	samplePlayerData := ""
	if len(players) > 0 {
		// Sample first 10 players' names and overalls
		sampleSize := 10
		if len(players) < sampleSize {
			sampleSize = len(players)
		}
		for i := 0; i < sampleSize; i++ {
			samplePlayerData += fmt.Sprintf("%s:%d;", players[i].Name, players[i].Overall)
		}
	}

	// Simple hash function
	cacheInput := fmt.Sprintf("%s:%s:%s:%s:%d:%s",
		datasetID, playerUID, compareDivision, comparePosition, playerCount, samplePlayerData)

	hash := 0
	for i := 0; i < len(cacheInput); i++ {
		char := int(cacheInput[i])
		hash = ((hash << 5) - hash) + char
		hash &= hash // Convert to 32-bit integer
	}

	cacheKey := fmt.Sprintf("player_percentiles_%s", fmt.Sprintf("%016x", uint64(hash))[:12])

	logDebug(ctx, "Generated player percentiles cache key", "cache_key", cacheKey, "duration_ms", time.Since(start).Milliseconds())
	return cacheKey
}

// savePlayerPercentilesToCache saves player percentiles calculation to cache
func savePlayerPercentilesToCache(ctx context.Context, cacheKey, datasetID, playerUID, compareDivision, comparePosition string, players []Player, percentiles map[string]interface{}) {
	logInfo(ctx, "Starting player percentiles cache save", "cache_key", cacheKey, "dataset_id", datasetID, "player_count", len(players))
	start := time.Now()

	cacheData := PlayerPercentilesCacheData{
		Version:     cacheVersion,
		GeneratedAt: time.Now(),
		CacheKey: PlayerPercentilesCacheKey{
			DatasetID:       datasetID,
			PlayerUID:       playerUID,
			CompareDivision: compareDivision,
			ComparePosition: comparePosition,
			PlayerCount:     len(players),
			DataHash:        generateDataHash(ctx, players),
		},
		Percentiles: percentiles,
	}

	// Use the existing storage interface through a custom cache storage path
	cacheDatasetID := fmt.Sprintf("cache_player_percentiles_%s", cacheKey)

	// Create a cache DatasetData using the dedicated cache field
	cacheDataset := DatasetData{
		Players:   []Player{}, // Empty since we're storing cache data separately
		CacheData: "",         // We'll encode our cache data here as JSON
	}

	// Encode our cache data as JSON and store it in the cache data field
	cacheJSON, err := json.Marshal(cacheData)
	if err != nil {
		logError(ctx, "Error marshaling player percentiles cache data", "error", err, "cache_key", cacheKey)
		return
	}

	cacheDataset.CacheData = string(cacheJSON)

	if err := storage.Store(cacheDatasetID, cacheDataset); err != nil {
		logError(ctx, "Error storing player percentiles cache", "error", err, "cache_key", cacheKey, "cache_dataset_id", cacheDatasetID)
		return
	}

	logDebug(ctx, "Player percentiles cached successfully", "cache_key", cacheKey, "duration_ms", time.Since(start).Milliseconds())
}

// loadPlayerPercentilesFromCache loads player percentiles calculation from cache
func loadPlayerPercentilesFromCache(ctx context.Context, cacheKey, datasetID, playerUID, compareDivision, comparePosition string, players []Player) (map[string]interface{}, bool) {
	logInfo(ctx, "Starting player percentiles cache load", "cache_key", cacheKey, "dataset_id", datasetID, "player_count", len(players))
	start := time.Now()

	cacheDatasetID := fmt.Sprintf("cache_player_percentiles_%s", cacheKey)

	dummyData, err := storage.Retrieve(cacheDatasetID)
	if err != nil {
		logDebug(ctx, "Player percentiles cache miss", "cache_key", cacheKey, "error", err.Error())
		return nil, false
	}

	// Decode our cache data from the cache data field
	var cacheData PlayerPercentilesCacheData
	cacheSource := dummyData.CacheData
	if cacheSource == "" {
		// Fallback to currency symbol for backward compatibility
		cacheSource = dummyData.CurrencySymbol
	}
	if err := json.Unmarshal([]byte(cacheSource), &cacheData); err != nil {
		logError(ctx, "Error unmarshaling player percentiles cache data", "error", err, "cache_key", cacheKey)
		return nil, false
	}

	// Validate cache data
	if cacheData.Version != cacheVersion {
		logDebug(ctx, "Player percentiles cache version mismatch, recalculating", "cache_version", cacheData.Version, "expected_version", cacheVersion)
		return nil, false
	}

	if cacheData.CacheKey.DatasetID != datasetID ||
		cacheData.CacheKey.PlayerUID != playerUID ||
		cacheData.CacheKey.CompareDivision != compareDivision ||
		cacheData.CacheKey.ComparePosition != comparePosition {
		logDebug(ctx, "Player percentiles cache key mismatch, recalculating", "cache_key", cacheKey)
		return nil, false
	}

	if cacheData.CacheKey.PlayerCount != len(players) {
		logDebug(ctx, "Player count changed, recalculating player percentiles",
			"cached_count", cacheData.CacheKey.PlayerCount,
			"current_count", len(players))
		return nil, false
	}

	if cacheData.CacheKey.DataHash != generateDataHash(ctx, players) {
		logDebug(ctx, "Dataset hash changed, recalculating player percentiles", "cache_key", cacheKey)
		return nil, false
	}

	logDebug(ctx, "Loaded player percentiles from cache",
		"cache_key", cacheKey,
		"generated_at", cacheData.GeneratedAt.Format(time.RFC3339),
		"duration_ms", time.Since(start).Milliseconds())
	return cacheData.Percentiles, true
}

// BargainHunterCacheKey represents the cache key for bargain hunter calculation
type BargainHunterCacheKey struct {
	DatasetID   string `json:"datasetId"`
	MaxBudget   int64  `json:"maxBudget"`
	MaxSalary   int64  `json:"maxSalary"`
	MinAge      int    `json:"minAge"`
	MaxAge      int    `json:"maxAge"`
	MinOverall  int    `json:"minOverall"`
	PlayerCount int    `json:"playerCount"`
	DataHash    string `json:"dataHash"`
}

// BargainHunterCacheData represents cached bargain hunter data
type BargainHunterCacheData struct {
	Version     string                  `json:"version"`
	GeneratedAt time.Time               `json:"generatedAt"`
	CacheKey    BargainHunterCacheKey   `json:"cacheKey"`
	Results     []BargainHunterResponse `json:"results"`
}

// generateBargainHunterCacheKey generates a cache key for bargain hunter calculation
func generateBargainHunterCacheKey(ctx context.Context, datasetID string, maxBudget, maxSalary int64, minAge, maxAge, minOverall int, players []Player) string {
	logDebug(ctx, "Generating bargain hunter cache key", "dataset_id", datasetID, "player_count", len(players), "max_budget", maxBudget)
	start := time.Now()

	playerCount := len(players)
	dataHash := generateDataHash(ctx, players)

	// Simple hash function
	cacheInput := fmt.Sprintf("%s:%d:%d:%d:%d:%d:%d:%s",
		datasetID, maxBudget, maxSalary, minAge, maxAge, minOverall, playerCount, dataHash)

	hash := 0
	for i := 0; i < len(cacheInput); i++ {
		char := int(cacheInput[i])
		hash = ((hash << 5) - hash) + char
		hash &= hash
	}

	cacheKey := fmt.Sprintf("bargain_hunter_%s", fmt.Sprintf("%016x", uint64(hash))[:12])

	logDebug(ctx, "Generated bargain hunter cache key", "cache_key", cacheKey, "duration_ms", time.Since(start).Milliseconds())
	return cacheKey
}

// saveBargainHunterToCache saves bargain hunter calculation to cache
func saveBargainHunterToCache(ctx context.Context, cacheKey, datasetID string, maxBudget, maxSalary int64, minAge, maxAge, minOverall int, players []Player, results []BargainHunterResponse) {
	logInfo(ctx, "Starting bargain hunter cache save", "cache_key", cacheKey, "dataset_id", datasetID, "player_count", len(players), "results_count", len(results))
	start := time.Now()

	cacheData := BargainHunterCacheData{
		Version:     cacheVersion,
		GeneratedAt: time.Now(),
		CacheKey: BargainHunterCacheKey{
			DatasetID:   datasetID,
			MaxBudget:   maxBudget,
			MaxSalary:   maxSalary,
			MinAge:      minAge,
			MaxAge:      maxAge,
			MinOverall:  minOverall,
			PlayerCount: len(players),
			DataHash:    generateDataHash(ctx, players),
		},
		Results: results,
	}

	cacheDatasetID := fmt.Sprintf("cache_bargain_hunter_%s", cacheKey)

	cacheDataset := DatasetData{
		Players:   []Player{},
		CacheData: "",
	}

	cacheJSON, err := json.Marshal(cacheData)
	if err != nil {
		logError(ctx, "Error marshaling bargain hunter cache data", "error", err, "cache_key", cacheKey)
		return
	}

	cacheDataset.CacheData = string(cacheJSON)

	if err := storage.Store(cacheDatasetID, cacheDataset); err != nil {
		logError(ctx, "Error storing bargain hunter cache", "error", err, "cache_key", cacheKey, "cache_dataset_id", cacheDatasetID)
		return
	}

	logDebug(ctx, "Bargain hunter results cached successfully", "cache_key", cacheKey, "duration_ms", time.Since(start).Milliseconds())
}

// loadBargainHunterFromCache loads bargain hunter calculation from cache
func loadBargainHunterFromCache(ctx context.Context, cacheKey, datasetID string, maxBudget, maxSalary int64, minAge, maxAge, minOverall int, players []Player) ([]BargainHunterResponse, bool) {
	logInfo(ctx, "Starting bargain hunter cache load", "cache_key", cacheKey, "dataset_id", datasetID, "player_count", len(players))
	start := time.Now()

	cacheDatasetID := fmt.Sprintf("cache_bargain_hunter_%s", cacheKey)

	dummyData, err := storage.Retrieve(cacheDatasetID)
	if err != nil {
		logDebug(ctx, "Bargain hunter cache miss", "cache_key", cacheKey, "error", err.Error())
		return nil, false
	}

	var cacheData BargainHunterCacheData
	cacheSource := dummyData.CacheData
	if cacheSource == "" {
		// Fallback to currency symbol for backward compatibility
		cacheSource = dummyData.CurrencySymbol
	}
	if err := json.Unmarshal([]byte(cacheSource), &cacheData); err != nil {
		logError(ctx, "Error unmarshaling bargain hunter cache data", "error", err, "cache_key", cacheKey)
		return nil, false
	}

	// Validate cache data
	if cacheData.Version != cacheVersion {
		logDebug(ctx, "Bargain hunter cache version mismatch, recalculating", "cache_version", cacheData.Version, "expected_version", cacheVersion)
		return nil, false
	}

	if cacheData.CacheKey.DatasetID != datasetID ||
		cacheData.CacheKey.MaxBudget != maxBudget ||
		cacheData.CacheKey.MaxSalary != maxSalary ||
		cacheData.CacheKey.MinAge != minAge ||
		cacheData.CacheKey.MaxAge != maxAge ||
		cacheData.CacheKey.MinOverall != minOverall {
		logDebug(ctx, "Bargain hunter cache key mismatch, recalculating", "cache_key", cacheKey)
		return nil, false
	}

	if cacheData.CacheKey.PlayerCount != len(players) {
		logDebug(ctx, "Player count changed, recalculating bargain hunter",
			"cached_count", cacheData.CacheKey.PlayerCount,
			"current_count", len(players))
		return nil, false
	}

	if cacheData.CacheKey.DataHash != generateDataHash(ctx, players) {
		logDebug(ctx, "Dataset hash changed, recalculating bargain hunter", "cache_key", cacheKey)
		return nil, false
	}

	logDebug(ctx, "Loaded bargain hunter results from cache",
		"cache_key", cacheKey,
		"generated_at", cacheData.GeneratedAt.Format(time.RFC3339),
		"duration_ms", time.Since(start).Milliseconds())
	return cacheData.Results, true
}
