# Technical debt

Findings from an investigation on 2026-12-22, at commit `a9e71f5`. Line numbers refer to that commit.

Sizes are relative: S (a small, contained change), M (touches several files or needs design), L (ongoing work).

## Status

Resolved on 2026-12-22, in commits `4a460b1` to `863e253` and the one that added this section. The text below describes the code as it was found.

Still open:

- **Git history (3.4, optional):** the old binaries are still in it. Removing them rewrites history, so it needs every clone to be coordinated.
- **Production manifests (1.3, 1.7, 3.5):** production is deployed from a separate repository, which was not changed. Copy the probes, grace period, `SHUTDOWN_TIMEOUT_SECONDS` and `DATASET_CACHE_MAX_BYTES` from `kube/kube.yaml` into it.
- **Authentication (1.8):** the app is public. The debug endpoints are off the public router and the LLM endpoints are rate limited, but there is still no login, so anyone can call endpoints such as `POST /api/config`.

## Baseline

| Check | Result |
|---|---|
| Go tests | Pass, with and without `GOEXPERIMENT=jsonv2` (production builds use it) |
| Go coverage, main package | 59.5% of statements |
| Frontend tests | 598 pass, 5 skipped |
| Frontend coverage | 44.7% of statements |
| Biome, golangci-lint, `go vet`, `govulncheck` | Clean |
| `npm audit` | 1 critical, 2 high, all in development dependencies |
| CI on `main` | 38 consecutive failed runs since 2026-10-23 |

## Suggested order

1. Fix CI, gate deploys, update Vite (1.1, 1.2, 3.6).
2. Make uploads survive restarts; fix error reporting and health checks (1.3, 1.4, 1.6, 1.7, 1.8).
3. Fix caching, then reduce the initial load (1.5, 2.1 to 2.4).
4. Delete dead code and binaries, then split large files gradually (section 3).

## 1. Reliability

### 1.1 CI fails, and the Go tests do not run (S)

- [x] Use one Node version in all workflows and Dockerfiles, and declare it in `package.json` `engines`.
- [x] Split the frontend and Go tests into separate jobs, so one failing does not hide the other.
- [x] Add `go test -race ./...` (needs cgo and a C compiler).

The workflows pin Node 20, which lacks `zstdCompressSync`, used by `src/utils/fmSave/testing/buildSave.js`. The Dockerfile uses Node 26. The frontend tests run first in the `test` job and fail, so the Go test step is skipped. Earlier runs in the failing streak also had Go test and lint failures.

Related: the weekly security scan (`scheduled-security-scan.yml`) failed on 2026-12-20. Its `develop` jobs failed on a git step; check whether that branch still exists. `code-quality.yml` also only triggers on `develop`.

**Done when:** CI is green on `main` and its log shows the Go tests running.

### 1.2 Deploys are not gated on tests (S)

- [x] Make the deploy job in `.github/workflows/dev-build.yml` depend on passing tests.
- [x] Remove `continue-on-error: true` from its `code-quality` job.

The workflow runs no tests and restarts the deployment on every push to `main` or `dev`. `release-please.yml` also publishes images on pushes to `main`; check its gating at the same time.

**Done when:** a commit with a failing test cannot be deployed.

### 1.3 A restart can lose an upload (M)

- [x] Start the server with `exec` in `entrypoint.sh`, so it receives SIGTERM.
- [x] Handle SIGTERM in `main.go` with `server.Shutdown`.
- [x] Track background saves and wait for them before exiting, within the Kubernetes grace period.

`uploadHandler` answers the client, then calculates percentiles and saves the dataset in a goroutine (`src/api/handlers.go:748`). Nothing waits for that goroutine on exit. Each push to `main` restarts the app, and `kube/` also contains CronJobs that restart it every 8 hours (not listed in `kustomization.yaml`, so check whether they are applied).

This was found by reading the code, not reproduced.

**Done when:** a test uploads a dataset, sends SIGTERM straight away, restarts, and finds the dataset.

### 1.4 Failed saves are hidden from the user (M)

- [x] Expose a saved, pending or failed status for each dataset.
- [x] Show a warning in the UI when a save fails.

The error from `persistUploadedDataset` is discarded in `uploadHandler`. After three failed attempts it is only logged, and the dataset exists only in memory.

### 1.5 Pages can show stale data after a save import (S-M)

- [x] Include a dataset version in every derived cache key, or invalidate every key for a dataset.
- [x] Add a test covering every cached endpoint.
- [x] Review the `Cache-Control: public, max-age=300` headers, which can keep stale responses in the browser too.

A save import uploads the squad first, then replaces it with the full dataset under the same id. `invalidateDatasetCache` (`src/api/store.go:262`) clears only the `leagues_`, `teams_` and `players_` keys. A temporary test confirmed that these survive, for up to 5 minutes:

- `nations_summary_v2_*`
- `top_teams_summary_*`
- `nation_top_players_v2_*`
- `performance:*`

The full import flow was not tested in a browser.

### 1.6 Storage outages look like missing data (S)

- [x] Return the error from `GetDatasetContext` (`src/api/store.go`) and separate "not found" from "unavailable".
- [x] Answer 503 for storage errors, in `wishlistGetHandler` too.

