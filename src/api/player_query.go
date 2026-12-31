package main

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

const (
	// maxQueryRows is the most players a query answers with, as many as the table shows.
	maxQueryRows     = 1000
	maxQueryBodySize = 1 << 20
)

// playerQuery is the body of POST /api/player-query/{id}.
type playerQuery struct {
	// Filters are those of the players page, by its names (player_filter.go).
	Filters map[string]json.RawMessage `json:"filters"`
	// Without leaves a club's own players out; an empty division means every division. The wages
	// that free agents are likely to ask for, and the players' interest, are those for this
	// club, or else for the managed one.
	Without *struct {
		Club     string `json:"club"`
		Division string `json:"division"`
	} `json:"without"`
	// UIDs asks for these players only.
	UIDs []int64    `json:"uids"`
	Sort playerSort `json:"sort"`
	// Role shows the rating in a role as each player's Overall, and StatSummary the rating worked
	// out from the card stats for players without the role.
	Role        string `json:"role"`
	StatSummary bool   `json:"statSummary"`
	Limit       int    `json:"limit"`
}

// overall is the rating the query shows as a player's Overall.
func (q *playerQuery) overall(p *Player) int {
	if q.Role != "" {
		if score, ok := roleOverallOf(p, q.Role); ok {
			return score
		}
	}
	if q.StatSummary {
		return cardStatOverall(p)
	}
	return p.Overall()
}

// playerQueryHandler serves POST /api/player-query/{datasetId}: the first players of a Dataset
// that pass the filters, in order, and how many pass.
func playerQueryHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	datasetID, ok := datasetIDOfPath(w, r, "/api/player-query/", http.MethodPost)
	if !ok {
		return
	}
	var q playerQuery
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxQueryBodySize)).Decode(&q); err != nil {
		WriteErrorResponse(w, r, "invalid_request", "The query could not be read", nil, http.StatusBadRequest)
		return
	}
	ds, err := GetDatasetContext(ctx, datasetID)
	if err != nil {
		writeDatasetError(w, r, err, "dataset_not_found", "Player data not found for the given ID.")
		return
	}
	players := ds.Players
	view := ds.managedClubView()
	if q.Without != nil {
		view = ds.viewFor(q.Without.Club, q.Without.Division)
	}
	checks, err := compilePlayerFilters(q.Filters, traitsOf(players), view)
	if err != nil {
		WriteErrorResponse(w, r, "invalid_filter", err.Error(), nil, http.StatusBadRequest)
		return
	}
	if len(q.UIDs) > 0 {
		wanted := make(map[int64]bool, len(q.UIDs))
		for _, uid := range q.UIDs {
			wanted[uid] = true
		}
		checks = append(checks, func(p *Player) bool { return wanted[p.UID] })
	}
	browsable := len(players)
	if own := q.Without; own != nil && own.Club != "" {
		isOwn := func(p *Player) bool {
			return p.Club() == own.Club && (own.Division == "" || p.Division() == own.Division)
		}
		for i := range players {
			if isOwn(&players[i]) {
				browsable--
			}
		}
		checks = append(checks, func(p *Player) bool { return !isOwn(p) })
	}

	rows := matchingPlayers(players, checks)
	total := len(rows)
	goalkeepers, highestTotal := 0, 0
	for _, i := range rows {
		p := &players[i]
		if isGoalkeeper(p) {
			goalkeepers++
		}
		highestTotal = max(highestTotal, p.TotalStats())
	}
	goalkeeperView := q.isForGoalkeepers() || goalkeepers*2 > total
	sortPlayerRows(players, rows, q.Sort, goalkeeperView, q.overall, view)
	limit := maxQueryRows
	if q.Limit > 0 {
		limit = min(limit, q.Limit)
	}
	list := playerList{players: players, rows: rows[:min(limit, total)], overlay: func(row *Player) {
		row.SetOverall(q.overall(row))
		view.show(row, ds.Currency)
		row.ClearPercentiles()
	}}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	setCORSHeaders(w, r)
	out := &jsonObjectWriter{w: w}
	out.field("total", total)
	out.field("browsable", browsable)
	out.field("goalkeeperView", goalkeeperView)
	out.field("maxTotalStats", highestTotal)
	out.field("currencySymbol", ds.Currency)
	out.field("attributeFormats", list.formats().listFormats())
	out.players(ctx, "players", list)
	if err := out.close(); err != nil {
		logWarn(ctx, "Player query ended early", "dataset_id", datasetID, "error", err)
	}
}

