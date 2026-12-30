package main

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	pb "api/proto"
)

// League represents a division/league with its teams
type League struct {
	Name        string `json:"name"`
	Country     string `json:"country,omitempty"`
	TeamCount   int    `json:"teamCount"`
	PlayerCount int    `json:"playerCount"`
	BestOverall int    `json:"bestOverall"`
	AttRating   int    `json:"attRating"`
	MidRating   int    `json:"midRating"`
	DefRating   int    `json:"defRating"`
}

// Team represents a team with its ratings and stats
type Team struct {
	Name        string   `json:"name"`
	Division    string   `json:"division"`
	PlayerCount int      `json:"playerCount"`
	BestOverall int      `json:"bestOverall"`
	AttRating   int      `json:"attRating"`
	MidRating   int      `json:"midRating"`
	DefRating   int      `json:"defRating"`
	Players     []Player `json:"players,omitempty"`
	// FirstTeamStats is only there with the teams of a league, for its Team of the Season.
	FirstTeamStats map[int64]map[string]string `json:"firstTeamStats,omitempty"`
}

// leaguesHandler returns league data with teams and their ratings
func leaguesHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	startTime := time.Now()

	// Start comprehensive tracing
	ctx, span := StartSpan(ctx, "api.leagues.get")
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
		attribute.String("http.route", "/api/leagues"),
		attribute.String("response.format", serializer.ContentType()),
		attribute.Bool("client.supports_protobuf", supportsProtobuf),
		attribute.String("request.id", requestID),
	)

	if r.Method != http.MethodGet {
		WriteErrorResponse(w, r, "method_not_allowed", "Only GET method is allowed", nil, http.StatusMethodNotAllowed)
		return
	}

	pathParts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/leagues/"), "/")
	if len(pathParts) == 0 || pathParts[0] == "" {
		WriteErrorResponse(w, r, "missing_dataset_id", "Dataset ID is missing in the request path", nil, http.StatusBadRequest)
		return
	}
	datasetID := pathParts[0]

	logInfo(ctx, "Processing leagues request", "dataset_id", datasetID)

	// Try to get leagues data from cache first
	if derivedNotModified(w, r, datasetID) {
		return
	}
	cacheKey := derivedCacheKey(datasetID, "leagues")
	if cached, found := getFromMemCache(cacheKey); found {
		if leaguesData, ok := cached.([]League); ok {
			logInfo(ctx, "Retrieved leagues data from memory cache", "dataset_id", datasetID)

			// Set CORS headers
			setCORSHeaders(w, r)

			// Create response metadata
			metadata := CreateResponseMetadata(requestID, safeInt32(len(leaguesData)), true)

			if supportsProtobuf {
				// Create protobuf response
				protoLeagues := make([]string, len(leaguesData))
				for i, league := range leaguesData {
					protoLeagues[i] = league.Name
				}

				protoResponse := &pb.LeaguesResponse{
					Leagues:  protoLeagues,
					Metadata: metadata,
				}

				// Serialize to protobuf
				responseBytes, err := serializer.Serialize(protoResponse)
				if err == nil {
					// Protobuf serialization successful
					w.Header().Set("Content-Type", serializer.ContentType())
					w.Header().Set("X-Cache-Source", "memory")

					if shouldGzipResponse(w, r, serializer) {
						if compressed, cErr := gzipResponseData(responseBytes); cErr == nil {
							responseBytes = compressed
							w.Header().Set("Content-Encoding", "gzip")
						}
					}
					if _, writeErr := w.Write(responseBytes); writeErr != nil {
						logError(ctx, "Error writing protobuf response", "error", writeErr)
					}

					logDebug(ctx, "Leagues served as protobuf from cache",
						"league_count", len(leaguesData),
						"response_size_bytes", len(responseBytes),
						"processing_time_ms", time.Since(startTime).Milliseconds())
					return
				}

				// Log protobuf serialization failure
				logWarn(ctx, "Protobuf serialization failed for cached leagues, falling back to JSON", "error", err)
			}

			// Fallback to JSON
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Cache-Source", "memory")
			if err := json.NewEncoder(w).Encode(leaguesData); err != nil {
				WriteErrorResponse(w, r, "serialization_error", "Error encoding response", nil, http.StatusInternalServerError)
				logError(ctx, "Error encoding JSON response for cached leagues",
					"error", err,
					"dataset_id", datasetID)
				return
			}
			return
		}
	}

	leaguesData, err := sharedAggregate(ctx, cacheKey, datasetID, CreateConcurrentLeagueProcessor(runtime.NumCPU()).ProcessLeaguesAsync)
	if err != nil {
		writeAggregateError(ctx, w, r, datasetID, err)
		return
	}

	// Set CORS headers
	setCORSHeaders(w, r)

	// Create response metadata
	metadata := CreateResponseMetadata(requestID, safeInt32(len(leaguesData)), false)

	if supportsProtobuf {
		// Create protobuf response
		protoLeagues := make([]string, len(leaguesData))
		for i, league := range leaguesData {
			protoLeagues[i] = league.Name
		}

		protoResponse := &pb.LeaguesResponse{
			Leagues:  protoLeagues,
			Metadata: metadata,
		}

		// Serialize to protobuf
		responseBytes, err := serializer.Serialize(protoResponse)
		if err == nil {
			// Protobuf serialization successful
			w.Header().Set("Content-Type", serializer.ContentType())
			w.Header().Set("X-Cache-Source", "computed")

			if shouldGzipResponse(w, r, serializer) {
				if compressed, cErr := gzipResponseData(responseBytes); cErr == nil {
					responseBytes = compressed
					w.Header().Set("Content-Encoding", "gzip")
				}
			}
			if _, writeErr := w.Write(responseBytes); writeErr != nil {
				logError(ctx, "Error writing protobuf response", "error", writeErr)
			}

			logDebug(ctx, "Leagues served as protobuf",
				"league_count", len(leaguesData),
				"response_size_bytes", len(responseBytes),
				"processing_time_ms", time.Since(startTime).Milliseconds())
			return
		}

		// Log protobuf serialization failure
		logWarn(ctx, "Protobuf serialization failed for leagues, falling back to JSON", "error", err)
	}

	// Fallback to JSON
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Cache-Source", "computed")
	if err := json.NewEncoder(w).Encode(leaguesData); err != nil {
		WriteErrorResponse(w, r, "serialization_error", "Error encoding response", nil, http.StatusInternalServerError)
		logError(ctx, "Error encoding JSON response for leagues",
			"error", err,
			"dataset_id", datasetID)
		return
	}

	logDebug(ctx, "Leagues served as JSON",
		"league_count", len(leaguesData),
		"processing_time_ms", time.Since(startTime).Milliseconds())
}

