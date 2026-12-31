package main

import (
	"encoding/json"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"go.opentelemetry.io/otel/attribute"
)

// BargainHunterRequest represents the request body for bargain hunter analysis
type BargainHunterRequest struct {
	MaxBudget  int64 `json:"maxBudget"`
	MaxSalary  int64 `json:"maxSalary"`
	MinAge     int   `json:"minAge"`
	MaxAge     int   `json:"maxAge"`
	MinOverall int   `json:"minOverall"`
	// MinInterest is the name of an interestLevel; empty for any.
	MinInterest string `json:"minInterest"`
}

// BargainHunterResponse represents a player with calculated value score
type BargainHunterResponse struct {
	Player     Player  `json:"player"`
	ValueScore float64 `json:"valueScore"`
}

// bargainHunterHandler handles POST requests to find the best value players within budget constraints
func bargainHunterHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ctx, span := StartSpan(ctx, "api.bargain-hunter.post")
	defer span.End()

	if r.Method != http.MethodPost {
		WriteErrorResponse(w, r, "method_not_allowed", "Only POST method is allowed", nil, http.StatusMethodNotAllowed)
		return
	}

	pathParts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/bargain-hunter/"), "/")
	if len(pathParts) == 0 || pathParts[0] == "" {
		WriteErrorResponse(w, r, "missing_dataset_id", "Dataset ID is missing in the request path", nil, http.StatusBadRequest)
		return
	}
	datasetID := pathParts[0]

	var req BargainHunterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteErrorResponse(w, r, "invalid_request_body", "Error parsing request body: "+err.Error(), nil, http.StatusBadRequest)
		return
	}

	SetSpanAttributes(ctx,
		attribute.String("dataset.id", datasetID),
		attribute.Int64("bargain_hunter.max_budget", req.MaxBudget),
		attribute.Int64("bargain_hunter.max_salary", req.MaxSalary),
		attribute.Int("bargain_hunter.min_age", req.MinAge),
		attribute.Int("bargain_hunter.max_age", req.MaxAge),
		attribute.Int("bargain_hunter.min_overall", req.MinOverall),
	)

	logInfo(ctx, "Processing bargain hunter request",
		"dataset_id", datasetID,
		"max_budget", req.MaxBudget,
		"max_salary", req.MaxSalary,
		"min_age", req.MinAge,
		"max_age", req.MaxAge,
		"min_overall", req.MinOverall)

	// Get player data from storage
	ds, err := GetDatasetContext(ctx, datasetID)
	if err != nil {
		logWarn(ctx, "Player data not found", "error", err, "dataset_id", datasetID)
		writeDatasetError(w, r, err, "dataset_not_found", "Player data not found for the given ID.")
		return
	}

	players := ds.Players
	view := ds.managedClubView()
	minInterest := interestLevelOf(req.MinInterest)

	// Generate cache key and try to load from cache first
	cacheKey := generateBargainHunterCacheKey(ctx, datasetID, req.MaxBudget, req.MaxSalary, req.MinAge, req.MaxAge, req.MinOverall, minInterest, view.club, players)

	// Try to load from cache
	if cachedResults, found := loadBargainHunterFromCache(ctx, cacheKey, datasetID, req.MaxBudget, req.MaxSalary, req.MinAge, req.MaxAge, req.MinOverall, minInterest, view.club, players); found {
		logInfo(ctx, "Returning cached bargain hunter results",
			"dataset_id", datasetID,
			"cache_key", cacheKey,
			"result_count", len(cachedResults))

		if bargainHunterResultsCount != nil {
			bargainHunterResultsCount.Record(ctx, float64(len(cachedResults)))
		}

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Cache-Status", "HIT")
		setCORSHeaders(w, r)
		if err := json.NewEncoder(w).Encode(cachedResults); err != nil {
			logError(ctx, "Error encoding JSON response for cached bargain hunter", "dataset_id", sanitizeForLogging(datasetID), "error", err)
			WriteErrorResponse(w, r, "response_encoding_failed", "Error encoding response", nil, http.StatusInternalServerError)
		}
		return
	}

	// Cache miss - perform calculation
	logInfo(ctx, "Cache miss, calculating bargain hunter results",
		"dataset_id", datasetID,
		"cache_key", cacheKey)

	// Process bargain hunter analysis
	bargainPlayers := processBargainHunter(players, view, req.MaxBudget, req.MaxSalary, int64(req.MinAge), int64(req.MaxAge), int64(req.MinOverall), minInterest)
	for i := range bargainPlayers {
		view.show(&bargainPlayers[i].Player, ds.Currency)
	}
	if bargainHunterResultsCount != nil {
		bargainHunterResultsCount.Record(ctx, float64(len(bargainPlayers)))
	}

	// NEW: Save to cache for future requests
	go func() {
		saveBargainHunterToCache(ctx, cacheKey, datasetID, req.MaxBudget, req.MaxSalary, req.MinAge, req.MaxAge, req.MinOverall, minInterest, view.club, players, bargainPlayers)
	}()

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Cache-Status", "MISS")
	setCORSHeaders(w, r)
	if err := json.NewEncoder(w).Encode(bargainPlayers); err != nil {
		logError(ctx, "Error encoding JSON response for bargain hunter", "dataset_id", sanitizeForLogging(datasetID), "error", err)
		WriteErrorResponse(w, r, "response_encoding_failed", "Error encoding JSON response", nil, http.StatusInternalServerError)
	}
}

