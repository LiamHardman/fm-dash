package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"testing"
	"time"

	"api/internal/synthplayers"
	pb "api/proto"

	"github.com/klauspost/compress/gzip"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

// waitableStorage is a plain store (no streaming: Dataset objects go through the blob adapter)
// that signals every Store.
type waitableStorage struct {
	mu     sync.Mutex
	data   map[string]DatasetData
	stores map[string]int
	stored chan struct{}
}

func newWaitableStorage() *waitableStorage {
	return &waitableStorage{data: map[string]DatasetData{}, stores: map[string]int{}, stored: make(chan struct{}, 16)}
}

func (s *waitableStorage) Store(datasetID string, data DatasetData) error {
	s.mu.Lock()
	s.data[datasetID] = data
	s.stores[datasetID]++
	s.mu.Unlock()
	s.stored <- struct{}{}
	return nil
}

func (s *waitableStorage) Retrieve(datasetID string) (DatasetData, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, ok := s.data[datasetID]
	if !ok {
		return DatasetData{}, fmt.Errorf("dataset %s not found", datasetID)
	}
	return data, nil
}

func (s *waitableStorage) Delete(datasetID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.data, datasetID)
	return nil
}

func (s *waitableStorage) List() ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slicesCollect(maps.Keys(s.data)), nil
}

func (s *waitableStorage) CleanupOldDatasets(time.Duration, []string) error { return nil }

func slicesCollect(seq func(func(string) bool)) []string {
	var out []string
	for k := range seq {
		out = append(out, k)
	}
	return out
}

func syntheticCSVGz(t *testing.T, n int, seed uint64) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if err := synthplayers.Generate(zw, n, seed); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// duplicateMappingFor returns the file hash mapped to datasetID, if any.
func duplicateMappingFor(datasetID string) (string, bool) {
	hashMapMutex.RLock()
	defer hashMapMutex.RUnlock()
	for hash, id := range fileHashToDatasetMap {
		if id == datasetID {
			return hash, true
		}
	}
	return "", false
}

// assertSamePlayers fails unless got matches want field for field: every JSON-visible field
// (stores, nil versus empty, position slices) and every raw string.
func assertSamePlayers(t *testing.T, want, got []Player) {
	t.Helper()
	if len(want) != len(got) {
		t.Fatalf("%d players, want %d", len(got), len(want))
	}
	bad := 0
	for i := range want {
		wj, err := json.Marshal(&want[i])
		if err != nil {
			t.Fatal(err)
		}
		gj, err := json.Marshal(&got[i])
		if err != nil {
			t.Fatal(err)
		}
		same := bytes.Equal(wj, gj) && want[i].HasRawAttrs() == got[i].HasRawAttrs() &&
			maps.Equal(want[i].RawAttrsCopy(), got[i].RawAttrsCopy())
		if !same {
			if bad++; bad <= 3 {
				t.Errorf("player %d (UID %d) differs:\nwant %s\n got %s\nraw want %v\nraw  got %v",
					i, want[i].UID, wj, gj, want[i].RawAttrsCopy(), got[i].RawAttrsCopy())
			}
		}
	}
	if bad > 0 {
		t.Fatalf("%d of %d players differ", bad, len(want))
	}
}

// uploadAndGet uploads csvGz into a fresh streaming object store and returns the published
// (enriched, persisted) Dataset and the store.
func uploadAndGet(t *testing.T, csvGz []byte) (*Dataset, *budgetObjectStore) {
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
	id := publishCSVGz(t, objects, csvGz)
	ds := datasetCache.peek(id)
	if ds == nil {
		t.Fatal("the uploaded Dataset is not cached")
	}
	return ds, objects
}

