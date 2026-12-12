package main

import (
	"context"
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
		players[i] = Player{
			UID: int64(len(club)*1000 + i + 1), Name: fmt.Sprintf("%s %d", club, i), Club: club, Division: division,
			Nationality: "Norway", Position: position, ShortPositions: []string{position}, Overall: overall,
		}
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
		if squad[i].ShortPositions[0] == "ST" {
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
	if !errors.Is(err, errAggregateDatasetNotFound) {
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
			if i < 2 && squad[j].ShortPositions[0] == "ST" {
				squad[j].Overall = 99
			}
		}
		players = append(players, squad...)
	}
	// "Another League" ties with "League" on overall and must always be listed first.
	for _, p := range players {
		p.UID += 10_000
		p.Name, p.Club, p.Division = "Other "+p.Name, "Other "+p.Club, "Another League"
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
