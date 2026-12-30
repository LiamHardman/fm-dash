package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"api/internal/synthplayers"
)

// publishSyntheticDataset uploads n synthetic players through uploadHandler with the
// in-memory Dataset cache on, waits for the persist, and returns the Dataset ID.
func publishSyntheticDataset(t *testing.T, n int, seed uint64) string {
	t.Helper()
	if err := EnsureConfigInitialized(10 * time.Second); err != nil {
		t.Logf("config: %v (continuing with defaults)", err)
	}
	if memCache == nil {
		InitInMemoryCache()
	}
	objects := newBudgetObjectStore()
	originalStorage := storage
	storage = CreateProtobufStorage(objects)
	t.Cleanup(func() { storage = originalStorage })
	withDatasetCacheMaxBytes(t, defaultDatasetCacheMaxBytes)

	var csv bytes.Buffer
	zw := gzip.NewWriter(&csv)
	if err := synthplayers.Generate(zw, n, seed); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return publishCSVGz(t, objects, csv.Bytes())
}

// publishCSVGz uploads a gzipped CSV export through uploadHandler into objects (the current
// storage backend), waits for the persist, and returns the Dataset ID.
func publishCSVGz(t *testing.T, objects *budgetObjectStore, csvGz []byte) string {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("playerFile", "save.csv.gz")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(csvGz); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/upload", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := newHeadOnlyRecorder(4 << 10)
	uploadHandler(w, req)
	if w.code != http.StatusOK {
		t.Fatalf("upload returned %d: %s", w.code, w.head.String())
	}
	id := extractJSONString(w.head.Bytes(), "datasetId")
	if id == "" {
		t.Fatal("upload response had no datasetId")
	}
	t.Cleanup(func() {
		removeDuplicateMapping(id)
		datasetCache.remove(id)
	})
	deadline := time.Now().Add(2 * time.Minute)
	for objects.storeCount(id) < 1 {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for the persist")
		}
		time.Sleep(20 * time.Millisecond)
	}
	waitForPendingPercentileCalc(id)
	return id
}

