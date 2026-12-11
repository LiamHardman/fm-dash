package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
)

// uploadEcho uploads csvGz through uploadHandler and returns the whole response body, once the
// Dataset has been persisted (so a second upload of the same file is a duplicate).
func uploadEcho(t *testing.T, objects *budgetObjectStore, csvGz []byte) []byte {
	t.Helper()
	body, contentType := multipartUpload(t, "save.csv.gz", csvGz)
	req := httptest.NewRequest(http.MethodPost, "/api/upload", body)
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	uploadHandler(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("upload returned %d: %.300s", w.Code, w.Body.String())
	}
	id := extractJSONString(w.Body.Bytes(), "datasetId")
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
	for {
		if _, ok := duplicateMappingFor(id); ok || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	return w.Body.Bytes()
}

func listTestStorage(t *testing.T) *budgetObjectStore {
	t.Helper()
	_ = EnsureConfigInitialized(10 * time.Second)
	if memCache == nil {
		InitInMemoryCache()
	}
	objects := newBudgetObjectStore()
	originalStorage := storage
	storage = CreateProtobufStorage(objects)
	t.Cleanup(func() { storage = originalStorage })
	withDatasetCacheMaxBytes(t, defaultDatasetCacheMaxBytes)
	return objects
}

// TestUploadEchoKeepsItsShape: the streamed upload echo is the JSON value the buffered echo was
// (players with the upload defaults, no percentiles), plus rawAttributes and attributeFormats;
// and the raw text rebuilds from it exactly.
func TestUploadEchoKeepsItsShape(t *testing.T) {
	objects := listTestStorage(t)
	body := uploadEcho(t, objects, maskedFixtureCSVGz(t))
	id := extractJSONString(body, "datasetId")
	ds, ok := GetDataset(id)
	if !ok {
		t.Fatal("Dataset gone")
	}

	// The echo as it was built before impl 09: shallow copies with processBasicPlayerData's
	// defaults, marshalled whole. The upload's Dataset had no percentiles yet.
	old := make([]Player, len(ds.Players))
	for i := range ds.Players {
		old[i] = ds.Players[i]
		old[i].ClearPercentiles()
		basicEchoPlayer(&old[i])
	}
	want, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Players          []map[string]any               `json:"players"`
		AttributeFormats map[string]listAttributeFormat `json:"attributeFormats"`
		PlayerCount      int                            `json:"playerCount"`
		PercentilesReady *bool                          `json:"percentilesReady"`
		Roles            []string                       `json:"roles"`
		ParseCounts      *ParseCounts                   `json:"parseCounts"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if got.AttributeFormats == nil || got.PlayerCount != len(ds.Players) || got.PercentilesReady == nil || len(got.Roles) == 0 || got.ParseCounts == nil {
		t.Fatalf("envelope incomplete: %.300s", body)
	}
	for _, p := range got.Players {
		delete(p, "rawAttributes")
	}
	var wantPlayers []map[string]any
	if err := json.Unmarshal(want, &wantPlayers); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Players, wantPlayers) {
		t.Fatal("the streamed echo's players differ from the buffered echo's")
	}

	rebuilt := rebuildListAttributes(t, body)
	for i := range ds.Players {
		if want := ds.Players[i].RawAttrsCopy(); len(want) > 0 && !reflect.DeepEqual(rebuilt[i], want) {
			t.Fatalf("player %d: rebuilt %v, want %v", i, rebuilt[i], want)
		}
	}
}

// TestDuplicateUploadEchoesTheDataset: uploading a persisted file again answers with that
// Dataset's echo, so the client needs no load (map 09 decision 5).
func TestDuplicateUploadEchoesTheDataset(t *testing.T) {
	objects := listTestStorage(t)
	csvGz := syntheticCSVGz(t, 300, 7)
	first := uploadEcho(t, objects, csvGz)
	id := extractJSONString(first, "datasetId")

	body, contentType := multipartUpload(t, "save.csv.gz", csvGz)
	req := httptest.NewRequest(http.MethodPost, "/api/upload", body)
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	uploadHandler(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("duplicate upload returned %d", w.Code)
	}
	var echo struct {
		DatasetID        string            `json:"datasetId"`
		Message          string            `json:"message"`
		Players          []json.RawMessage `json:"players"`
		Roles            []string          `json:"roles"`
		PlayerCount      int               `json:"playerCount"`
		PercentilesReady bool              `json:"percentilesReady"`
		AttributeFormats map[string]any    `json:"attributeFormats"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &echo); err != nil {
		t.Fatal(err)
	}
	if echo.DatasetID != id || len(echo.Players) != 300 || echo.PlayerCount != 300 || len(echo.Roles) == 0 || !echo.PercentilesReady || echo.AttributeFormats == nil {
		t.Fatalf("duplicate echo: id %s (want %s), %d players, count %d, %d roles, ready %v", echo.DatasetID, id, len(echo.Players), echo.PlayerCount, len(echo.Roles), echo.PercentilesReady)
	}
	if !bytes.Contains(w.Body.Bytes(), []byte(`"performancePercentiles":{}`)) {
		t.Error("the duplicate echo should carry no percentiles, as a fresh upload's does not")
	}
}

