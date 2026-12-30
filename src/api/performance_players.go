package main

import (
	"math"
	"net/http"
	"slices"
	"strconv"
)

// Enough players for percentiles to mean something, without the ones who barely played.
const (
	performanceBestRated = 1000
	performanceMostUsed  = 400
	// The least that the ends of the page's sliders are.
	performanceMinutesEnd = 2000
	performanceOverallEnd = 100
)

func divisionOrNone(p *Player) string {
	if p.Division() == "" {
		return "N/A"
	}
	return p.Division()
}

func minutesOf(p *Player) float64 {
	minutes, _ := statOf(p, "Mins")
	return minutes
}

// performancePlayersHandler serves GET /api/performance-players/{datasetId}: the players of the
// Performance page with their match stats. division and position (a short one) may repeat; none
// means any. minOverall and minMinutes, when absent, are those of the best rated players in
// these divisions and positions, and of those among them who played most.
func performancePlayersHandler(w http.ResponseWriter, r *http.Request) {
	datasetID, ok := datasetIDOfPath(w, r, "/api/performance-players/", http.MethodGet)
	if !ok || derivedNotModified(w, r, datasetID) {
		return
	}
	ds, err := GetDatasetContext(r.Context(), datasetID)
	if err != nil {
		writeDatasetError(w, r, err, "dataset_not_found", "Player data not found for the given ID.")
		return
	}
	players, query := ds.Players, r.URL.Query()
	divisions, positions := setOf(query["division"]), setOf(query["position"])
	rows := matchingPlayers(players, []playerPredicate{func(p *Player) bool {
		return (len(divisions) == 0 || divisions[divisionOrNone(p)]) &&
			(len(positions) == 0 || slices.ContainsFunc(p.ShortPositions(), func(s string) bool { return positions[s] }))
	}})

	best := func(n int, value func(*Player) float64) float64 {
		if len(rows) == 0 {
			return 0
		}
		values := make([]float64, len(rows))
		for k, i := range rows {
			values[k] = value(&players[i])
		}
		slices.Sort(values)
		return values[len(values)-min(n, len(values))]
	}
	atLeast := func(limit float64, value func(*Player) float64) {
		rows = slices.DeleteFunc(rows, func(i int32) bool { return value(&players[i]) < limit })
	}
	overallOf := func(p *Player) float64 { return float64(p.Overall()) }

	minOverall, err := strconv.ParseFloat(query.Get("minOverall"), 64)
	if err != nil {
		minOverall = best(performanceBestRated, overallOf)
	}
	atLeast(minOverall, overallOf)
	minMinutes, err := strconv.ParseFloat(query.Get("minMinutes"), 64)
	if err != nil {
		minMinutes = math.Floor(best(performanceMostUsed, minutesOf)/50+0.5) * 50
	}
	atLeast(minMinutes, minutesOf)

	names := map[string]bool{}
	maxMinutes, maxOverall := float64(performanceMinutesEnd), performanceOverallEnd
	for i := range players {
		names[divisionOrNone(&players[i])] = true
		maxMinutes = max(maxMinutes, minutesOf(&players[i]))
		maxOverall = max(maxOverall, players[i].Overall())
	}
	list := playerList{players: players, rows: rows, overlay: func(row *Player) {
		// The player's details have these.
		row.ClearPercentiles()
		row.SetRoleOveralls(nil)
		row.ClearHidden()
	}}
	w.Header().Set("Content-Type", "application/json")
	setCORSHeaders(w, r)
	out := &jsonObjectWriter{w: w}
	out.field("playerCount", len(players))
	out.field("divisions", sortedNames(names))
	out.field("minOverall", minOverall)
	out.field("minMinutes", minMinutes)
	out.field("maxOverall", maxOverall)
	out.field("maxMinutes", maxMinutes)
	out.field("currencySymbol", ds.Currency)
	out.field("attributeFormats", list.formats().listFormats())
	out.players(r.Context(), "players", list)
	if err := out.close(); err != nil {
		logWarn(r.Context(), "Performance players ended early", "dataset_id", datasetID, "error", err)
	}
}
