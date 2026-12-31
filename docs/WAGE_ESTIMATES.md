# What free agents may ask for

A save has no wage for most free agents, so a highest wage could not leave out those who are too
expensive. `src/api/wage_demand.go` estimates it, for the
Players and Scouting pages, the AI scout, the Scout Assistant and the Bargain Hunter.

## The estimate

It is fitted once for each Dataset, on the wages of everyone under contract in it (300 or more, at
least 20 a week, not on loan): the logarithm of the wage by

- Current Ability, up to its cube
- age, its square, and the years over 31
- whether the player is a goalkeeper
- the club: how far it pays above or below the average for such players, mixed with three average players

A free agent's estimate is pitched at the wage level of the managed club, or at an average club
when there is none. It is rounded to two digits and shown with a `~`. A free agent for whom the save
still has a wage keeps that one.

## How it was tested

On players who were free in one save and had a club in a later one of the same career: the estimate
from the first save, at the club they joined, against the wage they got.

| Saves | Signed | Median error | Within 2x | Within 3x |
| --- | --- | --- | --- | --- |
| Man City, May to August 2028 | 171 | 1.49x | 81% | 96% |
| Montana, May to August 2050 | 112 | 1.44x | 75% | 96% |

- Without the club, 61% and 73% were within 2x. Reputation instead of Current Ability only did not help.
- An import of only the best 20% of players does as well for the players in it.
- For the 22 who still had an old wage, that was a little closer than the estimate.

## Limits

- It is what players agreed to, not what they first ask for, and says nothing of who would join.
- Most of those signings were at other clubs than the user's.
- Signing-on and agent fees are not in it.