// TestPlayerListRevalidates: an unchanged revisit gets a 304 with no body (also through the
// gzip middleware); another query, or a new version of the Dataset, gets the list.
func TestPlayerListRevalidates(t *testing.T) {
	objects := listTestStorage(t)
	id := extractJSONString(uploadEcho(t, objects, syntheticCSVGz(t, 200, 3)), "datasetId")
	handler := CompressionMiddleware(http.HandlerFunc(playerDataHandler))
	get := func(query, etag string, compressed bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/players/"+id+query, nil)
		req.Header.Set("Accept", "application/x-protobuf")
		if compressed {
			req.Header.Set("Accept-Encoding", "gzip, deflate, br, zstd")
		}
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}

	first := get("", "", false)
	etag := first.Header().Get("ETag")
	if first.Code != http.StatusOK || etag == "" || first.Header().Get("Cache-Control") != "private, no-cache" {
		t.Fatalf("first load: %d, ETag %q, Cache-Control %q", first.Code, etag, first.Header().Get("Cache-Control"))
	}
	for _, compressed := range []bool{false, true} {
		again := get("", etag, compressed)
		if again.Code != http.StatusNotModified || again.Body.Len() != 0 || again.Header().Get("Content-Encoding") != "" {
			t.Fatalf("revisit (compressed %v): %d, %d body bytes, Content-Encoding %q", compressed, again.Code, again.Body.Len(), again.Header().Get("Content-Encoding"))
		}
	}
	if other := get("?minAge=20", etag, false); other.Code != http.StatusOK || other.Header().Get("ETag") == etag {
		t.Fatalf("another query: %d, same ETag %v", other.Code, other.Header().Get("ETag") == etag)
	}
	if busted := get("?clear_cache=true", etag, false); busted.Code != http.StatusOK {
		t.Fatalf("clear_cache revisit: %d", busted.Code)
	}

	// A new version of the Dataset (here a republish) changes the ETag.
	ds, _ := GetDataset(id)
	publishPlayers(id, ds.Players, ds.Currency)
	if after := get("", etag, false); after.Code != http.StatusOK || after.Header().Get("ETag") == etag {
		t.Fatalf("after a republish: %d", after.Code)
	}
}

