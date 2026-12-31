# Would a player join?

FM works out a player's interest in a club while it runs and does not write it to the save. The
Interest column and filters are a guess, made in `src/api/club_view.go` from what is in the save.
The Scouting page shows only players who are at least possible, unless told otherwise.

## The rule

A player starts with no reluctance. These add to it:

| | Reluctance |
| --- | --- |
| Reputation | 3 for each 1,000 the player has over the club's, beyond the first 400 (1,000 when long without a club) |
| Ability | 0.2 for each point of CA over the mean of the club's five best players less 2 |
| Known abroad | 4 for a player from the club's nation, who does not play there, is over 300 better known now than at home, and whose world reputation is above the club's less 600 |
| From abroad | 1.8 for each 1,000 the club's reputation is short of 8,000, unless the player has the nationality of the club's nation or plays there |
| Long without a club | 2 less, from 120 days on |

Up to 0.5 is likely, up to 1.8 possible, up to 3.3 doubtful, and more is unlikely.

The club's own players, also those out on loan, have no interest shown, and nobody has in a Dataset
without reputations or before a club is set. A filter keeps players whose interest is not known.

Reputations go from 1 to 10,000. A player has three: one now, one
at home in their own nation, and one in the world. The export has the first, and `World Reputation` only for
players over 300 better known now than at home.
The save has no date for when a player lost their club, but it keeps
the end of the last contract (`src/utils/fmSave/lastContract.js`), exported as `Days Without Club`.
Of 11,097 players released between two saves, on three builds, 10,153 had a date between those saves, 18
another and 926 none. Players without a date count as just released, as does everyone in a save imported
before the column existed.

## How it was tested

**Against the game.** In a save of January 2027 the user manages Itabaiana (Brazil, reputation 4,468,
five best players at CA 96) and listed who was "Persuadable" in the game, best first. The 30 players of
that screenshot are all free agents from Brazil, and:

- 29 of the 30 had been without a club for almost six months or longer. Free agents of the same
  reputation who had just been released were missing.
- None is above CA 105.
- Nobody is from abroad.
- Their reputation is up to 5,600.

The rule has all 30 as likely or possible. The user also asked fourteen players directly:

| Answer | Players | The rule |
| --- | --- | --- |
| Would join | Jael, Leandrinho, Bochecha, Douglas Jardel | likely |
| Would join | Dener, Róbson | likely |
| Would join | Pablo | possible |
| Would not | Fernando Karanga, Diego Lopes, Iago | unlikely |
| Would not | Karim Benzema, Gastón Togni, Brian Andrada, Eduardo Person | unlikely |

The answers that told the explanations for Karanga, Lopes and Iago apart:

| | Joins | Now | At home | World |
| --- | --- | --- | --- | --- |
| Pablo | yes | 5,750 | 5,750 | 2,750 |
| Dener | yes | 5,537 | 5,537 | 4,250 |
| Róbson | yes | 5,500 | 4,689 | 2,500 |
| Iago | no | 5,500 | 4,811 | 4,500 |
| Fernando Karanga | no | 5,889 | 5,250 | 4,500 |
| Diego Lopes | no | 5,920 | 5,000 | 4,100 |

No single one of these explains them, but "known abroad", which takes two, does. It was chosen on these
players, so they do not test it. The careers below do: among players from the club's nation who did not play
there, 2 of 332 who joined fit it, and 23 of 154 others.

Being missing from the screenshot does not mean a player refuses: Jael and Leandrinho were missing too.
The save dates a field of some free agents with the day itself. That is not interest either: the field had
that date for Togni, Andrada and Person, and not for Leandrinho.

**Against transfers.** The numbers were fitted on who changed clubs between two saves of a career, May to
August, and rounded: a Man City save (2028) and a Bulgarian one (2050). Players count when they are at
most 5 CA under the mean of the 16 best at the club they joined. The others are random players who are
as good.

| | Players | Likely | Possible | Doubtful | Unlikely |
| --- | --- | --- | --- | --- | --- |
| 2028, joined from a club | 1,471 | 61% | 17% | 9% | 14% |
| others | 6,176 | 3% | 3% | 4% | 90% |
| 2050, joined from a club | 2,644 | 80% | 12% | 4% | 4% |
| others | 10,722 | 2% | 1% | 3% | 94% |

The rule tells those who joined from the others with an AUC of 0.95 and 0.98. Reputation alone, which was
the rule before, has 0.69 and 0.74.

## Limits

- "Likely" is not a promise. Few answers from the game are known, all of them of one club.
- It knows nothing of promised playing time, rival offers, favoured clubs or where a player wants to live.
- Who joined also depends on whom the clubs wanted, so part of the nation's weight is where clubs look.
- None of those answers is of a player under contract.
- For clubs of a reputation over 7,000 most good players are at least possible, so it says less there.
