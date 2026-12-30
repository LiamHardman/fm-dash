package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestComputeStars(t *testing.T) {
	for _, tt := range []struct {
		ca, benchmark int
		want          float64
	}{
		{189, 189, 10},
		{195, 189, 10},
		{175, 189, 8.5},
		{160, 189, 7},
		{142, 189, 5}, // five silver stars
		{120, 189, 2.5},
		{91, 189, 0.5},
		{0, 189, 0}, // no CA, so not rated
		{0, 0, 0},
		{60, 80, 5}, // the same scale in a weaker league
		{91, 0, 10},
	} {
		if got := computeStars(tt.ca, tt.benchmark); got != tt.want {
			t.Errorf("computeStars(%d, %d) = %v, want %v", tt.ca, tt.benchmark, got, tt.want)
		}
	}
}

func TestComputeDivisionStars(t *testing.T) {
	// One outstanding player; the median club's best is 155.
	bests := []int{189, 165, 160, 155, 150, 145, 140}
	for _, tt := range []struct {
		ca    int
		bests []int
		want  float64
	}{
		{189, bests, 10},
		{172, bests, 8.5},
		{155, bests, 7}, // two gold stars
		{140, bests, 5.5},
		{120, bests, 3},
		{91, bests, 0.5},
		{0, bests, 0},
		{155, []int{160, 150}, 7}, // between the middle two
		{150, []int{150, 150}, 10},
		{135, []int{180}, 5}, // one club: the squad scale
		{91, nil, 10},
	} {
		if got := computeDivisionStars(tt.ca, tt.bests); got != tt.want {
			t.Errorf("computeDivisionStars(%d, %v) = %v, want %v", tt.ca, tt.bests, got, tt.want)
		}
	}
}

func TestDivisionClubBests(t *testing.T) {
	mc := []string{"MC"}
	players := []Player{
		newPlayer(PlayerFields{UID: 1, Club: "A", Division: "Top", CA: 150, ShortPositions: mc}),
		newPlayer(PlayerFields{UID: 2, Club: "A", Division: "Top", CA: 120, ShortPositions: mc}),
		newPlayer(PlayerFields{UID: 3, Club: "B", Division: "Top", CA: 130, ShortPositions: mc}),
		newPlayer(PlayerFields{UID: 4, Club: "B", Division: "Top", CA: 170, ShortPositions: []string{"ST"}}),
		// A CSV loan row: the club plays in another division.
		newPlayer(PlayerFields{UID: 5, Club: "C", Division: "Top", CA: 60, ShortPositions: mc}),
		newPlayer(PlayerFields{UID: 6, Club: "C", Division: "Low", CA: 90, ShortPositions: mc}),
		newPlayer(PlayerFields{UID: 7, Club: "C", Division: "Low", CA: 80, ShortPositions: mc}),
	}
	check := func(subject int, position string, want ...int) {
		t.Helper()
		got := slices.Sorted(slices.Values(divisionClubBests(players, &players[subject], position)))
		if !slices.Equal(got, want) {
			t.Errorf("club bests at %s = %v, want %v", position, got, want)
		}
	}
	check(1, "mc", 130, 150)
	check(3, "ST", 150, 170) // the only striker: the best of each club in any position
}

func starsTestPlayers() []Player {
	return []Player{
		newPlayer(PlayerFields{UID: 1, Club: "Mine", Division: "Top", CA: 180, SaveCA: 180, Position: "M (C)", ShortPositions: []string{"MC"}}),
		newPlayer(PlayerFields{UID: 2, Club: "Mine", Division: "Top", CA: 90, SaveCA: 90, Position: "GK", ShortPositions: []string{"GK"}}),
		newPlayer(PlayerFields{UID: 3, Club: "Other", Division: "Top", CA: 120, SaveCA: 120, Position: "GK", ShortPositions: []string{"GK"}}),
		newPlayer(PlayerFields{UID: 4, Club: "Far", Division: "Low", CA: 200, SaveCA: 200, Position: "GK", ShortPositions: []string{"GK"}}),
	}
}

func TestScoutReportStarsOfALonePlayer(t *testing.T) {
	players := starsTestPlayers()
	// The squad's only keeper is compared with the whole squad, but the division has another one.
	squad, division := scoutReportStars(players, &players[1], "gk", "Mine")
	if squad != 0.5 || division != 4.5 {
		t.Errorf("stars = %v/%v, want 0.5/4.5", squad, division)
	}
}

func TestSavedReportsAreRatedAgain(t *testing.T) {
	withTempConfigStorage(t)
	const id = "saved-report-stars"
	SetPlayerData(id, starsTestPlayers(), "$")
	t.Cleanup(func() { DeletePlayerData(id) })

	store := func(key, value string) {
		t.Helper()
		if err := configStorage.StoreConfig(key, []byte(value)); err != nil {
			t.Fatal(err)
		}
	}
	store(scoutReportIndexStorageKey(id), `[{"playerUid":2,"position":"GK","squadStars":2.5,"divisionStars":4}]`)
	store(scoutReportStorageKey(id, 1, "GK"), `{"playerUid":1,"position":"GK","report":{"comparablePlayers":[{"uid":2,"squadStars":2.5,"divisionStars":4}]}}`)

	check := func(wantSquad, wantDivision float64) {
		t.Helper()
		w := httptest.NewRecorder()
		scoutReportsBookHandler(w, httptest.NewRequest(http.MethodGet, "/api/scout-reports/"+id, nil))
		var entries []ScoutingBookEntry
		if err := json.Unmarshal(w.Body.Bytes(), &entries); err != nil || len(entries) != 1 {
			t.Fatalf("got %v %s", err, w.Body.String())
		}
		if e := entries[0]; e.SquadStars != wantSquad || e.DivisionStars != wantDivision {
			t.Errorf("book stars = %v/%v, want %v/%v", e.SquadStars, e.DivisionStars, wantSquad, wantDivision)
		}

		w = httptest.NewRecorder()
		scoutReportHandler(w, httptest.NewRequest(http.MethodGet, "/api/scout-report/"+id+"?playerUid=1&position=GK", nil))
		var report ScoutReportResponse
		if err := json.Unmarshal(w.Body.Bytes(), &report); err != nil || len(report.ComparablePlayers) != 1 {
			t.Fatalf("got %v %s", err, w.Body.String())
		}
		if c := report.ComparablePlayers[0]; c.SquadStars != wantSquad || c.DivisionStars != wantDivision {
			t.Errorf("report stars = %v/%v, want %v/%v", c.SquadStars, c.DivisionStars, wantSquad, wantDivision)
		}
	}

	check(0, 0) // no managed team
	store(managedTeamStorageKey(id), `{"club":"Mine","division":"Top"}`)
	check(0.5, 4.5)
}