// teamsHandler returns detailed team data for a specific league
func teamsHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	startTime := time.Now()

	// Start comprehensive tracing
	ctx, span := StartSpan(ctx, "api.teams.get")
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
		attribute.String("http.route", "/api/teams"),
		attribute.String("response.format", serializer.ContentType()),
		attribute.Bool("client.supports_protobuf", supportsProtobuf),
		attribute.String("request.id", requestID),
	)

	if r.Method != http.MethodGet {
		WriteErrorResponse(w, r, "method_not_allowed", "Only GET method is allowed", nil, http.StatusMethodNotAllowed)
		return
	}

	// The division is the rest of the path: names can contain "/" ("Italian Serie C1/A").
	pathParts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/api/teams/"), "/", 2)
	if len(pathParts) < 2 || pathParts[0] == "" || pathParts[1] == "" {
		WriteErrorResponse(w, r, "missing_parameters", "Dataset ID and Division are required in the request path", nil, http.StatusBadRequest)
		return
	}
	datasetID := pathParts[0]
	division := pathParts[1]
	country := r.URL.Query().Get("country")

	logInfo(ctx, "Processing teams request", "dataset_id", datasetID, "division", division)

	// Try to get teams data from cache first
	if derivedNotModified(w, r, datasetID) {
		return
	}
	cacheKey := derivedCacheKey(datasetID, "teams", division, country)
	if cached, found := getFromMemCache(cacheKey); found {
		if teamsData, ok := cached.([]Team); ok {
			logInfo(ctx, "Retrieved teams data from memory cache", "dataset_id", datasetID, "division", division)

			// Set CORS headers
			setCORSHeaders(w, r)

			// Create response metadata
			metadata := CreateResponseMetadata(requestID, safeInt32(len(teamsData)), true)

			if supportsProtobuf {
				// Create protobuf response
				protoTeams := make([]string, len(teamsData))
				for i, team := range teamsData {
					protoTeams[i] = team.Name
				}

				protoResponse := &pb.TeamsResponse{
					Teams:    protoTeams,
					Metadata: metadata,
				}

				// Serialize to protobuf
				responseBytes, err := serializer.Serialize(protoResponse)
				if err == nil {
					// Protobuf serialization successful
					w.Header().Set("Content-Type", serializer.ContentType())
					w.Header().Set("X-Cache-Source", "memory")

					if shouldGzipResponse(w, r, serializer) {
						if compressed, cErr := gzipResponseData(responseBytes); cErr == nil {
							responseBytes = compressed
							w.Header().Set("Content-Encoding", "gzip")
						}
					}
					if _, writeErr := w.Write(responseBytes); writeErr != nil {
						logError(ctx, "Error writing protobuf response", "error", writeErr)
					}

					logDebug(ctx, "Teams served as protobuf from cache",
						"team_count", len(teamsData),
						"response_size_bytes", len(responseBytes),
						"processing_time_ms", time.Since(startTime).Milliseconds())
					return
				}

				// Log protobuf serialization failure
				logWarn(ctx, "Protobuf serialization failed for cached teams, falling back to JSON", "error", err)
			}

			// Fallback to JSON
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Cache-Source", "memory")
			if err := json.NewEncoder(w).Encode(teamsData); err != nil {
				WriteErrorResponse(w, r, "serialization_error", "Error encoding response", nil, http.StatusInternalServerError)
				logError(ctx, "Error encoding JSON response for cached teams",
					"error", err,
					"dataset_id", datasetID,
					"division", division)
			}
			return
		}
	}

	// Get player data from storage
	players, _, err := GetPlayerDataContext(r.Context(), datasetID)
	if err != nil {
		logWarn(ctx, "Player data not found", "error", err, "dataset_id", datasetID)
		writeDatasetError(w, r, err, "dataset_not_found", "Player data not found for the given ID.")
		return
	}

	// Process teams data for the specific division
	teamsData := processTeamsData(players, division, country)

	// Cache the result for 5 minutes
	setInMemCache(cacheKey, teamsData, 5*time.Minute)

	setCORSHeaders(w, r)

	// Create response metadata
	metadata := CreateResponseMetadata(requestID, safeInt32(len(teamsData)), false)

	if supportsProtobuf {
		// Create protobuf response
		protoTeams := make([]string, len(teamsData))
		for i, team := range teamsData {
			protoTeams[i] = team.Name
		}

		protoResponse := &pb.TeamsResponse{
			Teams:    protoTeams,
			Metadata: metadata,
		}

		// Serialize to protobuf
		responseBytes, err := serializer.Serialize(protoResponse)
		if err == nil {
			// Protobuf serialization successful
			w.Header().Set("Content-Type", serializer.ContentType())
			w.Header().Set("X-Cache-Source", "computed")

			if shouldGzipResponse(w, r, serializer) {
				if compressed, cErr := gzipResponseData(responseBytes); cErr == nil {
					responseBytes = compressed
					w.Header().Set("Content-Encoding", "gzip")
				}
			}
			if _, writeErr := w.Write(responseBytes); writeErr != nil {
				logError(ctx, "Error writing protobuf response", "error", writeErr)
			}

			logDebug(ctx, "Teams served as protobuf",
				"team_count", len(teamsData),
				"response_size_bytes", len(responseBytes),
				"processing_time_ms", time.Since(startTime).Milliseconds())
			return
		}

		// Log protobuf serialization failure
		logWarn(ctx, "Protobuf serialization failed for teams, falling back to JSON", "error", err)
	}

	// Fallback to JSON
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Cache-Source", "computed")
	if err := json.NewEncoder(w).Encode(teamsData); err != nil {
		http.Error(w, "Error encoding JSON response", http.StatusInternalServerError)
		logError(ctx, "Error encoding JSON response for teams", "dataset_id", sanitizeForLogging(datasetID), "division", sanitizeForLogging(division), "error", err)
	}
}

