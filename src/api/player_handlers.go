package main

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	pb "api/proto"
)

// playerDataHandler handles GET requests for retrieving player data by dataset ID.
func playerDataHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	startTime := time.Now()

	// Start comprehensive tracing
	ctx, span := StartSpan(ctx, "api.players.get")
	defer span.End()

	// Track active requests
	IncrementActiveRequests(ctx, "/api/players")
	defer DecrementActiveRequests(ctx, "/api/players")

	// Record API operation metrics at the end
	defer func() {
		status := http.StatusOK
		RecordAPIOperation(ctx, r.Method, "/api/players", status, time.Since(startTime))
	}()

	if r.Method != http.MethodGet {
		WriteErrorResponse(w, r, "method_not_allowed", "Only GET method is allowed", nil, http.StatusMethodNotAllowed)
		return
	}

	// The player list is always JSON, streamed (player_list_stream.go): a protobuf Accept gets
	// JSON too.
	SetSpanAttributes(ctx,
		attribute.String("http.method", r.Method),
		attribute.String("http.route", "/api/players"),
		attribute.String("response.format", "application/json"),
	)

	pathParts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/players/"), "/")
	if len(pathParts) == 0 || pathParts[0] == "" {
		logWarn(ctx, "Dataset ID missing in request path")
		SetSpanAttributes(ctx, attribute.String("error.type", "missing_dataset_id"))
		WriteErrorResponse(w, r, "missing_dataset_id", "Dataset ID is missing in the request path", nil, http.StatusBadRequest)
		return
	}
	datasetID := pathParts[0]

	SetSpanAttributes(ctx, attribute.String("dataset.id", datasetID))

	queryValues := r.URL.Query()

	// Check for cache-busting parameter to fix field name compatibility issues
	clearCache := queryValues.Get("clear_cache") == "true"
	if clearCache {
		invalidateDatasetCache(datasetID)
		logInfo(ctx, "Dataset cache cleared due to clear_cache parameter", "dataset_id", datasetID)
	}

	filterPosition := queryValues.Get("position")
	filterRole := queryValues.Get("role")
	minAgeStr := queryValues.Get("minAge")
	maxAgeStr := queryValues.Get("maxAge")
	minTransferValueStr := queryValues.Get("minTransferValue")
	maxTransferValueStr := queryValues.Get("maxTransferValue")
	maxSalaryStr := queryValues.Get("maxSalary")
	divisionFilterStr := queryValues.Get("divisionFilter") // "all", "same", "top5"
	targetDivision := queryValues.Get("targetDivision")
	positionCompare := queryValues.Get("positionCompare") // "all", "broad", "detailed"
	includePercentiles := queryValues.Get("include") == "percentiles"

	logDebug(ctx, "Processing player data request",
		"dataset_id", datasetID,
		"position_filter", filterPosition,
		"role_filter", filterRole,
		"min_age", minAgeStr,
		"max_age", maxAgeStr,
		"min_transfer_value", minTransferValueStr,
		"max_transfer_value", maxTransferValueStr,
		"max_salary", maxSalaryStr,
		"division_filter", divisionFilterStr,
		"target_division", targetDivision,
		"position_compare", positionCompare)

	// Parse division filter early
	var divisionFilter DivisionFilter
	switch divisionFilterStr {
	case "same":
		divisionFilter = DivisionFilterSame
	case "top5":
		divisionFilter = DivisionFilterTop5
	case "all", "":
		divisionFilter = DivisionFilterAll
	}

	// The Dataset is shared and read-only: its ratings already follow the current settings
	// (GetDataset rebuilds them once per settings change), so nothing is copied or recalculated
	// here. The role overall and division-filtered percentiles are a per-row overlay.
	ctx, dataSpan := StartSpan(ctx, "storage.get_dataset")
	cacheStatus := "miss"
	if datasetCache.peek(datasetID) != nil {
		cacheStatus = "hit"
	}
	ds, err := GetDatasetContext(r.Context(), datasetID)
	dataSpan.End()
	if playerDataCacheStatusTotal != nil {
		playerDataCacheStatusTotal.Add(ctx, 1, metric.WithAttributes(attribute.String("cache_status", cacheStatus)))
	}
	if err != nil {
		logWarn(ctx, "Player data not found", "error", err, "dataset_id", datasetID)
		writeDatasetError(w, r, err, "dataset_not_found", "Player data not found for the given ID.")
		return
	}
	players, currencySymbol := ds.Players, ds.Currency
	SetSpanAttributes(ctx,
		attribute.Int("dataset.initial_player_count", len(players)),
		attribute.String("dataset.currency", currencySymbol),
	)

	// An unchanged revisit revalidates: same published Dataset, ratings and query.
	etag := listETag(ds, queryValues)
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, no-cache")
	if !clearCache && notModified(r, etag) {
		SetSpanAttributes(ctx, attribute.Bool("response.not_modified", true))
		w.WriteHeader(http.StatusNotModified)
		return
	}

	// Percentiles for divisionFilter=all are stored on the players. Any other filter gets
	// distributions built from the shared Dataset, applied to the returned rows below.
	var percentileDists PercentileDistributions
	if includePercentiles {
		hasGlobal := len(players) > 0 && players[0].HasPercentiles() && players[0].HasPercentileGroup("Global")
		if divisionFilter != DivisionFilterAll || !hasGlobal {
			_, percentileSpan := StartSpan(ctx, "percentiles.calculate")
			percentileDists = BuildPercentileDistributions(players, divisionFilter, targetDivision)
			percentileSpan.End()
		}
	}

	var minAge, maxAge = -1, -1
	var minTransferValue, maxTransferValue int64 = -1, -1
	var maxSalary int64 = -1

	if val, err := strconv.Atoi(minAgeStr); err == nil {
		minAge = val
	}
	if val, err := strconv.Atoi(maxAgeStr); err == nil {
		maxAge = val
	}
	if val, err := strconv.ParseInt(minTransferValueStr, 10, 64); err == nil {
		minTransferValue = val
	}
	if val, err := strconv.ParseInt(maxTransferValueStr, 10, 64); err == nil {
		maxTransferValue = val
	}
	if val, err := strconv.ParseInt(maxSalaryStr, 10, 64); err == nil {
		maxSalary = val
	}

	// roleOverall is the role overall a role-filtered row shows as its Overall.
	roleOverall := func(p *Player) (int, bool) {
		for _, ro := range p.RoleOveralls() {
			if ro.RoleName == filterRole || strings.Contains(ro.RoleName, filterRole) {
				return ro.Score, true
			}
		}
		return 0, false
	}

	list := playerList{players: players}
	if filterPosition != "" || minAge != -1 || maxAge != -1 || minTransferValue != -1 || maxTransferValue != -1 || maxSalary != -1 || filterRole != "" {
		list.rows = make([]int32, 0, len(players))
		for i := range players {
			p := &players[i]
			if filterPosition != "" && !slices.Contains(p.ShortPositions, filterPosition) {
				continue
			}
			playerAgeVal, ageErr := strconv.Atoi(p.Age)
			if ageErr == nil {
				if minAge != -1 && playerAgeVal < minAge {
					continue
				}
				if maxAge != -1 && playerAgeVal > maxAge {
					continue
				}
			} else if minAge != -1 || maxAge != -1 {
				logWarn(ctx, "Skipping player due to unparsable age while age filters are active", "player_name", p.Name, "age", p.Age)
				continue
			}
			if minTransferValue != -1 && p.TransferValueAmount < minTransferValue {
				continue
			}
			if maxTransferValue != -1 && p.TransferValueAmount > maxTransferValue {
				continue
			}
			if maxSalary != -1 && p.WageAmount > maxSalary {
				continue
			}
			if filterRole != "" {
				if _, ok := roleOverall(p); !ok {
					continue
				}
			}
			list.rows = append(list.rows, int32(i))
		}
	}
	list.overlay = func(row *Player) {
		if filterRole != "" {
			row.Overall, _ = roleOverall(row) // the role's overall, shown as the main overall
		}
		if percentileDists != nil {
			applyPercentileOverlay(unsafe.Slice(row, 1), percentileDists)
		}
		if !includePercentiles {
			row.ClearPercentiles()
		}
	}

	logDebug(ctx, "Streaming players", "dataset_id", datasetID, "player_count", list.len())
	SetSpanAttributes(ctx, attribute.String("response.serialization", "json"))
	w.Header().Set("Content-Type", "application/json")
	setCORSHeaders(w, r)
	out := &jsonObjectWriter{w: w}
	out.players(ctx, "players", list)
	out.field("currencySymbol", currencySymbol)
	out.field("attributeFormats", list.formats().listFormats())
	if err := out.close(); err != nil {
		// The status line has gone: the client sees a truncated body.
		logWarn(ctx, "Player list stream ended early", "dataset_id", datasetID, "error", err)
		RecordBusinessOperation(ctx, "player_data_served", false, nil)
		return
	}

	logDebug(ctx, "Player data processed and served",
		"dataset_id", datasetID,
		"processed_count", list.len(),
		"original_count", len(players),
		"processing_time_ms", time.Since(startTime).Milliseconds())

	SetSpanAttributes(ctx,
		attribute.String("dataset.id", datasetID),
		attribute.Int("dataset.player_count", list.len()),
		attribute.String("filter.division", divisionFilterStr),
		attribute.Bool("filter.has_filters", filterPosition != "" || filterRole != "" || minAgeStr != "" || maxAgeStr != ""),
	)
	RecordBusinessOperation(ctx, "player_data_served", true, nil)
}

