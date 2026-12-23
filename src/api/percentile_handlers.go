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

	scope := divisionScopeFor(ctx, datasetID, players, req.DivisionFilter, req.TargetDivision)
	writePercentiles(w, r, datasetID, standingAmong(players, &players[targetPlayerIndex], scope))
}

// standingAmong is a player's performance percentiles within a scope of divisions.
func standingAmong(players []Player, subject *Player, scope divisionScope) map[string]map[string]float64 {
	return performanceStanding(comparisonGroupsOf(players, subject, scope), subject, minutesToCompare(players, scope))
}

func writePercentiles(w http.ResponseWriter, r *http.Request, datasetID string, percentiles map[string]map[string]float64) {
	w.Header().Set("Content-Type", "application/json")
	setCORSHeaders(w, r)
	if err := json.NewEncoder(w).Encode(percentiles); err != nil {
		logError(r.Context(), "Error encoding percentiles", "dataset_id", sanitizeForLogging(datasetID), "error", err)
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

	filter, division := req.CompareDivision, targetPlayer.Division
	switch filter {
	case "all", "", "same", "top5":
	default: // a specific division
		filter, division = "same", req.CompareDivision
	}
	percentiles := standingAmong(players, targetPlayer, divisionScopeFor(ctx, datasetID, players, filter, division))
	if group := req.ComparePosition; group != "Global" && group != "" {
		// Only this group, empty when the player has no position in it.
		of := percentiles[group]
		if of == nil {
			of = map[string]float64{}
		}
		percentiles = map[string]map[string]float64{group: of}
	}
	writePercentiles(w, r, datasetID, percentiles)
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
