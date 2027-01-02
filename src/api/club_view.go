package main

import (
	"math"
	"slices"
	"strings"
	"sync"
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
	// leagueReputation is the mean reputation of the clubs in the club's division, or the club's own.
	leagueReputation int
	clubs            map[clubKey]clubStanding
}

// clubStanding is how good a club is.
type clubStanding struct {
	reputation int // 0 when not known
	// standard is the mean ability of the best players under contract, 0 when not known.
	standard float64
}

// standardPlayers is how many of a club's players make its standard.
const standardPlayers = 16

// contractClub is the club a player has a contract with, which for a player on loan is not where they play.
func contractClub(p *Player) clubKey {
	if p.ParentClub() != "" {
		return clubKey{p.ParentClub(), p.ParentDivision()}
	}
	return clubKey{p.Club(), p.Division()}
}

// lazyClubStandings works the standings out once, when they are first asked for.
func lazyClubStandings(players []Player) func() map[clubKey]clubStanding {
	return sync.OnceValue(func() map[clubKey]clubStanding { return clubStandings(players) })
}

func clubStandings(players []Player) map[clubKey]clubStanding {
	standings, abilities := map[clubKey]clubStanding{}, map[clubKey][]int{}
	for i := range players {
		p := &players[i]
		if hasNoClub(p) {
			continue
		}
		if p.ClubReputation() > 0 {
			standings[clubKey{p.Club(), p.Division()}] = clubStanding{reputation: p.ClubReputation()}
		}
		if p.CA() > 0 {
			club := contractClub(p)
			abilities[club] = append(abilities[club], p.CA())
		}
	}
	for club, standing := range standings {
		standing.standard = meanOfBest(abilities[club], standardPlayers)
		standings[club] = standing
	}
	return standings
}

// meanOfBest is the mean of the n highest, or of all when there are fewer; 0 of none. It sorts them.
func meanOfBest(abilities []int, n int) float64 {
	if len(abilities) == 0 {
		return 0
	}
	slices.Sort(abilities)
	best, sum := abilities[max(0, len(abilities)-n):], 0
	for _, ability := range best {
		sum += ability
	}
	return float64(sum) / float64(len(best))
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
	if v.reputation > 0 && ds.clubStandings != nil {
		v.clubs = ds.clubStandings()
	}
	return v
}

// bestPlayers is how many of a club's players make its level.
const bestPlayers = 5

