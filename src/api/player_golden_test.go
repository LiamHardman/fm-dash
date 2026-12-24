package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"api/internal/synthplayers"
)

// The golden hashes of the player responses. The Player representation work
// (.scratch/import-memory-impl, impl 05 and 06) must keep the wire format byte-identical, so
// these change only with a deliberate response-shape change (impl 09). Regenerate with
// GOLDEN_UPDATE=1, which also writes the responses to GOLDEN_DIR (default: the test's temp
// dir) for diffing.
//
// "json" is the list without what impl 09 added (rawAttributes, attributeFormats): unchanged
// since impl 05, so every field the list sent before is sent unchanged (the hashes moved once
// more, when the synthetic export gained the contract, condition, sharpness and team columns, and
// when MBR gained the PA-based potential modifier, and when the card stats were fitted to real
// cards, see card_stats.go). "list" is the whole
// list as sent. The protobuf list was retired in impl 09.
var playerResponseGolden = map[string]string{
	"synthetic/json": "a1d3cc5fa027c35c5da5c451cd9c4351a9fa9eb7503374f076f1e79d363c4b19", // 4,568,439 bytes
	"synthetic/list": "a19dbd74e674208c4e8e4d1984304baecd2bdc5aa56807ae426e00b474ee1889", // 4,723,353 bytes
	"masked/json":    "24bc86e15938959f1498503543a131b148761d4b413146fca9a59e008d1edf29", // 121,724 bytes
	"masked/list":    "57a7634cd586b104be9a7307e4f42799d933d808d7997f3ac365b951b2480bfe", // 127,485 bytes
}

// maskedFixtureCSVGz builds a small export in which attributes are masked the ways scouted
// exports mask them: ranges ("8-12"), a dash, and an empty cell.
func maskedFixtureCSVGz(t *testing.T) []byte {
	t.Helper()
	var plain bytes.Buffer
	if err := synthplayers.Generate(&plain, 40, 23); err != nil {
		t.Fatal(err)
	}
	r := csv.NewReader(&plain)
	r.Comma = ';'
	rows, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[h] = i
	}
	masks := []string{"8-12", "-", "", "15-18", "1-20"}
	for r, row := range rows[1:] {
		for j, name := range []string{"Passing", "Finishing", "Pace", "Decisions", "Strength", "Handling"} {
			i, ok := col[name]
			if !ok {
				t.Fatalf("fixture has no %q column", name)
			}
			if (r+j)%3 == 0 {
				row[i] = masks[(r+j)%len(masks)]
			}
		}
	}
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	w := csv.NewWriter(zw)
	w.Comma = ';'
	if err := w.WriteAll(rows); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return gz.Bytes()
}

// playerResponses uploads csvGz and returns the player list response, and the Dataset it was
// served from.
func playerResponses(t *testing.T, csvGz []byte) ([]byte, *Dataset) {
	t.Helper()
	objects := newBudgetObjectStore()
	originalStorage := storage
	storage = CreateProtobufStorage(objects)
	t.Cleanup(func() { storage = originalStorage })
	withDatasetCacheMaxBytes(t, defaultDatasetCacheMaxBytes)
	if memCache == nil {
		InitInMemoryCache()
	}
	id := publishCSVGz(t, objects, csvGz)

	get := func(accept string) []byte {
		req := httptest.NewRequest(http.MethodGet, "/api/players/"+id, nil)
		req.Header.Set("Accept", accept)
		w := httptest.NewRecorder()
		playerDataHandler(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("%s load returned %d: %s", accept, w.Code, w.Body.String())
		}
		if ct := w.Header().Get("Content-Type"); ct != "application/json" {
			t.Fatalf("%s load answered %s", accept, ct)
		}
		return w.Body.Bytes()
	}
	body := get("application/json")
	if !bytes.Equal(get("application/x-protobuf"), body) {
		t.Fatal("a protobuf Accept gets a different list than JSON")
	}
	ds, ok := GetDataset(id)
	if !ok {
		t.Fatal("Dataset gone")
	}
	return body, ds
}

