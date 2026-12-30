package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

type NationSummary struct {
	Name                 string `json:"name"`
	NationalityISO       string `json:"nationalityIso,omitempty"`
	PlayerCount          int    `json:"playerCount"`
	BestFormationOverall int    `json:"bestFormationOverall"`
	AttRating            int    `json:"attRating"`
	MidRating            int    `json:"midRating"`
	DefRating            int    `json:"defRating"`
}

func nationTopPlayersHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	pathParts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/api/nation-top-players/"), "/", 2)
	if len(pathParts) < 2 || pathParts[0] == "" || pathParts[1] == "" {
		WriteErrorResponse(w, r, "invalid_url", "Invalid URL format. Expected: /api/nation-top-players/{datasetID}/{nationName}", nil, http.StatusBadRequest)
		return
	}

	datasetID := pathParts[0]
	nationName, err := url.PathUnescape(pathParts[1])
	if err != nil {
		WriteErrorResponse(w, r, "invalid_nation_name", "Invalid nation name", nil, http.StatusBadRequest)
		return
	}

	limit := 35
	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		parsedLimit, parseErr := strconv.Atoi(rawLimit)
		if parseErr == nil && parsedLimit > 0 && parsedLimit < limit {
			limit = parsedLimit
		}
	}

	if derivedNotModified(w, r, datasetID) {
		return
	}
	cacheKey := derivedCacheKey(datasetID, "nation_top_players", nationName, limit)
	if cached, found := getFromMemCache(cacheKey); found {
		if response, ok := cached.(map[string]interface{}); ok {
			writeGenericJSONDataResponse(ctx, w, r, response, datasetID, "nation", nationName)
			return
		}
	}

	players, currencySymbol, err := GetPlayerDataContext(r.Context(), datasetID)
	if err != nil {
		logError(ctx, "Failed to get dataset for nation top players", "error", err,
			"dataset_id", datasetID,
			"nation", nationName)
		writeDatasetError(w, r, err, "dataset_not_found", "Dataset not found")
		return
	}

	nationPlayers := prepareNationPlayersForRatings(players, nationName)
	topPlayers := selectTopNationPlayers(nationPlayers, nationName, limit)
	if len(topPlayers) == 0 {
		WriteErrorResponse(w, r, "no_players_found", fmt.Sprintf("No players found for nation: %s", nationName), nil, http.StatusNotFound)
		return
	}

	response := map[string]interface{}{
		"players":         topPlayers,
		"dataset_id":      datasetID,
		"currency_symbol": currencySymbol,
		"type":            "nation",
		"name":            nationName,
		"player_count":    len(topPlayers),
		"limit":           limit,
	}

	setInMemCache(cacheKey, response, 5*time.Minute)
	writeGenericJSONDataResponse(ctx, w, r, response, datasetID, "nation", nationName)
}

func nationsSummaryHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	startTime := time.Now()

	ctx, span := StartSpan(ctx, "api.nations-summary.get")
	defer span.End()

	if r.Method != http.MethodGet {
		WriteErrorResponse(w, r, "method_not_allowed", "Only GET method is allowed", nil, http.StatusMethodNotAllowed)
		return
	}

	pathParts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/nations-summary/"), "/")
	if len(pathParts) == 0 || pathParts[0] == "" {
		WriteErrorResponse(w, r, "missing_dataset_id", "Dataset ID is missing in the request path", nil, http.StatusBadRequest)
		return
	}
	datasetID := pathParts[0]

	if derivedNotModified(w, r, datasetID) {
		return
	}
	cacheKey := derivedCacheKey(datasetID, "nations_summary")
	if cached, found := getFromMemCache(cacheKey); found {
		if summaryData, ok := cached.([]NationSummary); ok {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Cache-Source", "memory")
			setCORSHeaders(w, r)
			if err := json.NewEncoder(w).Encode(summaryData); err != nil {
				WriteErrorResponse(w, r, "serialization_error", "Error encoding response", nil, http.StatusInternalServerError)
			}
			return
		}
	}

	summaryData, err := sharedAggregate(ctx, cacheKey, datasetID, func(_ context.Context, players []Player) []NationSummary {
		return processNationsSummaryData(players)
	})
	if err != nil {
		writeAggregateError(ctx, w, r, datasetID, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Cache-Source", "computed")
	setCORSHeaders(w, r)
	if err := json.NewEncoder(w).Encode(summaryData); err != nil {
		logError(ctx, "Error encoding JSON response for nations summary", "dataset_id", sanitizeForLogging(datasetID), "error", err)
		WriteErrorResponse(w, r, "serialization_error", "Error encoding JSON response", nil, http.StatusInternalServerError)
		return
	}

	logInfo(ctx, "Nations summary request completed",
		"dataset_id", datasetID,
		"nation_count", len(summaryData),
		"processing_time_ms", time.Since(startTime).Milliseconds())
}

func processNationsSummaryData(players []Player) []NationSummary {
	nations := make(map[string][]int32) // indices into players: rows are large to copy
	nationISO := make(map[string]string)

	for i := range players {
		player := &players[i]
		nationName := strings.TrimSpace(player.Nationality())
		if nationName == "" {
			continue
		}
		nations[nationName] = append(nations[nationName], int32(i))
		if nationISO[nationName] == "" && player.NationalityISO() != "" {
			nationISO[nationName] = player.NationalityISO()
		}
	}

	names := slices.Collect(maps.Keys(nations))
	summaries := make([]NationSummary, len(names))
	parallelFor(len(names), 1, func(n int) {
		nationName, indices := names[n], nations[names[n]]
		nationPlayers := make([]Player, len(indices))
		for i, index := range indices {
			nationPlayers[i] = players[index]
		}
		ratings := calculateTeamRatings(selectTopNationPlayers(nationPlayers, nationName, 35))
		summaries[n] = NationSummary{
			Name:                 nationName,
			NationalityISO:       nationISO[nationName],
			PlayerCount:          len(nationPlayers),
			BestFormationOverall: ratings.BestOverall,
			AttRating:            ratings.AttRating,
			MidRating:            ratings.MidRating,
			DefRating:            ratings.DefRating,
		}
	})

	sort.Slice(summaries, func(i, j int) bool {
		if summaries[i].BestFormationOverall != summaries[j].BestFormationOverall {
			return summaries[i].BestFormationOverall > summaries[j].BestFormationOverall
		}
		if summaries[i].PlayerCount != summaries[j].PlayerCount {
			return summaries[i].PlayerCount > summaries[j].PlayerCount
		}
		return summaries[i].Name < summaries[j].Name
	})

	return summaries
}
