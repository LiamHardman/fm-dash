# Would a player join?

FM works out a player's interest in a club while it runs and does not write it to the save. The
Interest column and filters are a guess, made in `src/api/club_view.go` from two reputations that are
in the save (1 to 10,000): the player's current one and the club's. The parser reads them in
`src/utils/fmSave/` and the import carries them as the columns `Reputation` and `Club Reputation`.

## The rule

With R the club's reputation in thousands, a player is

| Interest | when their reputation is above the club's by at most | for a free agent |
| --- | --- | --- |
| Likely | 750 − 170R, at least 0 | 700 more |
| Possible | 1250 − 190R, at least 100 | 650 more |
| Doubtful | 2050 − 260R, at least 300 | 400 more |
| Unlikely | anything beyond | |

The club's own players, also those out on loan, have no interest shown, and nobody has in a Dataset
without reputations or before a club is set. A filter keeps players whose interest is not known.

## How it was tested

On the players who changed clubs between two saves of a career, May to August: 3,229 in a Man City
save (2028) and 5,002 in a Montana save (2050). Only those good enough to improve the squad they
joined are counted, against random other players who would improve it as well.

| | Joined | Likely | Possible | Doubtful | Unlikely |
| --- | --- | --- | --- | --- | --- |
| Man City save, from a club | 905 | 47% | 28% | 20% | 6% |
| others | | 13% | 14% | 22% | 51% |
| Man City save, free agents | 58 | 47% | 29% | 19% | 5% |
| others | | 27% | 20% | 17% | 37% |
| Montana save, from a club | 1,351 | 62% | 23% | 11% | 4% |
| others | | 20% | 13% | 19% | 47% |
| Montana save, free agents | 27 | 56% | 33% | 4% | 7% |
| others | | 38% | 16% | 13% | 34% |

- The table is of the data the rule was fitted on, before its numbers were rounded. Fitted on one
  career and tried on the other, 45/24/24/7% and 73/15/9/3% of those who left a club were likely,
  possible, doubtful and unlikely.
- The difference in reputation tells those who joined from the others with an AUC of 0.81 in both.
- The reputation of the player's present club, their ambition and their loyalty added next to nothing.

## Limits

- It is best at ruling out players who are out of reach. "Likely" is not a promise.
- It knows nothing of promised playing time, rival offers, favoured clubs or where a player wants to live.
- Who joined also depends on whom the clubs wanted.
- It was fitted on clubs with a reputation of 1,500 to 7,000. For the biggest clubs nearly everyone
  is likely, so it says little there.