// datasetHash is a content hash of every field of every player, maps included (fmt prints
// maps in key order), plus the Dataset's own fields.
func datasetHash(ds *Dataset) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s|%s|%s|%d\n", ds.ID, ds.Currency, ds.RatingsVersion, len(ds.Players))
	for i := range ds.Players {
		fmt.Fprintf(h, "%+v\n", ds.Players[i])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// TestReadersNeverMutateTheSharedDataset calls every handler that reads a Dataset and checks
// the published Dataset is byte-for-byte unchanged and still the same version afterwards.
func TestReadersNeverMutateTheSharedDataset(t *testing.T) {
	id := publishSyntheticDataset(t, 1500, 3)
	ds, ok := GetDataset(id)
	if !ok {
		t.Fatal("published Dataset not found")
	}
	before := datasetHash(ds)

	// A subject with a club, a division and match data, for the per-player endpoints.
	var subject *Player
	for i := range ds.Players {
		p := &ds.Players[i]
		if p.Club() != "" && p.Division() != "" && p.Nationality() != "" && p.StatCount() > 30 && len(p.ShortPositions()) > 0 {
			subject = p
			break
		}
	}
	if subject == nil {
		t.Fatal("no suitable subject player in the synthetic Dataset")
	}
	uid := strconv.FormatInt(subject.UID, 10)
	previousConfig := configStorage
	configStorage = &localConfigStorage{dir: t.TempDir()}
	t.Cleanup(func() { configStorage = previousConfig })
	esc := url.PathEscape

	type call struct {
		name    string
		handler http.HandlerFunc
		method  string
		target  string
		body    any
		accept  string
	}
	calls := []call{
		{"players protobuf", playerDataHandler, http.MethodGet, "/api/players/" + id, nil, "application/x-protobuf"},
		{"players json", playerDataHandler, http.MethodGet, "/api/players/" + id, nil, "application/json"},
		{"players percentiles same", playerDataHandler, http.MethodGet, "/api/players/" + id + "?include=percentiles&divisionFilter=same&targetDivision=" + url.QueryEscape(subject.Division()), nil, "application/json"},
		{"players percentiles top5", playerDataHandler, http.MethodGet, "/api/players/" + id + "?include=percentiles&divisionFilter=top5&role=" + url.QueryEscape("Ball Playing Defender - Defend"), nil, "application/json"},
		{"leagues", leaguesHandler, http.MethodGet, "/api/leagues/" + id, nil, ""},
		{"top leagues", topLeaguesHandler, http.MethodGet, "/api/top-leagues/" + id, nil, ""},
		{"divisions", divisionsHandler, http.MethodGet, "/api/divisions/" + id, nil, ""},
		{"teams", teamsHandler, http.MethodGet, "/api/teams/" + id + "/" + esc(subject.Division()), nil, ""},
		{"top teams", topTeamsHandler, http.MethodGet, "/api/top-teams/" + id + "?limit=20", nil, ""},
		{"nations summary", nationsSummaryHandler, http.MethodGet, "/api/nations-summary/" + id, nil, ""},
		{"nation top players", nationTopPlayersHandler, http.MethodGet, "/api/nation-top-players/" + id + "/" + esc(subject.Nationality()) + "?limit=30", nil, ""},
		{"percentiles", percentilesHandler, http.MethodPost, "/api/percentiles/" + id, map[string]string{"playerName": subject.Name, "divisionFilter": "same", "targetDivision": subject.Division()}, ""},
		{"player percentiles", playerPercentilesHandler, http.MethodPost, "/api/player-percentiles/" + id, map[string]string{"playerUID": uid, "compareDivision": "same", "comparePosition": "Global"}, ""},
		{"percentiles status", percentilesStatusHandler, http.MethodGet, "/api/percentiles-status/" + id, nil, ""},
		{"bargain hunter", bargainHunterHandler, http.MethodPost, "/api/bargain-hunter/" + id, map[string]any{"maxBudget": 50_000_000, "maxSalary": 200_000, "minAge": 16, "maxAge": 35, "minOverall": 1}, ""},
		{"set managed team", managedTeamHandler, http.MethodPut, "/api/managed-team/" + id, map[string]string{"club": subject.Club()}, ""},
		{"scout report stars", scoutReportStarsHandler, http.MethodGet, "/api/scout-report-stars/" + id + "?playerUid=" + uid + "&position=" + url.QueryEscape(subject.ShortPositions()[0]), nil, ""},
		{"full player stats", fullPlayerStatsHandler, http.MethodGet, "/api/fullplayerstats/" + id + "/" + uid, nil, ""},
		{"team data", teamDataHandler, http.MethodGet, "/api/team-data/" + id + "/team/" + esc(subject.Club()), nil, ""},
		{"nation data", teamDataHandler, http.MethodGet, "/api/team-data/" + id + "/nation/" + esc(subject.Nationality()), nil, ""},
		{"upgrade finder", upgradeFinderHandler, http.MethodPost, "/api/upgrade-finder", map[string]any{"datasetId": id, "team": subject.Club(), "position": "D (C)", "minOverall": 1, "maxAge": 40}, ""},
		{"performance", performanceDataHandler, http.MethodGet, "/api/performance/" + id, nil, ""},
		{"performance same", performanceDataHandler, http.MethodGet, "/api/performance/" + id + "?divisionFilter=same&targetDivision=" + url.QueryEscape(subject.Division()), nil, ""},
		{"export csv", exportDataHandler, http.MethodGet, "/api/export/" + id + "?format=csv", nil, ""},
		{"export json", exportDataHandler, http.MethodGet, "/api/export/" + id + "?format=json", nil, ""},
		{"debug player", debugPlayerDataHandler, http.MethodGet, "/api/debug/player?dataset=" + id + "&player=" + url.QueryEscape(subject.Name), nil, ""},
		{"progression", progressionAnalyzeHandler, http.MethodPost, "/api/progression/analyze?sortField=Overall&sortDir=desc", map[string]any{"datasetIds": []string{id, id}}, ""},
		{"dataset summary", datasetSummaryHandler, http.MethodGet, "/api/dataset-summary/" + id, nil, ""},
		{"player query", playerQueryHandler, http.MethodPost, "/api/player-query/" + id, map[string]any{"filters": map[string]any{"minOverall": 1}, "role": "Ball Playing Defender - Defend", "statSummary": true, "sort": map[string]string{"field": "Overall", "direction": "desc"}}, ""},
		{"similar players", similarPlayersHandler, http.MethodGet, "/api/similar-players/" + id + "?role=" + url.QueryEscape(subject.RoleOverallsCopy()[0].RoleName), nil, ""},
		{"performance players", performancePlayersHandler, http.MethodGet, "/api/performance-players/" + id, nil, ""},
		{"world xi", worldXiHandler, http.MethodGet, "/api/world-xi/" + id + "?by=overall", nil, ""},
		{"world xi by performance", worldXiHandler, http.MethodGet, "/api/world-xi/" + id + "?by=performance", nil, ""},
		{"scouting", scoutingHandler, http.MethodPost, "/api/scouting/" + id, map[string]any{"view": "wonderkids", "need": map[string]any{"position": "DC", "ageTo": 50, "ratingTo": 99}, "squad": map[string]string{"club": subject.Club()}, "limit": 50}, ""},
		{"save analysis", saveAnalysisHandler, http.MethodGet, "/api/save-analysis/" + id, nil, ""},
		{"save analysis table", saveAnalysisHandler, http.MethodGet, "/api/save-analysis/" + id + "?part=table&sort=ratingDiff", nil, ""},
		{"player references", playerReferencesHandler, http.MethodPost, "/api/profile/player-references", map[string]any{"references": []map[string]any{{"datasetId": id, "playerUid": subject.UID}}}, ""},
	}

	for _, c := range calls {
		var body *bytes.Reader
		if c.body != nil {
			b, err := json.Marshal(c.body)
			if err != nil {
				t.Fatal(err)
			}
			body = bytes.NewReader(b)
		} else {
			body = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(c.method, c.target, body)
		if c.body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if c.accept != "" {
			req.Header.Set("Accept", c.accept)
		}
		w := newHeadOnlyRecorder(512)
		c.handler(w, req)
		if w.code >= 400 {
			t.Errorf("%s: HTTP %d %s (the handler must reach the Dataset for this test to mean anything)", c.name, w.code, w.head.String())
		}
		if got, ok := GetDataset(id); !ok || got != ds {
			t.Fatalf("%s: the published Dataset was replaced (rebuild or reload) during a read", c.name)
		}
		if after := datasetHash(ds); after != before {
			t.Fatalf("%s mutated the shared Dataset", c.name)
		}
	}
}

// TestRatingsRebuildIsCopyOnWriteAndRunsOnce checks a settings change: concurrent readers
// trigger exactly one rebuild, get the same new version, the old version is untouched, and the
// new ratings equal a full recalculation under the new settings.
func TestRatingsRebuildIsCopyOnWriteAndRunsOnce(t *testing.T) {
	id := publishSyntheticDataset(t, 1200, 5)
	old, ok := GetDataset(id)
	if !ok {
		t.Fatal("published Dataset not found")
	}
	oldHash := datasetHash(old)

	original := GetUseScaledRatings()
	t.Cleanup(func() { SetUseScaledRatings(original) })
	SetUseScaledRatings(!original)

	startRebuilds := ratingsRebuilds.Load()
	const readers = 4
	results := make([]*Dataset, readers)
	var wg sync.WaitGroup
	for i := range readers {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ds, ok := GetDataset(id)
			if !ok {
				t.Error("GetDataset failed after a settings change")
				return
			}
			results[i] = ds
		}(i)
	}
	wg.Wait()
	if got := ratingsRebuilds.Load() - startRebuilds; got != 1 {
		t.Fatalf("%d concurrent reads after a settings change ran %d rebuilds, want 1", readers, got)
	}
	for i := 1; i < readers; i++ {
		if results[i] != results[0] {
			t.Fatal("concurrent readers got different rebuilt versions")
		}
	}
	rebuilt := results[0]
	if rebuilt == old || rebuilt.RatingsVersion == old.RatingsVersion {
		t.Fatal("the settings change did not produce a new version")
	}
	if datasetHash(old) != oldHash {
		t.Fatal("rebuilding the ratings layer wrote into the previous version")
	}

	// The rebuilt ratings equal a from-scratch recalculation on a private deep copy.
	reference := FastDeepCopyPlayers(old.Players)
	for i := range reference {
		RecalculatePlayerRatings(&reference[i])
		reference[i].SetMBR(CalculateMoneyballRating(&reference[i]))
	}
	NormalizeMBRScoresRelativeToMax(reference)
	changed := 0
	for i := range reference {
		got, want := rebuilt.Players[i], reference[i]
		if got.Overall() != want.Overall() || got.PAC() != want.PAC() || got.GK() != want.GK() || got.MBR() != want.MBR() ||
			got.BestRoleOverall() != want.BestRoleOverall() || fmt.Sprint(got.RoleOverallsCopy()) != fmt.Sprint(want.RoleOverallsCopy()) {
			t.Fatalf("player %d (%s): rebuilt ratings differ from a full recalculation", i, got.Name)
		}
		if got.Overall() != old.Players[i].Overall() || got.PAC() != old.Players[i].PAC() {
			changed++
		}
	}
	if changed == 0 {
		t.Fatal("switching scaled ratings changed no player's ratings; the test is not exercising a rebuild")
	}

	// A later read at the same settings is a plain hit.
	again, _ := GetDataset(id)
	if again != rebuilt || ratingsRebuilds.Load()-startRebuilds != 1 {
		t.Fatal("a read after the rebuild did not reuse the rebuilt version")
	}
}

// TestConcurrentReadsDuringSettingsChanges runs readers while the settings flip back and forth.
// Under -race it proves readers and rebuilds never touch the same memory; without it, a
// concurrent map write would still crash the test binary.
func TestConcurrentReadsDuringSettingsChanges(t *testing.T) {
	id := publishSyntheticDataset(t, 800, 7)
	original := GetUseScaledRatings()
	t.Cleanup(func() { SetUseScaledRatings(original) })

	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				req := httptest.NewRequest(http.MethodGet, "/api/players/"+id+"?include=percentiles&divisionFilter=top5", nil)
				req.Header.Set("Accept", "application/json")
				w := newHeadOnlyRecorder(64)
				playerDataHandler(w, req)
				if w.code != http.StatusOK {
					t.Errorf("load during settings changes returned %d", w.code)
					return
				}
			}
		}()
	}
	for i := range 6 {
		SetUseScaledRatings(i%2 == 0)
		time.Sleep(30 * time.Millisecond)
	}
	close(stop)
	wg.Wait()
}

// Re-enhancing a player must not write into the position slices it shares with a published
// Dataset (and with positionGroupCache).
func TestEnhancementLeavesSharedPositionSlicesAlone(t *testing.T) {
	original := newPlayer(PlayerFields{Name: "A", Club: "C", Position: "D (LC), DM"})
	EnhancePlayerWithCalculations(&original, RoleSetFM24)
	if len(original.ParsedPositions()) == 0 || len(original.PositionGroups()) == 0 {
		t.Fatal("fixture has no positions")
	}
	var wg sync.WaitGroup
	for range 4 {
		again := original // shares the slices
		wg.Go(func() { EnhancePlayerWithCalculations(&again, RoleSetFM24) })
		for _, s := range [][]string{original.ParsedPositions(), original.ShortPositions(), original.PositionGroups()} {
			_ = strings.Join(s, "") // the race detector reports a concurrent write
		}
	}
	wg.Wait()
}