// fullPlayerStatsHandler returns detailed stats for a single player
func fullPlayerStatsHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	startTime := time.Now()

	// Start comprehensive tracing
	ctx, span := StartSpan(ctx, "api.fullplayerstats.get")
	defer span.End()

	// Extract player UID and dataset ID from URL
	pathParts := strings.Split(r.URL.Path, "/")
	if len(pathParts) < 5 {
		WriteErrorResponse(w, r, "invalid_url", "Invalid URL format. Expected: /api/fullplayerstats/{datasetID}/{playerUID}", nil, http.StatusBadRequest)
		return
	}

	datasetID := pathParts[3]
	playerUIDStr := pathParts[4]

	// Parse player UID
	playerUID, err := strconv.ParseInt(playerUIDStr, 10, 64)
	if err != nil {
		WriteErrorResponse(w, r, "invalid_player_uid", "Invalid player UID", nil, http.StatusBadRequest)
		return
	}

	SetSpanAttributes(ctx,
		attribute.String("dataset.id", datasetID),
		attribute.Int64("player.uid", playerUID),
	)

	// Get dataset
	ctx, dataSpan := StartSpan(ctx, "storage.get_dataset")
	players, currencySymbol, err := GetPlayerDataContext(r.Context(), datasetID)
	dataSpan.End()

	if err != nil {
		logError(ctx, "Failed to get dataset for full player stats", "error", err,
			"dataset_id", datasetID,
			"player_uid", playerUID)
		writeDatasetError(w, r, err, "dataset_not_found", "Dataset not found")
		return
	}

	// Ensure configuration is loaded before processing player data
	// This is crucial for calculating role overall ratings and FM attributes
	if err := EnsureConfigInitialized(5 * time.Second); err != nil {
		logWarn(ctx, "Configuration initialization timed out, proceeding with default weights",
			"error", err,
			"dataset_id", datasetID,
			"player_uid", playerUID)
		// Continue with default weights rather than failing the request
	}

	// Find the specific player
	var targetPlayer *Player
	for _, player := range players {
		if player.UID == playerUID {
			targetPlayer = &player
			break
		}
	}

	if targetPlayer == nil {
		WriteErrorResponse(w, r, "player_not_found", "Player not found", nil, http.StatusNotFound)
		return
	}

	// OPTIMIZATION: Only calculate percentiles for this specific player if missing
	if targetPlayer.PercentileGroupCount() == 0 {
		logInfo(ctx, "Player missing percentiles, calculating for this player only",
			"dataset_id", datasetID,
			"player_uid", playerUID,
			"player_name", targetPlayer.Name)

		// OPTIMIZATION: Use division-based filtering for better performance
		// Default to "same" division instead of "all" for faster processing
		ctx, percentileSpan := StartSpan(ctx, "percentiles.calculate_single_player")

		// Filter players by the same division as the target player
		var filteredPlayers []Player
		targetDivision := targetPlayer.Division

		// Add the target player first
		filteredPlayers = append(filteredPlayers, *targetPlayer)

		// Add players in the same division for comparison
		for _, player := range players {
			if player.UID != targetPlayer.UID && player.Division == targetDivision {
				filteredPlayers = append(filteredPlayers, player)
				// Limit to 50 players for faster processing
				if len(filteredPlayers) >= 50 {
					break
				}
			}
		}

		// If we don't have enough players in the same division, add some from similar positions
		if len(filteredPlayers) < 20 {
			for _, player := range players {
				if len(filteredPlayers) >= 50 {
					break
				}

				// Skip if already included
				alreadyIncluded := false
				for _, included := range filteredPlayers {
					if included.UID == player.UID {
						alreadyIncluded = true
						break
					}
				}

				if !alreadyIncluded && player.Position == targetPlayer.Position {
					filteredPlayers = append(filteredPlayers, player)
				}
			}
		}

		// Calculate percentiles only for the filtered comparison group
		resetPercentileOverlay(filteredPlayers)
		CalculatePlayerPerformancePercentiles(filteredPlayers)

		// Find the updated player with percentiles
		for _, player := range filteredPlayers {
			if player.UID == playerUID {
				targetPlayer = &player
				break
			}
		}

		percentileSpan.End()

		logInfo(ctx, "Successfully calculated percentiles for player",
			"dataset_id", datasetID,
			"player_uid", playerUID,
			"player_name", targetPlayer.Name,
			"percentile_groups", targetPlayer.PercentileGroupCount(),
			"comparison_players", len(filteredPlayers),
			"target_division", targetDivision)
	}

	// Create response with full player data
	response := map[string]interface{}{
		"player":          targetPlayer,
		"dataset_id":      datasetID,
		"currency_symbol": currencySymbol,
	}

	// Serialize to JSON string for protobuf compatibility
	jsonData, err := json.Marshal(response)
	if err != nil {
		logError(ctx, "Failed to marshal full player stats response",
			"error", err,
			"dataset_id", datasetID,
			"player_uid", playerUID)
		WriteErrorResponse(w, r, "response_encoding_failed", "Internal server error", nil, http.StatusInternalServerError)
		return
	}

	// Use GenericResponse for protobuf compatibility
	protoResponse := &pb.GenericResponse{
		Data: string(jsonData),
	}

	// Use content negotiation to determine response format
	if err := WriteResponse(w, r, protoResponse); err != nil {
		logError(ctx, "Failed to write full player stats response",
			"error", err,
			"dataset_id", datasetID,
			"player_uid", playerUID)
		WriteErrorResponse(w, r, "response_error", "Internal server error", nil, http.StatusInternalServerError)
		return
	}

	logInfo(ctx, "Successfully returned full player stats",
		"dataset_id", datasetID,
		"player_uid", playerUID,
		"player_name", targetPlayer.Name,
		"response_time_ms", time.Since(startTime).Milliseconds())
}

// Debug endpoint to check JSON serialization
func debugPlayerDataHandler(w http.ResponseWriter, r *http.Request) {
	datasetID := r.URL.Query().Get("dataset")
	playerName := r.URL.Query().Get("player")

	if datasetID == "" || playerName == "" {
		http.Error(w, "Missing dataset or player parameter", http.StatusBadRequest)
		return
	}

	players, _, err := GetPlayerDataContext(r.Context(), datasetID)
	if err != nil {
		writeDatasetError(w, r, err, "dataset_not_found", "Dataset not found")
		return
	}

	// Find the specific player
	for _, player := range players {
		if strings.Contains(strings.ToLower(player.Name), strings.ToLower(playerName)) {
			// Return the raw JSON for this player
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(player); err != nil {
				logError(r.Context(), "Error encoding debug player data", "error", err)
			}
			return
		}
	}

	http.Error(w, "Player not found", http.StatusNotFound)
}