// readClub finds what interest needs to know of the club. A club without a reputation needs none of it.
func (v *clubView) readClub(players []Player) {
	var abilities []int
	division := ""
	for i := range players {
		p := &players[i]
		if p.ClubReputation() <= 0 || !v.owns(p.Club(), p.Division()) {
			continue
		}
		if v.reputation == 0 {
			v.reputation, v.nation, division = p.ClubReputation(), p.BasedIn(), p.Division()
		}
		if p.CA() > 0 {
			abilities = append(abilities, p.CA())
		}
	}
	v.level = meanOfBest(abilities, bestPlayers)
	v.leagueReputation = v.reputation
	if v.nation == "" {
		return
	}
	counts, most := map[string]int{}, 0
	league := map[string]int{} // the reputation of each club in the division
	for i := range players {
		p := &players[i]
		if p.BasedIn() != v.nation {
			continue
		}
		if nationality := p.Nationality(); nationality != "" {
			counts[nationality]++
			if n := counts[nationality]; n > most {
				v.nationality, most = nationality, n
			}
		}
		if division != "" && p.Division() == division && p.ClubReputation() > 0 {
			league[p.Club()] = p.ClubReputation()
		}
	}
	if len(league) > 0 {
		sum := 0
		for _, reputation := range league {
			sum += reputation
		}
		v.leagueReputation = sum / len(league)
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

// What makes a player without a club reluctant to join, in points. The numbers were fitted on the
// transfers of two careers and rounded, then tried on a third.
const (
	// For each point of reputation the player has over the club's and the room on top of it, which
	// is larger for who has long been without a club.
	reluctancePerReputation = 3.0 / 1000
	reputationRoom          = 400
	reputationRoomIdle      = 1000

	// For a player from the club's nation who is better known abroad than at home, and whose world
	// reputation is over the club's less some.
	reluctanceKnownAbroad = 4.0
	worldBelowClub        = 600

	// For each point of CA over the club's level, less a little.
	reluctancePerAbility = 0.2
	abilityBelowLevel    = 2

	// For each point of reputation the club is short of worldFamous, when the player is not from its
	// nation.
	reluctanceAbroad = 1.8 / 1000
	worldFamous      = 8000

	// After so many days without a club a player settles for less.
	idleDays       = 120
	idleReluctance = -2.0
)

// What makes a player under contract reluctant to join. They mostly compare the club with their own.
const (
	// For each point of reputation their own club has over this one and the room on top of it. Small
	// clubs have more room: for each point they are short of smallClub.
	reluctancePerStepDown = 7.0 / 1000
	stepDownRoom          = 600
	stepDownRoomSmall     = 0.5
	smallClub             = 6000

	// What takes the step down off a player whose own club can spare them: for each point of ability
	// they are short of its standard, and when it has them listed. Up to youngAge their potential counts.
	stepDownPerSpareAbility = 0.3
	stepDownListed          = 3.0
	youngAge                = 23

	// The reputation and ability that count against the club, the larger reluctance of the two.
	contractedReputationRoom = 800
	contractedAbilityRoom    = 10

	// For each point of reputation the clubs of its league are short of strongLeague on average, when
	// the player neither is from its nation nor plays there. A famous club makes up for a weak league.
	reluctanceWeakLeague = 3.0 / 1000
	strongLeague         = 6800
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
	reluctance := 0.0
	if hasNoClub(p) {
		reluctance = v.freeAgentReluctance(p)
	} else {
		reluctance = v.contractedReluctance(p)
	}
	for _, step := range interestSteps {
		if reluctance <= step.most {
			return step.level
		}
	}
	return interestUnlikely
}

// isCompatriot reports whether a player has the nationality of the club's nation.
func (v clubView) isCompatriot(p *Player) bool {
	return p.Nationality() == v.nationality || slices.Contains(p.SecondNationalities(), v.nationality)
}

func (v clubView) freeAgentReluctance(p *Player) float64 {
	reluctance, room := 0.0, reputationRoom
	if p.DaysWithoutClub() >= idleDays {
		reluctance, room = idleReluctance, reputationRoomIdle
	}
	reluctance += reluctancePerReputation * float64(max(0, p.Reputation()-v.reputation-room))
	if v.level > 0 {
		reluctance += reluctancePerAbility * max(0, float64(p.CA()+abilityBelowLevel)-v.level)
	}
	switch {
	case v.nation == "" || p.BasedIn() == v.nation:
	case v.isCompatriot(p):
		if world := p.WorldReputation(); world > 0 && world > v.reputation-worldBelowClub {
			reluctance += reluctanceKnownAbroad
		}
	default:
		reluctance += v.abroadReluctance()
	}
	return reluctance
}

// abroadReluctance is that of a player from abroad without a club.
func (v clubView) abroadReluctance() float64 {
	return reluctanceAbroad * float64(max(0, worldFamous-v.reputation))
}

func (v clubView) contractedReluctance(p *Player) float64 {
	byReputation := reluctancePerReputation * float64(max(0, p.Reputation()-v.reputation-contractedReputationRoom))
	byAbility := 0.0
	if v.level > 0 {
		byAbility = reluctancePerAbility * max(0, float64(p.CA()-contractedAbilityRoom)-v.level)
	}
	reluctance := max(byReputation, byAbility) + v.stepDownReluctance(p)
	if v.nation != "" && p.BasedIn() != v.nation && !v.isCompatriot(p) {
		reluctance += min(v.abroadReluctance(), reluctanceWeakLeague*float64(max(0, strongLeague-v.leagueReputation)))
	}
	return reluctance
}

// stepDownReluctance is that of a player whose own club is the better known one.
func (v clubView) stepDownReluctance(p *Player) float64 {
	own := v.clubs[contractClub(p)]
	room := stepDownRoom + stepDownRoomSmall*float64(max(0, smallClub-v.reputation))
	reluctance := reluctancePerStepDown * (float64(own.reputation-v.reputation) - room)
	if reluctance <= 0 {
		return 0
	}
	ability := p.CA()
	if ageOf(p) <= youngAge {
		ability = max(ability, p.PA())
	}
	if ability > 0 {
		reluctance -= stepDownPerSpareAbility * max(0, own.standard-float64(ability))
	}
	if slices.Contains(infCodes(p.Inf()), "Wnt") {
		reluctance -= stepDownListed
	}
	return max(0, reluctance)
}

// allows reports whether a player's interest is at least a level. A player whose interest is not
// known is never left out.
func (v clubView) allows(p *Player, least interestLevel) bool {
	level := v.interest(p)
	return level == interestUnknown || level >= least
}
