package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	pb "api/proto"
)

// SearchResult represents a search result item
type SearchResult struct {
	ID          string `json:"id"`
	UID         int64  `json:"uid,omitempty"` // of a player: names are not unique
	Name        string `json:"name"`
	Type        string `json:"type"`        // "player", "team", "league", "nation"
	Description string `json:"description"` // Additional context (e.g., team/division for player)
	URL         string `json:"url"`         // URL to navigate to
	Overall     int    `json:"overall"`     // Include overall rating for sorting
}

// searchHandler handles GET requests for searching players, teams, leagues, and nations
func searchHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	startTime := time.Now()

	// Start tracing
	ctx, span := StartSpan(ctx, "search.handler")
	defer span.End()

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
		attribute.String("http.route", "/api/search"),
		attribute.String("response.format", serializer.ContentType()),
		attribute.Bool("client.supports_protobuf", supportsProtobuf),
		attribute.String("request.id", requestID),
	)

	if r.Method != http.MethodGet {
		WriteErrorResponse(w, r, "method_not_allowed", "Only GET method is allowed", nil, http.StatusMethodNotAllowed)
		return
	}

	// Track active requests
	IncrementActiveRequests(ctx, "/search")
	defer DecrementActiveRequests(ctx, "/search")

	// Extract dataset ID from URL path
	pathParts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(pathParts) < 3 || pathParts[0] != "api" || pathParts[1] != "search" {
		WriteErrorResponse(w, r, "invalid_url", "Invalid URL format. Expected /api/search/{datasetId}", nil, http.StatusBadRequest)
		return
	}

	datasetID := pathParts[2]
	if datasetID == "" {
		WriteErrorResponse(w, r, "missing_dataset_id", "Dataset ID is required", nil, http.StatusBadRequest)
		return
	}

	// Get search query from URL parameters
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if query == "" {
		// Return empty results for empty query
		setCORSHeaders(w, r)

		// Create response metadata
		metadata := CreateResponseMetadata(requestID, 0, false)

		if supportsProtobuf {
			// Create empty protobuf response
			protoResponse := &pb.SearchResponse{
				Players:  []*pb.Player{},
				Query:    "",
				Metadata: metadata,
			}

			// Serialize to protobuf
			responseBytes, err := serializer.Serialize(protoResponse)
			if err == nil {
				// Protobuf serialization successful
				w.Header().Set("Content-Type", serializer.ContentType())

				if shouldGzipResponse(w, r, serializer) {
					if compressed, cErr := gzipResponseData(responseBytes); cErr == nil {
						responseBytes = compressed
						w.Header().Set("Content-Encoding", "gzip")
					}
				}
				if _, writeErr := w.Write(responseBytes); writeErr != nil {
					logError(ctx, "Error writing protobuf response", "error", writeErr)
				}

				logDebug(ctx, "Empty search results served as protobuf",
					"response_size_bytes", len(responseBytes),
					"processing_time_ms", time.Since(startTime).Milliseconds())
				return
			}

			// Log protobuf serialization failure
			logWarn(ctx, "Protobuf serialization failed for empty search results, falling back to JSON", "error", err)
		}

		// Fallback to JSON
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode([]SearchResult{}); err != nil {
			logError(ctx, "Error encoding empty search results", "error", err)
			WriteErrorResponse(w, r, "serialization_error", "Error encoding response", nil, http.StatusInternalServerError)
		}
		return
	}

	SetSpanAttributes(ctx,
		attribute.String("dataset.id", datasetID),
		attribute.String("search.query", query),
	)

	// Get player data
	// Quick dataset existence check (no expensive operations)
	_, _, err := GetPlayerDataForIndexing(datasetID)
	if err != nil {
		writeDatasetError(w, r, err, "dataset_not_found", "Dataset not found")
		return
	}

	logDebug(ctx, "Performing search", "dataset_id", datasetID, "query", query)

	// NEW: Generate cache key (lightweight)
	cacheKey := derivedCacheKey(datasetID, "search", strings.ToLower(strings.TrimSpace(query)))

	// Try to load from cache
	if cached, found := getFromMemCache(cacheKey); found {
		cachedResults, _ := cached.([]SearchResult)
		logInfo(ctx, "Returning cached search results",
			"dataset_id", datasetID,
			"query", query,
			"cache_key", cacheKey,
			"result_count", len(cachedResults))

		SetSpanAttributes(ctx,
			attribute.Int("search.results_count", len(cachedResults)),
			attribute.String("search.cache_status", "HIT"))
		if searchCacheStatusTotal != nil {
			searchCacheStatusTotal.Add(ctx, 1, metric.WithAttributes(attribute.String("cache_status", "hit")))
		}
		if searchResultsCount != nil {
			searchResultsCount.Record(ctx, float64(len(cachedResults)))
		}

		// Set CORS headers
		setCORSHeaders(w, r)

		// Create response metadata
		metadata := CreateResponseMetadata(requestID, safeInt32(len(cachedResults)), true)

		if supportsProtobuf {
			// Create protobuf response
			// Note: For search results we only include minimal player data in protobuf format
			protoPlayers := make([]*pb.Player, 0, len(cachedResults))
			for _, result := range cachedResults {
				if result.Type == "player" {
					// Create a minimal player representation for search results
					protoPlayer := &pb.Player{
						Uid:      int64(0), // We don't have UID in search results
						Name:     result.Name,
						Position: result.Description,
						Overall:  int32(result.Overall),
					}
					protoPlayers = append(protoPlayers, protoPlayer)
				}
			}

			protoResponse := &pb.SearchResponse{
				Players:  protoPlayers,
				Query:    query,
				Metadata: metadata,
			}

			// Serialize to protobuf
			responseBytes, err := serializer.Serialize(protoResponse)
			if err == nil {
				// Protobuf serialization successful
				w.Header().Set("Content-Type", serializer.ContentType())
				w.Header().Set("X-Cache-Status", "HIT")

				if shouldGzipResponse(w, r, serializer) {
					if compressed, cErr := gzipResponseData(responseBytes); cErr == nil {
						responseBytes = compressed
						w.Header().Set("Content-Encoding", "gzip")
					}
				}
				if _, writeErr := w.Write(responseBytes); writeErr != nil {
					logError(ctx, "Error writing protobuf response", "error", writeErr)
				}

				logDebug(ctx, "Search results served as protobuf from cache",
					"result_count", len(cachedResults),
					"response_size_bytes", len(responseBytes),
					"processing_time_ms", time.Since(startTime).Milliseconds())
				return
			}

			// Log protobuf serialization failure
			logWarn(ctx, "Protobuf serialization failed for cached search results, falling back to JSON", "error", err)
		}

		// Fallback to JSON
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Cache-Status", "HIT")
		if err := json.NewEncoder(w).Encode(cachedResults); err != nil {
			WriteErrorResponse(w, r, "serialization_error", "Error encoding response", nil, http.StatusInternalServerError)
			return
		}
		return
	}

	// Cache miss - perform search
	logInfo(ctx, "Cache miss, performing search",
		"dataset_id", datasetID,
		"query", query,
		"cache_key", cacheKey)

	// Perform optimized search
	results, searchErr := GetHybridSearchService().Search(ctx, datasetID, query, 100)
	if searchErr != nil {
		logError(ctx, "Error performing optimized search", "error", searchErr)
		WriteErrorResponse(w, r, "search_error", "Search failed", nil, http.StatusInternalServerError)
		return
	}

	// NEW: Save to cache for future requests (only cache if results are not too large)
	if len(results) <= 1000 { // Reasonable limit to avoid caching huge result sets
		setInMemCache(cacheKey, results, aggregateCacheTTL)
	}

	SetSpanAttributes(ctx,
		attribute.Int("search.results_count", len(results)),
		attribute.String("search.cache_status", "MISS"))
	if searchCacheStatusTotal != nil {
		searchCacheStatusTotal.Add(ctx, 1, metric.WithAttributes(attribute.String("cache_status", "miss")))
	}
	if searchResultsCount != nil {
		searchResultsCount.Record(ctx, float64(len(results)))
	}

	// Set CORS headers
	setCORSHeaders(w, r)

	// Create response metadata
	metadata := CreateResponseMetadata(requestID, safeInt32(len(results)), false)

	if supportsProtobuf {
		// Create protobuf response
		// Note: For search results we only include minimal player data in protobuf format
		protoPlayers := make([]*pb.Player, 0, len(results))
		for _, result := range results {
			if result.Type == "player" {
				// Create a minimal player representation for search results
				protoPlayer := &pb.Player{
					Uid:      int64(0), // We don't have UID in search results
					Name:     result.Name,
					Position: result.Description,
					Overall:  safeInt32(result.Overall),
				}
				protoPlayers = append(protoPlayers, protoPlayer)
			}
		}

		protoResponse := &pb.SearchResponse{
			Players:  protoPlayers,
			Query:    query,
			Metadata: metadata,
		}

		// Serialize to protobuf
		responseBytes, err := serializer.Serialize(protoResponse)
		if err == nil {
			// Protobuf serialization successful
			w.Header().Set("Content-Type", serializer.ContentType())
			w.Header().Set("X-Cache-Status", "MISS")

			if shouldGzipResponse(w, r, serializer) {
				if compressed, cErr := gzipResponseData(responseBytes); cErr == nil {
					responseBytes = compressed
					w.Header().Set("Content-Encoding", "gzip")
				}
			}
			if _, writeErr := w.Write(responseBytes); writeErr != nil {
				logError(ctx, "Error writing protobuf response", "error", writeErr)
			}

			logDebug(ctx, "Search results served as protobuf",
				"result_count", len(results),
				"response_size_bytes", len(responseBytes),
				"processing_time_ms", time.Since(startTime).Milliseconds())
			return
		}

		// Log protobuf serialization failure
		logWarn(ctx, "Protobuf serialization failed for search results, falling back to JSON", "error", err)
	}

	// Fallback to JSON
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Cache-Status", "MISS")
	if err := json.NewEncoder(w).Encode(results); err != nil {
		WriteErrorResponse(w, r, "serialization_error", "Error encoding response", nil, http.StatusInternalServerError)
		return
	}

	logInfo(ctx, "Search completed", "results_count", len(results))
}

