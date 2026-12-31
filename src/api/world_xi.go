package main

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// worldXiPerPosition is how many of the best a position offers. The other ten slots of a lineup
// take at most ten of them, so the best eleven are always among these.
const worldXiPerPosition = 11

type leagueAverages struct {
	Overall float64 `json:"overall"`
	Rating  float64 `json:"rating"`
}

// worldXiHandler serves GET /api/world-xi/{datasetId}?by=overall|performance: everyone who can be
// in the best eleven of a Dataset, whatever the formation, and the averages of their leagues.
// The browser picks the eleven (pickWorldXi in src/utils/worldXi.js), so the choice must be
// wide enough for its rules. By performance: the first-team regulars of the top five leagues, by
// average match rating.
func worldXiHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	datasetID, ok := datasetIDOfPath(w, r, "/api/world-xi/", http.MethodGet)
	if !ok || derivedNotModified(w, r, datasetID) {
		return
	}
	ds, err := GetDatasetContext(ctx, datasetID)
	if err != nil {
		writeDatasetError(w, r, err, "dataset_not_found", "Player data not found for the given ID.")
		return
	}
	players := ds.Players
	var pool []int32
	rate := func(p *Player, position string) float64 { return float64(positionRating(p, position)) }
	leagues := topLeagues{}
	if r.URL.Query().Get("by") == "performance" {
		leagues = append(leagues, topLeaguesOf(ctx, datasetID, players)...)
		pool = regularsOf(players, leagues)
		rate = func(p *Player, position string) float64 {
			rating, _ := firstTeamRating(p)
			return rating + float64(positionRating(p, position))/100000
		}
	} else {
		pool = matchingPlayers(players, nil)
	}
	rows := bestPerPosition(players, pool, rate)
	writePlayers(w, r, ds, rows, playerWages{}, map[string]any{
		"leagues":        leagues,
		"leagueAverages": averagesByLeague(players, rows),
	})
}

func bestPerPosition(players []Player, pool []int32, rate func(*Player, string) float64) []int32 {
	type rated struct {
		row    int32
		rating float64
	}
	chosen := map[int32]bool{}
	for _, position := range positionOrder {
		var able []rated
		for _, i := range pool {
			if p := &players[i]; slices.Contains(p.ShortPositions(), position) {
				able = append(able, rated{i, rate(p, position)})
			}
		}
		slices.SortStableFunc(able, func(a, b rated) int {
			switch {
			case a.rating > b.rating:
				return -1
			case a.rating < b.rating:
				return 1
			}
			return 0
		})
		for _, a := range able[:min(len(able), worldXiPerPosition)] {
			chosen[a.row] = true
		}
	}
	rows := make([]int32, 0, len(chosen))
	for i := range chosen {
		rows = append(rows, i)
	}
	slices.Sort(rows) // ties go by the Dataset's order
	return rows
}

// positionRating is the player's best role rating in a position they play, as the lineups of the
// app have it (getPlayerOverallForRole in src/composables/useBestXI.js).
func positionRating(p *Player, position string) int {
	if p.RoleOverallCount() == 0 {
		return p.Overall()
	}
	best := 0
	for _, r := range p.RoleOveralls() {
		if base, _, _ := strings.Cut(r.RoleName, " - "); base == position {
			best = max(best, r.Score)
		}
	}
	if best == 0 {
		return max(10, p.Overall())
	}
	return best
}

func averageRating(p *Player) (float64, bool) {
	rating, ok := statOf(p, "Av Rat")
	return rating, ok && rating != 0
}

// regularsOf returns the first-team players of the leagues who have an average rating and at least a
// quarter of the minutes of whoever played most, both in first-team matches.
func regularsOf(players []Player, leagues topLeagues) []int32 {
	rows := matchingPlayers(players, []playerPredicate{leagues.contain, inFirstTeam})
	most := 0.0
	for _, i := range rows {
		most = max(most, firstTeamMinutes(&players[i]))
	}
	return slices.DeleteFunc(rows, func(i int32) bool {
		_, rated := firstTeamRating(&players[i])
		return !rated || firstTeamMinutes(&players[i]) < most/4
	})
}

func leagueKey(p *Player) string { return p.Division() + "|" + p.BasedIn() }

// averagesByLeague gives the average overall and match rating of the first teams of the leagues of
// rows, by "division|country".
func averagesByLeague(players []Player, rows []int32) map[string]leagueAverages {
	type sums struct{ overall, overalls, rating, ratings float64 }
	leagues := map[string]*sums{}
	for _, i := range rows {
		leagues[leagueKey(&players[i])] = &sums{}
	}
	for i := range players {
		p := &players[i]
		s := leagues[leagueKey(p)]
		if s == nil || !playsInFirstTeam(p) {
			continue
		}
		if p.Overall() > 0 {
			s.overall += float64(p.Overall())
			s.overalls++
		}
		if rating, ok := seasonRating(p); ok {
			s.rating += rating
			s.ratings++
		}
	}
	averages := make(map[string]leagueAverages, len(leagues))
	for key, s := range leagues {
		a := leagueAverages{Overall: 65, Rating: 6.8}
		if s.overalls > 0 {
			a.Overall = s.overall / s.overalls
		}
		if s.ratings > 0 {
			a.Rating = s.rating / s.ratings
		}
		averages[key] = a
	}
	return averages
}

// seasonRating is the average rating as the team of the season reads it: whole texts only.
func seasonRating(p *Player) (float64, bool) {
	for _, key := range []string{"Av Rat", "Rating", "Average Rating"} {
		if v, ok := p.Stat(key); ok {
			return v, true
		}
		text, _ := p.RawAttr(key)
		text = strings.TrimSpace(strings.NewReplacer("%", "", ",", "").Replace(text))
		if v, err := strconv.ParseFloat(text, 64); err == nil {
			return v, true
		}
	}
	return 0, false
}
