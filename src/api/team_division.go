package main

import "slices"

// playersWithClubMetadata returns a private projection for club-level grouping.
// Only string fields change; shared maps and slices must remain read-only.
// Player records in parsing, storage and player responses keep their source values.
func playersWithClubMetadata(players []Player) []Player {
	projection := make([]Player, len(players))
	copy(projection, players)
	CanonicalizePlayerClubMetadata(projection)
	return projection
}

// CanonicalizePlayerClubMetadata normalizes a private aggregation projection to
// each club's most common Division and BasedIn values. Loan rows can disagree
// with club-level metadata; never apply this transformation to source records.
func CanonicalizePlayerClubMetadata(players []Player) {
	clubs := newClubMetadata(players)
	for i := range players {
		division, basedIn := clubs.of(&players[i])
		players[i].SetDivision(division)
		players[i].SetBasedIn(basedIn)
	}
}

// clubMetadata is each club's most common Division and BasedIn, looked up per player: grouping
// a whole database by club needs no copy of its players.
type clubMetadata map[string]*clubVotes

type clubVotes struct{ division, basedIn valueVotes }

// valueVotes counts the values of one field. A club has few distinct ones, so a list will do.
type valueVotes struct {
	values []string
	counts []int
	best   int // index of the winner
}

func (v *valueVotes) add(value string) {
	if value == "" {
		return
	}
	i := slices.Index(v.values, value)
	if i < 0 {
		i = len(v.values)
		v.values = append(v.values, value)
		v.counts = append(v.counts, 0)
	}
	v.counts[i]++
	// Strict ">": the first value to reach a given count keeps priority on ties.
	if v.counts[i] > v.counts[v.best] {
		v.best = i
	}
}

func (v *valueVotes) winner(fallback string) string {
	if len(v.values) == 0 {
		return fallback
	}
	return v.values[v.best]
}

func newClubMetadata(players []Player) clubMetadata {
	clubs := make(clubMetadata)
	for i := range players {
		p := &players[i]
		if p.Club() == "" {
			continue
		}
		votes := clubs[p.Club()]
		if votes == nil {
			votes = &clubVotes{}
			clubs[p.Club()] = votes
		}
		votes.division.add(p.Division())
		votes.basedIn.add(p.BasedIn())
	}
	return clubs
}

// of returns p's club's Division and BasedIn, or p's own where the club has none.
func (c clubMetadata) of(p *Player) (division, basedIn string) {
	votes := c[p.Club()]
	if votes == nil {
		return p.Division(), p.BasedIn()
	}
	return votes.division.winner(p.Division()), votes.basedIn.winner(p.BasedIn())
}