// processTeamsData returns detailed team data for a specific division
func processTeamsData(players []Player, division, country string) []Team {
	clubs := newClubMetadata(players)

	// Players of the division (and country/BasedIn when the league name is ambiguous), by club
	teamMap := make(map[string][]Player)
	for i := range players {
		p := &players[i]
		if p.Club() == "" {
			continue
		}
		clubDivision, clubBasedIn := clubs.of(p)
		if clubDivision != division || (country != "" && clubBasedIn != country) {
			continue
		}
		teamMap[p.Club()] = append(teamMap[p.Club()], *p)
	}

	teams := make([]Team, 0, len(teamMap))
	for teamName, teamPlayers := range teamMap {
		team := Team{
			Name:           teamName,
			Division:       division,
			PlayerCount:    len(teamPlayers),
			Players:        teamPlayers,
			FirstTeamStats: firstTeamStatsOf(teamPlayers),
		}

		ratings := calculateTeamRatings(teamPlayers)
		team.BestOverall = ratings.BestOverall
		team.AttRating = ratings.AttRating
		team.MidRating = ratings.MidRating
		team.DefRating = ratings.DefRating

		teams = append(teams, team)
	}

	sortTeams(teams)

	return teams
}

// sortTeams puts the best teams first. Equal ratings go by name, so that the order, and which
// teams a limit keeps, is the same on every load.
func sortTeams(teams []Team) {
	slices.SortFunc(teams, func(a, b Team) int {
		return cmp.Or(cmp.Compare(b.BestOverall, a.BestOverall), cmp.Compare(a.Name, b.Name))
	})
}

