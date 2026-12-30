package main

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"
)

// The top five leagues of a Dataset are the five of highest reputation in the user's save. A save
// import sends its leagues by reputation with the Save context. Other imports carry no reputation,
// so their leagues are ordered as on the Leagues page, by the strength of their best teams.

const topLeagueCount = 5

// SaveLeague is a league of a save, as the Division of its players, with its current reputation
// (0-200, the game's own scale).
type SaveLeague struct {
	Name       string `json:"name"`
	Reputation int    `json:"reputation"`
}

// topLeague names a league by its players' Division, and by country where leagues share the name.
type topLeague struct {
	Name    string `json:"name"`
	Country string `json:"country,omitempty"` // empty when the name says enough
}

type topLeagues []topLeague

func (t topLeagues) contain(p *Player) bool {
	return p.Division() != "" && slices.ContainsFunc(t, func(l topLeague) bool {
		return l.Name == p.Division() && (l.Country == "" || l.Country == p.BasedIn())
	})
}

func (t topLeagues) names() []string {
	names := make([]string, len(t))
	for i, l := range t {
		names[i] = l.Name
	}
	return names
}

// topLeaguesOf returns the top five leagues of a Dataset, best first: fewer when it has fewer.
func topLeaguesOf(ctx context.Context, datasetID string, players []Player) topLeagues {
	key := derivedCacheKey(datasetID, "top-leagues")
	if cached, found := getFromMemCache(key); found {
		if joined, ok := cached.(string); ok {
			return decodeTopLeagues(joined)
		}
	}
	leagues := leaguesOfHighestReputation(getSaveContext(datasetID), players)
	if len(leagues) == 0 {
		leagues = strongestLeagues(ctx, players)
	}
	setInMemCache(key, leagues.encode(), time.Hour)
	return leagues
}

// The memory cache sizes strings, not every struct, so the list is kept as one.
func (t topLeagues) encode() string {
	lines := make([]string, len(t))
	for i, l := range t {
		lines[i] = l.Name + "\t" + l.Country
	}
	return strings.Join(lines, "\n")
}

func decodeTopLeagues(encoded string) topLeagues {
	var leagues topLeagues
	for line := range strings.SplitSeq(encoded, "\n") {
		if name, country, ok := strings.Cut(line, "\t"); ok {
			leagues = append(leagues, topLeague{Name: name, Country: country})
		}
	}
	return leagues
}

func leaguesOfHighestReputation(saveCtx *SaveContext, players []Player) topLeagues {
	if saveCtx == nil || len(saveCtx.Leagues) == 0 {
		return nil
	}
	divisions := make(map[string]bool)
	for i := range players {
		divisions[players[i].Division()] = true
	}
	var top topLeagues
	for _, league := range saveCtx.Leagues { // in order of reputation: parseSaveContext
		if divisions[league.Name] && len(top) < topLeagueCount {
			top = append(top, topLeague{Name: league.Name})
		}
	}
	return top
}

func strongestLeagues(ctx context.Context, players []Player) topLeagues {
	var top topLeagues
	for _, league := range CreateConcurrentLeagueProcessor(0).ProcessLeaguesAsync(ctx, players) {
		if league.BestOverall > 0 && len(top) < topLeagueCount {
			top = append(top, topLeague{Name: league.Name, Country: league.Country})
		}
	}
	return top
}

// topLeaguesResponse is the JSON of GET /api/top-leagues/{datasetId}.
type topLeaguesResponse struct {
	Leagues topLeagues `json:"leagues"`
}

// topLeaguesHandler serves GET /api/top-leagues/{datasetId}: the top five leagues, best first.
func topLeaguesHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if r.Method != http.MethodGet {
		WriteErrorResponse(w, r, "method_not_allowed", "Only GET method is allowed", nil, http.StatusMethodNotAllowed)
		return
	}
	datasetID := strings.TrimPrefix(r.URL.Path, "/api/top-leagues/")
	if datasetID == "" || strings.Contains(datasetID, "/") {
		WriteErrorResponse(w, r, "invalid_url", "Expected /api/top-leagues/{datasetId}", nil, http.StatusBadRequest)
		return
	}
	if derivedNotModified(w, r, datasetID) {
		return
	}
	players, _, err := GetPlayerDataContext(ctx, datasetID)
	if err != nil {
		writeDatasetError(w, r, err, "dataset_not_found", "Player data not found for the given ID.")
		return
	}
	leagues := topLeaguesOf(ctx, datasetID, players)
	if leagues == nil {
		leagues = topLeagues{} // [] rather than null
	}
	w.Header().Set("Content-Type", "application/json")
	setCORSHeaders(w, r)
	if err := json.NewEncoder(w).Encode(topLeaguesResponse{Leagues: leagues}); err != nil {
		logError(ctx, "Error encoding top leagues", "dataset_id", sanitizeForLogging(datasetID), "error", err)
	}
}
