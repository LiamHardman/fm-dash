package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// unroundedOverall is the Overall of setRoleRatings but for the rounding: up to half a point per role, and
// then the decimals of the mean (FM24) or up to half a point more (FM27).
func TestUnroundedOverallMatchesOverall(t *testing.T) {
	previous := GetUseScaledRatings()
	t.Cleanup(func() { SetUseScaledRatings(previous) })
	for _, scaled := range []bool{true, false} {
		SetUseScaledRatings(scaled)
		for _, set := range []RoleSet{RoleSetFM24, RoleSetFM27} {
			for _, positions := range [][]string{{"GK"}, {"DC"}, {"MC"}, {"ST"}, {"DR", "AMR"}} {
				for base := 4; base <= 20; base++ {
					player := new(newPlayer(PlayerFields{ShortPositions: positions}))
					stored := map[string]int{}
					i := 0
					for _, code := range slices.Sorted(maps.Values(progressAttributeCodes)) {
						value := max(1, base-i%4)
						player.SetAttr(code, value)
						stored[code] = value * 5
						i++
					}
					player.SetRawAttr("Left Foot", "20")
					player.SetRawAttr("Right Foot", strconv.Itoa(max(1, base-3)))
					stored[weakerFootKey] = max(1, base-3) * 5
					setRoleRatings(player, player, set)
					got := unroundedOverall(stored, player.ShortPositions(), set)
					low, high := -0.5, 1.5
					if set == RoleSetFM27 {
						low, high = -1, 1
					}
					if diff := got - float64(player.Overall()); diff < low || diff > high {
						t.Errorf("scaled %t, %s %v at %d: unrounded %.2f, Overall %d", scaled, set, positions, base, got, player.Overall())
					}
				}
			}
		}
	}
	if got := unroundedOverall(map[string]int{"Pas": 50}, nil, RoleSetFM27); got != 0 {
		t.Errorf("without positions = %v, want 0", got)
	}
}