// TeamRatings holds the calculated ratings for a team
type TeamRatings struct {
	BestOverall int
	AttRating   int
	MidRating   int
	DefRating   int
}

// teamSquad returns copies of club's players. Save imports cover the whole database, where
// clubs in different countries share a name ("Everton", "River Plate"): a non-empty division
// keeps only the club playing in it. A save's Division is the club's own, so every squad
// member has it. Other imports are not narrowed: their loan rows can carry another Division.
func teamSquad(players []Player, club, division string) []Player {
	squad := make([]Player, 0)
	for i := range players {
		p := &players[i]
		if p.Club() != club || (division != "" && p.SaveCA() > 0 && p.Division() != division) {
			continue
		}
		squad = append(squad, *p)
	}
	return squad
}

// loanedOutPlayers returns copies of the players contracted to club who are on loan elsewhere,
// so teamSquad doesn't have them. Only save imports know the parent club; division narrows it
// as in teamSquad.
func loanedOutPlayers(players []Player, club, division string) []Player {
	loaned := make([]Player, 0)
	for i := range players {
		p := &players[i]
		if p.ParentClub() == club && (division == "" || p.ParentDivision() == division) {
			loaned = append(loaned, *p)
		}
	}
	return loaned
}

// teamDataHandler returns detailed stats for all players in a team or nation
func teamDataHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Expected format: /api/team-data/{datasetID}/{type}/{name}
	// The name is the rest of the path: names can contain "/" ("Bodø/Glimt").
	pathParts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/api/team-data/"), "/", 3)
	if len(pathParts) < 3 {
		WriteErrorResponse(w, r, "invalid_url", "Invalid URL format. Expected: /api/team-data/{datasetID}/{type}/{name}", nil, http.StatusBadRequest)
		return
	}

	datasetID := pathParts[0]
	dataType := pathParts[1] // "team" or "nation"
	teamOrNationName := pathParts[2]

	// Validate data type
	if dataType != "team" && dataType != "nation" {
		WriteErrorResponse(w, r, "invalid_data_type", "Invalid data type. Must be 'team' or 'nation'", nil, http.StatusBadRequest)
		return
	}

	// Get dataset
	players, currencySymbol, err := GetPlayerDataContext(r.Context(), datasetID)
	if err != nil {
		logError(ctx, "Failed to get dataset for team data", "error", err,
			"dataset_id", datasetID,
			"type", dataType,
			"name", teamOrNationName)
		writeDatasetError(w, r, err, "dataset_not_found", "Dataset not found")
		return
	}

	// Filter players based on type
	var filteredPlayers []Player
	if dataType == "team" {
		filteredPlayers = teamSquad(players, teamOrNationName, r.URL.Query().Get("division"))
	} else { // nation
		filteredPlayers = make([]Player, 0)
		for _, player := range players {
			if player.Nationality() == teamOrNationName {
				filteredPlayers = append(filteredPlayers, player)
			}
		}
	}

	if len(filteredPlayers) == 0 {
		WriteErrorResponse(w, r, "no_players_found", fmt.Sprintf("No players found for %s: %s", dataType, teamOrNationName), nil, http.StatusNotFound)
		return
	}

	// filteredPlayers holds row copies of shared players. Percentiles relative to this team or
	// nation are a per-request overlay: each row gets new percentile maps.
	playersWithPercentiles := filteredPlayers
	for i := range playersWithPercentiles {
		playersWithPercentiles[i].ClearPercentiles()
	}
	CalculatePlayerPerformancePercentiles(playersWithPercentiles)

	// Create response with full team/nation data
	response := map[string]interface{}{
		"players":         playersWithPercentiles,
		"dataset_id":      datasetID,
		"currency_symbol": currencySymbol,
		"type":            dataType,
		"name":            teamOrNationName,
		"player_count":    len(playersWithPercentiles),
	}
	if dataType == "team" {
		// Listed apart from the squad: they count towards none of its figures.
		response["loaned_out"] = loanedOutPlayers(players, teamOrNationName, r.URL.Query().Get("division"))
		// The ratings the Teams and Leagues pages show for this club.
		ratings := calculateTeamRatings(filteredPlayers)
		response["division"] = playersWithClubMetadata(filteredPlayers)[0].Division()
		response["ratings"] = map[string]int{
			"bestOverall": ratings.BestOverall,
			"attRating":   ratings.AttRating,
			"midRating":   ratings.MidRating,
			"defRating":   ratings.DefRating,
		}
	}

	// Serialize to JSON string for protobuf compatibility
	jsonData, err := json.Marshal(response)
	if err != nil {
		logError(ctx, "Failed to marshal team data response",
			"error", err,
			"dataset_id", datasetID,
			"type", dataType,
			"name", teamOrNationName)
		WriteErrorResponse(w, r, "response_encoding_failed", "Internal server error", nil, http.StatusInternalServerError)
		return
	}

	// Use GenericResponse for protobuf compatibility
	protoResponse := &pb.GenericResponse{
		Data: string(jsonData),
	}

	// Use content negotiation to determine response format
	if err := WriteResponse(w, r, protoResponse); err != nil {
		logError(ctx, "Failed to write team data response",
			"error", err,
			"dataset_id", datasetID,
			"type", dataType,
			"name", teamOrNationName)
		WriteErrorResponse(w, r, "response_error", "Internal server error", nil, http.StatusInternalServerError)
		return
	}

	logInfo(ctx, "Successfully returned team data",
		"dataset_id", datasetID,
		"type", dataType,
		"name", teamOrNationName,
		"player_count", len(playersWithPercentiles))
}

