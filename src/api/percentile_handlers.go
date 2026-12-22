package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// PercentileRequest represents the request body for percentile recalculation
type PercentileRequest struct {
	PlayerName     string `json:"playerName"`
	DivisionFilter string `json:"divisionFilter"`
	TargetDivision string `json:"targetDivision"`
}

// PlayerPercentilesRequest represents a request for player percentiles by UID
type PlayerPercentilesRequest struct {
	PlayerUID       string `json:"playerUID"`
	CompareDivision string `json:"compareDivision"` // "all", "same", "top5"
	ComparePosition string `json:"comparePosition"` // position group like "Global", "Midfielders", etc.
}

// percentilesHandler handles POST requests to recalculate percentiles for a specific player with division filtering
func percentilesHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if r.Method != http.MethodPost {
		WriteErrorResponse(w, r, "method_not_allowed", "Only POST method is allowed", nil, http.StatusMethodNotAllowed)
		return
	}

	pathParts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/percentiles/"), "/")
	if len(pathParts) == 0 || pathParts[0] == "" {
		WriteErrorResponse(w, r, "missing_dataset_id", "Dataset ID is missing in the request path", nil, http.StatusBadRequest)
		return
	}
	datasetID := pathParts[0]

	var req PercentileRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteErrorResponse(w, r, "invalid_request_body", "Error parsing request body: "+err.Error(), nil, http.StatusBadRequest)
		return
	}

	logInfo(ctx, "Processing percentiles request",
		"dataset_id", datasetID,
		"player_name", req.PlayerName,
		"division_filter", req.DivisionFilter,
		"target_division", req.TargetDivision)

	// Get the full dataset
	players, _, err := GetPlayerDataContext(r.Context(), datasetID)
	if err != nil {
		logWarn(ctx, "Player data not found", "error", err, "dataset_id", datasetID)
		writeDatasetError(w, r, err, "dataset_not_found", "Player data not found for the given ID.")
		return
	}

	// Find the specific player
	var targetPlayerIndex = -1
	for i := range players {
		if players[i].Name == req.PlayerName {
			targetPlayerIndex = i
			break
		}
	}

	if targetPlayerIndex == -1 {
		WriteErrorResponse(w, r, "player_not_found", "Player not found in dataset", nil, http.StatusNotFound)
		return
	}

	// Parse division filter
	var divisionFilter = DivisionFilterAll
	switch req.DivisionFilter {
	case "same":
		divisionFilter = DivisionFilterSame
	case "top5":
		divisionFilter = DivisionFilterTop5
	case "all", "":
		divisionFilter = DivisionFilterAll
	}

	// NEW: Generate cache key and try to load from cache first
	cacheKey := generatePercentilesCacheKey(ctx, datasetID, req.PlayerName, req.DivisionFilter, req.TargetDivision, players)

	logDebug(ctx, "Generated cache key for percentiles request",
		"dataset_id", datasetID,
		"player_name", req.PlayerName,
		"division_filter", req.DivisionFilter,
		"target_division", req.TargetDivision,
		"cache_key", cacheKey,
		"player_count", len(players))

	// Try to load from cache
	if cachedPercentiles, found := loadPercentilesFromCache(ctx, cacheKey, datasetID, req.PlayerName, req.DivisionFilter, req.TargetDivision, players); found {
		logDebug(ctx, "ðŸŽ¯ CACHE HIT - Returning cached percentiles",
			"dataset_id", datasetID,
			"player_name", req.PlayerName,
			"division_filter", req.DivisionFilter,
			"target_division", req.TargetDivision,
			"cache_key", cacheKey)

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Cache-Status", "HIT")
		setCORSHeaders(w, r)
		if err := json.NewEncoder(w).Encode(cachedPercentiles); err != nil {
			logError(ctx, "Error encoding JSON response for cached percentiles", "dataset_id", sanitizeForLogging(datasetID), "error", err)
			WriteErrorResponse(w, r, "response_encoding_failed", "Error encoding response", nil, http.StatusInternalServerError)
		}
		return
	}

	// Cache miss - perform optimized calculation
	logDebug(ctx, "ðŸ’« CACHE MISS - calculating percentiles",
		"dataset_id", datasetID,
		"player_name", req.PlayerName,
		"division_filter", req.DivisionFilter,
		"target_division", req.TargetDivision,
		"cache_key", cacheKey)

	// OPTIMIZATION: Filter players first, then only copy the filtered subset
	var filteredPlayers []Player
	var targetPlayerInFiltered bool

	// Filter players based on division criteria
	for i := range players {
		if isPlayerInTargetDivision(&players[i], divisionFilter, req.TargetDivision) {
			filteredPlayers = append(filteredPlayers, players[i])
			if i == targetPlayerIndex {
				targetPlayerInFiltered = true
			}
		}
	}

	// If target player is not in filtered set, add them
	if !targetPlayerInFiltered {
		filteredPlayers = append(filteredPlayers, players[targetPlayerIndex])
	}

	logDebug(ctx, "Filtered players for percentile calculation",
		"total_players", len(players),
		"filtered_players", len(filteredPlayers),
		"target_player_included", targetPlayerInFiltered)

	// Create a copy of only the filtered players (much smaller dataset)
	playersCopy := make([]Player, len(filteredPlayers))
	copy(playersCopy, filteredPlayers)

	// Calculate percentiles only for the filtered subset
	resetPercentileOverlay(playersCopy)
	CalculatePlayerPerformancePercentilesWithDivisionFilter(playersCopy, DivisionFilterAll, "")

	// Find the target player in the filtered copy
	var updatedPlayer *Player
	for i := range playersCopy {
		if playersCopy[i].Name == req.PlayerName {
			updatedPlayer = &playersCopy[i]
			break
		}
	}

	if updatedPlayer == nil {
		WriteErrorResponse(w, r, "player_not_found", "Player not found after calculation", nil, http.StatusInternalServerError)
		return
	}

	// Get the updated percentiles for the target player
	updatedPercentiles := updatedPlayer.PercentilesCopy()

	// NEW: Save to cache for future requests
	go func() {
		savePercentilesToCache(ctx, cacheKey, datasetID, req.PlayerName, req.DivisionFilter, req.TargetDivision, players, updatedPercentiles)
	}()

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Cache-Status", "MISS")
	setCORSHeaders(w, r)
	if err := json.NewEncoder(w).Encode(updatedPercentiles); err != nil {
		logError(ctx, "Error encoding JSON response for percentiles", "dataset_id", sanitizeForLogging(datasetID), "error", err)
		WriteErrorResponse(w, r, "response_encoding_failed", "Error encoding response", nil, http.StatusInternalServerError)
	}
}

