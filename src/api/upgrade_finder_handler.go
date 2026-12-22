package main

import (
	"encoding/json"
	"net/http"
	"time"

	"go.opentelemetry.io/otel/attribute"
)

// UpgradeFinderRequest represents the request parameters for finding player upgrades
type UpgradeFinderRequest struct {
	DatasetID        string `json:"datasetId"`     // Dataset to search for upgrades (transfer market)
	TeamDatasetID    string `json:"teamDatasetId"` // Optional: Dataset containing the team (current squad)
	Team             string `json:"team"`
	Position         string `json:"position"`
	Role             string `json:"role"`
	MinOverall       int    `json:"minOverall"`
	MaxAge           int    `json:"maxAge"`
	MaxTransferValue int64  `json:"maxTransferValue"`
	MaxSalary        int64  `json:"maxSalary"`
	// Minimum attribute filters
	MinPAC int `json:"minPAC"`
	MinDRI int `json:"minDRI"`
	MinSHO int `json:"minSHO"`
	MinPAS int `json:"minPAS"`
	MinDEF int `json:"minDEF"`
	MinPHY int `json:"minPHY"`
	MinGK  int `json:"minGK"`
	MinDIV int `json:"minDIV"`
	MinHAN int `json:"minHAN"`
	MinREF int `json:"minREF"`
	MinKIC int `json:"minKIC"`
	MinSPD int `json:"minSPD"`
	MinPOS int `json:"minPOS"`
}

// UpgradeFinderResponse represents the response for upgrade finding
type UpgradeFinderResponse struct {
	Players        []Player `json:"players"`
	CurrencySymbol string   `json:"currencySymbol"`
	BaseOverall    int      `json:"baseOverall"`
	TargetOverall  int      `json:"targetOverall"`
	TotalFound     int      `json:"totalFound"`
}