func TestOverallTrends(t *testing.T) {
	withTempConfigStorage(t)
	if memCache == nil {
		InitInMemoryCache()
	}
	cacheCareerHistory(careerTestDataset, nil) // other tests use the same dataset
	names := slices.Sorted(maps.Keys(progressAttributeCodes))
	attributes, _ := json.Marshal(names)
	months := func(values ...int) string {
		snapshots := make([]string, len(values))
		for i, value := range values {
			snapshots[i] = "[" + strings.TrimSuffix(strings.Repeat(fmt.Sprintf("%d,", value), len(names)), ",") + "]"
		}
		return "[" + strings.Join(snapshots, ",") + "]"
	}
	store := func(players string) {
		t.Helper()
		h, err := parseCareerHistory([]byte(careerTestProgressDoc(
			fmt.Sprintf(`{"attributes":%s,"end":"2048-06","players":{%s}}`, attributes, players))))
		if err != nil {
			t.Fatal(err)
		}
		if err := storeCareerHistory(careerTestDataset, h); err != nil {
			t.Fatal(err)
		}
	}
	player := func(uid int64, position string) Player {
		raw := map[string]string{}
		for _, code := range progressAttributeCodes {
			raw[code] = "14"
		}
		p := newPlayer(PlayerFields{UID: uid, Name: "Trend player", Position: position}).WithMaps(PlayerMaps{Raw: raw})
		EnhancePlayerWithCalculations(&p, RoleSetFM27)
		return p
	}
	players := []Player{player(1, "M (C)"), player(2, "GK"), player(3, "ST (C)"), player(4, "D (C)"), player(5, "")}
	datasetCache.put(publishDataset(careerTestDataset, players, "£", RoleSetFM27, currentRatingsVersion()))
	t.Cleanup(func() {
		datasetCache.remove(careerTestDataset)
		cacheCareerHistory(careerTestDataset, nil)
		invalidateDatasetCache(careerTestDataset)
	})

	get := func(method, etag string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/career-history/"+careerTestDataset+"/overall-trends", nil)
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		rec := httptest.NewRecorder()
		careerHistoryHandler(rec, req)
		return rec
	}
	read := func() OverallTrendsResponse {
		t.Helper()
		rec := get(http.MethodGet, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET = %d: %s", rec.Code, rec.Body.String())
		}
		var got OverallTrendsResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}

	// CSV imports, and saves imported before career histories.
	missing := get(http.MethodGet, "")
	if missing.Code != http.StatusNotFound || !strings.Contains(missing.Body.String(), "career_history_not_found") {
		t.Fatalf("without a career history = %d: %s", missing.Code, missing.Body.String())
	}
	if rec := get(http.MethodPost, ""); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST = %d", rec.Code)
	}

	// Saves imported before monthly attributes. The answer from before must not come again.
	old, err := parseCareerHistory([]byte(careerTestDoc(careerTestPlayers)))
	if err != nil {
		t.Fatal(err)
	}
	if err := storeCareerHistory(careerTestDataset, old); err != nil {
		t.Fatal(err)
	}
	if rec := get(http.MethodGet, missing.Header().Get("ETag")); rec.Code != http.StatusOK {
		t.Errorf("a stored career history left the ETag as it was: %d", rec.Code)
	}
	if got := read(); len(got.Players) != 0 {
		t.Errorf("without progress = %+v", got)
	}

	// 1: more months than are shown, each a fifth of a point better. 2: no change. 3: new at the
	// club. 4: no snapshots. 5: no positions to be rated in. 6: not in the dataset.
	store(`"1":` + months(20, 40, 66, 67, 68, 69, 70, 71) + `,"2":` + months(70, 70, 70) + `,"3":` + months(70) +
		`,"4":[],"5":` + months(69, 70) + `,"6":` + months(69, 70))
	got := read()
	if got.End != "2048-06" || !slices.Equal(slices.Sorted(maps.Keys(got.Players)), []int64{1, 2, 3}) {
		t.Fatalf("trends = %+v, want players 1, 2 and 3 up to 2048-06", got)
	}
	overall := func(i int) float64 { return float64(players[i].Overall()) }
	rising := got.Players[1]
	if len(rising) != overallTrendMonths || rising[len(rising)-1] != overall(0) {
		t.Errorf("trend = %v, want %d months up to %v", rising, overallTrendMonths, overall(0))
	}
	for i := 1; i < len(rising); i++ {
		if rising[i] <= rising[i-1] {
			t.Errorf("trend = %v, want every month higher", rising)
		}
	}
	for _, value := range rising {
		if math.Abs(value*10-math.Round(value*10)) > 1e-9 {
			t.Errorf("%v has more than one decimal", value)
		}
	}
	if want := []float64{overall(1), overall(1), overall(1)}; !slices.Equal(got.Players[2], want) {
		t.Errorf("flat trend = %v, want %v", got.Players[2], want)
	}
	if want := []float64{overall(2)}; !slices.Equal(got.Players[3], want) {
		t.Errorf("one month = %v, want %v", got.Players[3], want)
	}

	// Unchanged, it is answered from the cache; a new career history replaces it.
	if _, found := getFromMemCache(derivedCacheKey(careerTestDataset, overallTrendsPath)); !found {
		t.Error("the trends were not cached")
	}
	etag := get(http.MethodGet, "").Header().Get("ETag")
	if rec := get(http.MethodGet, etag); rec.Code != http.StatusNotModified {
		t.Errorf("unchanged trends = %d, want 304", rec.Code)
	}
	store(`"1":` + months(70, 70))
	if rec := get(http.MethodGet, etag); rec.Code != http.StatusOK {
		t.Errorf("trends after a new import = %d, want 200", rec.Code)
	}
	if got := read(); len(got.Players) != 1 || len(got.Players[1]) != 2 {
		t.Errorf("trends after a new import = %+v", got)
	}
}