// processTopTeamsData returns the top teams across all divisions
func processTopTeamsData(players []Player, limit int) []Team {
	clubs := newClubMetadata(players)
	teamMap := make(map[string][]*Player, len(clubs))
	for i := range players {
		if p := &players[i]; p.Club() != "" {
			teamMap[p.Club()] = append(teamMap[p.Club()], p)
		}
	}

	teams := make([]Team, 0, len(teamMap))
	for teamName, teamPlayers := range teamMap {
		// Skip teams with too few players (likely data issues)
		if len(teamPlayers) < 5 {
			continue
		}
		division, _ := clubs.of(teamPlayers[0])
		teams = append(teams, Team{Name: teamName, Division: division, PlayerCount: len(teamPlayers)})
	}
	parallelFor(len(teams), 16, func(i int) {
		ratings := calculateSquadRatings(teamMap[teams[i].Name])
		teams[i].BestOverall = ratings.BestOverall
		teams[i].AttRating = ratings.AttRating
		teams[i].MidRating = ratings.MidRating
		teams[i].DefRating = ratings.DefRating
	})

	sortTeams(teams)

	// Return top N teams
	if limit > 0 && len(teams) > limit {
		return teams[:limit]
	}

	return teams
}

// topTeamsHandler returns the top teams across all divisions
func topTeamsHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	startTime := time.Now()

	// Start comprehensive tracing
	ctx, span := StartSpan(ctx, "api.top-teams.get")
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
		attribute.String("http.route", "/api/top-teams"),
		attribute.String("response.format", serializer.ContentType()),
		attribute.Bool("client.supports_protobuf", supportsProtobuf),
		attribute.String("request.id", requestID),
	)

	if r.Method != http.MethodGet {
		WriteErrorResponse(w, r, "method_not_allowed", "Only GET method is allowed", nil, http.StatusMethodNotAllowed)
		return
	}

	pathParts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/top-teams/"), "/")
	if len(pathParts) < 1 || pathParts[0] == "" {
		WriteErrorResponse(w, r, "missing_parameters", "Dataset ID is required in the request path", nil, http.StatusBadRequest)
		return
	}
	datasetID := pathParts[0]

	// Get limit from query parameter, default to 100
	limit := 100
	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		if parsedLimit, err := strconv.Atoi(limitStr); err == nil && parsedLimit > 0 {
			limit = parsedLimit
		}
	}

	logInfo(ctx, "Processing top teams request", "dataset_id", datasetID, "limit", limit)

	// Try to get top teams data from cache first
	if derivedNotModified(w, r, datasetID) {
		return
	}
	cacheKey := derivedCacheKey(datasetID, "top_teams", limit)
	if cached, found := getFromMemCache(cacheKey); found {
		if teamsData, ok := cached.([]Team); ok {
			logInfo(ctx, "Retrieved top teams data from memory cache", "dataset_id", datasetID, "limit", limit)

			// Set CORS headers
			setCORSHeaders(w, r)

			if supportsProtobuf {
				// Create protobuf response with full team data
				jsonData, err := json.Marshal(teamsData)
				if err == nil {
					protoResponse := &pb.GenericResponse{
						Data: string(jsonData),
					}

					// Serialize to protobuf
					responseBytes, err := serializer.Serialize(protoResponse)
					if err == nil {
						// Protobuf serialization successful
						w.Header().Set("Content-Type", serializer.ContentType())
						w.Header().Set("X-Cache-Source", "memory")

						if shouldGzipResponse(w, r, serializer) {
							if compressed, cErr := gzipResponseData(responseBytes); cErr == nil {
								responseBytes = compressed
								w.Header().Set("Content-Encoding", "gzip")
							}
						}
						if _, writeErr := w.Write(responseBytes); writeErr != nil {
							logError(ctx, "Error writing protobuf response", "error", writeErr)
						}

						logDebug(ctx, "Top teams served as protobuf from cache",
							"team_count", len(teamsData),
							"response_size_bytes", len(responseBytes),
							"processing_time_ms", time.Since(startTime).Milliseconds())
						return
					}

					// Log protobuf serialization failure
					logWarn(ctx, "Protobuf serialization failed for cached top teams, falling back to JSON", "error", err)
				}
			}

			// Fallback to JSON
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Cache-Source", "memory")
			if err := json.NewEncoder(w).Encode(teamsData); err != nil {
				WriteErrorResponse(w, r, "serialization_error", "Error encoding response", nil, http.StatusInternalServerError)
				logError(ctx, "Error encoding JSON response for cached top teams",
					"error", err,
					"dataset_id", datasetID,
					"limit", limit)
			}
			return
		}
	}

	teamsData, err := sharedAggregate(ctx, cacheKey, datasetID, func(_ context.Context, players []Player) []Team {
		return processTopTeamsData(players, limit)
	})
	if err != nil {
		writeAggregateError(ctx, w, r, datasetID, err)
		return
	}

	// Set CORS headers
	setCORSHeaders(w, r)

	if supportsProtobuf {
		// Create protobuf response with full team data
		jsonData, err := json.Marshal(teamsData)
		if err == nil {
			protoResponse := &pb.GenericResponse{
				Data: string(jsonData),
			}

			// Serialize to protobuf
			responseBytes, err := serializer.Serialize(protoResponse)
			if err == nil {
				// Protobuf serialization successful
				w.Header().Set("Content-Type", serializer.ContentType())
				w.Header().Set("X-Cache-Source", "computed")

				if shouldGzipResponse(w, r, serializer) {
					if compressed, cErr := gzipResponseData(responseBytes); cErr == nil {
						responseBytes = compressed
						w.Header().Set("Content-Encoding", "gzip")
					}
				}
				if _, writeErr := w.Write(responseBytes); writeErr != nil {
					logError(ctx, "Error writing protobuf response", "error", writeErr)
				}

				logDebug(ctx, "Top teams served as protobuf",
					"team_count", len(teamsData),
					"response_size_bytes", len(responseBytes),
					"processing_time_ms", time.Since(startTime).Milliseconds())
				return
			}

			// Log protobuf serialization failure
			logWarn(ctx, "Protobuf serialization failed for top teams, falling back to JSON", "error", err)
		}
	}

	// Fallback to JSON
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Cache-Source", "computed")
	if err := json.NewEncoder(w).Encode(teamsData); err != nil {
		http.Error(w, "Error encoding JSON response", http.StatusInternalServerError)
		logError(ctx, "Error encoding JSON response for top teams", "dataset_id", sanitizeForLogging(datasetID), "limit", limit, "error", err)
		return
	}

	logInfo(ctx, "Top teams request completed",
		"dataset_id", datasetID,
		"limit", limit,
		"team_count", len(teamsData),
		"processing_time_ms", time.Since(startTime).Milliseconds())
}

