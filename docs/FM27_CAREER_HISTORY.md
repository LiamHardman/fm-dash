# FM27 save format: player career history

Findings from reverse-engineering where an FM27 `.fm` save keeps each player's career
statistics (season, club, apps, goals, assists, rating). The save importer reads it in
`src/utils/fmSave/careerHistory.js`; see [Implementation](#implementation) at the end.
Everything below was measured on one save (`montanatestsave2048.fm`, build 27.x, about 22
in-game seasons, 113,271 players); re-check offsets against another save before relying on them.

There are three parts:

1. a table of history rows (`player_stats_hist_dt`) with no player key,
2. an index frame that groups those rows into one ordered list per person,
3. a slot number in each player's `game_db` data that names their list.

## 1. History rows: `player_stats_hist_dt.cmt`

A listed section (95 MB compressed, 373 MB decompressed on the reference save). Its body is
an 8-byte header followed by fixed 168-byte rows, with no count, index or footer:

```text
header    03 01 74 6d 63 2e 07 00      "\x03\x01tmc." schema 7
rows      (decompressed size - 8) / 168 rows   (2,219,322 on the reference save)
```

A row is one person, one year, one team and one kind of competition (@31). Every season at a
club has a league row, played or not, and rows of the other kinds when there were such matches.
The rows of kinds 1 to 3 sum to the season line that the game shows.

```text
@0    u8    always 0
@1    i32   team id (same id space as the player record's TEAM_ID_OFFSET); -1 = no club
@5    i16   the club's division that season; -1 often
@7    i32   -1 or 0 (meaning unknown; 0 appears on rows around a move)
@11   u16   year (2025..2048 on the reference save). Its high byte, @12, is 7 before 2048
            and 8 from 2048: it is not a row kind.
@13   u16   rating sum        rating = sum / 10 / rated
@15   u16   minutes
@24   u8    starts
@25   u8    sub appearances
@26   u8    rated matches
@17   u8    conceded
@22   u8    clean sheets
@27   u8    goals
@28   u8    assists
@31   u8    kind of competition: 0 friendly, 1 league, 2 cup, 3 continental, 4 international
@40.. the rest of the current-season line's fields, each 13 bytes later than in that line
      (passes attempted @40, shots @58, xG hundredths @104, ...)
```

The kinds are the numbers of the first five slots of the current-season stats frame. How they
were told apart, on saves from 2028 and 2049:

- the frame's Overall slot has exactly the minutes of slots 1 + 2 + 3, for all 134,140 players
  with one, so 0 and 4 are what the game leaves out of a season's figures
- kind 0 is played by whole squads: in a save from mid-August, 1,015 clubs have 22 or more
  starts in it (24 Preston players share 90), against 8 clubs in kind 4
- kind 4 is played by few of a club's players and by whole nations (31 Thais share 158 starts);
  its rows still name the player's club as the team
- no other value occurs

A row can lack the "advanced" fields (distance, interceptions, key passes and so on), which
are then all zero: a third of the rows with minutes on the reference save. Pressures attempted
(@134) needs both bytes: it goes past 255 in a season.

Of 25 goalkeepers' rows matched to a current-season line, five differ from it by one or two in
conceded or clean sheets while every other field is equal. Why is open.

The offsets from @24 on were found by matching rows against the current-season stats lines
that `seasonStats.js` already decodes (51 players, every field equal). @18/@19/@29 look like
yellow cards, red cards and player-of-the-match awards but were seen non-zero only a few times.

The current season is in the table as live rows (they equal the current-season lines), so the
newest year is in progress. Whether `year` is the season's first year or a calendar year still
needs checking against the in-game History screen. The rows matched the current-season stats
frame's calendar-year slot (6), and a few of them its internationals slot (4).

Rows without a team (`@1` = -1) that hold minutes are nearly all internationals (kind 4: 1,965 of
2,034 on the 2049 save) of players without a club; the rest are friendlies.

`fzstd`'s one-shot `decompress` throws "Invalid string length" on this section, so it
has to be read with streaming decompression.

## 2. The index frame

One frame in the unlisted gap after `non_pl_hist_ls` (the same gap that holds the
current-season stats frame). It is the `tad.` schema-4 frame in that gap whose body is mostly
multiples of 168; on the reference save it is frame 1457 of 1460 (9.4 MB). Byte offsets in the
frame count rows from the end of the history section's 8-byte header (`row = value / 168`).

```text
header        03 01 74 61 64 2e 04 00
part 1        u32 n1, then n1 × u32 row byte offsets
              retired persons' careers, concatenated in order with no boundaries
              (158,656 rows, about 5,700 careers on the reference save)
part 2        u32 n2 (list slots: 126,830), then n2 lists of
                u32 count, count × i32 v
              decoded as  row[0] = v[0] / 168,  row[k] = (v[k] + v[k-1]) / 168
              (sums taken modulo 2^32: v wraps round on long careers)
free list     u32 n3, then n3 × u32 slot numbers: exactly the slots whose list is empty
footer        a8 00 00 00  07 00        (168 = row size, 7 = the history section's schema)
```

Checks on the reference save: parts 1 and 2 together name every row exactly once; 98.3% of
consecutive rows in a list have non-decreasing years; the free list is exactly the 10,928
empty slots.

## 3. Player → list: the history slot in `game_db`

Between a player's record and their closing person header (`closingPersonHeader` in
`playerScan.js`) sits the history slot:

