package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// derivedTestPlayers are n players of club, enough for a rated team.
func derivedTestPlayers(club string, n int) []Player {
	players := make([]Player, n)
	for i := range players {
		players[i] = newPlayer(PlayerFields{
			UID: int64(1000 + i), Name: fmt.Sprintf("%s Player %d", club, i), Club: club, Division: "Test Division",
			Nationality: "England", NationalityISO: "gb-eng", NationalityFIFACode: "ENG",
			Position: "ST (C)", Age: "25", Overall: 60 + i,
		}).WithMaps(PlayerMaps{
			Raw: map[string]string{"Pac": "15", "Fin": "14", "Mins": "900", "Gls": "5"},
		})
		players[i].SetRoleOveralls([]RoleOverallScore{{RoleName: "ST - Poacher", Score: 60 + i}})
	}
	return players
}

type cachedEndpoint struct {
	name, path string
	handler    http.HandlerFunc
}

func cachedEndpoints(id string) []cachedEndpoint {
	return []cachedEndpoint{
		{"leagues", "/api/leagues/" + id, leaguesHandler},
		{"teams", "/api/teams/" + id + "/Test%20Division", teamsHandler},
		{"top teams", "/api/top-teams/" + id, topTeamsHandler},
		{"nations summary", "/api/nations-summary/" + id, nationsSummaryHandler},
		{"nation top players", "/api/nation-top-players/" + id + "/England", nationTopPlayersHandler},
		{"divisions", "/api/divisions/" + id, divisionsHandler},
		{"performance", "/api/performance/" + id, performanceDataHandler},
		{"search", "/api/search/" + id + "?q=Player", searchHandler},
	}
}

func getEndpoint(e cachedEndpoint, accept, etag string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, e.path, nil)
	r.Header.Set("Accept", accept)
	if etag != "" {
		r.Header.Set("If-None-Match", etag)
	}
	rec := httptest.NewRecorder()
	e.handler(rec, r)
	return rec
}

// A save import publishes the squad, then the whole Dataset under the same id. Every endpoint
// must show the second publication at once, in the server's caches and the browser's.
func TestEveryCachedEndpointFollowsARepublishedDataset(t *testing.T) {
	InitInMemoryCache()
	id := uuid.NewString()
	t.Cleanup(func() { DeletePlayerData(id) })

	publishPlayers(id, derivedTestPlayers("Squad FC", 11), "£")
	first := map[string]*httptest.ResponseRecorder{}
	for _, e := range cachedEndpoints(id) {
		first[e.name] = getEndpoint(e, "application/json", "")
		if first[e.name].Code != http.StatusOK {
			t.Fatalf("%s: %d %s", e.name, first[e.name].Code, first[e.name].Body)
		}
		if again := getEndpoint(e, "application/json", ""); again.Body.String() != first[e.name].Body.String() {
			t.Errorf("%s: a repeated request answered differently", e.name)
		}
		if etag := first[e.name].Header().Get("ETag"); e.name != "search" {
			if got := getEndpoint(e, "application/json", etag); got.Code != http.StatusNotModified {
				t.Errorf("%s: revalidating an unchanged Dataset answered %d, want 304", e.name, got.Code)
			}
		}
		if cc := first[e.name].Header().Get("Cache-Control"); strings.Contains(cc, "max-age") {
			t.Errorf("%s: Cache-Control %q lets the browser reuse a stale response", e.name, cc)
		}
	}

	full := append(derivedTestPlayers("Squad FC", 11), derivedTestPlayers("Other Club", 11)...)
	for i := range full {
		full[i].UID = int64(1000 + i)
		full[i].SetMaps(PlayerMaps{Raw: map[string]string{"Pac": "8", "Fin": "7", "Mins": "1800", "Gls": "9"}})
		if full[i].Club() == "Other Club" {
			full[i].SetDivision("Second Division")
		}
	}
	publishPlayers(id, full, "£")
	for _, e := range cachedEndpoints(id) {
		got := getEndpoint(e, "application/json", first[e.name].Header().Get("ETag"))
		if got.Code != http.StatusOK {
			t.Errorf("%s: %d after the Dataset was replaced, want 200", e.name, got.Code)
		} else if got.Body.String() == first[e.name].Body.String() {
			t.Errorf("%s: still serves the replaced Dataset: %s", e.name, got.Body)
		}
	}
}