// TestStoredDatasetRoundTrip: publish → StoreDataset → OpenDataset gives the published players
// back field for field, raw strings included, on every fixture.
func TestStoredDatasetRoundTrip(t *testing.T) {
	fixtures := map[string][]byte{"synthetic": syntheticCSVGz(t, 1500, 41), "masked": maskedFixtureCSVGz(t)}
	if path := os.Getenv("IMPORT_BENCH_CSV"); path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		fixtures["IMPORT_BENCH_CSV"] = raw
	}
	for name, csvGz := range fixtures {
		t.Run(name, func(t *testing.T) {
			ds, objects := uploadAndGet(t, csvGz)
			if objects.storeCount(ds.ID) != 1 {
				t.Fatalf("the upload stored %d objects, want 1", objects.storeCount(ds.ID))
			}
			opened, err := OpenDataset(context.Background(), ds.ID)
			if err != nil {
				t.Fatal(err)
			}
			if opened.Currency != ds.Currency || opened.RatingsVersion != ds.RatingsVersion {
				t.Fatalf("currency %q version %q, want %q %q", opened.Currency, opened.RatingsVersion, ds.Currency, ds.RatingsVersion)
			}
			assertSamePlayers(t, ds.Players, opened.Players)
			t.Logf("%d players, object %d bytes", len(ds.Players), len(objects.objects[ds.ID].RawBytes))

			// A stale ratings stamp makes the load recompute the ratings layer, which must give
			// the same fields under unchanged settings.
			stale := *ds
			stale.ID = ds.ID + "-stale"
			stale.RatingsVersion = "stale"
			if err := StoreDataset(context.Background(), &stale); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = storage.Delete(stale.ID) })
			rebuilt, err := OpenDataset(context.Background(), stale.ID)
			if err != nil {
				t.Fatal(err)
			}
			if rebuilt.RatingsVersion != currentRatingsVersion() {
				t.Fatalf("a stale stamp loaded as %q", rebuilt.RatingsVersion)
			}
			assertSamePlayers(t, ds.Players, rebuilt.Players)
		})
	}
}

// TestUploadPersistsOnceAfterPercentiles: an upload persists one object, with percentiles, and
// records its duplicate mapping only once the persist has succeeded.
func TestUploadPersistsOnceAfterPercentiles(t *testing.T) {
	_ = EnsureConfigInitialized(10 * time.Second)
	if memCache == nil {
		InitInMemoryCache()
	}
	backend := newWaitableStorage()
	originalStorage := storage
	storage = CreateProtobufStorage(backend)
	t.Cleanup(func() { storage = originalStorage })
	withDatasetCacheMaxBytes(t, defaultDatasetCacheMaxBytes)

	body, contentType := multipartUpload(t, "save.csv.gz", syntheticCSVGz(t, 400, 7))
	req := httptest.NewRequest(http.MethodPost, "/api/upload", body)
	req.Header.Set("Content-Type", contentType)
	w := newHeadOnlyRecorder(4 << 10)
	uploadHandler(w, req)
	if w.code != http.StatusOK {
		t.Fatalf("upload returned %d: %s", w.code, w.head.String())
	}
	id := extractJSONString(w.head.Bytes(), "datasetId")
	t.Cleanup(func() {
		removeDuplicateMapping(id)
		datasetCache.remove(id)
	})
	select {
	case <-backend.stored:
	case <-time.After(30 * time.Second):
		t.Fatal("timed out waiting for the persist")
	}
	waitForPendingPercentileCalc(id)
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, ok := duplicateMappingFor(id); ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no duplicate mapping after the persist")
		}
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond) // a second persist, if any, would land by now
	backend.mu.Lock()
	stores, stored := backend.stores[id], backend.data[id]
	backend.mu.Unlock()
	if stores != 1 {
		t.Fatalf("the upload stored the Dataset %d times, want once", stores)
	}
	if stored.CurrencySymbol != compactDatasetMarker {
		t.Fatalf("the persisted object is not a compact Dataset (marker %q)", stored.CurrencySymbol)
	}
	opened, err := OpenDataset(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	withPercentiles := 0
	for i := range opened.Players {
		if opened.Players[i].PercentileGroupCount() > 0 {
			withPercentiles++
		}
	}
	if withPercentiles == 0 {
		t.Fatal("the persisted Dataset has no percentiles: it was persisted before they were computed")
	}
}

