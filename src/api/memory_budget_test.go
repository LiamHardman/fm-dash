package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"api/internal/synthplayers"
)

// TestMemoryBudget guards the import and first-load memory of a Dataset against regressions.
//
// It runs the real handlers on a synthetic, FM27-shaped export (internal/synthplayers) under
// the production storage path (ProtobufStorage over an object store, the Dataset cache at its
// default bound) and measures each phase the way the import does it in the browser:
//
//	upload   POST /api/upload with a .csv.gz, as SaveImportPage sends it
//	persist  until the one persist (after percentiles) has finished
//	load1    GET /api/players/{id} with Accept: application/x-protobuf, as DatasetPage does;
//	         the upload published the Dataset into the cache, so this is a warm hit
//	cold     the same load after dropping all in-memory state, as after a restart
//
// Each measurement is divided by the player count and checked against memoryBudget
// (memory_budget_limits_test.go), so the limits don't depend on the fixture size. The limits
// ratchet: each implementation ticket of .scratch/import-memory-impl tightens its own line.
//
// It runs in a process of its own. Heap left behind by the package's other tests raises the
// heap size the GC collects at, so inside the suite a phase's peak would include their slack.
//
// MEMORY_BUDGET_PLAYERS overrides the player count (default 20,000).
func TestMemoryBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("memory budget skipped in -short mode")
	}
	if raceEnabled {
		t.Skip("the race detector's own allocations would count against the budget")
	}
	if os.Getenv(memoryBudgetProcess) == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestMemoryBudget$", "-test.v", "-test.timeout=10m")
		cmd.Env = append(os.Environ(), memoryBudgetProcess+"=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("memory budget process: %v\n%s", err, out)
		}
		t.Logf("%s", out)
		return
	}
	n := 20_000
	if v := os.Getenv("MEMORY_BUDGET_PLAYERS"); v != "" {
		parsed, err := strconv.Atoi(v)
		if err != nil || parsed < 1000 {
			t.Fatalf("MEMORY_BUDGET_PLAYERS=%q: want an integer ≥ 1000", v)
		}
		n = parsed
	}
	// Collect often, as production does near GOMEMLIMIT, so peaks track the live set rather
	// than GC timing.
	defer debug.SetGCPercent(debug.SetGCPercent(memoryBudgetGOGC))
	m := runMemoryBudgetScenario(t, n)
	t.Logf("memory budget, %d players:\n%s", n, m.table())

	for _, v := range memoryBudget.check(m) {
		t.Error(v)
	}

	// The Dataset cache owns the only resident copy: load1 is a warm hit, and the heap after
	// persist is at most the cached Dataset plus 100 MB per fm27save.fm-sized import (scaled
	// to this fixture: 100 MB / 112,613 players per player).
	if m.load1Retrieves != 0 {
		t.Errorf("load1 loaded the Dataset from storage %d times; the upload's publication should make it a warm hit", m.load1Retrieves)
	}
	resident := sub(m.residentAfterPersist, m.storedObjectBytes)
	if slack := uint64(100e6 / 112_613 * float64(m.players)); resident > m.cachedDatasetBytes+slack {
		t.Errorf("resident after persist %.1f MB (less %.1f MB of stored objects) is over the cached Dataset (%.1f MB) + %.1f MB",
			float64(resident)/1e6, float64(m.storedObjectBytes)/1e6, float64(m.cachedDatasetBytes)/1e6, float64(slack)/1e6)
	}

	// Self-check: a regression that keeps one more copy of the Dataset must trip the
	// resident line. Inflate the measurement by the measured Dataset copy and re-check.
	inflated := m
	inflated.residentAfterPersist += m.datasetCopyBytes
	if len(memoryBudget.check(inflated)) == 0 {
		t.Errorf("budget did not catch an extra resident Dataset copy (%d B/player): the resident limit is too loose",
			m.datasetCopyBytes/uint64(m.players))
	}
}

// memoryBudgetProcess marks the process TestMemoryBudget starts to measure in.
const memoryBudgetProcess = "MEMORY_BUDGET_PROCESS"

// memoryBudgetGOGC is the GC percentage the budget runs at.
const memoryBudgetGOGC = 25

