package main

import (
	"cmp"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// The Save Analysis page: how the CA of a save compares with our Overall.

const (
	outliersShown       = 15
	analysisRowsDefault = 20
	analysisRowsMax     = 200
)

// analysisGroups are the kinds of position the scatter chart colours, by GetPlayerPositionGroupsGo.
var analysisGroups = []string{"Goalkeepers", "Defenders", "Wing-Backs", "Midfielders", "Attackers"}

type analysisRow struct {
	UID             int64    `json:"uid"`
	Name            string   `json:"name"`
	Club            string   `json:"club"`
	ShortPositions  []string `json:"shortPositions"`
	BestRoleOverall string   `json:"bestRoleOverall"`
	CA              int      `json:"ca"`
	Overall         int      `json:"overall"`
	CAScaled        int      `json:"caScaled"`
	RatingDiff      int      `json:"ratingDiff"`
}

type analysisRole struct {
	Role  string `json:"role"`
	Count int    `json:"count"`
}

// analysisPoints is the scatter chart, with one point for everyone of a group in the same place:
// the first of them, and how many they are.
type analysisPoints struct {
	Groups  []int    `json:"groups"` // indices into analysisGroups
	CA      []int    `json:"ca"`
	Overall []int    `json:"overall"`
	Counts  []int    `json:"counts"`
	UIDs    []int64  `json:"uids"`
	Names   []string `json:"names"`
	Clubs   []string `json:"clubs"`
	Roles   []string `json:"roles"`
}

// caAsOverall rescales CA, up to 200, to an Overall, up to 99.
func caAsOverall(ca int) int { return roundHalfUp(float64(ca) / 200 * 99) }

func analysisRowOf(p *Player) analysisRow {
	scaled := caAsOverall(p.CA())
	return analysisRow{
		UID: p.UID, Name: p.Name, Club: p.Club(), ShortPositions: p.ShortPositions(),
		BestRoleOverall: p.BestRoleOverall(), CA: p.CA(), Overall: p.Overall(),
		CAScaled: scaled, RatingDiff: p.Overall() - scaled,
	}
}

// analysisOrders compares players by the columns of the page's table.
var analysisOrders = map[string]func(a, b *Player) int{
	"name": func(a, b *Player) int { return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) },
	"club": func(a, b *Player) int { return cmp.Compare(strings.ToLower(a.Club()), strings.ToLower(b.Club())) },
	"positions": func(a, b *Player) int {
		return slices.Compare(a.ShortPositions(), b.ShortPositions())
	},
	"bestRoleOverall": func(a, b *Player) int { return cmp.Compare(a.BestRoleOverall(), b.BestRoleOverall()) },
	"ca":              func(a, b *Player) int { return a.CA() - b.CA() },
	"caScaled":        func(a, b *Player) int { return a.CA() - b.CA() },
	"overall":         func(a, b *Player) int { return a.Overall() - b.Overall() },
	"ratingDiff": func(a, b *Player) int {
		return a.Overall() - caAsOverall(a.CA()) - (b.Overall() - caAsOverall(b.CA()))
	},
}

func sortAnalysis(players []Player, rows []int32, column string, descending bool) []int32 {
	order := analysisOrders[column]
	sorted := slices.Clone(rows)
	slices.SortStableFunc(sorted, func(a, b int32) int {
		if descending {
			a, b = b, a
		}
		return order(&players[a], &players[b])
	})
	return sorted
}

func analysisPage(players []Player, rows []int32) []analysisRow {
	page := make([]analysisRow, len(rows))
	for i, row := range rows {
		page[i] = analysisRowOf(&players[row])
	}
	return page
}