func multipartUpload(t *testing.T, filename string, content []byte) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("playerFile", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	return &body, mw.FormDataContentType()
}

// failingObjects fails the first fail puts, after the writer has run (as a failed upload of
// a fully streamed object would).
type failingObjects struct {
	*InMemoryStorage
	fail    int
	puts    int
	encoded []int
}

func (f *failingObjects) putDatasetObject(ctx context.Context, id string, write func(io.Writer) error) error {
	f.puts++
	var buf bytes.Buffer
	if err := write(&buf); err != nil {
		return err
	}
	f.encoded = append(f.encoded, buf.Len())
	if f.puts <= f.fail {
		return errors.New("injected PutObject failure")
	}
	return blobDatasetObjects{f.InMemoryStorage}.putDatasetObject(ctx, id, func(w io.Writer) error {
		_, err := w.Write(buf.Bytes())
		return err
	})
}

func (f *failingObjects) openDatasetObject(ctx context.Context, id string) (io.ReadCloser, datasetObjectFormat, error) {
	return blobDatasetObjects{f.InMemoryStorage}.openDatasetObject(ctx, id)
}

// TestFailedPersistIsRetriedAndLeavesNoDuplicateMapping: a failing PutObject is retried by
// re-encoding, twice; a persist that never succeeds leaves no duplicate mapping.
func TestFailedPersistIsRetriedAndLeavesNoDuplicateMapping(t *testing.T) {
	saved := datasetPersistBackoff
	datasetPersistBackoff = []time.Duration{time.Millisecond, time.Millisecond}
	t.Cleanup(func() { datasetPersistBackoff = saved })
	originalStorage := storage
	t.Cleanup(func() { storage = originalStorage })
	players := []Player{{UID: 1, Name: "A"}, {UID: 2, Name: "B"}}

	for _, tc := range []struct {
		name    string
		fail    int
		persist bool
	}{{"recovers on the third attempt", 2, true}, {"fails every attempt", 3, false}} {
		t.Run(tc.name, func(t *testing.T) {
			objects := &failingObjects{InMemoryStorage: CreateInMemoryStorage(), fail: tc.fail}
			storage = objects
			id, hash := "persist-retry-"+fmt.Sprint(tc.fail), "hash-persist-retry-"+fmt.Sprint(tc.fail)
			t.Cleanup(func() { removeDuplicateMapping(id) })
			ds := publishDataset(id, players, "£", RoleSetFM24, currentRatingsVersion())
			err := persistUploadedDataset(context.Background(), ds, hash)
			if objects.puts != 3 || len(objects.encoded) != 3 {
				t.Fatalf("%d attempts encoding %d times, want 3 each", objects.puts, len(objects.encoded))
			}
			if objects.encoded[0] == 0 || objects.encoded[0] != objects.encoded[2] {
				t.Fatalf("the attempts encoded %v bytes: each retry must re-encode the whole object", objects.encoded)
			}
			_, mapped := checkForDuplicateUpload(hash)
			if tc.persist {
				if err != nil || !mapped {
					t.Fatalf("err %v, mapped %v; want the persist to succeed and be mapped", err, mapped)
				}
				opened, err := OpenDataset(context.Background(), id)
				if err != nil {
					t.Fatal(err)
				}
				assertSamePlayers(t, ds.Players, opened.Players)
				return
			}
			if err == nil {
				t.Fatal("a persist that failed every attempt returned no error")
			}
			if mapped {
				t.Fatal("a failed persist left a duplicate mapping to a Dataset that was never stored")
			}
		})
	}
}

