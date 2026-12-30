package main

// A save puts a club's reserve and youth players in the division of the club, and adds up the
// statistics of every team someone played for. Matches of those teams say nothing about how good a
// player is in the division.

// Columns of a save import, only filled for who also played for reserve or youth teams this season:
// their minutes, appearances and average rating ("-" for none) without those teams. They stay raw text.
const (
	firstTeamMinutesColumn = "First Team Minutes"
	firstTeamAppsColumn    = "First Team Apps"
	firstTeamRatingColumn  = "First Team Rating"
)

// inFirstTeam reports whether p is in their club's first team, or the import doesn't say.
func inFirstTeam(p *Player) bool { return p.TeamSlot() <= 1 }

func firstTeamMinutes(p *Player) float64 {
	if text, ok := p.RawAttr(firstTeamMinutesColumn); ok {
		minutes, _ := leadingFloat(text)
		return minutes
	}
	return minutesOf(p)
}

// firstTeamRating is the average match rating, if p has one.
func firstTeamRating(p *Player) (float64, bool) {
	if text, ok := p.RawAttr(firstTeamRatingColumn); ok {
		rating, ok := leadingFloat(text)
		return rating, ok && rating != 0
	}
	return averageRating(p)
}

// playsInFirstTeam reports whether p is in the first team and their statistics are mostly from
// first-team matches.
func playsInFirstTeam(p *Player) bool {
	return inFirstTeam(p) && firstTeamMinutes(p)*2 >= minutesOf(p)
}

// firstTeamStatsOf gives the appearances and rating in first-team matches, by UID and column, of the
// players whose import tells them apart. Player JSON has no raw text.
func firstTeamStatsOf(players []Player) map[int64]map[string]string {
	var stats map[int64]map[string]string
	for i := range players {
		rating, ok := players[i].RawAttr(firstTeamRatingColumn)
		if !ok {
			continue
		}
		if stats == nil {
			stats = make(map[int64]map[string]string)
		}
		stats[players[i].UID] = map[string]string{
			firstTeamRatingColumn: rating,
			firstTeamAppsColumn:   players[i].RawAttrValue(firstTeamAppsColumn),
		}
	}
	return stats
}
