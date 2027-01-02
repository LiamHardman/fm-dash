package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
)

// ratingsRebuilds counts ratings-layer rebuilds, for tests and diagnostics.
var ratingsRebuilds atomic.Int64

// datasetRetrieves counts Dataset loads from storage (cache misses that did the load), for
// tests and diagnostics.
var datasetRetrieves atomic.Int64

// Dataset is a published, read-only Dataset. Every reader shares the same value: nothing may
// write to it after publication. That covers its fields, the Players slice, and every map or
// slice a Player holds. A handler that needs a different order, a subset or per-request values
// works on an index slice over Players (see datasetIndices) and keeps derived values in its own
// overlay (for example a fresh PerformancePercentiles map on a row copy it returns).
//
// Writers exist only before publication: the import pipeline, the retrieval pipeline and a
// ratings rebuild each fill a private []Player, then call publishDataset.
type Dataset struct {
	ID       string
	Currency string
	// Players is shared by every reader. Never assign to, sort or append to it, and never
	// write into a map or slice of one of its players.
	Players []Player
	// RoleSet is the game whose roles the players are rated on.
	RoleSet RoleSet
	// RatingsVersion is the ratingsVersion the rating fields (FIFA stats, role overalls,
	// Overall, BestRoleOverall, MBR) were computed under.
	RatingsVersion string
	// wageModel is fitted when it is first asked for; nil when too few players have a wage.
	wageModel func() *wageModel
	// clubStandings are worked out when they are first asked for.
	clubStandings func() map[clubKey]clubStanding
	// size bounds the heap the Dataset holds, counted once at publication.
	size int64
	// version numbers this publication within the process (see listETag).
	version uint64
}

// Size is the Dataset's heap footprint in bytes (an upper bound; see computeDatasetSize).
func (ds *Dataset) Size() int64 { return ds.size }

// currentRatingsVersion is a content hash of every setting the rating fields depend on:
// useScaledRatings, the Overall and card stat formulas, the attribute weights and the role weights of every
// RoleSet. It is a hash, not a counter, so a persisted stamp stays meaningful across restarts.
func currentRatingsVersion() string {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "scaled=%t;overall=%d;cards=%d;", GetUseScaledRatings(), overallFormulaVersion, cardStatsFormulaVersion)
	muAttributeWeights.RLock()
	hashWeights(h, "attr", attributeWeights)
	muAttributeWeights.RUnlock()
	muRoleSpecificOverallWeights.RLock()
	hashWeights(h, "role", roleSpecificOverallWeights)
	hashWeights(h, "fm27", fm27RoleWeights)
	muRoleSpecificOverallWeights.RUnlock()
	return hex.EncodeToString(h.Sum(nil)[:12])
}

func hashWeights(h interface{ Write([]byte) (int, error) }, label string, weights map[string]map[string]int) {
	_, _ = fmt.Fprintf(h, "%s:%d;", label, len(weights))
	outer := make([]string, 0, len(weights))
	for k := range weights {
		outer = append(outer, k)
	}
	slices.Sort(outer)
	for _, k := range outer {
		inner := weights[k]
		keys := make([]string, 0, len(inner))
		for ik := range inner {
			keys = append(keys, ik)
		}
		slices.Sort(keys)
		_, _ = fmt.Fprintf(h, "%s{", k)
		for _, ik := range keys {
			_, _ = fmt.Fprintf(h, "%s=%d,", ik, inner[ik])
		}
		_, _ = fmt.Fprint(h, "}")
	}
}

// publishDataset turns a private, fully processed []Player into a published Dataset stamped
// with the roleSet and ratingsVersion its ratings were computed under. The caller must not touch players afterwards.
func publishDataset(id string, players []Player, currency string, roleSet RoleSet, ratingsVersion string) *Dataset {
	ds := &Dataset{ID: id, Currency: currency, Players: players, RoleSet: roleSet, RatingsVersion: ratingsVersion, version: datasetVersions.Add(1)}
	ds.wageModel = lazyWageModel(players)
	ds.clubStandings = lazyClubStandings(players)
	ds.size = computeDatasetSize(ds)
	return ds
}

// prepareRetrievedPlayers finishes a private []Player read back from storage: it fills the
// derived numeric maps where they are missing and computes the ratings layer under the current
// settings. It returns the ratingsVersion the ratings were computed under.
func prepareRetrievedPlayers(players []Player, roleSet RoleSet) string {
	version := currentRatingsVersion()
	forEachPlayerParallel(players, func(p *Player) {
		if p.AttrCount() == 0 || !p.HasStats() {
			EnhancePlayerWithCalculations(p, roleSet)
		}
		applyRatingFields(p, roleSet)
	})
	NormalizeMBRScoresRelativeToMax(players)
	return version
}

