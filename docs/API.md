# FM-Dash API

The API listens on `http://localhost:8091` in development. In production nginx serves it under `/api/` on the same origin as the frontend.

A Go test (`src/api/docs_config_test.go`) checks that this page names every public route.

## Conventions

- **There is no authentication.** Anyone who can reach the API can read and change its data. Put it behind a proxy with a login if that matters.
- `{datasetId}` is the ID that an upload returns.
- Requests and responses are JSON unless stated otherwise. Several endpoints also answer in protobuf when `Accept: application/x-protobuf` is sent.
- Dataset aggregates (leagues, teams, nations, performance) carry an `ETag`. A request with a matching `If-None-Match` gets `304 Not Modified`.

### Errors

Most errors have this form:

```json
{
  "error_code": "dataset_not_found",
  "message": "Dataset not found"
}
```

| Status | Meaning |
|---|---|
| `400` | The request is not valid |
| `404` | The dataset or document does not exist |
| `405` | The endpoint does not support the method |
| `413` | The upload is larger than `MAX_UPLOAD_SIZE` |
| `429` | Too many AI requests. `Retry-After` gives the wait in seconds |
| `503` | Storage is unavailable (`storage_unavailable`). The data is not lost: try again |

### Rate limits

AI requests are limited to `LLM_RATE_LIMIT_PER_MINUTE` (20) per client per minute. Nothing else is limited by the server.

## Health

`GET /api/health` returns `200 {"status":"ok"}` while the process can answer. It does not check storage: use it as the liveness probe.

### Readiness

```http
GET /api/ready
```

`200 {"status":"ready"}` when Dataset storage is reachable; `503 {"status":"unavailable","error":"..."}` otherwise. With S3 configured the API never falls back to in-memory storage, so an unreachable bucket makes the API unready (use this path as the readiness probe). Without S3 the local file storage directory is checked.

## Endpoints

### Uploads

| Method | Path | Purpose |
|---|---|---|
| POST | `/api/upload` | Import a file, sent as the form field `playerFile` |
| POST | `/api/upload/preflight` | Check a file without importing it (form field `playerFile`) |
| GET | `/api/dataset-status/{datasetId}` | Whether the dataset is stored yet: `pending`, `saved`, `partial` or `failed` |
| POST | `/api/save-import/timings` | Record how long a browser import took |

An upload answers before the dataset has been stored. Poll `/api/dataset-status/` to know when it is safe.

### Dataset contents