// memoryMeasurement holds bytes above the phase's starting live heap.
type memoryMeasurement struct {
	players int

	uploadPeak           uint64 // peak heap during POST /api/upload
	persistPeak          uint64 // peak heap from the upload response until the persist finishes
	residentAfterPersist uint64 // live heap kept once the import has settled
	load1Peak            uint64 // peak heap during the first load after the import
	load1Alloc           uint64 // bytes allocated by that load
	coldPeak             uint64 // peak heap during a load after dropping in-memory state
	coldAlloc            uint64
	cachedDatasetBytes   uint64 // the Dataset cache's counted size after persist
	load1Retrieves       int64  // storage loads during load1 (0: a warm hit)
	storedObjectBytes    uint64 // the stand-in object store's objects, part of resident

	uploadWall, persistWall, load1Wall, coldWall time.Duration

	datasetCopyBytes uint64 // live heap of one extra copy of the Dataset, for the self-check
}

func (m memoryMeasurement) table() string {
	var b bytes.Buffer
	pp := func(v uint64) string {
		return fmt.Sprintf("%8.0f B/player %7.1f MB", float64(v)/float64(m.players), float64(v)/1e6)
	}
	fmt.Fprintf(&b, "  upload  peak   %s  %v\n", pp(m.uploadPeak), m.uploadWall.Round(time.Millisecond))
	fmt.Fprintf(&b, "  persist peak   %s  %v\n", pp(m.persistPeak), m.persistWall.Round(time.Millisecond))
	fmt.Fprintf(&b, "  resident       %s\n", pp(m.residentAfterPersist))
	fmt.Fprintf(&b, "  resident Dataset %s  (less stored objects: the resident line)\n", pp(sub(m.residentAfterPersist, m.storedObjectBytes)))
	fmt.Fprintf(&b, "  (cache  counted %s; stored objects %s)\n", pp(m.cachedDatasetBytes), pp(m.storedObjectBytes))
	fmt.Fprintf(&b, "  load1   peak   %s  %v\n", pp(m.load1Peak), m.load1Wall.Round(time.Millisecond))
	fmt.Fprintf(&b, "  load1   alloc  %s\n", pp(m.load1Alloc))
	fmt.Fprintf(&b, "  cold    peak   %s  %v\n", pp(m.coldPeak), m.coldWall.Round(time.Millisecond))
	fmt.Fprintf(&b, "  cold    alloc  %s\n", pp(m.coldAlloc))
	fmt.Fprintf(&b, "  (one Dataset copy %s)\n", pp(m.datasetCopyBytes))
	return b.String()
}

// budgetObjectStore stands in for S3: it keeps each object's bytes. Dataset objects are read as
// a stream over them (as GetObject is); generic reads hand back a copy, as io.ReadAll does.
type budgetObjectStore struct {
	mu      sync.Mutex
	objects map[string]DatasetData
	stores  map[string]int
	changed chan struct{}
}

func newBudgetObjectStore() *budgetObjectStore {
	return &budgetObjectStore{objects: map[string]DatasetData{}, stores: map[string]int{}, changed: make(chan struct{}, 64)}
}

func (s *budgetObjectStore) Store(id string, data DatasetData) error {
	s.mu.Lock()
	s.objects[id] = data
	s.stores[id]++
	s.mu.Unlock()
	select {
	case s.changed <- struct{}{}:
	default:
	}
	return nil
}

func (s *budgetObjectStore) putDatasetObject(_ context.Context, id string, write func(io.Writer) error) error {
	var buf bytes.Buffer
	if err := write(&buf); err != nil {
		return err
	}
	return s.Store(id, DatasetData{RawBytes: bytes.Clone(buf.Bytes()), CurrencySymbol: compactDatasetMarker})
}

func (s *budgetObjectStore) openDatasetObject(_ context.Context, id string) (io.ReadCloser, datasetObjectFormat, error) {
	s.mu.Lock()
	data, ok := s.objects[id]
	s.mu.Unlock()
	if !ok {
		return nil, 0, fmt.Errorf("dataset %s not found", id)
	}
	switch {
	case data.CurrencySymbol == compactDatasetMarker:
		return io.NopCloser(bytes.NewReader(data.RawBytes)), datasetFormatCompact, nil
	case len(data.RawBytes) > 0: // a legacy .pb.gz object
		return io.NopCloser(bytes.NewReader(data.RawBytes)), datasetFormatLegacyProtobuf, nil
	default:
		return blobDatasetObjects{s}.openDatasetObject(context.Background(), id)
	}
}

