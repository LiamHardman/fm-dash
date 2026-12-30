package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// squadFor is an 11-player club that fills a 4-4-2 exactly, each player rated overall.
func squadFor(club, division string, overall int) []Player {
	positions := []string{"GK", "DR", "DC", "DC", "DL", "MR", "MC", "MC", "ML", "ST", "ST"}
	players := make([]Player, len(positions))
	for i, position := range positions {
		players[i] = newPlayer(PlayerFields{
			UID: int64(len(club)*1000 + i + 1), Name: fmt.Sprintf("%s %d", club, i), Club: club, Division: division,
			Nationality: "Norway", Position: position, ShortPositions: []string{position}, Overall: overall,
		})
	}
	return players
}

func TestCalculateTeamRatings(t *testing.T) {
	squad := squadFor("Club", "League", 60)
	if got := calculateTeamRatings(squad[:10]); got != (TeamRatings{}) {
		t.Errorf("ten players: got %+v, want no rating", got)
	}
	if got, want := calculateTeamRatings(squad), (TeamRatings{60, 60, 60, 60}); got != want {
		t.Errorf("flat squad: got %+v, want %+v", got, want)
	}

	// A role overall at the position beats the general Overall; roles elsewhere don't count.
	for i := range squad {
		if squad[i].ShortPositions()[0] == "ST" {
			squad[i].SetRoleOveralls([]RoleOverallScore{{RoleName: "ST - Poacher", Score: 80}, {RoleName: "AMC - Playmaker", Score: 99}})
		}
	}
	if got := calculateTeamRatings(squad); got.AttRating != 80 || got.DefRating != 60 {
		t.Errorf("rated strikers: got %+v, want attack 80 and defence 60", got)
	}
}

func TestRankedPlayersKeepsBestAndEarlierOnTies(t *testing.T) {
	var ranked rankedPlayers
	for i, score := range []int{50, 70, 70, 90, 10} {
		ranked.insert(&Player{UID: int64(i)}, score, 3)
	}
	var uids []int64
	for _, p := range ranked.players {
		uids = append(uids, p.UID)
	}
	if fmt.Sprint(uids) != "[3 1 2]" {
		t.Errorf("ranked UIDs: got %v, want [3 1 2]", uids)
	}
}

// Save imports cover the whole database, whose club and competition names can contain "/".
func TestTeamAndLeaguePagesAcceptSlashInNames(t *testing.T) {
	InitInMemoryCache()
	const id, club, division = "slash-names", "Bodø/Glimt", "Italian Serie C1/A"
	SetPlayerData(id, squadFor(club, division, 60), "£")

	for _, tc := range []struct {
		path    string
		handler http.HandlerFunc
	}{
		{"/api/teams/" + id + "/" + url.PathEscape(division), teamsHandler},
		{"/api/team-data/" + id + "/team/" + url.PathEscape(club), teamDataHandler},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		req.Header.Set("Accept", "application/json")
		rec := httptest.NewRecorder()
		tc.handler(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), club) {
			t.Errorf("%s: status %d, body %.200s", tc.path, rec.Code, rec.Body.String())
		}
	}
}

// My Team asks for one club's squad: the ratings must be the Teams page's, and a save's
// same-named club in another country must not be mixed in.
func TestTeamDataRatingsAndDivision(t *testing.T) {
	InitInMemoryCache()
	const id = "team-data-squad"
	english := squadFor("Everton", "Premier League", 70)
	chilean := squadFor("Everton", "", 50)
	for i := range english {
		english[i].SetSaveCA(120)
		chilean[i].SetSaveCA(80)
		chilean[i].UID += 10_000
		chilean[i].Name = "Chilean " + chilean[i].Name
	}
	SetPlayerData(id, append(english, chilean...), "£")

	// Not from a save: a loan row's other division must not drop the player.
	const csvID = "team-data-csv"
	csvSquad := squadFor("Everton", "Premier League", 70)
	csvSquad[0].SetDivision("Championship")
	SetPlayerData(csvID, csvSquad, "£")

	type teamData struct {
		Division    string         `json:"division"`
		PlayerCount int            `json:"player_count"`
		Ratings     map[string]int `json:"ratings"`
	}
	get := func(id, query string) teamData {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/team-data/"+id+"/team/Everton"+query, nil)
		req.Header.Set("Accept", "application/json")
		rec := httptest.NewRecorder()
		teamDataHandler(rec, req)
		var envelope struct {
			Data string `json:"data"`
		}
		var got teamData
		if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
			t.Fatalf("status %d, body %.200s: %v", rec.Code, rec.Body.String(), err)
		}
		if err := json.Unmarshal([]byte(envelope.Data), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}

	const scoped = "?division=Premier%20League"
	if got := get(id, ""); got.PlayerCount != 22 {
		t.Errorf("no division: got %d players, want both clubs' 22", got.PlayerCount)
	}
	got := get(id, scoped)
	stored, _, _ := GetPlayerDataContext(context.Background(), id)
	want := processTopTeamsData(stored[:11], 0)[0] // the English club, as stored
	if got.PlayerCount != 11 || got.Division != "Premier League" {
		t.Errorf("scoped squad: got %+v", got)
	}
	if (TeamRatings{got.Ratings["bestOverall"], got.Ratings["attRating"], got.Ratings["midRating"], got.Ratings["defRating"]}) !=
		(TeamRatings{want.BestOverall, want.AttRating, want.MidRating, want.DefRating}) {
		t.Errorf("ratings: got %v, want the Teams page's %+v", got.Ratings, want)
	}
	if got := get(csvID, scoped); got.PlayerCount != 11 || got.Division != "Premier League" {
		t.Errorf("CSV squad with a loan row: got %+v", got)
	}
}

