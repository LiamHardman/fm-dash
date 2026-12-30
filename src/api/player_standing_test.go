package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

// standingPlayer is a central defender with the given minutes and statistics.
func standingPlayer(uid int64, division string, minutes float64, stats map[string]float64) Player {
	p := newPlayer(PlayerFields{
		UID: uid, Name: fmt.Sprintf("P%d", uid), Division: division,
		ShortPositions: []string{"DC"}, PositionGroups: []string{"Defenders"},
	})
	p.InitStats(len(stats) + 1)
	if minutes >= 0 {
		p.SetStat("Mins", minutes)
	}
	for key, value := range stats {
		p.SetStat(key, value)
	}
	return p
}

func getStanding(t *testing.T, id string, uid int64, query string) playerStandingResponse {
	t.Helper()
	w := httptest.NewRecorder()
	playerStandingHandler(w, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/player-standing/%s/%d%s", id, uid, query), nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	var got playerStandingResponse
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestTopLeaguesFollowTheSavesReputations(t *testing.T) {
	withTempConfigStorage(t)
	const id = "top-leagues-reputation"
	var players []Player
	for i, division := range []string{"A", "B", "C", "D", "E", "F", ""} {
		players = append(players, standingPlayer(int64(i+1), division, 900, nil))
	}
	publishPlayers(id, players, "£")
	t.Cleanup(func() { DeletePlayerData(id) })
	saveCtx, err := parseSaveContext(`{"leagues":[{"name":"B","reputation":170},{"name":"Not in the dataset","reputation":199},
		{"name":"F","reputation":190},{"name":"A","reputation":180},{"name":"C","reputation":170},
		{"name":"","reputation":200},{"name":"D","reputation":0},{"name":"E","reputation":100}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if err := storeSaveContext(id, saveCtx); err != nil {
		t.Fatal(err)
	}
	want := []string{"F", "A", "B", "C", "E"}
	for range 2 { // computed, then cached
		if got := topLeaguesOf(t.Context(), id, players); !slices.Equal(got.names(), want) {
			t.Errorf("top leagues %v, want %v", got.names(), want)
		}
	}
	w := httptest.NewRecorder()
	topLeaguesHandler(w, httptest.NewRequest(http.MethodGet, "/api/top-leagues/"+id, nil))
	var got topLeaguesResponse
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || !slices.Equal(got.Leagues.names(), want) {
		t.Errorf("the endpoint answers %d %s", w.Code, w.Body)
	}
	scope := divisionScopeFor(t.Context(), id, players, "top5", "")
	if !scope.includes(&players[0]) || scope.includes(&players[3]) || scope.includes(&players[6]) {
		t.Error("the top5 scope does not follow the top leagues")
	}
}

func TestDivisionScopesAreFirstTeams(t *testing.T) {
	inTeam := func(slot int, firstTeamMinutes string) Player {
		p := standingPlayer(int64(slot), "A", 900, map[string]float64{"Tck/90": float64(slot)})
		p.setNum(numTeamSlot, slot)
		if firstTeamMinutes != "" {
			p.SetRawAttr(firstTeamMinutesColumn, firstTeamMinutes)
		}
		return p
	}
	same := divisionScope{filter: DivisionFilterSame, division: "A"}
	for _, scope := range []divisionScope{same, {filter: DivisionFilterTop5, top: topLeagues{{Name: "A"}}}} {
		for _, c := range []struct {
			name string
			p    Player
			want bool
		}{
			{"unknown team", inTeam(0, ""), true},
			{"first team", inTeam(1, ""), true},
			{"reserves", inTeam(2, ""), false},
			{"half of it for the first team", inTeam(1, "450"), true},
			{"mostly for the reserves", inTeam(1, "449"), false},
		} {
			if got := scope.includes(&c.p); got != c.want {
				t.Errorf("%s: %v, want %v", c.name, got, c.want)
			}
		}
	}
	reserve := inTeam(2, "")
	if !(divisionScope{}).includes(&reserve) {
		t.Error("everyone counts without a division")
	}
	// A reserve player is compared with the first teams, and counts there themselves.
	players := []Player{inTeam(1, ""), reserve, inTeam(3, "")}
	if got := comparisonGroupsOf(players, &players[1], same)[0].members; len(got) != 2 {
		t.Errorf("compared with %d players, want 2", len(got))
	}
}

func TestTeamsCarryFirstTeamStats(t *testing.T) {
	inClub := func(uid int64) Player {
		return newPlayer(PlayerFields{UID: uid, Name: fmt.Sprint(uid), Club: "C", Division: "A", ShortPositions: []string{"DC"}})
	}
	split := inClub(2)
	split.SetRawAttr(firstTeamRatingColumn, "-")
	split.SetRawAttr(firstTeamAppsColumn, "0")
	id := publishForTest(t, []Player{inClub(1), split})
	w := httptest.NewRecorder()
	teamsHandler(w, httptest.NewRequest(http.MethodGet, "/api/teams/"+id+"/A", nil))
	var teams []struct {
		FirstTeamStats map[string]map[string]string
	}
	if err := json.Unmarshal(w.Body.Bytes(), &teams); err != nil || len(teams) != 1 {
		t.Fatalf("%v: %s", err, w.Body)
	}
	if got := fmt.Sprint(teams[0].FirstTeamStats); got != "map[2:map[First Team Apps:0 First Team Rating:-]]" {
		t.Errorf("first-team stats: %s", got)
	}
}

func TestTopLeaguesHandlerErrors(t *testing.T) {
	for _, c := range []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/api/top-leagues/", http.StatusBadRequest},
		{http.MethodPost, "/api/top-leagues/x", http.StatusMethodNotAllowed},
		{http.MethodGet, "/api/top-leagues/no-such-dataset", http.StatusNotFound},
	} {
		w := httptest.NewRecorder()
		topLeaguesHandler(w, httptest.NewRequest(c.method, c.path, nil))
		if w.Code != c.want {
			t.Errorf("%s %s: status %d, want %d", c.method, c.path, w.Code, c.want)
		}
	}
}

func TestTopLeaguesWithoutReputationsAreTheStrongest(t *testing.T) {
	withTempConfigStorage(t)
	const id = "top-leagues-strength"
	var players []Player
	for league := range 7 {
		squad := squadFor(fmt.Sprintf("Club %d", league), fmt.Sprintf("League %d", league), 50+league*5)
		players = append(players, squad...)
	}
	got := topLeaguesOf(t.Context(), id, players).names()
	if want := []string{"League 6", "League 5", "League 4", "League 3", "League 2"}; !slices.Equal(got, want) {
		t.Errorf("top leagues %v, want %v", got, want)
	}
}

func TestTopLeaguesTellSharedNamesApartByCountry(t *testing.T) {
	top := topLeagues{{Name: "Premier League", Country: "England"}, {Name: "LaLiga"}}
	for _, c := range []struct {
		division, basedIn string
		want              bool
	}{
		{"Premier League", "England", true},
		{"Premier League", "Kazakhstan", false},
		{"LaLiga", "Andorra", true},
		{"", "England", false},
	} {
		if got := top.contain(new(newPlayer(PlayerFields{Division: c.division, BasedIn: c.basedIn}))); got != c.want {
			t.Errorf("%q in %q: %v, want %v", c.division, c.basedIn, got, c.want)
		}
	}
	if got := decodeTopLeagues(top.encode()); !slices.Equal(got, top) {
		t.Errorf("round trip %v", got)
	}
	if got := decodeTopLeagues(topLeagues(nil).encode()); len(got) != 0 {
		t.Errorf("none round trips to %v", got)
	}
}

func TestPlayerStanding(t *testing.T) {
	withTempConfigStorage(t)
	const id = "player-standing"
	players := []Player{
		standingPlayer(1, "Top", 1000, map[string]float64{"Tck/90": 4, "Poss Lost/90": 5}),
		standingPlayer(2, "Top", 1000, map[string]float64{"Tck/90": 1, "Poss Lost/90": 20}),
		standingPlayer(3, "Top", 1000, map[string]float64{"Tck/90": 2, "Poss Lost/90": 15}),
		standingPlayer(4, "Top", 1000, map[string]float64{"Tck/90": 3, "Poss Lost/90": 10}),
		standingPlayer(5, "Top", 0, map[string]float64{"Tck/90": 0, "Poss Lost/90": 0}),
		standingPlayer(6, "Top", 100, map[string]float64{"Tck/90": 40, "Poss Lost/90": 0}),
		standingPlayer(7, "Lower", 1000, map[string]float64{"Tck/90": 9, "Poss Lost/90": 1}),
	}
	for i := range players {
		players[i].SetAttr("Tck", 10+i)
	}
	publishPlayers(id, players, "£")
	t.Cleanup(func() { DeletePlayerData(id) })
	if err := storeSaveContext(id, &SaveContext{Leagues: []SaveLeague{{Name: "Top", Reputation: 190}}}); err != nil {
		t.Fatal(err)
	}

	best := getStanding(t, id, 1, "")
	if best.Divisions != "top5" || !slices.Equal(best.TopLeagues, []string{"Top"}) || best.MinMinutes != 400 {
		t.Errorf("scope %q %v, %d minutes", best.Divisions, best.TopLeagues, best.MinMinutes)
	}
	for _, group := range []string{"Global", "Defenders", "Centre-backs"} {
		stats := best.Performance[group]
		// Best of the four who played enough, counting half of themself. Losing the ball least is
		// best, also beside players who never had it.
		if stats["Tck/90"] != 88 || stats["Poss Lost/90"] < 87 {
			t.Errorf("%s: tackles %v, possession lost %v", group, stats["Tck/90"], stats["Poss Lost/90"])
		}
		if stats["Gls/90"] != -1 {
			t.Errorf("%s: a statistic without a value has percentile %v", group, stats["Gls/90"])
		}
	}
	// 1 to 4 among those who played enough; the 0 and the 40 of the others don't count.
	if got := best.Ranges["Centre-backs"]["Tck/90"]; got != (statRange{Min: 1, Low: 2, High: 3, Max: 4}) {
		t.Errorf("range of tackles %+v", got)
	}
	if _, ok := best.Ranges["Global"]["Gls/90"]; ok {
		t.Error("a statistic without a value has a range")
	}
	if !slices.Equal(best.Leagues, []string{"Lower", "Top"}) {
		t.Errorf("leagues %v", best.Leagues)
	}
	// Attributes don't depend on minutes: values 10 to 15.
	if got := best.Attributes["Centre-backs"]["Tck"]; got != (attributeStanding{Low: 11, High: 14, Percentile: 8}) {
		t.Errorf("tackling %+v", got)
	}

	all := getStanding(t, id, 1, "?divisions=all")
	if all.Divisions != "all" || all.Performance["Global"]["Tck/90"] != 70 {
		t.Errorf("all: %q %v", all.Divisions, all.Performance["Global"]["Tck/90"])
	}
	if lower := getStanding(t, id, 1, "?divisions=Lower"); lower.Divisions != "Lower" || lower.Performance["Global"]["Tck/90"] != 25 {
		t.Errorf("a named division: %q %v", lower.Divisions, lower.Performance["Global"]["Tck/90"])
	}
	for _, uid := range []int64{5, 6} {
		if got := getStanding(t, id, uid, "").Performance["Global"]["Tck/90"]; got != -1 {
			t.Errorf("player %d has too few minutes but percentile %v", uid, got)
		}
		if got := getStanding(t, id, uid, "").Ranges["Global"]["Tck/90"]; got.Low != 2 {
			t.Errorf("player %d, with too few minutes, is to be compared with the range %+v", uid, got)
		}
	}

	for path, want := range map[string]int{"/api/player-standing/" + id + "/99": 404, "/api/player-standing/" + id: 400, "/api/player-standing/" + id + "/x": 400} {
		w := httptest.NewRecorder()
		playerStandingHandler(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != want {
			t.Errorf("%s: %d, want %d", path, w.Code, want)
		}
	}
}

func TestStandingEarlyInASeasonAndWithoutMinutes(t *testing.T) {
	early := []Player{
		standingPlayer(1, "D", 90, nil), standingPlayer(2, "D", 180, nil),
		standingPlayer(3, "D", 200, nil), standingPlayer(4, "D", 0, nil),
	}
	if got := minutesToCompare(early, divisionScope{}); got != 180 {
		t.Errorf("early in the season %v minutes are needed, want the median 180", got)
	}
	none := []Player{
		standingPlayer(1, "D", -1, map[string]float64{"Tck/90": 1}),
		standingPlayer(2, "D", -1, map[string]float64{"Tck/90": 2}),
	}
	if got := standingAmong(none, &none[1], divisionScope{})["Global"]["Tck/90"]; got != 75 {
		t.Errorf("an import without minutes gives percentile %v, want 75", got)
	}
}

// Percentiles of the whole Dataset once counted players who had not played, and praised conceding.
func TestDatasetPercentilesLeaveOutThoseWhoDidNotPlay(t *testing.T) {
	players := []Player{
		standingPlayer(1, "D", 900, map[string]float64{"Con/90": 0.5, "Tck/90": 1}),
		standingPlayer(2, "D", 900, map[string]float64{"Con/90": 2, "Tck/90": 2}),
		standingPlayer(3, "D", 0, map[string]float64{"Con/90": 0, "Tck/90": 0}),
	}
	stored := append([]Player(nil), players...)
	CalculatePlayerPerformancePercentiles(stored)
	overlaid := append([]Player(nil), players...)
	applyPercentileOverlay(overlaid, BuildPercentileDistributions(players, divisionScope{}))
	for name, rows := range map[string][]Player{"stored": stored, "overlaid": overlaid} {
		for _, group := range []string{"Global", "Defenders", "Centre-backs"} {
			value := func(i int, key string) float64 {
				v, ok := rows[i].Percentile(group, key)
				if !ok {
					return -1
				}
				return v
			}
			if value(0, "Con/90") <= value(1, "Con/90") {
				t.Errorf("%s %s: conceding less gives %v, conceding more %v", name, group, value(0, "Con/90"), value(1, "Con/90"))
			}
			if value(2, "Con/90") >= 0 || value(2, "Tck/90") >= 0 {
				t.Errorf("%s %s: a player with no minutes has percentiles", name, group)
			}
			if value(0, "Tck/90") != 25 {
				t.Errorf("%s %s: worst of two is at %v, want 25", name, group, value(0, "Tck/90"))
			}
		}
	}
}

func TestImportingASaveAgainAddsItsReputations(t *testing.T) {
	withTempConfigStorage(t)
	csv := saveImportCSV("901;Again A;FC;First League;England;M (C);24", "902;Again B;FC;First League;England;D (C);27")
	upload := func(saveContext string) string {
		w := postSaveImportUpload(t, "again.csv", csv, map[string]string{"echo": "none", "saveContext": saveContext})
		if w.Code != http.StatusOK {
			t.Fatalf("upload: %d %s", w.Code, w.Body)
		}
		var id string
		if err := json.Unmarshal(decodeUploadBody(t, w)["datasetId"], &id); err != nil {
			t.Fatal(err)
		}
		waitForPendingPercentileCalc(id)
		return id
	}
	originalStorage := storage
	backend := newWaitableStorage()
	storage = backend
	t.Cleanup(func() { storage = originalStorage })

	first := upload(`{"saveName":"S"}`)
	t.Cleanup(func() { removeDuplicateMapping(first) })
	<-backend.stored
	waitFor(t, func() bool { return hasDuplicateMapping(first) })
	again := upload(`{"saveName":"S","leagues":[{"name":"First League","reputation":120}]}`)
	if again != first {
		t.Fatalf("importing again gave %s, not the existing dataset %s", again, first)
	}
	if got := getSaveContext(first); got == nil || len(got.Leagues) != 1 {
		t.Errorf("the save context after importing again: %+v", got)
	}
}

func waitFor(t *testing.T, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !done(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
	}
}

func hasDuplicateMapping(datasetID string) bool {
	hashMapMutex.RLock()
	defer hashMapMutex.RUnlock()
	for _, id := range fileHashToDatasetMap {
		if id == datasetID {
			return true
		}
	}
	return false
}