// rebuildRatingsLayer publishes a new version of ds whose rating fields follow the current
// settings. It copies only the []Player header array: maps, slices and strings stay shared with
// ds (they are never written), and each player gets new rating fields and new
// role slices. ds itself is untouched, so readers still holding it are unaffected.
func rebuildRatingsLayer(ds *Dataset, version string) *Dataset {
	ratingsRebuilds.Add(1)
	players := make([]Player, len(ds.Players))
	copy(players, ds.Players)
	forEachPlayerParallel(players, func(p *Player) { applyRatingFields(p, ds.RoleSet) })
	NormalizeMBRScoresRelativeToMax(players)
	return publishDataset(ds.ID, players, ds.Currency, ds.RoleSet, version)
}

// applyRatingFields recomputes the fields that depend on the rating settings from the player's
// numeric attributes. It writes only struct fields of *p and new role slices,
// never into a map the player shares with a published Dataset.
func applyRatingFields(p *Player, roleSet RoleSet) {
	recalculateRatingFields(p, roleSet)
	p.SetMBR(CalculateMoneyballRating(p))
}

// forEachPlayerParallel runs fn on every player, split across GOMAXPROCS workers.
func forEachPlayerParallel(players []Player, fn func(*Player)) {
	forEachPlayerIndexParallel(len(players), func(i int) { fn(&players[i]) })
}

// forEachPlayerIndexParallel runs fn on 0..n-1, split across GOMAXPROCS workers.
func forEachPlayerIndexParallel(n int, fn func(i int)) {
	workers := min(runtime.GOMAXPROCS(0), max(1, n/512))
	if workers <= 1 {
		for i := range n {
			fn(i)
		}
		return
	}
	chunk := (n + workers - 1) / workers
	var wg sync.WaitGroup
	for start := 0; start < n; start += chunk {
		wg.Go(func() {
			for i := start; i < min(start+chunk, n); i++ {
				fn(i)
			}
		})
	}
	wg.Wait()
}

// datasetFlight collapses concurrent work on the same key into one call (a minimal
// singleflight: one load or one ratings rebuild per Dataset at a time).
type datasetFlight struct {
	mu    sync.Mutex
	calls map[string]*datasetFlightCall
}

type datasetFlightCall struct {
	done chan struct{}
	ds   *Dataset
	err  error
}

var datasetFlights = &datasetFlight{calls: map[string]*datasetFlightCall{}}

// doContext runs fn once for key; concurrent callers with the same key wait for and share its
// result. A caller stops waiting when ctx ends, but the work itself keeps
// running (in its own goroutine) for the other waiters and for the cache, so one timed-out
// request never cancels a load others share.
func (f *datasetFlight) doContext(ctx context.Context, key string, fn func() (*Dataset, error)) (*Dataset, error) {
	f.mu.Lock()
	c, ok := f.calls[key]
	if !ok {
		c = &datasetFlightCall{done: make(chan struct{})}
		f.calls[key] = c
		go func() {
			func() {
				defer func() {
					if r := recover(); r != nil {
						c.err = fmt.Errorf("dataset %s: %v", key, r)
					}
				}()
				c.ds, c.err = fn()
			}()
			f.mu.Lock()
			delete(f.calls, key)
			f.mu.Unlock()
			close(c.done)
		}()
	}
	f.mu.Unlock()
	select {
	case <-c.done:
		return c.ds, c.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// datasetIndices returns the indices 0..n-1, for handlers that filter or reorder a shared
// Dataset without copying it.
func datasetIndices(n int) []int32 {
	idx := make([]int32, n)
	for i := range idx {
		idx[i] = int32(i)
	}
	return idx
}

// applyPercentileOverlay computes per-request percentiles for rows, which must be the caller's
// own row copies of shared players. Each row gets new PerformancePercentiles maps, so the maps
// of the shared Dataset are never written.
func applyPercentileOverlay(rows []Player, dists PercentileDistributions) {
	resetPercentileOverlay(rows)
	ApplyPercentilesFromDistributions(rows, dists)
}

// resetPercentileOverlay prepares rows (the caller's row copies of shared players) for a
// per-request percentile pass: each row drops its reference to the shared percentile maps, so
// the pass allocates new ones instead of writing into the published Dataset.
func resetPercentileOverlay(rows []Player) {
	for i := range rows {
		rows[i].ClearPercentiles()
	}
}