// getExpectedValuePerRating returns the expected value-per-rating ratio (millions per overall point)
// for players of different overall ratings, based on typical market pricing
func getExpectedValuePerRating(overall float64) float64 {
	// These values are based on typical FM market pricing patterns
	// Higher rated players typically cost more per rating point due to scarcity
	switch {
	case overall >= 85:
		return 1.2 // Elite players: ~Â£1.2m per overall point
	case overall >= 80:
		return 0.8 // World class players: ~Â£0.8m per overall point
	case overall >= 75:
		return 0.5 // Quality players: ~Â£0.5m per overall point
	case overall >= 70:
		return 0.3 // Good players: ~Â£0.3m per overall point
	case overall >= 65:
		return 0.2 // Decent players: ~Â£0.2m per overall point
	case overall >= 60:
		return 0.15 // Average players: ~Â£0.15m per overall point
	default:
		return 0.1 // Below average players: ~Â£0.1m per overall point
	}
}

// processBargainHunter calculates value scores and filters players by budget constraints. Free
// agents cost no fee, and their wage is what they are likely to ask of the view's club.
func processBargainHunter(players []Player, view clubView, maxBudget, maxSalary, minAge, maxAge, minOverall int64, minInterest interestLevel) []BargainHunterResponse {
	// Pre-allocate with estimated capacity (typically 10-20% of players match criteria)
	estimatedResults := len(players) / 8 // Estimate ~12.5% match
	if estimatedResults < 20 {
		estimatedResults = 20
	}
	if estimatedResults > 500 {
		estimatedResults = 500 // Cap at max results limit
	}
	results := make([]BargainHunterResponse, 0, estimatedResults)

	for i := range players {
		player := players[i]

		if player.Overall() == 0 {
			continue
		}
		// Skip players whose club asks an unknown fee, or doesn't sell
		fee := player.TransferValueAmount
		if hasNoClub(&player) {
			fee = 0
		} else if fee == 0 || strings.Contains(strings.ToLower(player.TransferValue()), "not for sale") {
			continue
		}

		// Skip players outside budget constraints
		if maxBudget > 0 && fee > maxBudget {
			continue
		}
		if maxSalary > 0 {
			if wage, _ := view.wage(&player); wage > maxSalary {
				continue
			}
		}

		if !view.allows(&player, minInterest) {
			continue
		}

		// Skip players outside age constraints
		if minAge > 0 || maxAge > 0 {
			playerAge, ageErr := strconv.Atoi(player.Age())
			if ageErr != nil {
				continue // Skip players with unparseable age
			}
			if minAge > 0 && int64(playerAge) < minAge {
				continue
			}
			if maxAge > 0 && int64(playerAge) > maxAge {
				continue
			}
		}

		// Skip players below minimum overall
		if minOverall > 0 && int64(player.Overall()) < minOverall {
			continue
		}

		// Calculate value score using improved algorithm
		var valueScore float64
		overall := float64(player.Overall())
		transferValueMillions := float64(fee) / 1000000.0

		// Calculate value-per-rating ratio (millions per overall point)
		valuePerRating := transferValueMillions / overall

		// Use logarithmic scaling to reduce the penalty for expensive but valuable players
		// This helps ensure that an 85-rated Â£50m player can compete with a 75-rated Â£5m player
		logValuePerRating := math.Log10(valuePerRating + 1) // +1 to avoid log(0)

		// Base efficiency score: higher overall rating and lower value-per-rating is better
		baseEfficiency := overall / (logValuePerRating + 1)

		// Apply tier-based multipliers to maintain some differentiation
		switch {
		case overall >= 80:
			// Elite players (80+) - Expect premium pricing, moderate penalty for cost
			valueScore = baseEfficiency * 1.2
		case overall >= 70:
			// Quality players (70-79) - Good balance of quality and value
			valueScore = baseEfficiency * 1.0
		case overall >= 60:
			// Decent players (60-69) - Should be better value for money
			valueScore = baseEfficiency * 0.9
		case overall >= 55:
			// Budget players (55-59) - Expected to be cheap
			valueScore = baseEfficiency * 0.8
		default:
			// Youth/development players (<55) - Penalized for poor current ability
			valueScore = baseEfficiency * 0.6
		}

		// Apply bonus for exceptional value scenarios
		// If a player's value-per-rating is significantly below their tier average
		expectedValuePerRating := getExpectedValuePerRating(overall)
		if valuePerRating < expectedValuePerRating*0.7 { // 30% below expected
			valueScore *= 1.3 // 30% bonus for exceptional value
		} else if valuePerRating < expectedValuePerRating*0.85 { // 15% below expected
			valueScore *= 1.15 // 15% bonus for good value
		}

		results = append(results, BargainHunterResponse{
			Player:     player,
			ValueScore: valueScore,
		})
	}

	// Sort by value score (highest first)
	sort.Slice(results, func(i, j int) bool {
		return results[i].ValueScore > results[j].ValueScore
	})

	// Normalize value scores so highest = 100, lowest = 0
	if len(results) > 1 {
		// Find min and max scores
		maxScore := results[0].ValueScore              // Already sorted, so first is highest
		minScore := results[len(results)-1].ValueScore // Last is lowest

		// Apply normalization formula: ((score - min) / (max - min)) * 100
		if maxScore != minScore { // Avoid division by zero
			for i := range results {
				normalized := ((results[i].ValueScore - minScore) / (maxScore - minScore)) * 100
				results[i].ValueScore = normalized
			}
		} else {
			// If all scores are the same, set them all to 100
			for i := range results {
				results[i].ValueScore = 100
			}
		}
	} else if len(results) == 1 {
		// Single result gets score of 100
		results[0].ValueScore = 100
	}

	// Limit to top 500 results for better performance and visualization
	maxResults := 500
	if len(results) > maxResults {
		results = results[:maxResults]
	}

	return results
}