// saveAnalysisHandler serves GET /api/save-analysis/{datasetId}?part=charts|table for the players
// of a position and range of Overall (position, minOverall and maxOverall, all optional). The
// table also takes sort, direction, page (from 1) and rows.
func saveAnalysisHandler(w http.ResponseWriter, r *http.Request) {
	datasetID, ok := datasetIDOfPath(w, r, "/api/save-analysis/", http.MethodGet)
	if !ok {
		return
	}
	query := r.URL.Query()
	number := func(name string, fallback int) int {
		if v, err := strconv.Atoi(query.Get(name)); err == nil {
			return v
		}
		return fallback
	}
	sort := cmp.Or(query.Get("sort"), "overall")
	if analysisOrders[sort] == nil {
		WriteErrorResponse(w, r, "invalid_sort", "Unknown column to sort by", nil, http.StatusBadRequest)
		return
	}
	if derivedNotModified(w, r, datasetID) {
		return
	}
	ds, err := GetDatasetContext(r.Context(), datasetID)
	if err != nil {
		writeDatasetError(w, r, err, "dataset_not_found", "Player data not found for the given ID.")
		return
	}
	players, position := ds.Players, query.Get("position")
	lowest, highest := number("minOverall", 0), number("maxOverall", 1000)
	rows := matchingPlayers(players, []playerPredicate{func(p *Player) bool {
		return p.Overall() >= lowest && p.Overall() <= highest && (position == "" || slices.Contains(p.ShortPositions(), position))
	}})

	answer := map[string]any{"total": len(rows)}
	if query.Get("part") == "table" {
		size := min(max(1, number("rows", analysisRowsDefault)), analysisRowsMax)
		from := min(len(rows), (max(1, min(number("page", 1), len(rows)))-1)*size)
		sorted := sortAnalysis(players, rows, sort, query.Get("direction") != "asc")
		answer["rows"] = analysisPage(players, sorted[from:min(len(rows), from+size)])
	} else {
		best := func(descending bool) []analysisRow {
			return analysisPage(players, sortAnalysis(players, rows, "ratingDiff", descending)[:min(len(rows), outliersShown)])
		}
		answer["overrated"], answer["underrated"] = best(true), best(false)
		answer["roles"] = bestRoleCounts(players, rows)
		answer["points"] = analysisChart(players, rows)
		answer["positions"] = positionsPlayed(players)
	}
	body, err := json.Marshal(answer)
	if err != nil {
		WriteErrorResponse(w, r, "response_encoding_failed", "Error encoding response", nil, http.StatusInternalServerError)
		return
	}
	writeJSONBody(w, r, body)
}

// bestRoleCounts tells how many players are best in each role, the most common first.
func bestRoleCounts(players []Player, rows []int32) []analysisRole {
	counts := map[string]int{}
	for _, i := range rows {
		counts[players[i].BestRoleOverall()]++
	}
	roles := make([]analysisRole, 0, len(counts))
	for role, count := range counts {
		roles = append(roles, analysisRole{role, count})
	}
	slices.SortFunc(roles, func(a, b analysisRole) int {
		return cmp.Or(b.Count-a.Count, cmp.Compare(a.Role, b.Role))
	})
	return roles
}

func positionsPlayed(players []Player) []string {
	played := map[string]bool{}
	for i := range players {
		for _, position := range players[i].ShortPositions() {
			played[position] = true
		}
	}
	return sortedNames(played)
}

func analysisChart(players []Player, rows []int32) analysisPoints {
	chart := analysisPoints{
		Groups: []int{}, CA: []int{}, Overall: []int{}, Counts: []int{},
		UIDs: []int64{}, Names: []string{}, Clubs: []string{}, Roles: []string{},
	}
	type place struct{ group, ca, overall int }
	at := map[place]int{}
	for _, i := range rows {
		p := &players[i]
		if p.CA() == 0 || p.Overall() == 0 {
			continue
		}
		group := slices.IndexFunc(analysisGroups, func(name string) bool { return slices.Contains(p.PositionGroups(), name) })
		if group < 0 {
			group = slices.Index(analysisGroups, "Midfielders")
		}
		where := place{group, p.CA(), p.Overall()}
		if known, ok := at[where]; ok {
			chart.Counts[known]++
			continue
		}
		at[where] = len(chart.CA)
		chart.Groups, chart.CA = append(chart.Groups, group), append(chart.CA, p.CA())
		chart.Overall, chart.Counts = append(chart.Overall, p.Overall()), append(chart.Counts, 1)
		chart.UIDs, chart.Names = append(chart.UIDs, p.UID), append(chart.Names, p.Name)
		chart.Clubs, chart.Roles = append(chart.Clubs, p.Club()), append(chart.Roles, p.BestRoleOverall())
	}
	return chart
}