func TestDivisionsAreCached(t *testing.T) {
	InitInMemoryCache()
	id := uuid.NewString()
	t.Cleanup(func() { DeletePlayerData(id) })
	publishPlayers(id, derivedTestPlayers("Squad FC", 11), "£")
	e := cachedEndpoint{"divisions", "/api/divisions/" + id, divisionsHandler}
	getEndpoint(e, "application/json", "")
	if _, found := getFromMemCache(derivedCacheKey(id, "divisions")); !found {
		t.Error("the divisions were not cached")
	}
}

// A computation that started before a publication must not be served after it.
func TestAggregateStartedBeforeRepublishIsNotServedAfter(t *testing.T) {
	InitInMemoryCache()
	id := uuid.NewString()
	t.Cleanup(func() { DeletePlayerData(id) })
	publishPlayers(id, derivedTestPlayers("Squad FC", 11), "£")

	oldKey := derivedCacheKey(id, "test")
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		_, _ = sharedAggregate(context.Background(), oldKey, id, func(_ context.Context, p []Player) int {
			close(started)
			<-release
			return len(p)
		})
	}()
	<-started
	publishPlayers(id, derivedTestPlayers("Squad FC", 20), "£")
	close(release)
	<-done

	got, err := sharedAggregate(context.Background(), derivedCacheKey(id, "test"), id, func(_ context.Context, p []Player) int { return len(p) })
	if err != nil || got != 20 {
		t.Errorf("got %d players (%v), want the republished 20", got, err)
	}
}

// Performance responses are cached as serialized bytes, so each format needs its own entry.
func TestPerformanceCacheKeepsFormatsApart(t *testing.T) {
	InitInMemoryCache()
	id := uuid.NewString()
	t.Cleanup(func() { DeletePlayerData(id) })
	publishPlayers(id, derivedTestPlayers("Squad FC", 11), "£")
	e := cachedEndpoint{"performance", "/api/performance/" + id, performanceDataHandler}
	for _, accept := range []string{"application/x-protobuf", "application/json"} {
		if ct := getEndpoint(e, accept, "").Header().Get("Content-Type"); ct != accept {
			t.Errorf("Accept %s was answered with %s", accept, ct)
		}
	}
}

// The comprehensive search (long query, few index hits) must search the Dataset asked for.
func TestSearchDoesNotMixDatasets(t *testing.T) {
	InitInMemoryCache()
	a, b := uuid.NewString(), uuid.NewString()
	t.Cleanup(func() { DeletePlayerData(a); DeletePlayerData(b) })
	publishPlayers(a, derivedTestPlayers("Alpha United", 3), "£")
	publishPlayers(b, derivedTestPlayers("Bravo United", 3), "£")
	for _, c := range []struct{ id, want, not string }{{a, "Alpha", "Bravo"}, {b, "Bravo", "Alpha"}, {a, "Alpha", "Bravo"}} {
		body := getEndpoint(cachedEndpoint{"search", "/api/search/" + c.id + "?q=united", searchHandler}, "application/json", "").Body.String()
		if !strings.Contains(body, c.want) || strings.Contains(body, c.not) {
			t.Errorf("search of the %s dataset returned %s", c.want, body)
		}
	}
}

func TestErrorResponsesAreNotRevalidated(t *testing.T) {
	InitInMemoryCache()
	rec := getEndpoint(cachedEndpoint{"leagues", "/api/leagues/" + uuid.NewString(), leaguesHandler}, "application/json", "")
	if rec.Code != http.StatusNotFound || rec.Header().Get("ETag") != "" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("got %d, ETag %q, Cache-Control %q", rec.Code, rec.Header().Get("ETag"), rec.Header().Get("Cache-Control"))
	}
}