// A club's loaned-out players come beside its squad, and not into its count or ratings.
func TestTeamDataLoanedOut(t *testing.T) {
	InitInMemoryCache()
	const id = "team-data-loans"
	everton := squadFor("Everton", "Premier League", 70)
	other := squadFor("Leeds", "Championship", 90)
	for i := range everton {
		everton[i].SetSaveCA(120)
		other[i].SetSaveCA(150)
		other[i].UID += 10_000
	}
	other[0].SetParentClub("Everton")
	other[0].SetParentDivision("Premier League")
	other[0].SetLoanEnd("2049-05-31")
	other[1].SetParentClub("Everton")
	other[1].SetParentDivision("Primera") // the Chilean club
	SetPlayerData(id, append(everton, other...), "£")

	req := httptest.NewRequest(http.MethodGet, "/api/team-data/"+id+"/team/Everton?division=Premier%20League", nil)
	req.Header.Set("Accept", "application/json")
	rec := httptest.NewRecorder()
	teamDataHandler(rec, req)
	var envelope struct {
		Data string `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("status %d: %v", rec.Code, err)
	}
	var got struct {
		PlayerCount int            `json:"player_count"`
		Ratings     map[string]int `json:"ratings"`
		LoanedOut   []struct {
			UID     int64  `json:"uid"`
			Club    string `json:"club"`
			LoanEnd string `json:"loanEnd"`
		} `json:"loaned_out"`
	}
	if err := json.Unmarshal([]byte(envelope.Data), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.LoanedOut) != 1 || got.LoanedOut[0].UID != other[0].UID ||
		got.LoanedOut[0].Club != "Leeds" || got.LoanedOut[0].LoanEnd != "2049-05-31" {
		t.Errorf("loaned out: got %+v", got.LoanedOut)
	}
	stored, _, _ := GetPlayerDataContext(context.Background(), id)
	if want := calculateTeamRatings(stored[:11]).BestOverall; got.PlayerCount != 11 || got.Ratings["bestOverall"] != want {
		t.Errorf("squad: got %d players rated %d, want 11 rated %d", got.PlayerCount, got.Ratings["bestOverall"], want)
	}
}

func TestSharedAggregateSharesWorkAndSurvivesTimeout(t *testing.T) {
	InitInMemoryCache()
	const id, key = "shared-aggregate", "shared_aggregate_test"
	SetPlayerData(id, squadFor("Club", "League", 60), "£")

	var computations atomic.Int32
	release := make(chan struct{})
	compute := func(_ context.Context, players []Player) int {
		computations.Add(1)
		<-release
		return len(players)
	}

	// The first caller gives up; the computation it started must carry on.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if _, err := sharedAggregate(ctx, key, id, compute); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timed-out caller: got error %v, want deadline exceeded", err)
	}

	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if got, err := sharedAggregate(context.Background(), key, id, compute); err != nil || got != 11 {
				t.Errorf("got %d, %v; want 11", got, err)
			}
		}()
	}
	close(release)
	wg.Wait()
	if n := computations.Load(); n != 1 {
		t.Errorf("computed %d times, want once", n)
	}
}

func TestSharedAggregateErrors(t *testing.T) {
	InitInMemoryCache()
	_, err := sharedAggregate(context.Background(), "missing_test", "no-such-dataset", func(context.Context, []Player) int { return 1 })
	if !errors.Is(err, errAggregateDataset) {
		t.Errorf("unknown dataset: got %v", err)
	}

	SetPlayerData("panicking", squadFor("Club", "League", 60), "£")
	_, err = sharedAggregate(context.Background(), "panic_test", "panicking", func(context.Context, []Player) int { panic("boom") })
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("panicking computation: got %v", err)
	}
}

// The attack, midfield and defence ratings must come from the same top teams as the overall,
// and must not depend on the order in which the teams' ratings finish.
func TestLeagueSectionRatingsComeFromTopTeams(t *testing.T) {
	var players []Player
	for i := range 8 {
		squad := squadFor(fmt.Sprintf("Club %d", i), "League", 50+5*i)
		for j := range squad {
			squad[j].UID = int64(i*100 + j + 1)
			// The two weakest clubs have the best strikers: they must not count.
			if i < 2 && squad[j].ShortPositions()[0] == "ST" {
				squad[j].SetOverall(99)
			}
		}
		players = append(players, squad...)
	}
	// "Another League" ties with "League" on overall and must always be listed first.
	for _, p := range players {
		p.UID += 10_000
		p.Name = "Other " + p.Name
		p.SetClub("Other " + p.Club())
		p.SetDivision("Another League")
		players = append(players, p)
	}

	for range 50 {
		leagues := CreateConcurrentLeagueProcessor(4).ProcessLeaguesAsync(context.Background(), players)
		if len(leagues) != 2 || leagues[0].Name != "Another League" {
			t.Fatalf("got leagues %+v, want Another League then League", leagues)
		}
		// The top four clubs are rated 85, 80, 75 and 70.
		for _, l := range leagues {
			if got, want := (TeamRatings{l.BestOverall, l.AttRating, l.MidRating, l.DefRating}), (TeamRatings{77, 77, 77, 77}); got != want {
				t.Fatalf("%s: got %+v, want %+v", l.Name, got, want)
			}
		}
	}
}
