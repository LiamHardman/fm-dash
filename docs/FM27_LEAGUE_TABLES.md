# FM27 save format: league tables

Where an FM27 `.fm` save keeps the current table of each league. The importer reads the tables of
the active leagues in `src/utils/fmSave/leagueTables.js`, and the Leagues page shows them.

## Which leagues are active

`save_game_summary` starts, after 8 bytes, with a length-prefixed string of four fields for each
nation and gender:

```text
760,MALE,1,0,390,FEMALE,0,0
nation's database id, gender, lowest level (from 0), not decoded (always 0)
```

A level can have several divisions: Italy's third has three.

## Tables

Each competition has a section `comp_<database id>.dat` in the `rgman` group, active or not. A
table is a `u16` number of teams, then a row for each, in the order of the table:

```text
+0    u32   team id (as in the player records)
+4    u8    position, from 0
+5    u8    ff in the second copy of the table, else a position
+6          not decoded; some are earlier positions
+23   u32   ffffffff
+27   4 records of 17 bytes: overall, home, away and one that is not decoded
+95         results against each opponent, in most leagues; the length varies
```

A record:

```text
@0    u8    not decoded, mostly the same as @1
@1    u8    played
@2    u8    won
@3    u8    drawn
@4    u8    lost
@5    u8    0
@6    u16   goals for
@8    u16   goals against
@10   i16   points
@12   u8    0
@13   u32   ffffffff
```

- **Points** differ from three for a win and one for a draw where the game deducted some, or carried
  them over: Romania's groups start from half those of the regular season.
- **Every table is there twice.** The second copy has the same rows with another number at +4.
- **A split league** (Romania) has its full table first, then one for each group. Scotland's
  Premiership stays one table.
- **Parts of a season** can have tables too (the Dutch second division's periods, South Africa).
  They are of all, or nearly all, of the same teams. The importer leaves them out.
- Before the first match, a table is all zeros and in alphabetical order.

Nothing points to a table, so the reader finds rows by their shape. A row counts when its team exists,
its records are sound and home and away add up to overall. A table counts when its rows run from the
first position to the last. A league counts when goals for equal goals against, and wins equal
losses, over all its teams. Anything else gives no table, and an active nation without one gives a
warning.

## How it was checked

On 46 saves of three careers, builds 27.0.0 to 27.2.1, with game dates from 2027 to 2061:

- Every active nation had a table, for as many levels as are active or more.
- Where a row's results against each opponent could be read, they added up to its overall record.

## Not checked

- The tables have not been compared with the game's own screen.
- A league that plays two full tournaments a year (Argentina, Mexico): the second one's table would
  be taken for a part of the season, and left out.
- Leagues with conferences are only covered by a unit test.

## Divisions before the first match

A club's Division comes from its latest league match in the log. A new career has none, so until
then it comes from the tables, which are there from the start. Only active leagues have one, so
clubs elsewhere have no Division yet. Without this, the managed club of a new career was not
detected, as it needs a Division.

## Implementation

- `leagueTables.js` returns `{id, name, country, women?, phases}` for each league. A phase is a list
  of tables: one, unless the league is in groups. A split adds a phase.
- The worker sends them with the player table, as `leagueTables` in the upload.
- `src/api/league_tables.go` checks them, keeps them in config storage as `league-tables/<id>.json`
  and serves them at `GET /api/league-tables/{datasetId}`.
- `src/components/LeagueTable.vue` shows a league's tables, the latest phase first.
- Saves imported before this have to be imported again.