func (s *budgetObjectStore) Retrieve(id string) (DatasetData, error) {
	s.mu.Lock()
	data, ok := s.objects[id]
	s.mu.Unlock()
	if !ok {
		return DatasetData{}, fmt.Errorf("dataset %s not found", id)
	}
	data.RawBytes = bytes.Clone(data.RawBytes)
	return data, nil
}

func (s *budgetObjectStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.objects, id)
	return nil
}

func (s *budgetObjectStore) List() ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := make([]string, 0, len(s.objects))
	for id := range s.objects {
		ids = append(ids, id)
	}
	return ids, nil
}

func (s *budgetObjectStore) CleanupOldDatasets(time.Duration, []string) error { return nil }

// heldBytes is the heap the stored objects take (in production they live in S3, not the heap).
func (s *budgetObjectStore) heldBytes() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	var b uint64
	for _, d := range s.objects {
		b += uint64(cap(d.RawBytes))
	}
	return b
}

func (s *budgetObjectStore) storeCount(id string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stores[id]
}

// heapSampler polls the live object heap every millisecond and keeps the peak.
type heapSampler struct {
	peak atomic.Uint64
	stop chan struct{}
	done chan struct{}
}

var budgetHeapMetrics = []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}, {Name: "/gc/heap/allocs:bytes"}}

func readHeap() (live, allocated uint64) {
	s := make([]metrics.Sample, len(budgetHeapMetrics))
	copy(s, budgetHeapMetrics)
	metrics.Read(s)
	return s[0].Value.Uint64(), s[1].Value.Uint64()
}

// settledHeap forces collection and returns the live heap.
func settledHeap() uint64 {
	runtime.GC()
	runtime.GC()
	live, _ := readHeap()
	return live
}

func startHeapSampler() *heapSampler {
	h := &heapSampler{stop: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(h.done)
		tick := time.NewTicker(time.Millisecond)
		defer tick.Stop()
		for {
			live, _ := readHeap()
			if live > h.peak.Load() {
				h.peak.Store(live)
			}
			select {
			case <-h.stop:
				return
			case <-tick.C:
			}
		}
	}()
	return h
}

func (h *heapSampler) finish() uint64 {
	close(h.stop)
	<-h.done
	live, _ := readHeap()
	return max(h.peak.Load(), live)
}

// phase measures fn: peak live heap and bytes allocated above the settled heap at its start.
func phase(fn func()) (peak, allocated uint64, wall time.Duration) {
	base := settledHeap()
	_, alloc0 := readHeap()
	h := startHeapSampler()
	start := time.Now()
	fn()
	wall = time.Since(start)
	p := h.finish()
	_, alloc1 := readHeap()
	if p > base {
		peak = p - base
	}
	return peak, alloc1 - alloc0, wall
}