| Method | Path | Purpose |
|---|---|---|
| GET | `/api/dataset-summary/{datasetId}` | What a Dataset has, without its players: counts, names, ranges and stats (see below) |
| POST | `/api/player-query/{datasetId}` | The first players that pass the filters, in order (see below) |
| POST | `/api/scouting/{datasetId}` | Who on the market fits a need (see below) |
| GET | `/api/save-analysis/{datasetId}?part=&position=&minOverall=&maxOverall=` | How CA compares with Overall. `part=charts` gives the outliers, best roles and scatter chart, with one point for everyone in the same place. `part=table` gives a page of the players: `sort`, `direction`, `page` and `rows` |
| GET | `/api/performance-players/{datasetId}?division=&position=&minOverall=&minMinutes=` | The players of the Performance page and the ends of its filters. `division` and `position` may repeat. Without minimums the server chooses them, and says which |
| GET | `/api/similar-players/{datasetId}?role=&minScore=&maxAge=&minMinutes=&club=&uid=` | The eight cheapest players rated at least `minScore` in a role. `club` and `uid` are left out |
| GET | `/api/world-xi/{datasetId}?by=` | Everyone who can be in the World XI, whatever the formation, by `overall` or `performance` (first-team regulars of the top five leagues, without their matches for reserve and youth teams), with the averages of their leagues |
| GET | `/api/players/{datasetId}` | All players (see below). For scripts and exports: no page loads it |
| GET | `/api/fullplayerstats/{datasetId}/{playerUid}` | Every attribute and statistic of one player. For FM27 saves it includes `outOfPossessionRoles` and `traits`, which player lists leave out |
| GET | `/api/search/{datasetId}?q=` | Search clubs, leagues, nations and players (with their `uid`), in that order: names by best match, players by highest overall, at most 100 of each |
| GET | `/api/leagues/{datasetId}` | Divisions with team counts and ratings |
| GET | `/api/top-leagues/{datasetId}` | The top five leagues (see below), best first: `leagues` of `{name, country}`, where `country` is only there for leagues that may share their name |
| GET | `/api/league-tables/{datasetId}` | The tables of the save's active leagues ([FM27_LEAGUE_TABLES.md](FM27_LEAGUE_TABLES.md)): `leagues` of `{id, name, country, women, phases}`, empty for a Dataset without them. A phase is a list of tables, a table a list of `{club, reserves, all, home, away}` from the top down, and the last three are `[played, won, drawn, lost, goals for, goals against, points]` |
| GET | `/api/divisions/{datasetId}` | Division names |
| GET | `/api/teams/{datasetId}/{division}?country=` | Teams of a division with their `players`, and in `firstTeamStats` (by UID) the first-team appearances and rating of those who also played for reserve or youth teams |
| GET | `/api/top-teams/{datasetId}?limit=` | Best teams |
| GET | `/api/team-data/{datasetId}/{type}/{name}?division=` | Squad of a team or nation; for a team in a save import, `loaned_out` lists its players on loan elsewhere |
| GET | `/api/nations-summary/{datasetId}` | Nations with ratings |
| GET | `/api/nation-top-players/{datasetId}/{nation}?limit=` | Best players of a nation |
| GET | `/api/performance/{datasetId}` | Data for the performance page |
| GET | `/api/career-history/{datasetId}` | Career histories, and the monthly attributes of the managed club's players. `PUT` stores them during a save import: for everyone, or with `"scope": "team"` for the managed club's players only, which answers with a `careerHistoryToken` for everyone's. Other players of such a Dataset have `teamOnly` |
| GET | `/api/career-history/{datasetId}/{playerUid}/{YYYY-MM}` | A managed club's player as rated on the attributes of an earlier month |
| GET | `/api/career-history/{datasetId}/overall-trends` | How the Overall of all the managed club's players moved over the last 6 months: `{"end": "2048-06", "players": {"<uid>": [71.4, 72, 73.1, 73.1, 73.6, 74]}}`, oldest first. Players without monthly attributes are left out; `404` without a career history |
| GET | `/api/export/{datasetId}?format=` | Download the dataset |

### Analysis

| Method | Path | Purpose |
|---|---|---|
| POST | `/api/percentiles/{datasetId}` | Percentiles by name: `playerName`, `divisionFilter`, `targetDivision` |
| POST | `/api/player-percentiles/{datasetId}` | Percentiles by UID: `playerUID`, `compareDivision`, `comparePosition` |
| GET | `/api/player-standing/{datasetId}/{uid}?divisions=` | How a player compares with others in their positions (see below) |
| GET | `/api/percentiles-status/{datasetId}` | Whether the percentiles of an upload have been calculated: `ready` (`true` or `false`), and `status`, `ready` or `calculating`. Players who have not played have none, so `percentile_valid_percent` stays below 100 |
| POST | `/api/bargain-hunter/{datasetId}` | Best value: `maxBudget`, `maxSalary`, `minAge`, `maxAge`, `minOverall`, `minInterest`. Free agents cost no fee; estimates are for the managed club |
| POST | `/api/upgrade-finder` | Better players for a team: `datasetId`, `team`, `position`, `role` and limits |
| POST | `/api/progression/analyze?sortField=&sortDir=` | Compare datasets over time (see [PROGRESSION.md](PROGRESSION.md)) |
| GET, PUT | `/api/progression/projects` | Saved progression projects |

### AI features

These use the key in the `X-OpenAI-Api-Key` header, or the server's own key when it has one. `X-OpenAI-Base-URL` and `X-OpenAI-Model` choose another provider and model. The `POST` requests are rate limited.