// listWithoutRawText removes what impl 09 added to the player list (each player's trailing
// rawAttributes and the envelope's attributeFormats), byte for byte, leaving the list as it was
// written before.
func listWithoutRawText(t *testing.T, body []byte) []byte {
	t.Helper()
	var env struct {
		Players          []json.RawMessage `json:"players"`
		CurrencySymbol   json.RawMessage   `json:"currencySymbol"`
		AttributeFormats json.RawMessage   `json:"attributeFormats"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatal(err)
	}
	if env.AttributeFormats == nil {
		t.Fatal("no attributeFormats")
	}
	out := []byte(`{"players":[`)
	for i, p := range env.Players {
		if i > 0 {
			out = append(out, ',')
		}
		if k := bytes.LastIndex(p, []byte(`,"rawAttributes":{`)); k >= 0 {
			var raw map[string]*string
			if err := json.Unmarshal(p[k+len(`,"rawAttributes":`):len(p)-1], &raw); err != nil {
				t.Fatalf("player %d: rawAttributes is not the last field: %v", i, err)
			}
			p = append(p[:k:k], '}')
		}
		out = append(out, p...)
	}
	out = append(out, `],"currencySymbol":`...)
	return append(append(out, env.CurrencySymbol...), '}')
}

// rebuildListAttributes rebuilds each player's raw attribute text from a player list, the way
// the frontend does (src/utils/playerAttributes.js): stats rendered with attributeFormats
// (String(v) without one), then numeric attributes as String(v), then rawAttributes applied.
func rebuildListAttributes(t *testing.T, body []byte) []map[string]string {
	t.Helper()
	var env struct {
		Players []struct {
			NumericAttributes       map[string]int     `json:"numericAttributes"`
			PerformanceStatsNumeric map[string]float64 `json:"performanceStatsNumeric"`
			RawAttributes           map[string]*string `json:"rawAttributes"`
		} `json:"players"`
		AttributeFormats map[string]listAttributeFormat `json:"attributeFormats"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatal(err)
	}
	out := make([]map[string]string, len(env.Players))
	for i, p := range env.Players {
		m := map[string]string{}
		for k, x := range p.PerformanceStatsNumeric {
			if f, ok := env.AttributeFormats[k]; ok {
				r := uint32(fmtDecSet | f.Decimals<<fmtDecShift)
				if f.Percent {
					r |= fmtPct
				}
				if f.Commas {
					r |= fmtComma
				}
				m[k] = string(appendStatText(nil, x, r))
			} else {
				m[k] = "\x00unformatted" // String(v) in JavaScript: never trusted to match
			}
		}
		for k, v := range p.NumericAttributes {
			m[k] = strconv.Itoa(v)
		}
		for k, v := range p.RawAttributes {
			if v == nil {
				delete(m, k)
			} else {
				m[k] = *v
			}
		}
		out[i] = m
	}
	return out
}

func TestPlayerResponsesMatchGolden(t *testing.T) {
	var synth bytes.Buffer
	zw := gzip.NewWriter(&synth)
	if err := synthplayers.Generate(zw, 1500, 29); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	fixtures := map[string][]byte{"synthetic": synth.Bytes(), "masked": maskedFixtureCSVGz(t)}

	update := os.Getenv("GOLDEN_UPDATE") == "1"
	for name, csvGz := range fixtures {
		body, ds := playerResponses(t, csvGz)

		// Every raw attribute text rebuilds exactly from the list.
		rebuilt := rebuildListAttributes(t, body)
		if len(rebuilt) != len(ds.Players) {
			t.Fatalf("%s: %d players listed, %d in the Dataset", name, len(rebuilt), len(ds.Players))
		}
		for i := range ds.Players {
			want := ds.Players[i].RawAttrsCopy()
			if want == nil {
				want = map[string]string{}
			}
			if !maps.Equal(rebuilt[i], want) {
				t.Fatalf("%s player %d: rebuilt raw text %v, want %v", name, i, rebuilt[i], want)
			}
		}

		for kind, b := range map[string][]byte{"json": listWithoutRawText(t, body), "list": body} {
			key := name + "/" + kind
			sum := sha256.Sum256(b)
			got := hex.EncodeToString(sum[:])
			if update {
				dir := os.Getenv("GOLDEN_DIR")
				if dir == "" {
					dir = t.TempDir()
				}
				path := filepath.Join(dir, name+"."+kind)
				if err := os.WriteFile(path, b, 0o600); err != nil {
					t.Fatal(err)
				}
				t.Logf("%q: %q, // %d bytes, written to %s", key, got, len(b), path)
				continue
			}
			if want := playerResponseGolden[key]; got != want {
				t.Errorf("%s response changed: sha256 %s, golden %s (%d bytes); rerun with GOLDEN_UPDATE=1 to inspect", key, got, want, len(b))
			}
		}
	}
}
