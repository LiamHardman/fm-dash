# FM27 save format: monthly attributes

An FM27 save keeps the attributes of the user's own players for every month since they joined.
Decoded on 25 December 2026 from one save (`montanatestsave2048.fm`, build 27.2.0). Re-check
against another save before relying on the details.

## Who has them

- The players of the club that the user manages, including those out on loan (49 of 49).
- Nobody else (0 of about 113,000), and not the 67 players still in the save who had left the club
  in the ten years before: the list goes when the player does.

A save can therefore not show how other clubs' players developed. Progression, which compares
several saves, can.

## Layout

In `game_db`, between a player's record and their closing person header:

```text
u32 count, then count blocks of 69 bytes, oldest first
  @0       u8   always 2
  @1..47   u8   attributes, 1..100, in the order of HISTORY_ATTRIBUTE_KEYS
  @48..68       not decoded (@48 was always 7)
```

- The 47 are all attributes but the hidden ones (dirtiness, consistency, important matches,
  injury proneness, versatility). The feet are missing too. No current or potential ability was
  found.
- The newest block matches the current attributes: 95% are equal and 99.7% within 1 of 100.
- Nothing marks the list. The reader finds it by its shape and by that match, so a layout that
  has moved gives no progress rather than wrong progress.

## Dates

The blocks have none. There is one for each month that began since the player joined, which held
for all 34 players with a join date, and the newest is that of the save's month. The longest list
had 125 (over ten years), with no sign of a limit.

## Not checked

- Other saves and builds.
- A save from the first day of a month: the newest block may still be that of the month before,
  which would date everything a month late.
- A manager who changed clubs, and a player who left and came back.

## Implementation

- `src/utils/fmSave/attributeHistory.js` reads the list, for the managed club's players only.
- `src/utils/fmSave/careerExport.js` sends it in the career history document, as `progress`:
  `{attributes, end: "2048-06", players: {uid: [[47 values], ...]}}`.
- `src/api/career_history.go` checks and stores it, and gives a player's own in `progress` of
  `GET /api/career-history/{datasetId}/{uid}`.
- PlayerDetailDialog offers Progress to the players who have it
  (`player-detail/ProgressView.vue`). Saves imported before this have to be imported again.
- The Year select beside Progress shows the player in an earlier year. Each year stands for the same
  month as the save's, or for the first month there is (`src/utils/playerYears.js`).
  `src/api/career_ratings.go` rates that month's attributes on today's weights and positions. The
  season's appearances, goals, assists and average rating come from the career history. The save
  has no value, wage, contract, personality, hidden attributes, ability or division from then, so
  they are left out, as are stars and percentiles, which compare with today's players.