```text
... [date a] [u8] [date b] [date c] [i32 history slot] [i32] [date d] ...
```

A date is `[u16 day + flag bits][u16 year]`; the empty date is `01 00 6c 07` (day 1 of 1900).
Date a is nearly always real, and b and c nearly always empty, but each can be the other way round
(0.1-0.4% of players). At least one of b and c has been empty for every player seen.

Rule: take the last place before the closing person header where all four are empty or have a year
in 1950..2100, with b or c empty. The i32 after date c is the part-2 slot; -1 means the
player has no history yet.

All of the dates matter. Runs of two or more empty dates are common in other records, and the
bytes before one can read as a year by chance. An earlier rule looked only at a, b and c, with b
and c always empty. It read an empty date as the slot of four players in one save (124518401 =
`0x076c0001`) and missed those with a real date b or c.

A slot that is out of range, names bad rows or is claimed twice costs only the players involved
their history. When that is over 1% of the players with a slot, the layout has moved and no
career is imported.

Checks on the reference save, over all 113,280 players:

- every player has a slot, 6,943 of them -1 (checked on eleven other saves too)
- 106,319 players mapped, no slot claimed twice, no empty list
- no career starts before age 13 (first row year - birth year)
- the latest row's team equals the current team for 76%; most of the rest end on a
  no-club row or moved during the current season

Example (Krasimir Bakardzhiev, b. 2013): Etropole 2028 → CSKA 1948 2029–39 (Dobrudzha in
2037) → Yantra Gabrovo 2039–42 → Levski Karlovo 2042–47 → Belasitsa 2047, his current club.

## Pitfalls met on the way

- Matching history rows to current-season lines on (rating sum, minutes) alone gives
  thousands of coincidences, and a newest-year row sits at the end of its list whoever owns
  it. Real matches share 44+ non-zero u16 values; chance matches share at most about 38.
- Row numbers and slot numbers are small integers that occur all over `game_db` by chance, so
  "does the value occur" tests mean nothing there without a random baseline.
- The upstream fm27-scout-code project lists `player_stats_hist_dt` as schema 7 but does not
  decode it.

## Still unknown

- Which cup or continental competition a row of kind 2 or 3 is.
- The meaning of @7 and of the byte after date a (0x00, 0x10, 0x14 seen).
- Year semantics (season start or calendar year), see above. The importer labels a season
  `2047/48` from its year, which assumes season start.

## Implementation

- `src/utils/fmSave/careerHistory.js` reads the slot from each player's record, finds the index
  frame by peeking candidate headers, streams the history section once (4 MB reads through
  fzstd's streaming `Decompress`), and folds each player's rows into one entry per year and
  team, leaving out friendlies, plus one per year for internationals. It fails closed: any layout check that fails leaves every career undefined and adds a
  `career history unavailable: ...` warning, and the rest of the import goes on. The current
  season is added from the season-statistics lines when the table lacks it, one entry per team:
  after a move, the table already has the spell that ended.
- `src/utils/fmSave/careerExport.js` turns careers into a compact JSON document keyed by CSV
  UID: `{version, fields, clubs, players: {uid: [[year, kind, club, teamSlot, starts, subs,
  goals, assists, minutes, ratingSum, rated], ...]}}`. `stats` has the other statistics of each
  season with appearances, packed as varints (`packStats`). The worker gzips it: 85 MB → 32 MB on
  a save from 2049, 41 MB on one from 2058. Over the server's limit of 48 MB it goes without
  `stats`, and the import has a warning.
- Careers are read after the player table has been sent, which needs none of them: first those
  of the managed club's players (`teamOnly`, a document with `"scope":"team"`), then everyone's,
  unless the user chose their team only on the Save Import page. The answer to the first PUT has
  the token for the second. A `team` document never replaces everyone's.
- After the full dataset upload, the save-import store PUTs it to
  `/api/career-history/{datasetId}` with the one-time `careerHistoryToken` that the upload
  response carries when the form had `careerHistory=pending`. `src/api/career_history.go`
  validates it while stream-decoding, stores it in config storage as
  `career-history/<id>.json.gz` and deletes it with the dataset. Parsing the
  2058 save's file takes 3.2 s and retains about 107 MB. Files of version 1, from before friendlies
  were left out, are still read; their seasons are marked `withFriendlies`.
- `GET /api/career-history/{datasetId}/{uid}` serves one player's seasons (404 when the dataset
  has no career history). `player-detail/CareerTable.vue` shows the club seasons and totals in
  PlayerDetailDialog, and opens `CareerDetailDialog.vue` with all stats and the internationals. While this browser is still importing the dataset it shows a skeleton
  instead of asking, and loads the seasons once the PUT is done (`careerHistory` in
  `saveImportStore.js`).