// playerPercentilesHandler handles POST requests to get percentiles for a specific player by UID
func playerPercentilesHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if r.Method != http.MethodPost {
		WriteErrorResponse(w, r, "method_not_allowed", "Only POST method is allowed", nil, http.StatusMethodNotAllowed)
		return
	}

	pathParts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/player-percentiles/"), "/")
	if len(pathParts) == 0 || pathParts[0] == "" {
		WriteErrorResponse(w, r, "missing_dataset_id", "Dataset ID is missing in the request path", nil, http.StatusBadRequest)
		return
	}
	datasetID := pathParts[0]

	var req PlayerPercentilesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteErrorResponse(w, r, "invalid_request_body", "Error parsing request body: "+err.Error(), nil, http.StatusBadRequest)
		return
	}

	logInfo(ctx, "Processing player percentiles request",
		"dataset_id", datasetID,
		"player_uid", req.PlayerUID,
		"compare_division", req.CompareDivision,
		"compare_position", req.ComparePosition)

	// Get the full dataset
	players, _, err := GetPlayerDataContext(r.Context(), datasetID)
	if err != nil {
		logWarn(ctx, "Player data not found", "error", err, "dataset_id", datasetID)
		writeDatasetError(w, r, err, "dataset_not_found", "Player data not found for the given ID.")
		return
	}

	// Find the specific player by UID
	var targetPlayer *Player
	playerUID, err := strconv.ParseInt(req.PlayerUID, 10, 64)
	if err != nil {
		WriteErrorResponse(w, r, "invalid_player_uid", "Invalid player UID format", nil, http.StatusBadRequest)
		return
	}

	for i := range players {
		if players[i].UID == playerUID {
			targetPlayer = &players[i]
			break
		}
	}

	if targetPlayer == nil {
		WriteErrorResponse(w, r, "player_not_found", "Player not found in dataset", nil, http.StatusNotFound)
		return
	}

	// Parse division filter
	var divisionFilter DivisionFilter
	var targetDivision = ""

	switch req.CompareDivision {
	case "same":
		divisionFilter = DivisionFilterSame
		// For 'same', we need to get the target player's division
		targetDivision = targetPlayer.Division
	case "top5":
		divisionFilter = DivisionFilterTop5
	case "all", "":
		divisionFilter = DivisionFilterAll
	default:
		// If it's not a special filter type, treat it as a specific division
		divisionFilter = DivisionFilterSame
		targetDivision = req.CompareDivision
	}

	// Generate cache key for this specific request
	cacheKey := generatePlayerPercentilesCacheKey(ctx, datasetID, req.PlayerUID, req.CompareDivision, req.ComparePosition, players)

	logDebug(ctx, "Generated cache key for player percentiles request",
		"dataset_id", datasetID,
		"player_uid", req.PlayerUID,
		"compare_division", req.CompareDivision,
		"compare_position", req.ComparePosition,
		"cache_key", cacheKey,
		"player_count", len(players))

	// Try to load from cache
	if cachedPercentiles, found := loadPlayerPercentilesFromCache(ctx, cacheKey, datasetID, req.PlayerUID, req.CompareDivision, req.ComparePosition, players); found {
		logDebug(ctx, "ðŸŽ¯ CACHE HIT - Returning cached player percentiles",
			"dataset_id", datasetID,
			"player_uid", req.PlayerUID,
			"compare_division", req.CompareDivision,
			"compare_position", req.ComparePosition,
			"cache_key", cacheKey)

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Cache-Status", "HIT")
		setCORSHeaders(w, r)
		if err := json.NewEncoder(w).Encode(cachedPercentiles); err != nil {
			logError(ctx, "Error encoding JSON response for cached player percentiles", "dataset_id", sanitizeForLogging(datasetID), "error", err)
			WriteErrorResponse(w, r, "response_encoding_failed", "Error encoding response", nil, http.StatusInternalServerError)
		}
		return
	}

	// Cache miss - perform optimized calculation
	logDebug(ctx, "ðŸ’« CACHE MISS - calculating player percentiles",
		"dataset_id", datasetID,
		"player_uid", req.PlayerUID,
		"compare_division", req.CompareDivision,
		"compare_position", req.ComparePosition,
		"cache_key", cacheKey)

	// OPTIMIZATION: Filter players first, then only copy the filtered subset
	var filteredPlayers []Player
	var targetPlayerInFiltered bool

	// Filter players based on division criteria
	for i := range players {
		if isPlayerInTargetDivision(&players[i], divisionFilter, targetDivision) {
			filteredPlayers = append(filteredPlayers, players[i])
			if players[i].UID == playerUID {
				targetPlayerInFiltered = true
			}
		}
	}

	// If target player is not in filtered set, add them
	if !targetPlayerInFiltered {
		filteredPlayers = append(filteredPlayers, *targetPlayer)
	}

	logDebug(ctx, "Filtered players for percentile calculation",
		"total_players", len(players),
		"filtered_players", len(filteredPlayers),
		"target_player_included", targetPlayerInFiltered)

	// Create a copy of only the filtered players (much smaller dataset)
	playersCopy := make([]Player, len(filteredPlayers))
	copy(playersCopy, filteredPlayers)

	// Calculate percentiles only for the filtered subset
	resetPercentileOverlay(playersCopy)
	CalculatePlayerPerformancePercentilesWithDivisionFilter(playersCopy, DivisionFilterAll, "")

	// Find the target player in the filtered copy
	var updatedPlayer *Player
	for i := range playersCopy {
		if playersCopy[i].UID == playerUID {
			updatedPlayer = &playersCopy[i]
			break
		}
	}

	if updatedPlayer == nil {
		WriteErrorResponse(w, r, "player_not_found", "Player not found after calculation", nil, http.StatusInternalServerError)
		return
	}

	// Get the percentiles for the specific position group
	var resultPercentiles map[string]interface{}
	if req.ComparePosition == "Global" || req.ComparePosition == "" {
		// Return all percentiles
		resultPercentiles = make(map[string]interface{})
		for group := range updatedPlayer.PercentileGroupNames() {
			resultPercentiles[group] = updatedPlayer.PercentileGroupCopy(group)
		}
	} else {
		// Return only the specific position group
		if updatedPlayer.HasPercentileGroup(req.ComparePosition) {
			resultPercentiles = map[string]interface{}{
				req.ComparePosition: updatedPlayer.PercentileGroupCopy(req.ComparePosition),
			}
		} else {
			// Position group not found, return empty result
			resultPercentiles = map[string]interface{}{
				req.ComparePosition: map[string]int{},
			}
		}
	}

	// Save to cache for future requests
	go func() {
		savePlayerPercentilesToCache(ctx, cacheKey, datasetID, req.PlayerUID, req.CompareDivision, req.ComparePosition, players, resultPercentiles)
	}()

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Cache-Status", "MISS")
	setCORSHeaders(w, r)
	if err := json.NewEncoder(w).Encode(resultPercentiles); err != nil {
		logError(ctx, "Error encoding JSON response for player percentiles", "dataset_id", sanitizeForLogging(datasetID), "error", err)
		WriteErrorResponse(w, r, "response_encoding_failed", "Error encoding response", nil, http.StatusInternalServerError)
	}
}

