package main

import (
	"math"
	"strings"
)

// clubView is a Dataset as one club sees it: what a free agent is likely to ask of it, and who is
// likely to join it. Its zero value knows neither.
type clubView struct {
	wages     *wageModel
	wageLevel float64
	club      clubKey
	// reputation is 1 to 10,000; 0 when the Dataset has none, as only save imports do.
	reputation int
}

// viewFor pitches the estimates at what a club pays; an empty club pays like the average one, and
// nobody's interest in it is known. Without a division the name decides.
func (ds *Dataset) viewFor(club, division string) clubView {
	v := clubView{club: clubKey{club, division}}
	if ds.wageModel != nil {
		if m := ds.wageModel(); m != nil {
			v.wages, v.wageLevel = m, m.clubLevel(club, division)
		}
	}
	if club != "" {
		for i := range ds.Players {
			if p := &ds.Players[i]; p.ClubReputation() > 0 && v.owns(p.Club(), p.Division()) {
				v.reputation = p.ClubReputation()
				break
			}
		}
	}
	return v
}

// managedClubView is the view of the club the user manages, or of no club when that is not set.
func (ds *Dataset) managedClubView() clubView {
	team, _ := getManagedTeam(ds.ID)
	return ds.viewFor(team.Club, team.Division)
}

func (v clubView) owns(club, division string) bool {
	return v.club.club != "" && club == v.club.club && (v.club.division == "" || division == v.club.division)
}

// wage is the player's wage, or for a free agent without one what they are likely to ask for.
// 0 is unknown.
func (v clubView) wage(p *Player) (wage int64, isEstimate bool) {
	if p.WageAmount > 0 || v.wages == nil || !hasNoClub(p) {
		return p.WageAmount, false
	}
	ca, age := p.CA(), ageOf(p)
	if ca <= 0 || age <= 0 {
		return 0, false
	}
	ca = min(max(ca, v.wages.minCA), v.wages.maxCA)
	return roundEstimate(math.Exp(v.wages.logWage(ca, age, isGoalkeeper(p)) + v.wageLevel)), true
}

// estimateMark starts the text of a wage that is an estimate.
const estimateMark = "~"

func hasEstimatedWage(p *Player) bool { return strings.HasPrefix(p.Wage(), estimateMark) }

// show puts the estimates in the caller's copy of a player: the player's interest, and a wage with
// a text that starts with estimateMark.
func (v clubView) show(row *Player, currency string) {
	row.SetInterest(v.interest(row))
	if wage, isEstimate := v.wage(row); isEstimate {
		row.WageAmount = wage
		row.SetWage(estimateMark + currency + shortAmount(wage) + " p/w")
	}
}

// ---- Interest ----

// interestLevel is a guess at whether a player would join the club. FM works the real answer out
// while it runs and does not save it. How the guess was made is in docs/TRANSFER_INTEREST.md.
type interestLevel uint8

const (
	interestUnknown interestLevel = iota
	interestUnlikely
	interestDoubtful
	interestPossible
	interestLikely
)

var interestNames = [...]string{"", "unlikely", "doubtful", "possible", "likely"}

func (l interestLevel) String() string { return interestNames[l] }

// interestLevelOf reads a name; an unknown one is interestUnknown.
func interestLevelOf(name string) interestLevel {
	for i, known := range interestNames {
		if strings.EqualFold(name, known) {
			return interestLevel(i)
		}
	}
	return interestUnknown
}

// interestSteps are how far a player's reputation may be above the club's, best level first: about
// 50%, 80% and 95% of the players who joined a club in two careers were within them. The room
// shrinks as the club's reputation grows, and free agents accept a bigger step down.
var interestSteps = [...]struct {
	level                               interestLevel
	base, perThousand, freeAgent, least float64
}{
	{interestLikely, 750, -170, 700, 0},
	{interestPossible, 1250, -190, 650, 100},
	{interestDoubtful, 2050, -260, 400, 300},
}

// interest is unknown for the club's own players, out on loan or not.
func (v clubView) interest(p *Player) interestLevel {
	if v.reputation <= 0 || p.Reputation() <= 0 || v.owns(p.Club(), p.Division()) || v.owns(p.ParentClub(), p.ParentDivision()) {
		return interestUnknown
	}
	above := float64(p.Reputation() - v.reputation)
	for _, step := range interestSteps {
		room := step.base + step.perThousand*float64(v.reputation)/1000
		if hasNoClub(p) {
			room += step.freeAgent
		}
		if above <= max(room, step.least) {
			return step.level
		}
	}
	return interestUnlikely
}

// allows reports whether a player's interest is at least a level. A player whose interest is not
// known is never left out.
func (v clubView) allows(p *Player, least interestLevel) bool {
	level := v.interest(p)
	return level == interestUnknown || level >= least
}
