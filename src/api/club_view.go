package main

import (
	"math"
	"slices"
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
	// level is the mean ability of the club's best players, 0 when not known.
	level float64
	// nation is the club's, as BasedIn has it, and nationality what its people are called in
	// Nationality, whose names for some nations differ. Empty when not known.
	nation, nationality string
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
		v.readClub(ds.Players)
	}
	return v
}

// bestPlayers is how many of a club's players make its level.
const bestPlayers = 5

// readClub finds what interest needs to know of the club. A club without a reputation needs none of it.
func (v *clubView) readClub(players []Player) {
	var abilities []int
	for i := range players {
		p := &players[i]
		if p.ClubReputation() <= 0 || !v.owns(p.Club(), p.Division()) {
			continue
		}
		if v.reputation == 0 {
			v.reputation, v.nation = p.ClubReputation(), p.BasedIn()
		}
		if p.CA() > 0 {
			abilities = append(abilities, p.CA())
		}
	}
	if len(abilities) > 0 {
		slices.Sort(abilities)
		best := abilities[max(0, len(abilities)-bestPlayers):]
		for _, ability := range best {
			v.level += float64(ability) / float64(len(best))
		}
	}
	if v.nation == "" {
		return
	}
	counts, most := map[string]int{}, 0
	for i := range players {
		if p := &players[i]; p.BasedIn() == v.nation && p.Nationality() != "" {
			nationality := p.Nationality()
			counts[nationality]++
			if n := counts[nationality]; n > most {
				v.nationality, most = nationality, n
			}
		}
	}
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

// What makes a player reluctant to join, in points. The numbers were fitted on the transfers of two
// careers and rounded, then tried on a third.
const (
	// For each point of reputation the player has over the club's and the room on top of it, which
	// is larger for who has long been without a club.
	reluctancePerReputation = 3.0 / 1000
	reputationRoom          = 400
	reputationRoomIdle      = 1000

	// For a player from the club's nation, who does not play there, is better known abroad than at
	// home, and whose world reputation is over the club's less some.
	reluctanceKnownAbroad = 4.0
	worldBelowClub        = 600

	// For each point of CA over the club's level, less a little.
	reluctancePerAbility = 0.2
	abilityBelowLevel    = 2

	// For each point of reputation the club is short of worldFamous, when the player neither is from
	// its nation nor plays there.
	reluctanceAbroad = 1.8 / 1000
	worldFamous      = 8000

	// After so many days without a club a player settles for less.
	idleDays       = 120
	idleReluctance = -2.0
)

// interestSteps are the most reluctance of each level, best level first.
var interestSteps = [...]struct {
	level interestLevel
	most  float64
}{{interestLikely, 0.5}, {interestPossible, 1.8}, {interestDoubtful, 3.3}}

// interest is unknown for the club's own players, out on loan or not.
func (v clubView) interest(p *Player) interestLevel {
	if v.reputation <= 0 || p.Reputation() <= 0 || v.owns(p.Club(), p.Division()) || v.owns(p.ParentClub(), p.ParentDivision()) {
		return interestUnknown
	}
	reluctance, room := 0.0, reputationRoom
	if hasNoClub(p) && p.DaysWithoutClub() >= idleDays {
		reluctance, room = idleReluctance, reputationRoomIdle
	}
	reluctance += reluctancePerReputation * float64(max(0, p.Reputation()-v.reputation-room))
	if v.level > 0 {
		reluctance += reluctancePerAbility * max(0, float64(p.CA()+abilityBelowLevel)-v.level)
	}
	switch {
	case v.nation == "" || p.BasedIn() == v.nation:
	case p.Nationality() == v.nationality || slices.Contains(p.SecondNationalities(), v.nationality):
		if world := p.WorldReputation(); world > 0 && world > v.reputation-worldBelowClub {
			reluctance += reluctanceKnownAbroad
		}
	default:
		reluctance += reluctanceAbroad * float64(max(0, worldFamous-v.reputation))
	}
	for _, step := range interestSteps {
		if reluctance <= step.most {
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
