# Backend optimization report

Written on 2026-12-30, at commit `3941fea`. The goals are to use less memory, and to handle more players or more data for each player.

## Summary

- **Stay on Go.** A Rust rewrite would save some memory during imports, but does not remove the limit on scale.
- **The limit on scale was the player list.** Opening the largest test save sent the browser 87 MB (939 MB of JSON). It now sends about 0.5 MB.
- **A loaded dataset now takes 37% less memory**: 463 MiB instead of 735 MiB for the largest save.
- **Network transfers are the main bottleneck**, so smaller answers matter more than faster compression.

| # | Change | Main benefit | Size | Status |
|---|---|---|---|---|
| 1 | Lower the memory limits | Container limit from 8 GiB to 3 GiB | S | Not wanted: the limits stay |
| 2 | Fix `/api/percentiles-status` | Correct answer, much less work per call | S | Done |
| 3 | Choose the zstd level by list size | Large lists compress faster | S | Not wanted: it makes transfers larger |
| 4 | Shrink the `Player` struct | 272 MiB less for the largest dataset | M | Done |
| 5 | Stop sending every player to the browser | Removes the limit on scale | L | Done |

S is a small, contained change, M touches several files, and L is ongoing work.

## Measurements

The save is `Bulgaria BAN.fm`: 336,633 players, 527 MB, exported to a 40 MB `players.csv.gz`. The server was the production build (`GOEXPERIMENT=jsonv2`) on a 6-core machine, with local storage instead of S3. Most figures are single runs. Memory is that of the Go process, without nginx.

### Memory

These figures are from before step 4.

Peak over the upload and the background work after it:

| `GOMEMLIMIT` | Peak | Upload |
|---|---|---|
| 6.5 GiB (production) | 2.46 GiB | 6.9 s |
| 1.5 GiB | 1.55 GiB | 7.3 s |
| 1.17 GiB | 1.40 GiB | 8.4 s |
| 0.88 GiB | 1.35 GiB | 11.9 s |

Importing a second, different version of the save while the first is cached:

| `GOMEMLIMIT` | Peak | Second upload |
|---|---|---|
| **2 GiB** | 2.27 GiB | 9.3 s |
| 1.5 GiB | 1.81 GiB | 18.6 s |

`GOMEMLIMIT` is a soft limit, so the peak can pass it. The live heap with one dataset loaded is about 735 MiB. Loading it after a restart peaks at 1.04 GiB.

### Where the memory goes

From `TestImportMemoryBreakdown` on `fm27save.fm` (112,131 players, 2,325 bytes per player):

| Part | Bytes per player | Share |
|---|---|---|
| **`Player` struct** | 1,056 | 45% |
| Performance stats | 309 | 13% |
| Raw attribute text | 171 | 7% |
| Percentiles | 149 | 6% |
| Role ratings | 117 | 5% |
| Text | 70 | 3% |
| Attributes, visible and hidden | 64 | 3% |
| Position lists | 39 | 2% |

The rows do not add up to 100%: the remainder was not attributed to a field.

### The player list

Before step 5, every page that needed players loaded this list.

`GET /api/players/{id}` for all 336,633 players, median of three:

| Encoding | Time | Sent |
|---|---|---|
| None | 1.2 s | 939 MB |
| gzip | 2.3 s | 164 MB |
| zstd (what browsers get) | 7.1 s | 87 MB |

## Recommendations

Steps 1 and 3 are kept for their measurements.

### 1. Lower the memory limits (S)

- [ ] Set `GOMEMLIMIT` to `2147483648` (2 GiB) and the container limit to `3Gi`.
- [ ] Do it in the production manifests as well as `kube/kube.yaml`.
- [ ] Correct the comment in `kube/kube.yaml` that says an import peaks at about 6.7 GB.
- [ ] Watch the first large imports in production.

Before step 4, a second import took twice as long at 1.5 GiB. That has not been measured again.

**Not tested:** S3 storage, large imports at the same moment, and Career history uploads.

### 2. Fix `/api/percentiles-status` (S, done)

The endpoint said `ready` when 90% of players had valid percentiles. In this save 46% do, even when the work is finished, so it never got there. It now says whether the calculation has finished, and counts the players once per published Dataset.

