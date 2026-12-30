package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// withDatasetCacheMaxBytes sets the Dataset cache's bound for one test, starting empty, and
// restores the previous bound (empty) afterwards.
func withDatasetCacheMaxBytes(t *testing.T, n int64) {
	t.Helper()
	previous := datasetCache.stats().MaxBytes
	datasetCache.clear()
	datasetCache.setMaxBytes(n)
	t.Cleanup(func() {
		datasetCache.clear()
		datasetCache.setMaxBytes(previous)
	})
}

// TestDatasetSizeIsNotBelowRealHeap loads a Dataset the way a cold load does (decode from
// storage, rate, publish) and checks its counted Size against the heap it really holds: never
// below, and not so far above that the byte bound wastes most of its room.
func TestDatasetSizeIsNotBelowRealHeap(t *testing.T) {
	if testing.Short() {
		t.Skip("heap measurement skipped in -short mode")
	}
	// IMPORT_BENCH_CSV=/path/save.csv.gz measures a real export instead.
	var id string
	if path := os.Getenv("IMPORT_BENCH_CSV"); path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		objects := newBudgetObjectStore()
		originalStorage := storage
		storage = CreateProtobufStorage(objects)
		t.Cleanup(func() { storage = originalStorage })
		withDatasetCacheMaxBytes(t, defaultDatasetCacheMaxBytes)
		id = publishCSVGz(t, objects, raw)
	} else {
		id = publishSyntheticDataset(t, 6000, 11)
	}
	datasetCache.clear()

	before := settledHeap()
	players, currency, err := RetrieveDataset(id)
	if err != nil {
		t.Fatal(err)
	}
	ds := publishDataset(id, players, currency, RoleSetFM24, prepareRetrievedPlayers(players, RoleSetFM24))
	real := sub(settledHeap(), before)
	size := uint64(ds.Size())
	t.Logf("%d players: counted %d B/player, real %d B/player (×%.2f)",
		len(ds.Players), size/uint64(len(ds.Players)), real/uint64(len(ds.Players)), float64(size)/float64(real))
	if size < real {
		t.Errorf("Dataset.Size() %d is below the real heap %d", size, real)
	}
	if size > real*3/2 {
		t.Errorf("Dataset.Size() %d is more than 1.5× the real heap %d: the bound would hold far fewer Datasets than it could", size, real)
	}
	runtime.KeepAlive(ds)
}

func testDataset(id string, n int) *Dataset {
	players := make([]Player, n)
	for i := range players {
		players[i] = Player{UID: int64(i), Name: fmt.Sprintf("Player %d", i)}.WithMaps(PlayerMaps{Raw: map[string]string{"Pac": "12"}})
	}
	return publishDataset(id, players, "£", RoleSetFM24, "v1")
}

func TestDatasetLRUBoundsBytesAndAdmitsTheNewest(t *testing.T) {
	a, b, c := testDataset("a", 100), testDataset("b", 100), testDataset("c", 100)
	one := a.Size()
	lru := newDatasetLRU(2*one + one/2) // room for two

	lru.put(a)
	lru.put(b)
	if lru.get("a") != a { // a is now the most recently used
		t.Fatal("a missing")
	}
	lru.put(c) // evicts b, the least recently used
	if lru.peek("b") != nil || lru.peek("a") != a || lru.peek("c") != c {
		t.Fatalf("eviction order wrong: %+v", lru.stats())
	}
	if st := lru.stats(); st.Datasets != 2 || st.Bytes != a.Size()+c.Size() {
		t.Fatalf("stats %+v", st)
	}

	// A Dataset larger than the bound is still admitted, alone.
	big := testDataset("big", 1000)
	lru.put(big)
	if st := lru.stats(); st.Datasets != 1 || lru.peek("big") != big {
		t.Fatalf("the newest Dataset was not admitted alone: %+v", st)
	}

	// replace swaps only the version it was given; putIfAbsent keeps the cached version.
	newer := testDataset("big", 10)
	lru.replace(testDataset("big", 1), newer)
	if lru.peek("big") != big {
		t.Fatal("replace swapped a version it was not given")
	}
	lru.replace(big, newer)
	if lru.peek("big") != newer || lru.stats().Bytes != newer.Size() {
		t.Fatal("replace did not swap the given version or its size")
	}
	if got := lru.putIfAbsent(testDataset("big", 5)); got != newer {
		t.Fatal("putIfAbsent replaced a cached version")
	}

	lru.remove("big")
	if st := lru.stats(); st.Datasets != 0 || st.Bytes != 0 {
		t.Fatalf("remove left %+v", st)
	}

	// A bound of 0 caches nothing.
	off := newDatasetLRU(0)
	off.put(a)
	if got := off.putIfAbsent(b); got != b || off.peek("a") != nil || off.peek("b") != nil {
		t.Fatal("a 0 bound cached a Dataset")
	}
}