// TestPlayerListBodiesUseZstd: the two player-list bodies are zstd when the client accepts it
// (small enough for a browser's HTTP cache, so the ETag can work), within an 8 MB window, and
// decode to the identity body; other routes, and clients without zstd, keep gzip.
func TestPlayerListBodiesUseZstd(t *testing.T) {
	objects := listTestStorage(t)
	id := extractJSONString(uploadEcho(t, objects, syntheticCSVGz(t, 200, 3)), "datasetId")
	handler := CompressionMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/players/") && !strings.Contains(strings.TrimPrefix(r.URL.Path, "/api/players/"), "/") {
			playerDataHandler(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	get := func(path, acceptEncoding string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Accept-Encoding", acceptEncoding)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}

	identity := get("/api/players/"+id, "")
	zst := get("/api/players/"+id, "gzip, deflate, br, zstd")
	if zst.Header().Get("Content-Encoding") != "zstd" {
		t.Fatalf("list with zstd accepted: Content-Encoding %q", zst.Header().Get("Content-Encoding"))
	}
	dec, err := zstd.NewReader(bytes.NewReader(zst.Body.Bytes()), zstd.WithDecoderMaxWindow(8<<20))
	if err != nil {
		t.Fatal(err)
	}
	defer dec.Close()
	plain, err := io.ReadAll(dec)
	if err != nil {
		t.Fatalf("decoding within an 8 MB window: %v", err)
	}
	if !bytes.Equal(plain, identity.Body.Bytes()) {
		t.Fatalf("zstd body decodes to %d bytes, identity is %d", len(plain), identity.Body.Len())
	}

	for _, c := range []struct{ path, accept, want string }{
		{"/api/players/" + id, "gzip", "gzip"},
		{"/api/players/" + id, "gzip, zstd;q=0", "gzip"},
		{"/api/players/" + id + "/roles", "gzip, zstd", "gzip"},
		{"/api/roles", "gzip, zstd", "gzip"},
		{"/api/roles", "zstd", ""},
	} {
		if got := get(c.path, c.accept).Header().Get("Content-Encoding"); got != c.want {
			t.Errorf("%s with Accept-Encoding %q: Content-Encoding %q, want %q", c.path, c.accept, got, c.want)
		}
	}
}

func TestAcceptsEncoding(t *testing.T) {
	for _, c := range []struct {
		header, coding string
		want           bool
	}{
		{"gzip, deflate, br, zstd", "zstd", true},
		{"gzip, deflate, br, zstd", "gzip", true},
		{"gzip;q=0.5, zstd;q=0", "zstd", false},
		{"gzip;q=0.5, zstd;q=0.0", "zstd", false},
		{"gzip;q=0.5, zstd;q=0.1", "zstd", true},
		{"GZIP", "gzip", true},
		{"x-gzip", "gzip", false},
		{"", "gzip", false},
	} {
		if got := acceptsEncoding(c.header, c.coding); got != c.want {
			t.Errorf("acceptsEncoding(%q, %q) = %v, want %v", c.header, c.coding, got, c.want)
		}
	}
}

// TestPlayerListStopsWhenCancelled: the encoder checks the request's context before each player.
func TestPlayerListStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out bytes.Buffer
	o := &jsonObjectWriter{w: &out}
	o.players(ctx, "players", playerList{players: make([]Player, 3)})
	if err := o.close(); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
	if bytes.Contains(out.Bytes(), []byte(`"uid"`)) {
		t.Fatalf("wrote players after cancellation: %s", out.String())
	}
}

// TestJSRendersStat: stats whose JavaScript toFixed rendering could differ from strconv's are
// never left to the reader.
func TestJSRendersStat(t *testing.T) {
	rule := func(dec int) uint32 { return uint32(fmtDecSet | dec<<fmtDecShift) }
	for _, c := range []struct {
		x    float64
		dec  int
		want bool
	}{
		{56, 0, true}, {0.75, 2, true}, {1.005, 2, true}, {1234.5, 1, true}, {7.1, 2, true},
		{0.5, 0, false}, {2.5, 0, false}, {-2.5, 0, false}, {0.125, 2, false}, // exact ties
		{math.Copysign(0, -1), 2, false}, {1e21, 0, false}, {math.NaN(), 1, false}, {math.Inf(1), 0, false},
	} {
		if got := jsRendersStat(c.x, rule(c.dec)); got != c.want {
			t.Errorf("jsRendersStat(%v, %d decimals) = %v, want %v", c.x, c.dec, got, c.want)
		}
	}
	if jsRendersStat(56, 0) {
		t.Error("a stat with no format must never be left to the reader")
	}
}

// TestAppendJSONString matches encoding/json's string encoding, apart from HTML escaping.
func TestAppendJSONString(t *testing.T) {
	for _, s := range []string{"", "plain", `q"uo\te`, "tab\tnl\ncr\rbell\a", "Ünïcödé ✓", "bad\xffutf8", "<&>"} {
		var back string
		if err := json.Unmarshal(appendJSONString(nil, s), &back); err != nil {
			t.Fatalf("%q: %v", s, err)
		}
		var want string
		b, _ := json.Marshal(s)
		_ = json.Unmarshal(b, &want)
		if back != want {
			t.Errorf("%q decodes to %q, want %q", s, back, want)
		}
	}
}