func runMemoryBudgetScenario(t *testing.T, n int) memoryMeasurement {
	t.Helper()
	if err := EnsureConfigInitialized(10 * time.Second); err != nil {
		t.Logf("config: %v (continuing with defaults)", err)
	}
	if memCache == nil {
		InitInMemoryCache()
	}

	// Production storage path: ProtobufStorage over an object store, the Dataset cache at its
	// default bound.
	objects := newBudgetObjectStore()
	originalStorage := storage
	storage = CreateProtobufStorage(objects)
	t.Cleanup(func() { storage = originalStorage })
	withDatasetCacheMaxBytes(t, defaultDatasetCacheMaxBytes)

	var csv bytes.Buffer
	zw := gzip.NewWriter(&csv)
	if err := synthplayers.Generate(zw, n, 1); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("playerFile", "save.csv.gz")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(csv.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	csv = bytes.Buffer{}
	contentType := mw.FormDataContentType()

	m := memoryMeasurement{players: n}
	baseline := settledHeap()
	var datasetID string
	persistStart := time.Time{}

	// The upload response body is discarded as it is written, as a browser would consume it,
	// so the recorder does not add a copy of the response to the measurement.
	m.uploadPeak, _, m.uploadWall = phase(func() {
		req := httptest.NewRequest(http.MethodPost, "/api/upload", bytes.NewReader(body.Bytes()))
		req.Header.Set("Content-Type", contentType)
		w := newHeadOnlyRecorder(4 << 10)
		uploadHandler(w, req)
		persistStart = time.Now()
		if w.code != http.StatusOK {
			t.Fatalf("upload returned %d: %s", w.code, w.head.String())
		}
		var resp struct {
			DatasetID string `json:"datasetId"`
		}
		if err := json.Unmarshal(w.head.Bytes(), &resp); err != nil {
			// The head may be truncated; find the ID in what was kept.
			resp.DatasetID = extractJSONString(w.head.Bytes(), "datasetId")
		}
		datasetID = resp.DatasetID
	})
	body = bytes.Buffer{}
	if datasetID == "" {
		t.Fatal("upload response had no datasetId")
	}
	t.Cleanup(func() {
		removeDuplicateMapping(datasetID)
		datasetCache.remove(datasetID)
	})

	m.persistPeak, _, _ = phase(func() {
		deadline := time.After(5 * time.Minute)
		for objects.storeCount(datasetID) < 1 {
			select {
			case <-objects.changed:
			case <-time.After(100 * time.Millisecond):
			case <-deadline:
				t.Fatal("timed out waiting for the persist")
			}
		}
		waitForPendingPercentileCalc(datasetID)
	})
	m.persistWall = time.Since(persistStart)
	// Let the background goroutines that finished the stores exit before measuring.
	time.Sleep(200 * time.Millisecond)

	m.residentAfterPersist = sub(settledHeap(), baseline)
	m.cachedDatasetBytes = uint64(datasetCache.stats().Bytes)
	m.storedObjectBytes = objects.heldBytes()

	load := func() {
		req := httptest.NewRequest(http.MethodGet, "/api/players/"+datasetID, nil)
		req.Header.Set("Accept", "application/x-protobuf")
		w := newHeadOnlyRecorder(256)
		playerDataHandler(w, req)
		if w.code != http.StatusOK {
			t.Fatalf("load returned %d: %s", w.code, w.head.String())
		}
	}
	retrievesBefore := datasetRetrieves.Load()
	m.load1Peak, m.load1Alloc, m.load1Wall = phase(load)
	m.load1Retrieves = datasetRetrieves.Load() - retrievesBefore

	// Cold: drop every in-memory holder, as a restart would, then load again.
	datasetCache.clear()
	InitInMemoryCache()
	m.coldPeak, m.coldAlloc, m.coldWall = phase(load)

	// One extra Dataset copy, for the self-check.
	data, err := OpenDataset(context.Background(), datasetID)
	if err != nil {
		t.Fatal(err)
	}
	before := settledHeap()
	extra := FastDeepCopyPlayers(data.Players)
	m.datasetCopyBytes = sub(settledHeap(), before)
	runtime.KeepAlive(extra)
	runtime.KeepAlive(data)
	return m
}

func sub(a, b uint64) uint64 {
	if a > b {
		return a - b
	}
	return 0
}

// headOnlyRecorder is an http.ResponseWriter that keeps the status and the first bytes of the
// body and discards the rest.
type headOnlyRecorder struct {
	header http.Header
	code   int
	head   bytes.Buffer
	keep   int
}

func newHeadOnlyRecorder(keep int) *headOnlyRecorder {
	return &headOnlyRecorder{header: http.Header{}, code: http.StatusOK, keep: keep}
}

func (r *headOnlyRecorder) Header() http.Header  { return r.header }
func (r *headOnlyRecorder) WriteHeader(code int) { r.code = code }
func (r *headOnlyRecorder) Write(p []byte) (int, error) {
	if room := r.keep - r.head.Len(); room > 0 {
		r.head.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

var _ io.Writer = (*headOnlyRecorder)(nil)

// extractJSONString finds "key":"value" in a possibly truncated JSON document.
func extractJSONString(doc []byte, key string) string {
	needle := []byte(`"` + key + `":"`)
	i := bytes.Index(doc, needle)
	if i < 0 {
		return ""
	}
	rest := doc[i+len(needle):]
	j := bytes.IndexByte(rest, '"')
	if j < 0 {
		return ""
	}
	return string(rest[:j])
}
