# Performance

How FM-Dash stays fast, and how to measure it. Settings are in [CONFIGURATION.md](CONFIGURATION.md).

## Backend

- **Parsing** uses one worker per CPU core.
- **Datasets are immutable** once published. Handlers share one decoded copy, and an update publishes a new version.
- **Decoded datasets are cached** up to `DATASET_CACHE_MAX_BYTES`, least recently used first out.
- **Aggregates** (leagues, teams, nations, performance) are cached for five minutes. Their keys include the dataset's version (`src/api/derived_cache.go`), so a new version is never hidden by an old entry. Concurrent requests share one computation.
- **Browsers revalidate** with an `ETag` and get `304 Not Modified` while the dataset is unchanged.
- **Player lists are streamed**, so a large list is never held in memory as one JSON document.

### CPU limit

The Go runtime follows the container's CPU limit. Do not set `GOMAXPROCS` to the number of cores: the kernel then stops the whole process for part of each 100 ms, and every request waits. nginx's `worker_processes auto` counts the node's cores as well, so `nginx.conf` sets a number.

### Memory

A full-database save import is the peak. Set `GOMEMLIMIT` below the container's limit, so that the garbage collector works harder before the container is killed. Lower `DATASET_CACHE_MAX_BYTES` on small machines.

`src/api/memory_budget_test.go` fails when an import uses more memory than it should. `src/api/cmd/importbench` measures a whole import.

### Benchmarks

Both scripts hash what they produce: compare the hashes as well as the times. Run them with nothing else busy.

```bash
node scripts/bench-save-parse.mjs save.fm                     # the browser's save import
node scripts/bench-save-parse.mjs save.fm --src ../old/src    # the same, for another checkout
node scripts/bench-save-parse.mjs save.fm --top 10 --career team   # with the Save Import page's options
node scripts/fm-save-export.mjs save.fm --out /tmp/export     # makes the players.csv.gz used below
cd src/api && GOEXPERIMENT=jsonv2 go build -o /tmp/server . && cd ../..
node scripts/bench-api.mjs /tmp/server /tmp/export/players.csv.gz   # the requests behind each page
```

### Profiling

pprof runs on the debug port (8092), which nginx and the Kubernetes Service do not expose:

```bash
kubectl port-forward deploy/v2fmdash 8092   # in Kubernetes
go tool pprof http://localhost:8092/debug/pprof/heap
go tool pprof "http://localhost:8092/debug/pprof/profile?seconds=30"
curl "http://localhost:8092/debug/pprof/goroutine?debug=1"
curl http://localhost:8092/api/debug/memory/analysis
```

## Frontend

- **Each page is its own chunk.** Dialogs, charts and protobufjs are downloaded when first needed: see `src/utils/lazyDialog.js`.
- **CI enforces a size budget** for the scripts and styles that every page loads: `node scripts/check-bundle-size.mjs`, after `npm run build`. Prefer loading code on demand to raising the budget.
- **Brotli and gzip files are built ahead** and served by nginx (`brotli_static`, `gzip_static`).
- **File names contain a hash**, so browsers keep them for a year without asking again (`immutable`). `index.html` and `config.js` are always revalidated.
- **No page loads every player.** `playerStore.openDataset` loads a summary, and `src/services/datasetPlayers.js` asks for the players a page shows: the server filters and sorts ([API.md](API.md#players)). Calculations over everyone belong on the server too, as in `src/api/scouting.go`. Put new per-player data in the player's details, not in the lists.
- **Save files are decompressed by WebAssembly** (`src/utils/fmSave/zstd.js`), with fzstd as the fallback.
- **Career history comes after the players.** A save import is usable once the player table is uploaded; the worker then reads careers, the user's own team first.
- **A save import can be a part of the save.** The user can import only the best 50%, 25% or 10% of players besides their own club, and careers for their team only. On a save with 324,000 players, the best 10% took 8 s to import in Chromium, and everyone 31 s.
- **Large tables are virtualised**, and save files are read in a web worker.

To see what is in each chunk:

```bash
npm run build:analyze   # writes dist/stats.html
```
