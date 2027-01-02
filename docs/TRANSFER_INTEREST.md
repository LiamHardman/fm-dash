# Would a player join?

FM works out a player's interest in a club while it runs and does not write it to the save. The
Interest column and filters are a guess, made in `src/api/club_view.go` from what is in the save.
The Scouting page shows only players who are at least possible, unless told otherwise.

## The rule

A player starts with no reluctance. Up to 0.5 is likely, up to 1.8 possible, up to 3.3 doubtful, and more
is unlikely. What adds to it depends on whether the player has a club.

**Under contract**, players mostly compare the club with their own. For a player on loan that is the club
they have the contract with, not the one they play for.

| | Reluctance |
| --- | --- |
| Step down | 7 for each 1,000 their club's reputation is over this club's, beyond the first 600 and half of what this club is short of 6,000 |
| ... their club can spare them | 0.3 off the step down for each point of CA below the mean of their club's best 16. Up to the age of 23 the PA counts when it is higher |
| ... listed (the `Wnt` flag) | 3 off the step down |
| Reputation or ability, the larger | 3 for each 1,000 the player has over the club's reputation, beyond the first 800; 0.2 for each point of CA over the mean of the club's five best players plus 10 |
| From abroad | 3 for each 1,000 the clubs of the league are short of 6,800 on average, but never more than without a club. Nothing for who has the nationality of the club's nation or plays there |

**Without a club:**

| | Reluctance |
| --- | --- |
| Reputation | 3 for each 1,000 the player has over the club's, beyond the first 400 (1,000 when long without a club) |
| Ability | 0.2 for each point of CA over the mean of the club's five best players less 2 |
| Known abroad | 4 for a player from the club's nation who is over 300 better known now than at home, and whose world reputation is above the club's less 600 |
| From abroad | 1.8 for each 1,000 the club's reputation is short of 8,000, unless the player has the nationality of the club's nation |
| Long without a club | 2 less, from 120 days on |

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

**Under contract, against the game.** In a save of June 2027 the user manages Hull City (Premier League,
reputation 6,230) and told who would join. The rule before, which was the one for free agents, had 6 of
the 15 right: it marked down everyone from abroad, and called Williams-Barnett and McAidoo likely. The
reputation of the club they have the contract with tells them all apart:

| Would join | Own club | | Would not | Own club |
| --- | --- | --- | --- | --- |
| Gabriel Wesseh | Fredrikstad 5,600 | | Andrés Cuenca (on loan) | Como 7,103 |
| Tom Atcheson | Blackburn 5,897 | | Hákon Arnar Haraldsson | Lille 7,358 |
| Dereck Moncada | Lugano 6,000 | | Luca Williams-Barnett (on loan) | Tottenham 7,652 |
| Gilberto Mora | Tijuana 6,200 | | Jeanuël Belocian (on loan) | Leverkusen 7,750 |
| Kévin Danois | Auxerre 6,250 | | Lennart Karl | Bayern 8,875 |
| Matteo Prati (on loan) | Cagliari 6,450 | | Ryan McAidoo (on loan) | Man City 9,106 |
| Everardo López | Toluca 6,700 | | | |
| Harry Gray (on loan) | Leeds 6,861 | | | |
| Luca Weinhandl | Sturm Graz 6,900 | | | |

The player's own reputation does not: Mora has 7,474, more than any who refused. The new rule has all 15
right, in that save and in one of seven months before. The numbers were chosen with these players, so they
do not test it; the transfers below do.

**Without a club, against the game.** In a save of January 2027 the user manages Itabaiana (Brazil, reputation 4,468,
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

**Against transfers.** Who changed clubs between two saves of a career: Hull City (November 2026 to June
2027), Man City (May to August 2028) and a Bulgarian one (May to August 2050). Players count when they are
at most 5 CA under the mean of the 16 best at the club they joined.

- Above a reputation of 5,500, few joined a club over 800 below their own. Those who did were 26 to 32
  years old (medians), 8 to 18 CA under the best 16 of their own club, and up to 7% were 21 or younger.
- Of the players who joined, the share that is at least possible, by the reputation of the club they joined,
  before and after the change:

| Club joined | Hull City | Man City | Bulgaria |
| --- | --- | --- | --- |
| 3,000 to 4,300 | 70% to 90% | 76% to 84% | 87% to 93% |
| 4,300 to 5,300 | 73% to 94% | 77% to 81% | 85% to 91% |
| 5,300 to 6,000 | 76% to 86% | 65% to 67% | 94% to 94% |
| 6,000 to 7,000 | 71% to 93% | 63% to 78% | 75% to 89% |
| over 7,000 | 93% to 93% | 97% to 98% | 93% to 90% |

- Telling players who joined from others just as good, all of the club's own nation, the rule before had an
  AUC of 0.41 to 0.59 (0.5 is a coin toss). Now it is 0.51 to 0.60.
- With players from abroad among the others the rule before told them apart better at clubs over 5,300 (an
  AUC of 0.77 against 0.68 for Man City, 6,000 to 7,000). That is mostly where clubs look for players, not who
  would join, which the answers for Hull City show.

## Limits

- "Likely" is not a promise. Few answers from the game are known, of two clubs.
- It knows nothing of promised playing time, rival offers, favoured clubs or where a player wants to live.
- Who joined also depends on whom the clubs wanted, so part of the nation's weight is where clubs look.
- The answers of players under contract are all for one Premier League club. Weak leagues and small clubs
  have only the transfers to go by.
- For clubs of a reputation over 7,000 most good players are at least possible, so it says less there.
