# FM27 save format: club budgets

Where an FM27 `.fm` save keeps what a club can spend. The importer reads it in
`src/utils/fmSave/clubs.js` and stores the managed club's budgets with the Managed club. The
Players page opens with what is left of them as the highest transfer value and salary: the wage
limit is the wage budget less the wages paid.

## The full finance block

A club's record in `game_db` has a finance byte after its names: `1` for a club with full finances,
which the managed club has. From the byte after it, in pounds:

```text
+0    i32   transfer budget as the board set it
+4    i32   what is left of the transfer budget
+21   u32   wages paid a week
+62   u32   wage budget a week
```

The same block has the club's monthly finances, 49 bytes a month. They end at the last month's end,
so they miss the signings since.

## How it was checked

- The clubs whose value is that of their last monthly row, in a Man City save of 14 August 2028 (571
  clubs) and a Montana save of 17 July 2062 (320 clubs): `+62` 519 and 318, `+0` 443 and 278. `+4` and
  `+21` move during the month, so they match for fewer clubs.
- In saves of one career a week or two apart, `+4` moves and `+62` does not.
- Not compared with the numbers on the game's own finance screen.

## In the app

- Only the save's managed club has budgets, and only in Datasets imported since they are read.
- The Players and Scouting pages open with them as limits, and the Scout Assistant is told them.
- A budget of 0 or less sets no limit, since a limit of 0 means none.
- Free agents have no fee and stay within any highest transfer value; for the salary they count with
  what they are likely to ask for ([WAGE_ESTIMATES.md](WAGE_ESTIMATES.md)).
- A saved or shared search, a link with `?search=` or a link to a Scouting search opens without the budgets.
