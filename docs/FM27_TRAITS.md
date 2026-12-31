# FM27 save format: player traits

Where an FM27 `.fm` save keeps a player's traits (preferred moves). The importer reads them in
`src/utils/fmSave/traits.js`, and the player dialog shows them.

They are 64 bits, one per trait, in the 8 bytes before the ids of a person's names in `game_db`
(`blockStart - 8` in `src/utils/fmSave/persons.js`). Offset and names come from
[fm27-scout-code](https://github.com/shlk20/fm27-scout-code). `TRAIT_LABELS` lists them by bit.

The CSV has them in its `Traits` column, as labels joined with `, `. The backend stores them as the
same 64 bits (`src/api/player_traits.go`), so a label must keep its bit. Datasets imported before
the column existed have no traits until the save is imported again.

## How it was checked

On five saves (builds 27.0.0 and 27.2.1, 78,000 to 400,000 players each):

- 18% to 35% of the players have a trait, and 53% to 78% of those with a CA of 120 or more.
- Nobody has both of a pair that excludes itself: runs with ball often and rarely, dives and does
  not dive into tackles, moves and does not move into channels.
- "Moves ball to left foot" is for left-footed players (96% to 100%), "Plays ball with feet" for
  goalkeepers (99% to 100%).
- Known players match: Haaland tries to beat the offside trap, Kane demands to take penalties,
  Yamal curls the ball and cuts inside from the right.
- Between saves of one career 8 years apart, players kept 99% of their traits.

They were not compared with the trait list that the game shows.

## What is less certain

- **Bit 48**, "Uses long throw to start counter attacks" in fm27-scout-code, is spread over all
  positions and few of its players are goalkeepers. It is left out.
- **Bit 53** is never set.
- **Bit 63**, "Will retire at top", was set for one player in all five saves.