// countingStore wraps a backend, counting Retrieve calls and holding each one open for delay.
type countingStore struct {
	StorageInterface
	delay     time.Duration
	retrieves atomic.Int64
}

func (s *countingStore) Retrieve(id string) (DatasetData, error) {
	s.retrieves.Add(1)
	time.Sleep(s.delay)
	return s.StorageInterface.Retrieve(id)
}

// TestOverlappingColdLoadsShareOneRetrieve: with caching off, two loads of the same Dataset
// that overlap still read storage once.
func TestOverlappingColdLoadsShareOneRetrieve(t *testing.T) {
	id := publishSyntheticDataset(t, 500, 13)
	inner := storage.(*ProtobufStorage).backend
	counting := &countingStore{StorageInterface: inner, delay: 300 * time.Millisecond}
	storage.(*ProtobufStorage).backend = counting
	t.Cleanup(func() { storage.(*ProtobufStorage).backend = inner })
	withDatasetCacheMaxBytes(t, 0)

	var wg sync.WaitGroup
	results := make([]*Dataset, 2)
	for i := range 2 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ds, ok := GetDataset(id)
			if !ok {
				t.Error("load failed")
			}
			results[i] = ds
		}(i)
	}
	wg.Wait()
	if got := counting.retrieves.Load(); got != 1 {
		t.Fatalf("two overlapping cold loads read storage %d times, want 1", got)
	}
	if results[0] != results[1] {
		t.Fatal("the overlapping loads got different Datasets")
	}
	if datasetCache.stats().Datasets != 0 {
		t.Fatal("a 0 bound kept the loaded Dataset")
	}
	// Caching off: a later load reads storage again.
	if _, ok := GetDataset(id); !ok || counting.retrieves.Load() != 2 {
		t.Fatalf("a later load with caching off did not read storage (retrieves %d)", counting.retrieves.Load())
	}
}

// TestMemCacheEntriesAreNotUndercounted fills memCache through the handlers that use it, then
// frees each entry and checks the heap that freeing it returns is not more than the size the
// entry was counted at (the old estimateSize counted unknown types, such as a []Player, as 64 B).
func TestMemCacheEntriesAreNotUndercounted(t *testing.T) {
	if testing.Short() {
		t.Skip("heap measurement skipped in -short mode")
	}
	id := publishSyntheticDataset(t, 3000, 17)
	ds, _ := GetDataset(id)
	InitInMemoryCache()
	var division, nation string
	for i := range ds.Players {
		if ds.Players[i].Division() != "" && ds.Players[i].Nationality() != "" {
			division, nation = ds.Players[i].Division(), ds.Players[i].Nationality()
			break
		}
	}
	for _, target := range []struct {
		h    http.HandlerFunc
		path string
	}{
		{leaguesHandler, "/api/leagues/" + id},
		{divisionsHandler, "/api/divisions/" + id},
		{teamsHandler, "/api/teams/" + id + "/" + url.PathEscape(division)},
		{topTeamsHandler, "/api/top-teams/" + id + "?limit=50"},
		{nationsSummaryHandler, "/api/nations-summary/" + id},
		{nationTopPlayersHandler, "/api/nation-top-players/" + id + "/" + url.PathEscape(nation) + "?limit=100"},
		{performanceDataHandler, "/api/performance/" + id},
	} {
		w := newHeadOnlyRecorder(256)
		target.h(w, httptest.NewRequest(http.MethodGet, target.path, nil))
		if w.code >= 400 {
			t.Fatalf("%s: HTTP %d %s", target.path, w.code, w.head.String())
		}
	}

	memCache.mutex.Lock()
	keys := make([]string, 0, len(memCache.items))
	for k := range memCache.items {
		keys = append(keys, k)
	}
	memCache.mutex.Unlock()
	if len(keys) < 6 {
		t.Fatalf("only %d memCache entries after the handlers ran: %v", len(keys), keys)
	}
	const noise = 32 << 10 // heap measurement noise for small entries
	for _, k := range keys {
		memCache.mutex.Lock()
		node := memCache.items[k]
		memCache.mutex.Unlock()
		value, counted := node.Value.Value, node.Value.Size
		deleteFromMemCache(k)
		node = nil
		held := settledHeap()
		runtime.KeepAlive(value)
		real := sub(held, settledHeap())
		t.Logf("%-60s counted %9d real %9d", k, counted, real)
		if int64(real) > counted+noise {
			t.Errorf("memCache entry %s counted at %d bytes holds %d", k, counted, real)
		}
	}
}