// upgradeFinderHandler handles POST requests for finding player upgrades
func upgradeFinderHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	startTime := time.Now()

	// Start comprehensive tracing
	ctx, span := StartSpan(ctx, "api.upgrade-finder.post")
	defer span.End()

	// Track active requests
	IncrementActiveRequests(ctx, "/api/upgrade-finder")
	defer DecrementActiveRequests(ctx, "/api/upgrade-finder")

	// Record API operation metrics at the end
	defer func() {
		status := http.StatusOK
		RecordAPIOperation(ctx, r.Method, "/api/upgrade-finder", status, time.Since(startTime))
	}()

	if r.Method != http.MethodPost {
		WriteErrorResponse(w, r, "method_not_allowed", "Only POST method is allowed", nil, http.StatusMethodNotAllowed)
		return
	}

	// Initialize content negotiation
	negotiator := NewContentNegotiator(r)
	serializer := negotiator.SelectSerializer()
	supportsProtobuf := negotiator.SupportsProtobuf()

	// Get request ID for response metadata
	requestID := r.Header.Get("X-Request-ID")
	if requestID == "" {
		requestID = generateRequestID()
	}

	SetSpanAttributes(ctx,
		attribute.String("http.method", r.Method),
		attribute.String("http.route", "/api/upgrade-finder"),
		attribute.String("response.format", serializer.ContentType()),
		attribute.Bool("client.supports_protobuf", supportsProtobuf),
		attribute.String("request.id", requestID),
	)

	// Parse request body
	var req UpgradeFinderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		logError(ctx, "Error decoding upgrade finder request", "error", err)
		WriteErrorResponse(w, r, "invalid_request", "Invalid request body", nil, http.StatusBadRequest)
		return
	}

	// Validate required fields
	if req.DatasetID == "" {
		WriteErrorResponse(w, r, "missing_dataset_id", "Dataset ID is required", nil, http.StatusBadRequest)
		return
	}

	if req.Position == "" {
		WriteErrorResponse(w, r, "missing_position", "Position is required", nil, http.StatusBadRequest)
		return
	}

	if req.MinOverall <= 0 {
		WriteErrorResponse(w, r, "invalid_min_overall", "Minimum overall must be greater than 0", nil, http.StatusBadRequest)
		return
	}

	logDebug(ctx, "Processing upgrade finder request",
		"dataset_id", req.DatasetID,
		"team", req.Team,
		"position", req.Position,
		"role", req.Role,
		"min_overall", req.MinOverall,
		"max_age", req.MaxAge,
		"max_transfer_value", req.MaxTransferValue,
		"max_salary", req.MaxSalary)

	// Get players from the main dataset (transfer market) using optimized loader
	dataLoadStart := time.Now()
	players, currencySymbol, err := GetPlayerDataForUpgradeFinder(req.DatasetID)
	dataLoadTime := time.Since(dataLoadStart)

	if err != nil {
		logWarn(ctx, "No players found for main dataset", "error", err, "dataset_id", req.DatasetID)
		writeDatasetError(w, r, err, "no_players_found", "No players found for the specified dataset")
		return
	}

	logDebug(ctx, "Data loading completed for upgrade finder",
		"dataset_id", req.DatasetID,
		"player_count", len(players),
		"data_load_time_ms", dataLoadTime.Milliseconds())

	// If a team dataset is specified, get team players from it for validation
	var teamPlayers []Player
	if req.TeamDatasetID != "" && req.TeamDatasetID != req.DatasetID {
		teamLoadStart := time.Now()
		teamPlayersData, _, err := GetPlayerDataForUpgradeFinder(req.TeamDatasetID)
		teamLoadTime := time.Since(teamLoadStart)

		if err != nil {
			logWarn(ctx, "No players found for team dataset", "error", err, "team_dataset_id", req.TeamDatasetID)
			writeDatasetError(w, r, err, "no_team_players_found", "No players found for the specified team dataset")
			return
		}
		teamPlayers = teamPlayersData
		logDebug(ctx, "Using separate team dataset for team validation",
			"team_dataset_id", req.TeamDatasetID,
			"team_players_count", len(teamPlayers),
			"team_data_load_time_ms", teamLoadTime.Milliseconds())
	} else {
		// Use the same dataset for both team and upgrades
		teamPlayers = players
	}

	// Add debug logging
	logDebug(ctx, "Upgrade finder processing",
		"main_dataset_id", req.DatasetID,
		"team_dataset_id", req.TeamDatasetID,
		"using_separate_datasets", req.TeamDatasetID != "" && req.TeamDatasetID != req.DatasetID,
		"main_dataset_players", len(players),
		"team_dataset_players", len(teamPlayers),
		"team_name", req.Team,
		"position", req.Position,
		"min_overall", req.MinOverall)

	// Filter and find upgrades using optimized parallel processing
	filterStart := time.Now()
	upgrades := OptimizedFindPlayerUpgrades(players, teamPlayers, req)
	filterTime := time.Since(filterStart)

	logDebug(ctx, "Upgrade finder results",
		"upgrades_found", len(upgrades),
		"request_team", req.Team,
		"request_position", req.Position,
		"filter_time_ms", filterTime.Milliseconds(),
		"data_load_time_ms", dataLoadTime.Milliseconds(),
		"total_time_ms", time.Since(startTime).Milliseconds())
	if upgradeFinderResultsCount != nil {
		upgradeFinderResultsCount.Record(ctx, float64(len(upgrades)))
	}

	// Set CORS headers
	setCORSHeaders(w, r)

	// Create response
	response := UpgradeFinderResponse{
		Players:        upgrades,
		CurrencySymbol: currencySymbol,
		BaseOverall:    req.MinOverall,
		TargetOverall:  req.MinOverall + 1, // Default upgrade by 1
		TotalFound:     len(upgrades),
	}

	if supportsProtobuf {
		// Create protobuf response (if protobuf types are available)
		// For now, fall back to JSON
		logDebug(ctx, "Protobuf not implemented for upgrade finder, using JSON")
	}

	// Return JSON response
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		logError(ctx, "Error encoding JSON response for upgrade finder", "error", err)
		WriteErrorResponse(w, r, "serialization_error", "Error encoding response", nil, http.StatusInternalServerError)
		return
	}

	logDebug(ctx, "Upgrade finder response served",
		"upgrades_found", len(upgrades),
		"processing_time_ms", time.Since(startTime).Milliseconds())
}