// percentilesStatusHandler handles GET requests to check if percentiles are ready for a dataset
func percentilesStatusHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if r.Method != http.MethodGet {
		WriteErrorResponse(w, r, "method_not_allowed", "Only GET method is allowed", nil, http.StatusMethodNotAllowed)
		return
	}

	pathParts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/percentiles-status/"), "/")
	if len(pathParts) == 0 || pathParts[0] == "" {
		WriteErrorResponse(w, r, "missing_dataset_id", "Dataset ID is missing in the request path", nil, http.StatusBadRequest)
		return
	}
	datasetID := pathParts[0]

	logInfo(ctx, "Checking percentiles status", "dataset_id", datasetID)

	// Get the dataset
	players, _, err := GetPlayerDataContext(r.Context(), datasetID)
	if err != nil {
		logWarn(ctx, "Player data not found", "error", err, "dataset_id", datasetID)
		writeDatasetError(w, r, err, "dataset_not_found", "Player data not found for the given ID.")
		return
	}

	// Check percentile readiness
	totalPlayers := len(players)
	playersWithPercentiles := 0
	playersWithValidPercentiles := 0

	for i := range players {
		if players[i].HasPercentiles() {
			playersWithPercentiles++

			// Check if the player has valid percentiles (not all -1 or 0)
			if players[i].HasPercentileGroup("Global") {
				validCount := 0
				for _, percentile := range players[i].PercentileGroup("Global") {
					if percentile >= 0 {
						validCount++
					}
				}
				if validCount > 0 {
					playersWithValidPercentiles++
				}
			}
		}
	}

	// Calculate readiness percentages
	percentileInitialized := float64(playersWithPercentiles) / float64(totalPlayers) * 100
	percentileValid := float64(playersWithValidPercentiles) / float64(totalPlayers) * 100

	// Determine overall status
	var status string
	switch {
	case percentileValid >= 90:
		status = "ready"
	case percentileValid >= 50:
		status = "partial"
	case percentileInitialized >= 50:
		status = "calculating"
	default:
		status = "not_ready"
	}

	statusResponse := map[string]interface{}{
		"dataset_id":                     datasetID,
		"status":                         status,
		"total_players":                  totalPlayers,
		"players_with_percentiles":       playersWithPercentiles,
		"players_with_valid_percentiles": playersWithValidPercentiles,
		"percentile_initialized_percent": percentileInitialized,
		"percentile_valid_percent":       percentileValid,
		"message":                        getStatusMessage(status, percentileValid),
	}

	w.Header().Set("Content-Type", "application/json")
	setCORSHeaders(w, r)
	if err := json.NewEncoder(w).Encode(statusResponse); err != nil {
		logError(ctx, "Error encoding JSON response for percentiles status", "dataset_id", sanitizeForLogging(datasetID), "error", err)
		WriteErrorResponse(w, r, "response_encoding_failed", "Error encoding response", nil, http.StatusInternalServerError)
	}
}

// getStatusMessage returns a human-readable message for the percentile status
func getStatusMessage(status string, validPercent float64) string {
	switch status {
	case "ready":
		return "Performance percentiles are ready"
	case "partial":
		return fmt.Sprintf("Performance percentiles are %.1f%% ready", validPercent)
	case "calculating":
		return "Performance percentiles are being calculated"
	default:
		return "Performance percentiles are not available"
	}
}