// performSearch searches through players, teams, leagues, and nations
//
//nolint:unused // Retained for the full-data search cache path; the current handler uses the lightweight variant.
func performSearch(players []Player, query string) []SearchResult {
	// Pre-allocate with reasonable capacity for search results
	estimatedResults := 100 // Most searches return < 100 results
	if len(players) > 5000 {
		estimatedResults = 200 // Larger datasets might have more matches
	}
	results := make([]SearchResult, 0, estimatedResults)
	queryLower := strings.ToLower(query)

	// Collect unique teams, leagues, and nations with estimated capacities
	estimatedTeams := len(players) / 25    // Rough estimate: ~25 players per team
	estimatedLeagues := len(players) / 100 // Rough estimate: ~100 players per league
	estimatedNations := len(players) / 50  // Rough estimate: ~50 players per nation

	teams := make(map[string]struct {
		division string
		players  int
	}, estimatedTeams)
	leagues := make(map[string]int, estimatedLeagues) // league -> player count
	nations := make(map[string]int, estimatedNations) // nation -> player count

	// Search players and collect team/league/nation data
	for i := range players {
		player := &players[i]
		// Search players by name only
		if strings.Contains(strings.ToLower(player.Name), queryLower) {
			results = append(results, SearchResult{
				ID:          player.Name,
				UID:         player.UID,
				Name:        player.Name,
				Type:        "player",
				Description: fmt.Sprintf("%s • %s (%d OVR)", player.Club(), player.Division(), player.Overall()),
				URL:         fmt.Sprintf("/dataset/%s?search=%s", "", player.Name), // Frontend will fill dataset ID
				Overall:     player.Overall(),                                      // Include overall rating for sorting
			})
		}

		// Collect team data
		if player.Club() != "" {
			if _, exists := teams[player.Club()]; !exists {
				teams[player.Club()] = struct {
					division string
					players  int
				}{division: player.Division(), players: 0}
			}
			teamData := teams[player.Club()]
			teamData.players++
			teams[player.Club()] = teamData
		}

		// Collect league data
		if player.Division() != "" {
			leagues[player.Division()]++
		}

		// Collect nation data
		if player.Nationality() != "" {
			nations[player.Nationality()]++
		}
	}

	// Search teams
	for teamName, teamData := range teams {
		if strings.Contains(strings.ToLower(teamName), queryLower) {
			results = append(results, SearchResult{
				ID:          teamName,
				Name:        teamName,
				Type:        "team",
				Description: fmt.Sprintf("%s • %d players", teamData.division, teamData.players),
				URL:         fmt.Sprintf("/dataset/%s?team=%s", "", teamName), // Frontend will fill dataset ID
			})
		}
	}

	// Search leagues
	for leagueName, playerCount := range leagues {
		if strings.Contains(strings.ToLower(leagueName), queryLower) {
			results = append(results, SearchResult{
				ID:          leagueName,
				Name:        leagueName,
				Type:        "league",
				Description: fmt.Sprintf("%d players", playerCount),
				URL:         fmt.Sprintf("/leagues?league=%s", url.QueryEscape(leagueName)),
			})
		}
	}

	// Search nations - more flexible matching
	for nationName, playerCount := range nations {
		nationLower := strings.ToLower(nationName)
		// Direct substring match
		directMatch := strings.Contains(nationLower, queryLower)

		// Also check common nationality variations
		var variationMatch bool
		switch queryLower {
		case "fra", "france":
			variationMatch = strings.Contains(nationLower, "fran") || strings.Contains(nationLower, "french")
		case "eng", "england":
			variationMatch = strings.Contains(nationLower, "eng") || strings.Contains(nationLower, "british")
		case "ger", "germany":
			variationMatch = strings.Contains(nationLower, "ger") || strings.Contains(nationLower, "deutsch")
		case "spa", "spain":
			variationMatch = strings.Contains(nationLower, "spa") || strings.Contains(nationLower, "spanish")
		case "ita", "italy":
			variationMatch = strings.Contains(nationLower, "ita") || strings.Contains(nationLower, "italian")
		case "por", "portugal":
			variationMatch = strings.Contains(nationLower, "por") || strings.Contains(nationLower, "portuguese")
		case "bra", "brazil":
			variationMatch = strings.Contains(nationLower, "bra") || strings.Contains(nationLower, "brazilian")
		case "arg", "argentina":
			variationMatch = strings.Contains(nationLower, "arg") || strings.Contains(nationLower, "argentine")
		case "net", "netherlands":
			variationMatch = strings.Contains(nationLower, "net") || strings.Contains(nationLower, "dutch")
		case "bel", "belgium":
			variationMatch = strings.Contains(nationLower, "bel") || strings.Contains(nationLower, "belgian")
		default:
			// For any 3-letter query, also try matching the first 3 letters of nation names
			if len(queryLower) == 3 {
				if len(nationLower) >= 3 {
					variationMatch = strings.HasPrefix(nationLower, queryLower)
				}
			}
		}

		if directMatch || variationMatch {
			results = append(results, SearchResult{
				ID:          nationName,
				Name:        nationName,
				Type:        "nation",
				Description: fmt.Sprintf("%d players", playerCount),
				URL:         fmt.Sprintf("/nations?nation=%s", url.QueryEscape(nationName)),
			})
		}
	}

	// Sort results by the new priority order: nations, leagues, teams, then players by highest overall
	sort.Slice(results, func(i, j int) bool {
		// Define new type priority: nations (1), leagues (2), teams (3), players (4)
		typePriority := map[string]int{"nation": 1, "league": 2, "team": 3, "player": 4}

		// First sort by type priority
		if typePriority[results[i].Type] != typePriority[results[j].Type] {
			return typePriority[results[i].Type] < typePriority[results[j].Type]
		}

		// For players, sort by highest overall rating first
		if results[i].Type == "player" && results[j].Type == "player" {
			if results[i].Overall != results[j].Overall {
				return results[i].Overall > results[j].Overall // Highest overall first
			}
		}

		// For non-players or same overall rating, sort alphabetically by name
		return strings.ToLower(results[i].Name) < strings.ToLower(results[j].Name)
	})

	// Limit to top 500 results for better performance and visualization
	maxResults := 500
	if len(results) > maxResults {
		results = results[:maxResults]
	}

	return results
}
