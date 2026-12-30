package main

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"time"
)

// How the Overall of the managed club's players moved over the last months, for the graph in each
// row of My Team. All players come in one answer.

const (
	overallTrendsPath  = "overall-trends"
	overallTrendMonths = 6
)

// OverallTrendsResponse is GET /api/career-history/{datasetID}/overall-trends.
type OverallTrendsResponse struct {
	End string `json:"end"` // YYYY-MM of everyone's last value
	// By player UID, oldest first, one value a month, up to overallTrendMonths. The last is the
	// player's Overall. See overallTrend for the decimals of the others.
	Players map[int64][]float64 `json:"players"`
}

// unroundedOverall rates stored attribute values (1-100) like setRoleRatings, without its
// rounding: of the attributes to 1-20, of each role's score, and of their mean. It gives 0 for a
// player without rated positions.
func unroundedOverall(stored map[string]int, shortPositions []string, set RoleSet) float64 {
	index := roleIndexOf(set)
	scaled := GetUseScaledRatings()
	bestByCategory := map[string]float64{}
	best := 0.0 // of the positions, by the mean of their roles
	for _, position := range shortPositions {
		roles := index[position]
		if roles == nil {
			continue
		}
		scale := inPossessionScale(set, position)
		total, rated := 0.0, 0
		for _, role := range roles.inPossession {
			sum, weights := 0, 0
			for code, weight := range role.weights {
				if value, ok := stored[code]; ok {
					sum += min(max(value, 5), 100) * weight
					weights += weight
				}
			}
			if weights == 0 {
				continue
			}
			// Stored values have five steps to each one shown.
			score := float64(sum) / float64(weights) / 5 * scale
			if scaled {
				score = nonLinearScale(score)
			}
			score = min(score, 99)
			total += score
			rated++
			category := roleStyleCategory(role.name)
			bestByCategory[category] = max(bestByCategory[category], score)
		}
		if rated > 0 {
			best = max(best, total/float64(rated))
		}
	}
	if set == RoleSetFM27 {
		return best
	}
	if len(bestByCategory) == 0 {
		return 0
	}
	total := 0.0
	for _, score := range bestByCategory {
		total += score
	}
	return total / float64(len(bestByCategory))
}

// overallTrend is a player's Overall in each of the snapshots, to one decimal. A few months seldom
// move the whole number, so each month is today's Overall less what unroundedOverall says changed
// since. That leaves the last value the Overall that is shown everywhere else.
func overallTrend(player *Player, attributes []string, snapshots [][]int, set RoleSet) []float64 {
	if player.Overall() == 0 || len(snapshots) == 0 {
		return nil
	}
	snapshots = snapshots[max(0, len(snapshots)-overallTrendMonths):]
	trend := make([]float64, len(snapshots))
	for i, values := range snapshots {
		stored := make(map[string]int, len(attributes))
		for j, name := range attributes {
			if code, ok := progressAttributeCodes[name]; ok {
				stored[code] = values[j]
			}
		}
		if foot, ok := weakerFoot(player); ok { // that of now: the save keeps no earlier one
			stored[weakerFootKey] = foot * 5
		}
		if trend[i] = unroundedOverall(stored, player.ShortPositions(), set); trend[i] == 0 {
			return nil
		}
	}
	now := trend[len(trend)-1]
	for i, then := range trend {
		overall := min(max(float64(player.Overall())+then-now, 0), 99)
		trend[i] = math.Round(overall*10) / 10
	}
	return trend
}

func overallTrends(players []Player, progress *attributeProgress, set RoleSet) OverallTrendsResponse {
	response := OverallTrendsResponse{Players: map[int64][]float64{}}
	if progress == nil {
		return response
	}
	response.End = progress.End
	for i := range players {
		player := &players[i]
		if trend := overallTrend(player, progress.Attributes, progress.Players[player.UID], set); trend != nil {
			response.Players[player.UID] = trend
		}
	}
	return response
}

func overallTrendsHandler(w http.ResponseWriter, r *http.Request, datasetID string) {
	ctx := r.Context()
	if err := EnsureConfigInitialized(5 * time.Second); err != nil {
		LogWarn("career-history: rating with default weights: %v", err)
	}
	if derivedNotModified(w, r, datasetID) {
		return
	}
	cacheKey := derivedCacheKey(datasetID, overallTrendsPath)
	cached, _ := getFromMemCache(cacheKey)
	trends, ok := cached.(OverallTrendsResponse)
	if !ok {
		h, err := loadCareerHistory(datasetID)
		if err != nil {
			writeCareerHistoryError(w, r, datasetID, err)
			return
		}
		set, err := roleSetOfDataset(ctx, datasetID)
		if err != nil {
			writeDatasetError(w, r, err, "dataset_not_found", "Dataset not found")
			return
		}
		trends, err = sharedAggregate(ctx, cacheKey, datasetID, func(_ context.Context, players []Player) OverallTrendsResponse {
			return overallTrends(players, h.Progress, set)
		})
		if err != nil {
			writeAggregateError(ctx, w, r, datasetID, err)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(trends)
}