| Method | Path | Purpose |
|---|---|---|
| POST | `/api/chatbot/{datasetId}` | Scout Assistant, streamed |
| POST | `/api/who-to-sign/{datasetId}` | Transfer recommendations, streamed: `team`, `maxTransferBudget` (0 finds free agents only), `maxWageBudget`, `squadStatus` |
| GET, POST, DELETE | `/api/scout-report/{datasetId}` | Read, write or delete a player's scout report |
| GET | `/api/scout-reports/{datasetId}` | All reports of a dataset |
| GET | `/api/scout-report-stars/{datasetId}?playerUid=&position=` | `squadStars` and `divisionStars`: CA against others in that position, from 0.5 to 10. The best in the squad gets 10; in the division the best gets 10 and the median of each club's best gets 7. Up to 5 are silver stars; above that, gold (5.5 is half a gold star) |
| GET | `/api/player-images/{datasetId}` | The players that have a dynamic card image, as `images`: `[{"datasetId", "playerUid", "generatedAt"}]`. `datasetId` is an earlier version of the save's when the image is carried over |
| GET, POST | `/api/player-images/{datasetId}/{playerUid}` | A player's dynamic card image: its metadata, or generate one (`{"pose", "mode": "new"\|"edit"\|"face", "replace"}`). `edit` keeps the face of the current image; `face` sends the player's picture from `/api/faces` to the model instead of their age, nationality and looks. `409` when there is one already and `replace` is not `true`. `poses` lists the poses open to the player, which depend on their positions. `carriedOver` marks an image from an earlier version of the save |
| GET | `/api/player-images/{datasetId}/{playerUid}/image` | The image, a transparent 680 × 725 PNG |
| POST | `/api/llm/models` | Models that the configured provider offers |

### Saved documents

| Method | Path | Purpose |
|---|---|---|
| GET, PUT, DELETE | `/api/managed-team/{datasetId}` | The user's club: `club`, `division`, and from a save import what it has left to spend in pounds: `transferBudget`, and `spareWages` a week |
| GET, PUT, DELETE | `/api/wishlists/{datasetId}` | Wishlist of a dataset |
| GET, PUT | `/api/shortlists` | Shortlists across datasets |
| GET, PUT | `/api/saved-searches` | Saved filters |
| GET, PUT | `/api/colour-sets/{id}` | Colour sets |
| POST | `/api/profile/validate-backup` | Check a profile backup |
| POST | `/api/profile/player-references` | Find players across datasets |

### Images and configuration

| Method | Path | Purpose |
|---|---|---|
| GET | `/api/faces?uid=&nationality=&dataset=` | Player's face. Without a real one, a generated face for the player's gender, ethnicity and nations in the Dataset, or for `nationality` (a FIFA code) if `dataset` is left out or does not know their looks |
| GET | `/api/logos?teamId=` | Club's logo |
| GET | `/api/team-match?name=` | Club ID for a name |
| GET | `/api/club-logo/resolve?name=` | Logo details for a club name |
| GET, POST, DELETE | `/api/club-logo/overrides` | Confirmed and rejected logo matches |
| GET | `/api/roles?datasetId=` | Names of the roles players are filtered by: a Dataset's own, or the FM24 roles without `datasetId` |
| GET, POST | `/api/config` | Application settings |
| GET | `/api/cache-status` | Cache statistics |
| GET, DELETE | `/api/cache/{type}/{key}` | Read or clear a stored result: `percentiles`, `bargain-hunter` or `search` |

