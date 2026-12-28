package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

const careerTestDataset = "0b5d6c7e-1f2a-4b3c-9d8e-7f6a5b4c3d2e"

func careerTestDoc(players string) string {
	return `{"version":1,"fields":["year","kind","club","teamSlot","starts","subs","goals","assists","minutes","ratingSum","rated"],` +
		`"clubs":["Levski Karlovo","Belasitsa","Bulgaria"],"players":{` + players + `}}`
}

const careerTestPlayers = `"2000492730":[[2046,7,0,1,35,3,11,9,3139,2615,37],[2047,7,1,1,24,0,3,5,2126,1640,24],[2048,8,2,0,2,1,0,0,200,0,0]],` +
	`"77":[[0,7,-1,0,1,0,0,0,90,70,1]]`

func TestParseCareerHistory(t *testing.T) {
	h, err := parseCareerHistory([]byte(careerTestDoc(careerTestPlayers)))
	if err != nil {
		t.Fatalf("parseCareerHistory() error = %v", err)
	}
	if len(h.Clubs) != 3 || len(h.Players) != 2 {
		t.Fatalf("got %d clubs and %d players", len(h.Clubs), len(h.Players))
	}
	seasons := h.Players[2000492730]
	if len(seasons) != 3 || seasons[1][cfStarts] != 24 || seasons[1][cfClub] != 1 || seasons[2][cfKind] != careerKindInternational {
		t.Fatalf("seasons = %v", seasons)
	}

	rows := careerSeasonResponses(h, 2000492730)
	if rows[1].Club != "Belasitsa" || rows[1].Apps != 24 || rows[1].AverageRating == nil || *rows[1].AverageRating != 6.83 {
		t.Errorf("response row = %+v", rows[1])
	}
	if !rows[0].WithFriendlies {
		t.Error("seasons of the old version are not said to count friendlies")
	}
	if !rows[2].International || rows[2].AverageRating != nil {
		t.Errorf("international row = %+v", rows[2])
	}
	current := careerSeasonResponses(h, 77)[0]
	if !current.Current || current.Club != "" {
		t.Errorf("current-season row = %+v", current)
	}
}

func TestParseCareerHistoryRejects(t *testing.T) {
	cases := map[string]string{
		"version":          strings.Replace(careerTestDoc(careerTestPlayers), `"version":1`, `"version":3`, 1),
		"fields":           strings.Replace(careerTestDoc(careerTestPlayers), `"rated"]`, `"rating"]`, 1),
		"club index":       careerTestDoc(`"1":[[2046,7,3,1,0,0,0,0,0,0,0]]`),
		"short row":        careerTestDoc(`"1":[[2046,7,0,1,0,0,0,0,0,0]]`),
		"negative count":   careerTestDoc(`"1":[[2046,7,0,1,-2,0,0,0,0,0,0]]`),
		"fraction":         careerTestDoc(`"1":[[2046,7,0,1,1.5,0,0,0,0,0,0]]`),
		"kind":             careerTestDoc(`"1":[[2046,9,0,1,0,0,0,0,0,0,0]]`),
		"year":             careerTestDoc(`"1":[[1700,7,0,1,0,0,0,0,0,0,0]]`),
		"key":              careerTestDoc(`"abc":[]`),
		"duplicate player": careerTestDoc(`"1":[],"1":[]`),
		"players first":    `{"players":{},"version":1}`,
		"no players":       strings.Replace(careerTestDoc(""), `,"players":{}`, ``, 1),
		"trailing data":    careerTestDoc(careerTestPlayers) + `{}`,
		"not an object":    `[]`,
		"not json":         `{"version":`,
	}
	for name, doc := range cases {
		if _, err := parseCareerHistory([]byte(doc)); err == nil {
			t.Errorf("%s: parseCareerHistory() accepted %s", name, doc)
		}
	}
}

func careerTestProgressDoc(progress string) string {
	return strings.Replace(careerTestDoc(careerTestPlayers), `"players":{`, `"progress":`+progress+`,"players":{`, 1)
}

const careerTestProgress = `{"attributes":["passing","pace"],"end":"2048-06","players":{"77":[[60,41],[63,44]]}}`