### 3. Choose the zstd level by list size (S)

- [ ] Keep `SpeedBetterCompression` for lists that end up below 40 MB.
- [ ] Use `SpeedFastest` for larger ones.

The current level is there for a reason (`playerListZstdPool` in `src/api/middleware.go`): Chrome does not cache a response of 40 MB or more. That works for a save with 112,000 players. At 336,000 the list is 87 MB, so it is not cached at any of these levels.

Compressing that list on its own, outside the server:

| Level | Time | Size |
|---|---|---|
| `SpeedFastest` | 1.3 s | 106 MB |
| `SpeedDefault` | 1.5 s | 104 MB |
| `SpeedBetterCompression` (now) | 2.9 s | 87 MB |

The list is 21% larger at the fastest level, so slow connections lose. Measure it in the server first: compression there takes longer than in this test. Step 5 would make this change unnecessary.

### 4. Shrink the `Player` struct (M, done)

`Player` (`src/api/player.go`) is packed, and read through methods such as `p.Club()`:

- **Repeated text** (club, nation, age, prices, dates) is kept once in the process. A player holds an 8-byte handle to it, and the text is freed with the last player that uses it.
- **Position lists** and other nations are kept once per distinct combination.
- **Small numbers** take 1 or 2 bytes. A number that does not fit is kept separately, so none is cut off.

| Largest save, 336,633 players | Before | After |
|---|---|---|
| `Player` struct | 1,056 B | 600 B |
| One processed dataset, per player | 2,286 B | 1,447 B |
| Live heap of the server | 735 MiB | 463 MiB |
| Peak during the import | 2.31 GiB | 1.69 GiB |
| Import | 6.9 s | 6.8 s |

The saving is larger than the struct alone, because each name used to keep its whole CSV row in memory.

Loading a stored dataset takes longer: 0.9 s instead of 0.7 s for 112,131 players. API answers are the same, and take about as long as before.

What is left, if it is ever needed:

- [ ] Share the presence bitsets between players with the same columns: about 100 bytes per player.
- [ ] Store performance stats as `float32`: up to about 150 bytes per player. It can change the numbers in responses.

### 5. Stop sending every player to the browser (L, done)

The server filters, sorts and picks, and each page asks for what it shows ([docs/API.md](docs/API.md#players)). Only scripts and exports use the full list.

Compressed size of each answer for the save with 336,633 players, single runs:

| Request | Sent | Time |
|---|---|---|
| Full list, before | 87 MB | 8.4 s |
| Players page: first 1,000 players | 0.33 MB | 0.1 s |
| Every page: summary of the Dataset | 0.12 MB | 0.7 s, then from the cache |
| Performance page | 0.10 MB | 0.06 s |
| World XI | 0.09 MB | 0.4 s |
| Scouting page: one search | 0.04 to 0.05 MB | 0.1 s |
| Save Analysis: charts | 0.25 MB | 0.3 s |
| Save Analysis: one table page | 0.001 MB | 0.1 s |

Put new per-player data in the player details (`/api/fullplayerstats/`), not in the lists.

## Why not Rust

- **Smaller gain than it seems.** With the same data layout, Rust might peak at 0.8 to 1.0 GiB on one import, against 1.55 GiB for Go with a 1.5 GiB limit. This is an estimate: no prototype was built. The saving in step 4 came from the layout, so it needed no Rust.
- **Little garbage collection to remove.** Background collection was about 3% of CPU time in an import profile with no memory limit set.
- **High cost.** There are about 45,000 lines of Go and 25,000 lines of Go tests.
- **No good place to split.** Parsing, ratings, percentiles and responses all use the same player data. Moving one of them means copying that data or calling between languages.
- **Save files are parsed in the browser.** A Rust backend would not affect that. Rust compiled to WebAssembly could, but exporting this save took 11 s in Node, so it is not the first problem to solve.

Look at it again if garbage collection or live memory is still the limit.

## Measuring again

[docs/PERFORMANCE.md](docs/PERFORMANCE.md) describes the benchmarks and profiling. Use a save with more than 300,000 players, and compare the output hashes as well as the times.