Diagnostics are on the debug port only: see [PERFORMANCE.md](PERFORMANCE.md#profiling).

## Players

A save import has hundreds of thousands of players, so the pages ask for a part of them. `src/services/datasetPlayers.js` calls these endpoints.

`GET /api/dataset-summary/{datasetId}` returns:

- `playerCount` and `currencySymbol`
- `clubs`, `nationalities`, `divisions`, `personalities` and `mediaHandlings`: every name, in order
- `minTransferValue` and `maxTransferValue`
- `saveCa`, `pa` and `inf`: whether the Dataset has the game's own CA, PA and information flags
- `interest`: whether a player's interest in joining a club can be guessed ([TRANSFER_INTEREST.md](TRANSFER_INTEREST.md))
- `ratings` and `attributes`: the filters below that some player has a value for
- `numericAttributes` and `hiddenAttributes`: names
- `stats`: each match stat with the 1st and 99th percentile of its values, `{"Gls/90": {"low": 0, "high": 0.7}}`

`POST /api/player-query/{datasetId}` takes, all optional:

```json
{
  "filters": { "position": ["ST"], "ageRange": { "min": 15, "max": 21 }, "minOverall": 70 },
  "without": { "club": "Ajax", "division": "Eredivisie" },
  "uids": [123, 456],
  "sort": { "field": "Overall", "direction": "desc" },
  "role": "ST - Poacher",
  "statSummary": false,
  "limit": 1000
}
```

- **`filters`** has the names of saved searches (`src/composables/usePlayerFilters.js`). Filters for what the Dataset does not have are ignored.
- **`role`** shows, and sorts by, the rating in that role as each player's `overall`. `statSummary` does so with the rating worked out from the card stats, for players without the role.
- **`limit`** is at most 1000, which is also the default.

Free agents have no fee, so a highest transfer value never leaves them out. One without a wage is given, and filtered and sorted by, what they are likely to ask for at the club of `without` ([WAGE_ESTIMATES.md](WAGE_ESTIMATES.md)); such a `wage` starts with `~`. Without `without`, the club is the managed one.

`interest` (`likely`, `possible`, `doubtful` or `unlikely`) is a guess at whether the player would join that club ([TRANSFER_INTEREST.md](TRANSFER_INTEREST.md)). It is left out when unknown. The filter `minInterest` takes the lowest one wanted, and keeps players whose interest is unknown; `interest` is also a field to sort by.

The filter `contractMonths` (`{"min": 0, "max": 6}`, where 0 is no limit) goes by the months left on the contract as of the in-game date: more than `min` and at most `max`. Free agents, and players whose contract is not known, never pass it. `contractEnd` is also a field to sort by.

It returns `total` (how many pass), `browsable` (how many there are after `without`), `goalkeeperView`, `maxTotalStats` and `players`, in the same form as the player list.

`POST /api/scouting/{datasetId}` takes the state of the Scouting page (`scoutingRequest` in `src/api/scouting.go`): the `need`, the `view` (`upgrades`, `bargains`, `wonderkids` or `free`), the `sort`, the `squad` to leave out of the market, and the `baseRating` to improve on. It returns the first `limit` players with their rating and value score in `rows`, the `total`, the `counts` of every view, the points of the `chart`, and `relaxations`: the single changes that would find someone when nobody fits. Free agents have an estimated wage here too, and players their `interest`, for the club of the `squad`; `need.interest` is the lowest one wanted.

## Dataset player list

```http
GET /api/players/{datasetId}
```

Returns a Dataset's players as **JSON**, streamed one player at a time. An `Accept: application/x-protobuf` request also gets JSON; the protobuf list encoding is retired. `POST /api/upload` returns the same player shape in its response (also when the file is a duplicate of an existing Dataset, which then echoes that Dataset).

- **Envelope:** `players`, `currencySymbol` and `attributeFormats`. Each player carries its numeric fields (`numericAttributes`, `performanceStatsNumeric`, …) and a sparse `rawAttributes`. The `attributes` / `essentialAttributes` string maps are not sent: rebuild the export's raw text with `src/utils/playerAttributes.js` (`rebuildAttributes`). Each stat is rendered with its `attributeFormats` entry (`decimals`, optional `percent`, optional `commas`), or `String(v)` when it has none. Each numeric attribute is rendered as `String(v)`. Then `rawAttributes` is applied: a string replaces the text and `null` removes the key.
- **Revalidation:** the response has a weak `ETag` (Dataset ID, its published version, the ratings version and the query) and `Cache-Control: private, no-cache`. A request with a matching `If-None-Match` gets `304 Not Modified` with no body. `clear_cache=true` always gets the list.
- **Compression:** zstd (8 MB window) when `Accept-Encoding` lists it, otherwise gzip. zstd keeps a large save's list under a browser's HTTP-cache entry limit (Chrome's default is 40 MB), which the revalidation depends on: the 112,613-player test save is 28 MB as zstd and 51 MB as gzip. The player endpoints above use it too, except the summary and the World XI. Other endpoints use gzip.
- **Build:** the API is built with `GOEXPERIMENT=jsonv2` (Dockerfiles and CI). Without the experiment the list is identical but allocates far more per request.

## Percentiles and the top five leagues

- **100 is always best.** Statistics a player wants little of (`Con/90`, `Poss Lost/90`, `Fls`, `Mins/Gl`) are turned round.
- **Minutes:** a player with no minutes has no percentiles and counts in nobody else's. For one player's percentiles, both sides also need 400 minutes, or the median of those who have played when that is lower (early in a season).
- **First teams only:** a comparison within divisions (not `all`) leaves out players in a club's reserve and youth teams, and first-team players with most of their minutes there. The player asked about always counts. An import that does not say which team players are in keeps everyone.
- **`top5`** (`divisionFilter`, `compareDivision` and `divisions`) is the five leagues of highest reputation in the user's save, out of those with players in the Dataset. A Dataset without a save's reputations (an HTML or CSV export, or a save imported before they were read) uses its five strongest leagues, as rated on the Leagues page.

`GET /api/player-standing/{datasetId}/{uid}` takes `divisions`: `top5` (the default), `all` or a division's name. It returns, for `Global` and each group of positions the player belongs to, `performance` (percentiles, `-1` for none) and `attributes` (`low` and `high`, the range of the middle half of the group, and `percentile`), and `ranges` of the statistics among those who played enough (`low` to `high` is the middle half, `min` to `max` the middle 90%). It also returns the `divisions` used (`all` when the Dataset has no leagues), `topLeagues`, `leagues` (every division name), `minMinutes` and `roleWeights`, how much each attribute counts in each of the player's roles.

## Save imports and the AI features

A browser FM27 save import (and `fmdash datasets upload --save-context`) adds form fields to `POST /api/upload`:

- `saveContext` (optional): JSON describing the save — `saveName`, `build`, `gameDate` (ISO in-game date), `players` and the coverage counts `withClub`, `withDivision`, `withWage`, `withValue`, `withStats`, `topPercent` and `playersInSave` when only that share of the save's players was imported, plus parser `warnings` and `leagues` (up to 20, `{name, reputation}`, highest reputation first). It is kept beside the Dataset (like the Managed club) and deleted with it. A `build` starting `27.` rates the players on the FM27 roles, otherwise they are rated on the FM24 roles (see [fm27.md](fm27.md)). An invalid value is logged and ignored; it never fails the import.
- `leagueTables` (optional): the document that `GET /api/league-tables/{datasetId}` serves. An invalid one is logged and ignored.
- `previousDatasets` (optional): comma-separated IDs of up to 20 datasets the client already has, newest first. When one is an earlier version of the same save (same `saveName`, ignoring a `(v02)` suffix, and a `gameDate` no later than this one's), its players' dynamic images carry over. Only the IDs sent are considered, because a save has no ID of its own.
- `importPhase=squad`, then `replaceDatasetId` + `replaceToken`: the two-phase squad-first import (see `src/api/save_import.go`).

The Scout Assistant (`/api/chatbot/{datasetId}`) and Scout Report (`/api/scout-report/{datasetId}`) accept `X-FMDash-LLM-Reveal`, a comma list of `ca`, `pa` and `hidden`. The frontend sends it from Settings › Display (Show CA / Show PA / Show hidden attributes). Without it, the model is never shown true CA/PA or hidden and personality attributes and is told not to mention them. With a save Dataset, the Scout Assistant's prompt carries the save's in-game date, coverage gaps and importer warnings, and it gains the `squad_status`, `contract_watch` and `get_player` tools plus save-field filters on `search_players`.

## Profile document revisions

`GET /api/shortlists`, `GET /api/saved-searches`, and `GET /api/progression/projects` return their document directly with an `ETag` header. Send that exact revision in `If-Match` when replacing the corresponding document with `PUT`. Successful writes return the new revision.

- `428`: the revision header is missing; load the document first.
- `412`: another writer changed the document; reload and review both versions before saving.
- `503`: storage is unavailable; retain the local draft and retry later.

Only missing documents return defaults. Deploy frontend and backend together when adopting this contract.

`POST /api/profile/player-references` resolves player references across Datasets, with each player's current value and wage and the `currencySymbol` they are in. `POST /api/profile/validate-backup` validates a versioned profile backup without writing it. Restore writes each profile document independently using the revision contract above.