func TestCareerHistoryProgressRoundTrip(t *testing.T) {
	h, err := parseCareerHistory([]byte(careerTestProgressDoc(careerTestProgress)))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := encodeCareerHistory(h)
	if err != nil {
		t.Fatal(err)
	}
	inflated, err := inflateCareerHistory(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if h, err = parseCareerHistory(inflated); err != nil {
		t.Fatal(err)
	}
	if len(h.Players) != 2 {
		t.Errorf("got %d players", len(h.Players))
	}
	got := progressResponse(h, 77)
	if got == nil || got.End != "2048-06" || len(got.Snapshots) != 2 || got.Snapshots[1][1] != 44 {
		t.Errorf("progress = %+v", got)
	}
	if other := progressResponse(h, 2000492730); other != nil {
		t.Errorf("progress of another club's player = %+v", other)
	}
}

func TestParseCareerHistoryRejectsBadProgress(t *testing.T) {
	cases := map[string][2]string{
		"attribute name": {`"pace"`, `"<b>"`},
		"month":          {`2048-06`, `2048-13`},
		"short snapshot": {`[63,44]`, `[63]`},
		"value too low":  {`[63,44]`, `[63,0]`},
		"value too high": {`[63,44]`, `[63,126]`},
		"fraction":       {`[63,44]`, `[63,4.5]`},
		"player key":     {`"77"`, `"abc"`},
		"no attributes":  {`["passing","pace"]`, `[]`},
	}
	for name, swap := range cases {
		doc := careerTestProgressDoc(strings.Replace(careerTestProgress, swap[0], swap[1], 1))
		if _, err := parseCareerHistory([]byte(doc)); err == nil {
			t.Errorf("%s: parseCareerHistory() accepted %s", name, doc)
		}
	}
}

func TestEncodeCareerHistoryRoundTrip(t *testing.T) {
	h, err := parseCareerHistory([]byte(careerTestDoc(careerTestPlayers)))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := encodeCareerHistory(h)
	if err != nil {
		t.Fatal(err)
	}
	inflated, err := inflateCareerHistory(encoded)
	if err != nil {
		t.Fatal(err)
	}
	again, err := parseCareerHistory(inflated)
	if err != nil {
		t.Fatalf("re-parse error = %v (%s)", err, inflated)
	}
	if len(again.Players) != 2 || again.Players[2000492730][1] != h.Players[2000492730][1] {
		t.Errorf("round trip lost data: %v", again.Players)
	}
}

// Player 2000492730 has three seasons with appearances: varints of 1..6, with a -3 and a 200.
func careerTestStatsDoc(stats string) string {
	doc := strings.Replace(careerTestDoc(careerTestPlayers), `"version":1`, `"version":2`, 1)
	return strings.Replace(doc, `"players":{`, `"stats":`+stats+`,"players":{`, 1)
}

func careerTestStats(values ...int64) string {
	var packed []byte
	for _, value := range values {
		packed = binary.AppendVarint(packed, value)
	}
	return `{"fields":["shots","xgpHundredths"],"players":{"2000492730":"` + base64.StdEncoding.EncodeToString(packed) + `"}}`
}

func TestCareerHistoryStatsRoundTrip(t *testing.T) {
	h, err := parseCareerHistory([]byte(careerTestStatsDoc(careerTestStats(1, -3, 200, 4, 5, 6))))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := encodeCareerHistory(h)
	if err != nil {
		t.Fatal(err)
	}
	inflated, err := inflateCareerHistory(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if h, err = parseCareerHistory(inflated); err != nil {
		t.Fatal(err)
	}
	rows := careerSeasonResponses(h, 2000492730)
	if rows[0].Stats["xgpHundredths"] != -3 || rows[1].Stats["shots"] != 200 || rows[2].Stats["xgpHundredths"] != 6 {
		t.Errorf("stats = %v %v %v", rows[0].Stats, rows[1].Stats, rows[2].Stats)
	}
	if rows[0].WithFriendlies {
		t.Error("seasons of the new version are said to count friendlies")
	}
	if other := careerSeasonResponses(h, 77)[0].Stats; other != nil {
		t.Errorf("stats of a player without any = %v", other)
	}
}

func TestParseCareerHistoryRejectsBadStats(t *testing.T) {
	cases := map[string]string{
		"too few values":  careerTestStats(1, 2, 3, 4, 5),
		"too many values": careerTestStats(1, 2, 3, 4, 5, 6, 7),
		"value too high":  careerTestStats(1, 2, 3, 4, 5, 1<<40),
		"field name":      strings.Replace(careerTestStats(1, 2, 3, 4, 5, 6), "shots", "<b>", 1),
		"no fields":       `{"fields":[],"players":{}}`,
		"not base64":      `{"fields":["shots"],"players":{"77":"?"}}`,
		"unknown player":  strings.Replace(careerTestStats(1, 2, 3, 4, 5, 6), "2000492730", "5", 1),
	}
	for name, stats := range cases {
		if _, err := parseCareerHistory([]byte(careerTestStatsDoc(stats))); err == nil {
			t.Errorf("%s: parseCareerHistory() accepted %s", name, stats)
		}
	}
}

func TestCareerHistoryTokenIsSingleUse(t *testing.T) {
	token, err := registerCareerHistoryUpload(careerTestDataset)
	if err != nil {
		t.Fatal(err)
	}
	if consumeCareerHistoryToken(careerTestDataset, "wrong") {
		t.Error("a wrong token was accepted")
	}
	if !consumeCareerHistoryToken(careerTestDataset, token) {
		t.Fatal("the issued token was refused")
	}
	if consumeCareerHistoryToken(careerTestDataset, token) {
		t.Error("the token was accepted twice")
	}
}

func TestCareerHistoryHandlerPutGetDelete(t *testing.T) {
	withTempConfigStorage(t)
	cacheCareerHistory(careerTestDataset, nil)

	put := func(token string, body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPut, "/api/career-history/"+careerTestDataset, bytes.NewReader(body))
		req.Header.Set(careerHistoryTokenHeader, token)
		rec := httptest.NewRecorder()
		careerHistoryHandler(rec, req)
		return rec
	}
	get := func(uid string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/career-history/"+careerTestDataset+"/"+uid, nil)
		rec := httptest.NewRecorder()
		careerHistoryHandler(rec, req)
		return rec
	}

	if rec := get("77"); rec.Code != http.StatusNotFound {
		t.Fatalf("GET before upload = %d, want 404", rec.Code)
	}
	if rec := put("no-token", gzipBytes(t, []byte(careerTestDoc(careerTestPlayers)))); rec.Code != http.StatusForbidden {
		t.Fatalf("PUT without a token = %d, want 403", rec.Code)
	}

	token, _ := registerCareerHistoryUpload(careerTestDataset)
	if rec := put(token, []byte("not gzip")); rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT of a bad body = %d, want 400", rec.Code)
	}
	token, _ = registerCareerHistoryUpload(careerTestDataset)
	if rec := put(token, gzipBytes(t, []byte(careerTestDoc(careerTestPlayers)))); rec.Code != http.StatusCreated {
		t.Fatalf("PUT = %d: %s", rec.Code, rec.Body.String())
	}

	// Read back from storage, not the cache: a second replica would.
	cacheCareerHistory(careerTestDataset, nil)
	rec := get("2000492730")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET = %d: %s", rec.Code, rec.Body.String())
	}
	var body CareerHistoryResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.PlayerUID != 2000492730 || len(body.Seasons) != 3 || body.Seasons[0].Club != "Levski Karlovo" {
		t.Errorf("GET body = %+v", body)
	}
	if rec := get("123"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"seasons":[]`) {
		t.Errorf("GET of a player without history = %d %s", rec.Code, rec.Body.String())
	}
	if rec := get("x"); rec.Code != http.StatusBadRequest {
		t.Errorf("GET with a bad UID = %d", rec.Code)
	}

	deleteCareerHistory(careerTestDataset)
	if rec := get("2000492730"); rec.Code != http.StatusNotFound {
		t.Errorf("GET after delete = %d, want 404", rec.Code)
	}
}

func TestCareerHistoryOfTheTeamThenEveryone(t *testing.T) {
	withTempConfigStorage(t)
	cacheCareerHistory(careerTestDataset, nil)
	t.Cleanup(func() { cacheCareerHistory(careerTestDataset, nil) })

	everyone := careerTestDoc(careerTestPlayers)
	team := strings.Replace(careerTestDoc(`"501":[]`), `"version":1,`, `"version":1,"scope":"team",`, 1)
	if !strings.Contains(team, "scope") {
		t.Fatal("the test document has no scope")
	}
	token, _ := registerCareerHistoryUpload(careerTestDataset)
	put := func(doc string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPut, "/api/career-history/"+careerTestDataset, bytes.NewReader(gzipBytes(t, []byte(doc))))
		req.Header.Set(careerHistoryTokenHeader, token)
		rec := httptest.NewRecorder()
		careerHistoryHandler(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("PUT = %d: %s", rec.Code, rec.Body.String())
		}
		var response CareerHistoryStoredResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		token = response.CareerHistoryToken
	}
	get := func(uid string) (CareerHistoryResponse, string) {
		t.Helper()
		cacheCareerHistory(careerTestDataset, nil) // from storage
		rec := httptest.NewRecorder()
		careerHistoryHandler(rec, httptest.NewRequest(http.MethodGet, "/api/career-history/"+careerTestDataset+"/"+uid, nil))
		var response CareerHistoryResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		return response, rec.Header().Get("Cache-Control")
	}

	put(team)
	if hasFullCareerHistory(careerTestDataset) {
		t.Error("the team's careers count as everyone's")
	}
	if got, _ := get("501"); got.TeamOnly {
		t.Error("a player of the team is left out")
	}
	if got, cache := get("2000492730"); !got.TeamOnly || cache != "no-store" {
		t.Errorf("another player: teamOnly %v, Cache-Control %q", got.TeamOnly, cache)
	}
	if token == "" {
		t.Fatal("no token for everyone's careers")
	}

	put(everyone)
	if token != "" {
		t.Error("everyone's careers got yet another token")
	}
	if got, _ := get("2000492730"); got.TeamOnly || len(got.Seasons) != 3 {
		t.Errorf("after everyone's careers: %+v", got)
	}

	// The save again, for the team alone: everyone's careers stay.
	token, _ = registerCareerHistoryUpload(careerTestDataset)
	put(team)
	if !hasFullCareerHistory(careerTestDataset) {
		t.Error("the team's careers replaced everyone's")
	}
	if got, _ := get("2000492730"); len(got.Seasons) != 3 {
		t.Errorf("after importing the team again: %+v", got)
	}
}

func TestUploadIssuesCareerHistoryTokenOnlyForFullImports(t *testing.T) {
	originalStorage := storage
	backend := newWaitableStorage()
	storage = backend
	t.Cleanup(func() { storage = originalStorage })

	csv := saveImportCSV("41;Career player;Career FC;Premier Division;England;M (C);24")
	squad := postSaveImportUpload(t, "career-squad.csv", csv, map[string]string{
		"importPhase": "squad", "echo": "none", "careerHistory": "pending",
	})
	var squadResponse UploadResponse
	if err := json.Unmarshal(squad.Body.Bytes(), &squadResponse); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { datasetCache.remove(squadResponse.DatasetID) })
	if squadResponse.CareerHistoryToken != "" {
		t.Error("a squad upload got a career history token")
	}

	full := postSaveImportUpload(t, "career.csv", csv, map[string]string{
		"replaceDatasetId": squadResponse.DatasetID, "replaceToken": squadResponse.ReplaceToken,
		"echo": "none", "careerHistory": "pending",
	})
	if full.Code != http.StatusOK {
		t.Fatalf("full upload returned %d: %s", full.Code, full.Body.String())
	}
	var fullResponse UploadResponse
	if err := json.Unmarshal(full.Body.Bytes(), &fullResponse); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { removeDuplicateMapping(fullResponse.DatasetID) })
	<-backend.stored
	waitForPendingPercentileCalc(fullResponse.DatasetID)
	if fullResponse.CareerHistoryToken == "" {
		t.Fatal("the full upload got no career history token")
	}
	if !consumeCareerHistoryToken(fullResponse.DatasetID, fullResponse.CareerHistoryToken) {
		t.Error("the issued token does not open the dataset's career history upload")
	}
}

// Manual-gated: CAREER_HISTORY_FILE=career.json.gz go test -run RealCareerHistory -v
// (the gzipped careerJson that src/utils/fmSave/exportSave.js returns for a real save).
func TestRealCareerHistoryFile(t *testing.T) {
	path := os.Getenv("CAREER_HISTORY_FILE")
	if path == "" {
		t.Skip("CAREER_HISTORY_FILE not set")
	}
	compressed, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	started := time.Now()
	inflated, err := inflateCareerHistory(compressed)
	if err != nil {
		t.Fatal(err)
	}
	h, err := parseCareerHistory(inflated)
	if err != nil {
		t.Fatal(err)
	}
	parsed := time.Since(started)
	runtime.GC()
	runtime.ReadMemStats(&after)
	encoded, err := encodeCareerHistory(h)
	if err != nil {
		t.Fatal(err)
	}
	seasons := 0
	for _, s := range h.Players {
		seasons += len(s)
	}
	t.Logf("players=%d seasons=%d clubs=%d parse=%s retained=%.1f MB stored=%.1f MB",
		len(h.Players), seasons, len(h.Clubs), parsed,
		float64(after.HeapAlloc-before.HeapAlloc)/1e6, float64(len(encoded))/1e6)
}