// legacyProtobufBytes is a Dataset as the code before impl 07 persisted it.
func legacyProtobufBytes(t testing.TB, ds *Dataset) []byte {
	t.Helper()
	msg, err := (&PlayerDataWithCurrency{Players: ds.Players, CurrencySymbol: ds.Currency}).ToProto(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	b, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(b); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestLegacyObjectsStreamLikeWholeReads: the streaming legacy readers give what the whole-object
// reads they replace gave, from local files (the file backend's streaming open).
func TestLegacyObjectsStreamLikeWholeReads(t *testing.T) {
	ds, _ := uploadAndGet(t, syntheticCSVGz(t, 600, 23))
	dir := t.TempDir()
	local, err := CreateLocalFileStorage(dir)
	if err != nil {
		t.Fatal(err)
	}
	storage = CreateProtobufStorage(local) // uploadAndGet restores the original on cleanup

	pbgz := legacyProtobufBytes(t, ds)
	jsonDoc, err := json.Marshal(DatasetData{Players: ds.Players, CurrencySymbol: ds.Currency})
	if err != nil {
		t.Fatal(err)
	}
	var jsonGz bytes.Buffer
	zw := gzip.NewWriter(&jsonGz)
	_, _ = zw.Write(jsonDoc)
	_ = zw.Close()

	// What the whole-object reads produced: unmarshal everything, then finish as a load did.
	wholeProtobuf := func() []Player {
		raw, err := io.ReadAll(mustGunzip(t, pbgz))
		if err != nil {
			t.Fatal(err)
		}
		var msg pb.DatasetData
		if err := proto.Unmarshal(raw, &msg); err != nil {
			t.Fatal(err)
		}
		d, err := DatasetDataFromProto(context.Background(), &msg)
		if err != nil {
			t.Fatal(err)
		}
		prepareRetrievedPlayers(d.Players, RoleSetFM24)
		return d.Players
	}
	wholeJSON := func() []Player {
		var d DatasetData
		if err := json.Unmarshal(jsonDoc, &d); err != nil {
			t.Fatal(err)
		}
		prepareRetrievedPlayers(d.Players, RoleSetFM24)
		return d.Players
	}
	for _, tc := range []struct {
		ext   string
		data  []byte
		whole func() []Player
	}{
		{datasetExtProtobuf, pbgz, wholeProtobuf},
		{datasetExtJSON, jsonDoc, wholeJSON},
		{datasetExtJSONGzip, jsonGz.Bytes(), wholeJSON},
	} {
		t.Run(tc.ext, func(t *testing.T) {
			id := "legacy-" + strings.ReplaceAll(tc.ext[1:], ".", "-")
			if err := os.WriteFile(filepath.Join(dir, id+tc.ext), tc.data, 0o600); err != nil {
				t.Fatal(err)
			}
			opened, err := OpenDataset(context.Background(), id)
			if err != nil {
				t.Fatal(err)
			}
			if opened.Currency != ds.Currency || len(opened.Players) != len(ds.Players) {
				t.Fatalf("currency %q, %d players", opened.Currency, len(opened.Players))
			}
			assertSamePlayers(t, tc.whole(), opened.Players)
		})
	}
}

func mustGunzip(t testing.TB, b []byte) io.Reader {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return zr
}

// TestStoredRecordsResolveKeysByName: a record's keys are names in the header's tables, so a
// process whose registries number them differently (here in the opposite order) reads them
// right.
func TestStoredRecordsResolveKeysByName(t *testing.T) {
	columnKeys.intern("zz remap a") // registered first here: below "zz remap b"
	h := &pb.StoredDatasetHeader{Columns: []string{"zz remap b", "zz remap a"}, PctGroups: []string{"zz remap g"}, PctStats: []string{"zz remap s2", "zz remap s1"}}
	pctStatKeys.intern("zz remap s1")
	d, err := newWireDecoder(h)
	if err != nil {
		t.Fatal(err)
	}
	rec := &pb.StoredPlayer{
		Present:      wireHasAttrs | wireHasStats | wireHasPct | wireHasRaw,
		AttrMask:     []byte{0b11},
		AttrVals:     []byte{5, 255},
		AttrWide:     []int64{300},
		StatMask:     []byte{0b11},
		StatVals:     []float64{1.5, 2.5},
		PctGroupMask: []byte{0b1},
		PctCells:     []byte{0x80, 42}, // absent (-128), then 42
		RawExc:       []*pb.StoredRawEntry{{Col: 2, Val: "x"}, {Key: "zz remap unknown", Val: "y"}},
	}
	var p Player
	if err := d.player(rec, &p); err != nil {
		t.Fatal(err)
	}
	if v, _ := p.Attr("zz remap b"); v != 5 {
		t.Errorf("zz remap b = %d, want 5", v)
	}
	if v, _ := p.Attr("zz remap a"); v != 300 {
		t.Errorf("zz remap a = %d, want 300 (a wide value)", v)
	}
	if v, _ := p.Stat("zz remap b"); v != 1.5 {
		t.Errorf("stat zz remap b = %v, want 1.5", v)
	}
	if v, _ := p.Stat("zz remap a"); v != 2.5 {
		t.Errorf("stat zz remap a = %v, want 2.5", v)
	}
	if v, ok := p.Percentile("zz remap g", "zz remap s1"); !ok || v != 42 {
		t.Errorf("percentile = %v %v, want 42", v, ok)
	}
	if _, ok := p.Percentile("zz remap g", "zz remap s2"); ok {
		t.Error("an absent percentile cell read as present")
	}
	if v, _ := p.RawAttr("zz remap a"); v != "x" {
		t.Errorf("raw zz remap a = %q, want x", v)
	}
	if v, _ := p.RawAttr("zz remap unknown"); v != "y" {
		t.Errorf("raw zz remap unknown = %q, want y", v)
	}
	if _, ok := columnKeys.lookup("zz remap unknown"); ok {
		t.Error("a raw-only key was registered")
	}
}

// TestStoredDatasetRejectsDamage: a damaged object fails to load instead of loading short.
func TestStoredDatasetRejectsDamage(t *testing.T) {
	players := []Player{{UID: 1, Name: "A"}, {UID: 2, Name: "B"}, {UID: 3, Name: "C"}}
	var good bytes.Buffer
	if _, err := writeDatasetStream(&good, publishDataset("damage", players, "£", RoleSetFM24, "v")); err != nil {
		t.Fatal(err)
	}
	if _, err := readDatasetStream(bytes.NewReader(good.Bytes())); err != nil {
		t.Fatalf("the intact object: %v", err)
	}
	truncated := good.Bytes()[:good.Len()-12]
	if _, err := readDatasetStream(bytes.NewReader(truncated)); err == nil {
		t.Error("a truncated object loaded")
	}
	short := publishDataset("damage", players[:2], "£", RoleSetFM24, "v")
	var buf bytes.Buffer
	if _, err := writeDatasetStream(&buf, short); err != nil {
		t.Fatal(err)
	}
	// Rewrite the header to promise three players.
	raw, _ := io.ReadAll(mustGunzip(t, buf.Bytes()))
	var h pb.StoredDatasetHeader
	n, k := protowire.ConsumeVarint(raw)
	if err := proto.Unmarshal(raw[k:k+int(n)], &h); err != nil {
		t.Fatal(err)
	}
	h.PlayerCount = 3
	hb, _ := proto.Marshal(&h)
	forged := append(protowire.AppendVarint(nil, uint64(len(hb))), hb...)
	forged = append(forged, raw[k+int(n):]...)
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	_, _ = zw.Write(forged)
	_ = zw.Close()
	if _, err := readDatasetStream(&gz); !errors.Is(err, errStoredDatasetTruncated) {
		t.Errorf("a header listing more players than the object holds: %v, want %v", err, errStoredDatasetTruncated)
	}
}

// TestStoredPlayerCoversEveryField: every player field survives packing and the record, so a new
// field cannot be silently dropped by Player or by the persisted format.
func TestStoredPlayerCoversEveryField(t *testing.T) {
	stores := map[string]bool{"Attributes": true, "NumericAttributes": true, "PerformanceStatsNumeric": true,
		"PerformancePercentiles": true, "HiddenAttributes": true, "RoleSpecificOveralls": true, "OutOfPossessionRoles": true,
		"Interest": true} // a guess for one club, only ever in the rows of a response
	// The numbers: ones that fit the packed form, ones at its edges, and ones that do not fit.
	for _, base := range []int64{1, 200, 32700, 1 << 40, -1 << 40} {
		var want PlayerFields
		v := reflect.ValueOf(&want).Elem()
		for i := range v.NumField() {
			f, name := v.Field(i), v.Type().Field(i).Name
			switch {
			case stores[name]:
			case name == "Traits":
				f.SetUint(1<<63 | 1<<40 | 5) // more than an int64 holds
			case name == "Appearance":
				f.SetInt(int64(1000 + i))
			case f.Kind() == reflect.String:
				f.SetString("value of " + name)
			case f.Kind() == reflect.Int || f.Kind() == reflect.Int64:
				f.SetInt(base + int64(i))
			case f.Kind() == reflect.Bool:
				f.SetBool(true)
			case f.Type() == reflect.TypeFor[[]string]():
				f.Set(reflect.ValueOf([]string{name, "second"}))
			default:
				t.Fatalf("PlayerFields.%s (%s) is not covered by this test or by player_wire.go", name, f.Type())
			}
		}
		// Nobody has both, and neither is below 0.
		if base == 200 || base < 0 {
			want.ContractDays, want.DaysWithoutClub = 0, int(max(base, -base))
		} else {
			want.DaysWithoutClub = 0
		}
		p := newPlayer(want).WithMaps(PlayerMaps{Attrs: map[string]int{"Acc": 12}})
		p.SetOutOfPossessionRoles([]RoleOverallScore{{RoleName: "DC - Centre-Back - Out of Possession", Score: 71}})
		var buf bytes.Buffer
		if _, err := writeDatasetStream(&buf, publishDataset("fields", []Player{p}, "£", RoleSetFM24, "v")); err != nil {
			t.Fatal(err)
		}
		got, err := readDatasetStream(&buf)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got.players[0].OutOfPossessionRolesCopy(), p.OutOfPossessionRolesCopy()) {
			t.Errorf("out-of-possession roles = %v after the round trip", got.players[0].OutOfPossessionRolesCopy())
		}
		for what, player := range map[string]*Player{"packing": &p, "the round trip": &got.players[0]} {
			var after PlayerFields
			player.fields(&after)
			gv := reflect.ValueOf(after)
			for i := range v.NumField() {
				if name := v.Type().Field(i).Name; !stores[name] && !reflect.DeepEqual(v.Field(i).Interface(), gv.Field(i).Interface()) {
					t.Errorf("Player.%s = %v after %s, want %v", name, gv.Field(i).Interface(), what, v.Field(i).Interface())
				}
			}
		}
	}
}

// TestReadyReportsStorage: GET /api/ready is 503 while storage is unreachable.
func TestReadyReportsStorage(t *testing.T) {
	originalStorage := storage
	t.Cleanup(func() { storage = originalStorage })
	local, err := CreateLocalFileStorage(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		backend StorageInterface
		code    int
	}{
		{"local files", CreateProtobufStorage(local), http.StatusOK},
		{"S3 without a client", CreateProtobufStorage(&S3Storage{initErr: errors.New("bad endpoint")}), http.StatusServiceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			storage = tc.backend
			w := httptest.NewRecorder()
			readyHandler(w, httptest.NewRequest(http.MethodGet, "/api/ready", nil))
			if w.Code != tc.code {
				t.Fatalf("ready returned %d (%s), want %d", w.Code, w.Body.String(), tc.code)
			}
		})
	}
}

