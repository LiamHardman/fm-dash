package main

import "strings"

// ratingSection is the part of the pitch a formation slot counts towards.
type ratingSection int

const (
	sectionAttack ratingSection = iota
	sectionMidfield
	sectionDefence
	sectionCount
)

// ratingSlot is one kind of formation slot: the short position that fills it and its section.
type ratingSlot struct {
	position string
	section  ratingSection
}

// Indices into ratingSlots.
const (
	slotGK = iota
	slotDR
	slotDL
	slotDC
	slotWBR
	slotWBL
	slotDM
	slotMR
	slotML
	slotMC
	slotAMR
	slotAML
	slotAMC
	slotST
	ratingSlotCount
)

var ratingSlots = [ratingSlotCount]ratingSlot{
	slotGK:  {"GK", sectionDefence},
	slotDR:  {"DR", sectionDefence},
	slotDL:  {"DL", sectionDefence},
	slotDC:  {"DC", sectionDefence},
	slotWBR: {"WBR", sectionDefence},
	slotWBL: {"WBL", sectionDefence},
	slotDM:  {"DM", sectionMidfield},
	slotMR:  {"MR", sectionMidfield},
	slotML:  {"ML", sectionMidfield},
	slotMC:  {"MC", sectionMidfield},
	slotAMR: {"AMR", sectionAttack},
	slotAML: {"AML", sectionAttack},
	slotAMC: {"AMC", sectionMidfield},
	slotST:  {"ST", sectionAttack},
}

// ratingFormations lists the formations calculateTeamRatings tries, slots in fill order.
var ratingFormations = [][]int{
	{slotGK, slotDR, slotDC, slotDC, slotDL, slotMR, slotMC, slotMC, slotML, slotST, slotST},    // 4-4-2
	{slotGK, slotDR, slotDC, slotDC, slotDL, slotMC, slotMC, slotMC, slotAMR, slotST, slotAML},  // 4-3-3
	{slotGK, slotDR, slotDC, slotDC, slotDL, slotDM, slotDM, slotAMR, slotAMC, slotAML, slotST}, // 4-2-3-1
	{slotGK, slotDC, slotDC, slotDC, slotWBR, slotMC, slotMC, slotMC, slotWBL, slotST, slotST},  // 3-5-2
	{slotGK, slotDR, slotDC, slotDC, slotDL, slotDM, slotMR, slotMC, slotMC, slotML, slotST},    // 4-1-4-1
}

const (
	minSlotRating     = 10 // a player rated lower never fills a slot
	minRatedSlots     = 5  // fewer filled slots than this is not a viable team
	minRatedSquadSize = 11
	noSlotRating      = -1
	outOfRolePenalty  = 10
	roleNameSeparator = " - "
)

// slotRatings is a player's rating in each slot, noSlotRating where they can't play it.
type slotRatings [ratingSlotCount]int

// ratePlayerSlots rates p once in every slot they can play: their best role overall at that
// position, or their general Overall when no role covers it.
func ratePlayerSlots(p *Player) slotRatings {
	var best slotRatings
	for i := range p.RoleOverallCount() {
		role := p.RoleOverallAt(i)
		position, _, _ := strings.Cut(role.RoleName, roleNameSeparator)
		for slot := range ratingSlots {
			if ratingSlots[slot].position == position {
				best[slot] = max(best[slot], role.Score)
				break
			}
		}
	}

	fallback := p.Overall()
	if p.RoleOverallCount() > 0 {
		fallback = max(0, p.Overall()-outOfRolePenalty)
	}

	var ratings slotRatings
	for slot := range ratingSlots {
		ratings[slot] = noSlotRating
		for _, position := range p.ShortPositions() {
			if position != ratingSlots[slot].position {
				continue
			}
			rating := best[slot]
			if rating <= 0 {
				rating = fallback
			}
			if rating >= minSlotRating {
				ratings[slot] = rating
			}
			break
		}
	}
	return ratings
}

// calculateTeamRatings returns the overall and section ratings of the best formation the
// players can fill. It runs for every club and nation of a Dataset, so each player is rated
// once up front and only those ratings are compared per formation.
func calculateTeamRatings(players []Player) TeamRatings {
	return calculateSquadRatings(playerPointers(players))
}

func playerPointers(players []Player) []*Player {
	pointers := make([]*Player, len(players))
	for i := range players {
		pointers[i] = &players[i]
	}
	return pointers
}

// calculateSquadRatings is calculateTeamRatings for players of a shared Dataset, uncopied.
func calculateSquadRatings(players []*Player) TeamRatings {
	if len(players) < minRatedSquadSize {
		return TeamRatings{}
	}

	ratings := make([]slotRatings, len(players))
	for i := range players {
		ratings[i] = ratePlayerSlots(players[i])
	}

	var best TeamRatings
	for _, formation := range ratingFormations {
		if team := rateFormation(players, ratings, formation); team.BestOverall > best.BestOverall {
			best = team
		}
	}
	return best
}

// rateFormation fills formation's slots in order with the best unused player and averages the
// result. Repeated slots (two centre backs) each take a player, but only the last one counts
// towards the averages, as in the frontend's calculation.
func rateFormation(players []*Player, ratings []slotRatings, formation []int) TeamRatings {
	var filled slotRatings // rating of the player counted for each slot, 0 = unfilled
	used := make([]string, 0, minRatedSquadSize)

	for _, slot := range formation {
		bestPlayer, bestRating := -1, 0
		for i := range players {
			if ratings[i][slot] <= bestRating || players[i].Name == "" || isNameUsed(used, players[i].Name) {
				continue
			}
			bestPlayer, bestRating = i, ratings[i][slot]
		}
		if bestPlayer >= 0 {
			filled[slot] = bestRating
			used = append(used, players[bestPlayer].Name)
		}
	}

	var sums, counts [sectionCount]int
	total, count := 0, 0
	for slot, rating := range filled {
		if rating == 0 {
			continue
		}
		section := ratingSlots[slot].section
		sums[section] += rating
		counts[section]++
		total += rating
		count++
	}
	if count < minRatedSlots {
		return TeamRatings{}
	}

	average := func(section ratingSection) int {
		if counts[section] == 0 {
			return 0
		}
		return sums[section] / counts[section]
	}
	return TeamRatings{
		BestOverall: total / count,
		AttRating:   average(sectionAttack),
		MidRating:   average(sectionMidfield),
		DefRating:   average(sectionDefence),
	}
}

func isNameUsed(used []string, name string) bool {
	for _, u := range used {
		if u == name {
			return true
		}
	}
	return false
}

// rankedPlayers keeps the best players for one position, best first. Each player's score is
// computed once, when they are offered.
type rankedPlayers struct {
	players []*Player
	scores  []int
}

// insert adds candidate if they rank within limit. Ties keep the earlier player first.
func (r *rankedPlayers) insert(candidate *Player, score, limit int) {
	at := len(r.players)
	for at > 0 && (score > r.scores[at-1] ||
		(score == r.scores[at-1] && candidate.Overall() > r.players[at-1].Overall())) {
		at--
	}
	if at >= limit {
		return
	}
	r.players = append(r.players, nil)
	r.scores = append(r.scores, 0)
	copy(r.players[at+1:], r.players[at:])
	copy(r.scores[at+1:], r.scores[at:])
	r.players[at], r.scores[at] = candidate, score
	if len(r.players) > limit {
		r.players, r.scores = r.players[:limit], r.scores[:limit]
	}
}