// divisionsHandler returns unique divisions for a dataset
func divisionsHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	startTime := time.Now()

	// Start comprehensive tracing
	ctx, span := StartSpan(ctx, "api.divisions.get")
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
		attribute.String("http.route", "/api/divisions"),
		attribute.String("response.format", serializer.ContentType()),
		attribute.Bool("client.supports_protobuf", supportsProtobuf),
		attribute.String("request.id", requestID),
	)

	if r.Method != http.MethodGet {
		WriteErrorResponse(w, r, "method_not_allowed", "Only GET method is allowed", nil, http.StatusMethodNotAllowed)
		return
	}

	pathParts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/divisions/"), "/")
	if len(pathParts) == 0 || pathParts[0] == "" {
		WriteErrorResponse(w, r, "missing_dataset_id", "Dataset ID is missing in the request path", nil, http.StatusBadRequest)
		return
	}
	datasetID := pathParts[0]

	logInfo(ctx, "Processing divisions request", "dataset_id", datasetID)

	// Try to get divisions data from cache first
	if derivedNotModified(w, r, datasetID) {
		return
	}
	cacheKey := derivedCacheKey(datasetID, "divisions")
	if cached, found := getFromMemCache(cacheKey); found {
		if divisionsData, ok := cached.([]string); ok {
			logInfo(ctx, "Retrieved divisions data from memory cache", "dataset_id", datasetID)

			// Set CORS headers
			setCORSHeaders(w, r)

			// For now, only support JSON response for divisions
			// TODO: Add protobuf support when pb.DivisionsResponse is defined

			// Fallback to JSON
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Cache-Source", "memory")
			if err := json.NewEncoder(w).Encode(divisionsData); err != nil {
				WriteErrorResponse(w, r, "serialization_error", "Error encoding response", nil, http.StatusInternalServerError)
				logError(ctx, "Error encoding JSON response for cached divisions",
					"error", err,
					"dataset_id", datasetID)
				return
			}

			logDebug(ctx, "Divisions served as JSON from cache",
				"division_count", len(divisionsData),
				"processing_time_ms", time.Since(startTime).Milliseconds())
			return
		}
	}

	// Get player data from storage
	players, _, err := GetPlayerDataContext(r.Context(), datasetID)
	if err != nil {
		logWarn(ctx, "Player data not found", "error", err, "dataset_id", datasetID)
		writeDatasetError(w, r, err, "dataset_not_found", "Player data not found for the given ID.")
		return
	}

	// Extract unique divisions
	divisionsMap := make(map[string]bool)
	clubs := newClubMetadata(players)
	for i := range players {
		if division, _ := clubs.of(&players[i]); division != "" {
			divisionsMap[division] = true
		}
	}

	// Convert to sorted slice
	divisions := make([]string, 0, len(divisionsMap))
	for division := range divisionsMap {
		divisions = append(divisions, division)
	}
	sort.Strings(divisions)

	// Cache the result
	setInMemCache(cacheKey, divisions, aggregateCacheTTL)

	// Set CORS headers
	setCORSHeaders(w, r)

	// For now, only support JSON response for divisions
	// TODO: Add protobuf support when pb.DivisionsResponse is defined

	// Fallback to JSON
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(divisions); err != nil {
		WriteErrorResponse(w, r, "serialization_error", "Error encoding response", nil, http.StatusInternalServerError)
		logError(ctx, "Error encoding JSON response for divisions",
			"error", err,
			"dataset_id", datasetID)
		return
	}

	logDebug(ctx, "Divisions served as JSON",
		"division_count", len(divisions),
		"processing_time_ms", time.Since(startTime).Milliseconds())
}