// TestStoredDatasetAcceptance checks map ticket 06's acceptance numbers on a real export
// (IMPORT_BENCH_CSV, as gen-csv.mjs writes it): the object's size, the persist's time and heap
// above the published Dataset, and a cold load's time and heap, from the compact object and from
// a legacy .pb.gz.
func TestStoredDatasetAcceptance(t *testing.T) {
	path := os.Getenv("IMPORT_BENCH_CSV")
	if path == "" {
		t.Skip("set IMPORT_BENCH_CSV to a gzipped export (scripts/import-memory-bench/gen-csv.mjs)")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ds, objects := uploadAndGet(t, raw)
	defer debug.SetGCPercent(debug.SetGCPercent(memoryBudgetGOGC))
	const mb = 1 << 20

	object := objects.objects[ds.ID].RawBytes
	t.Logf("object %.1f MB for %d players", float64(len(object))/mb, len(ds.Players))
	if len(object) > 40*mb {
		t.Errorf("object %.1f MB, over 40 MB", float64(len(object))/mb)
	}

	var size int64
	peak, alloc, wall := phase(func() {
		counted := &countingWriter{w: io.Discard}
		if _, err := writeDatasetStream(counted, ds); err != nil {
			t.Error(err)
		}
		size = counted.n
	})
	t.Logf("persist encode: %v, peak %.1f MB above the Dataset, %.0f MB allocated, %d bytes", wall.Round(time.Millisecond), float64(peak)/mb, float64(alloc)/mb, size)
	if wall > 3*time.Second {
		t.Errorf("encode took %v, over 3 s", wall)
	}
	if peak > 50*mb {
		t.Errorf("persist peak %.1f MB above the Dataset, over 50 MB", float64(peak)/mb)
	}

	// Cold loads stream from files, as they stream from S3 in production: the objects are not
	// on the heap (held there, they would also inflate the GC's headroom over the load).
	dir := t.TempDir()
	local, err := CreateLocalFileStorage(dir)
	if err != nil {
		t.Fatal(err)
	}
	id, legacyID := ds.ID, ds.ID+"-legacy"
	if err := os.WriteFile(filepath.Join(dir, id+datasetExtCompact), object, 0o600); err != nil {
		t.Fatal(err)
	}
	legacy := legacyProtobufBytes(t, ds)
	if err := os.WriteFile(filepath.Join(dir, legacyID+datasetExtProtobuf), legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Logf("legacy object %.1f MB", float64(len(legacy))/mb)
	objects.mu.Lock()
	clear(objects.objects)
	objects.mu.Unlock()
	storage = CreateProtobufStorage(local) // uploadAndGet restores the original on cleanup
	datasetCache.clear()
	ds = nil
	for _, tc := range []struct {
		name, id string
		limit    time.Duration
	}{{"compact", id, 5 * time.Second}, {"legacy .pb.gz", legacyID, 0}} {
		var opened *Dataset
		peak, alloc, wall := phase(func() {
			opened, err = OpenDataset(context.Background(), tc.id)
			if err != nil {
				t.Fatal(err)
			}
		})
		before := settledHeap()
		runtime.KeepAlive(opened)
		opened = nil
		final := sub(before, settledHeap())
		t.Logf("cold load from %s: %v, peak %.1f MB, final Dataset %.1f MB, %.0f MB allocated",
			tc.name, wall.Round(time.Millisecond), float64(peak)/mb, float64(final)/mb, float64(alloc)/mb)
		if tc.limit > 0 && wall > tc.limit {
			t.Errorf("cold load from %s took %v, over %v", tc.name, wall, tc.limit)
		}
		if peak > final+100*mb {
			t.Errorf("cold load from %s peaked %.1f MB above the Dataset (%.1f MB), over 100 MB", tc.name, float64(peak-final)/mb, float64(final)/mb)
		}
	}
}