`readProfileDocument` in `src/api/profile_document.go` already does this correctly and is a good pattern to copy.

### 1.7 Health checks miss Go failures (S)

- [x] In `kube/kube.yaml`, use `/api/ready` for readiness.
- [x] Add a liveness check that reaches the Go process.

Both probes request `/`, which nginx serves on its own, so a hung Go process still looks healthy.

### 1.8 Debug and LLM endpoints have no authentication (S-M)

- [x] Decide whether the app is publicly reachable. If it is, restrict `/api/debug/*` and add authentication or rate limits to the LLM endpoints.

`/api/debug/memory/*` (including forced garbage collection) and `/api/debug/player` are on the main router, and nginx proxies all of `/api/`. The LLM endpoints (`/api/chatbot/`, `/api/who-to-sign/`, `/api/scout-report/`) can spend API credit. There may be protection in front of the app that is not visible in this repo.

## 2. Performance

### 2.1 Large initial load (M)

- [x] Lazy-load `PlayerDetailDialog`, `SettingsModal` and the playstyle catalogue.
- [x] Load Chart.js and protobufjs only where they are needed.
- [x] Set a size budget for the entry bundle in CI.

The scripts in `index.html` total about 1.26 MB before compression. The application chunk is 440 KB, mostly `PlayerDetailDialog.vue` and `playstyle-plus-catalog.mjs`. `defineAsyncComponent` is only used in `App.vue` and `PlayerDetailDialog.vue`.

### 2.2 The divisions cache does nothing (S)

- [x] Change `300` to `5*time.Minute` at `src/api/handlers.go:5879`.

`300` is read as 300 nanoseconds, so entries expire at once (confirmed with a test). **Fix 1.5 first or together with this**, because `divisions_*` is also missing from the invalidation list.

### 2.3 Brotli files are built but not served (S)

- [x] Serve the `.br` files (needs nginx's Brotli module), or stop generating them.

### 2.4 Runtime config can be cached for a year (S)

- [x] Add a `location = /config.js` block with `Cache-Control: no-cache` to `nginx.conf`, and check `nginx-frontend.conf`.

`config.js` has no hash in its name but matches the one-year rule for static files.

## 3. Longevity

### 3.1 Dead Go code (M)

- [x] Delete unreachable functions, and tests that only cover them.
- [x] Add a dead-code check to CI.

There are 198 functions, about 3,100 lines, unreachable outside tests. The largest groups are in `async_processing.go`, `protobuf_error_handler.go`, `player_data_handler_utils.go`, `tracing_enabled.go`, `errors/`, `http_client.go` and `workers.go`. Do this before refactoring. To list them:

```bash
cd src/api && go run golang.org/x/tools/cmd/deadcode@latest ./...
```

### 3.2 `handlers.go` is too large (L)

- [x] Move handlers into files by feature when changing them, rather than in one rewrite.

It has 6,025 lines and 86 functions, and is the joint most-changed source file of the last six months. `uploadHandler` alone is about 360 lines.

### 3.3 Large, lightly tested Vue files (L)

- [x] Add tests around current behaviour, then move logic into composables and split the components.

| File | Lines | Statement coverage |
|---|---|---|
| `src/components/PlayerDetailDialog.vue` | 4,896 | 9% |
| `src/components/UpgradeFinderDialog.vue` | 3,866 | Not recorded |
| `src/pages/NationsPage.vue` | 3,097 | 19% |
| `src/pages/LeaguesPage.vue` | 1,400 | 27% |

`src/services/playerService.js` (4%) and `src/composables/useProtobufApi.js` (1%) are also worth testing, since they sit on the main data path.

### 3.4 Binaries and duplicate files in git (S)

- [x] Stop tracking `src/api/api`, `src/api/fmdash-api` and `fm24-golang/api`, and ignore them.
- [x] Keep one copy of `teams_data.json`; `src/utils/` and `src/api/utils/` are identical.
- [ ] Optional: remove old binaries from history. This rewrites history, so coordinate it with every clone.

The tracked binaries are Mac builds. Old versions make up roughly 148 MB of the 249 MB history.

### 3.5 Misleading docs and config (S)

- [x] Remove or implement the 26 environment variables that the docs `export` but nothing uses, such as `WORKER_COUNT`, `BATCH_SIZE`, `UPLOAD_TIMEOUT` and `S3_MAX_RETRIES`.
- [x] Remove `DISABLE_IN_MEMORY_DATASET_CACHE` from `kube/kube.yaml`; the server ignores it. Use `DATASET_CACHE_MAX_BYTES`.
- [x] Remove the `copylocks` exclusion from `.golangci.yml`; lint passes without it.

### 3.6 Dependencies (S now, L later)

- [x] Run `npm audit fix` for the critical Vite issue (development server only; non-breaking).
- [x] Upgrade jsdom for the high-severity parse5 issue (tests only; major version).
- [x] Plan the Vite 8, Pinia 4 and Vue Router 5 upgrades once CI is reliable.

## Leave alone

The storage and dataset design (immutable published datasets, streamed storage, revision-checked profile documents) is well documented and tested. It does not need reworking.

## Not checked

- **Race conditions:** the race detector could not run because the machine had no C compiler. See 1.1.
- **Production:** live behaviour, load and memory use were not measured.