// isForGoalkeepers reports whether the filters ask for goalkeepers.
func (q *playerQuery) isForGoalkeepers() bool {
	positions, _ := stringsOf(q.Filters["position"])
	var role string
	_ = json.Unmarshal(q.Filters["role"], &role) // absent, or already refused
	return slices.Contains(positions, "GK") || strings.Contains(role, "Goalkeeper")
}

const similarPlayersShown = 8

// similarPlayersHandler serves GET /api/similar-players/{datasetId}?role=: the cheapest players
// with a transfer value who are at least minScore in a role. Optional: maxAge, minMinutes (of
// those whose minutes are known), and club and uid to leave out.
func similarPlayersHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	datasetID, ok := datasetIDOfPath(w, r, "/api/similar-players/", http.MethodGet)
	if !ok {
		return
	}
	query := r.URL.Query()
	number := func(name string, fallback float64) float64 {
		if v, err := strconv.ParseFloat(query.Get(name), 64); err == nil {
			return v
		}
		return fallback
	}
	role, club, uid := query.Get("role"), query.Get("club"), query.Get("uid")
	if role == "" {
		WriteErrorResponse(w, r, "missing_role", "A role is required", nil, http.StatusBadRequest)
		return
	}
	if derivedNotModified(w, r, datasetID) {
		return
	}
	ds, err := GetDatasetContext(ctx, datasetID)
	if err != nil {
		writeDatasetError(w, r, err, "dataset_not_found", "Player data not found for the given ID.")
		return
	}
	minScore, maxAge, minMinutes := number("minScore", 0), number("maxAge", 200), number("minMinutes", 0)
	players := ds.Players
	rows := matchingPlayers(players, []playerPredicate{func(p *Player) bool {
		if p.TransferValueAmount <= 0 || float64(ageOf(p)) > maxAge ||
			(club != "" && p.Club() == club) || strconv.FormatInt(p.UID, 10) == uid {
			return false
		}
		if score, ok := roleOverallOf(p, role); !ok || float64(score) < minScore {
			return false
		}
		minutes, ok := statOf(p, "Mins")
		return !ok || minutes >= minMinutes
	}})
	slices.SortStableFunc(rows, func(a, b int32) int {
		if d := players[a].TransferValueAmount - players[b].TransferValueAmount; d != 0 {
			return int(d)
		}
		ofA, _ := roleOverallOf(&players[a], role)
		ofB, _ := roleOverallOf(&players[b], role)
		return ofB - ofA
	})
	writePlayers(w, r, ds, rows[:min(len(rows), similarPlayersShown)], clubView{}, nil)
}

// writePlayers answers with rows of a Dataset as a player list, after the given fields. The zero
// clubView leaves the players as they are.
func writePlayers(w http.ResponseWriter, r *http.Request, ds *Dataset, rows []int32, view clubView, fields map[string]any) {
	list := playerList{players: ds.Players, rows: rows, overlay: func(row *Player) {
		row.ClearPercentiles()
		view.show(row, ds.Currency)
	}}
	w.Header().Set("Content-Type", "application/json")
	setCORSHeaders(w, r)
	out := &jsonObjectWriter{w: w}
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		out.field(name, fields[name])
	}
	out.field("currencySymbol", ds.Currency)
	out.field("attributeFormats", list.formats().listFormats())
	out.players(r.Context(), "players", list)
	if err := out.close(); err != nil {
		logWarn(r.Context(), "Player list ended early", "dataset_id", ds.ID, "error", err)
	}
}
