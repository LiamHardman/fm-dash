package main

import (
	"sort"
	"strconv"
	"strings"
)

// getPlayerOverallForRoleGo calculates the rating for a player in a specific role (EXACT same logic as frontend)
func getPlayerOverallForRoleGo(player Player, role string, positionSideMap, fallbackPositionMap, fmSlotRoleMatcher map[string][]string, fmMatcherToRoleKeyPrefix map[string]string) int {
	if player.Name == "" || role == "" {
		return 0
	}

	bestScoreForRole := 0

	// Check if player has role-specific overalls
	if player.RoleOverallCount() == 0 {
		// If no role-specific overalls, use player's general Overall as fallback
		return player.Overall
	}

	// Check if player has role-specific overalls (same logic as frontend)
	hasRoleOveralls := player.RoleOverallCount() > 0
	if !hasRoleOveralls {
		// If no role-specific overalls, use player's general Overall as fallback
		return player.Overall
	}

	// Get required positions for this role (same as frontend)
	upperSlotRole := strings.ToUpper(role)
	requiredPositions := []string{}
	if positions, exists := positionSideMap[upperSlotRole]; exists {
		requiredPositions = positions
	}

	// Check exact position matches first (same as frontend)
	if len(player.ShortPositions) > 0 {
		exactPositionMatches := []string{}
		for _, pos := range player.ShortPositions {
			for _, requiredPos := range requiredPositions {
				if pos == requiredPos {
					exactPositionMatches = append(exactPositionMatches, pos)
				}
			}
		}

		if len(exactPositionMatches) > 0 {
			// Find best role-specific rating for exact matches
			for _, rso := range player.RoleOveralls() {
				rsoBasePosition := strings.Split(rso.RoleName, " - ")[0]
				for _, exactMatch := range exactPositionMatches {
					if rsoBasePosition == exactMatch {
						if rso.Score > bestScoreForRole {
							bestScoreForRole = rso.Score
						}
					}
				}
			}

			if bestScoreForRole > 0 {
				return bestScoreForRole
			}
		}
	}

	// Fallback logic (same as frontend)
	if bestScoreForRole == 0 {
		upperSlotRole := strings.ToUpper(role)
		fmPositionMatchers := []string{}
		if matchers, exists := fmSlotRoleMatcher[upperSlotRole]; exists {
			fmPositionMatchers = matchers
		}
		if len(fmPositionMatchers) == 0 {
			fmPositionMatchers = []string{upperSlotRole}
		}

		// Build target role key prefixes (same as frontend)
		targetRoleKeyPrefixes := []string{}
		for _, matcher := range fmPositionMatchers {
			if prefix, exists := fmMatcherToRoleKeyPrefix[strings.ToUpper(matcher)]; exists {
				// Check if not already included
				found := false
				for _, existing := range targetRoleKeyPrefixes {
					if existing == prefix {
						found = true
						break
					}
				}
				if !found {
					targetRoleKeyPrefixes = append(targetRoleKeyPrefixes, prefix)
				}
			}
		}

		// Check role-specific overalls against target prefixes
		for _, rso := range player.RoleOveralls() {
			rsoBasePosition := strings.Split(rso.RoleName, " - ")[0]
			for _, targetPrefix := range targetRoleKeyPrefixes {
				if rsoBasePosition == targetPrefix {
					if rso.Score > bestScoreForRole {
						bestScoreForRole = rso.Score
					}
				}
			}
		}

		// Final fallback to player's general Overall rating if still nothing found
		if bestScoreForRole == 0 {
			fallbackOverall := player.Overall - 10
			if fallbackOverall < 0 {
				fallbackOverall = 0
			}
			bestScoreForRole = fallbackOverall
		}
	}

	return bestScoreForRole
}

func selectTopNationPlayers(players []Player, nationName string, limit int) []Player {
	if limit <= 0 {
		return []Player{}
	}

	positionOrder := []string{
		"GK",
		"DR",
		"DL",
		"DC",
		"WBR",
		"WBL",
		"DM",
		"MR",
		"ML",
		"MC",
		"AMR",
		"AML",
		"AMC",
		"ST",
	}

	positionQuotas := map[string]int{
		"GK":  3,
		"DR":  3,
		"DL":  3,
		"DC":  6,
		"WBR": 3,
		"WBL": 3,
		"DM":  6,
		"MR":  3,
		"ML":  3,
		"MC":  6,
		"AMR": 3,
		"AML": 3,
		"AMC": 6,
		"ST":  6,
	}
	topByPosition := make(map[string]*rankedPlayers, len(positionOrder))
	upperNames := make(map[string]string)
	nationPlayerCount := 0

	for i := range players {
		player := &players[i]
		if player.Nationality != nationName {
			continue
		}

		nationPlayerCount++
		positions := player.ShortPositions
		if len(positions) == 0 && player.Position != "" {
			positions = []string{player.Position}
		}

		for _, position := range positions {
			canonicalPosition := strings.ToUpper(strings.TrimSpace(position))
			if canonicalPosition == "" {
				continue
			}
			if !isNationTopPlayerPosition(canonicalPosition) {
				continue
			}

			ranked := topByPosition[canonicalPosition]
			if ranked == nil {
				ranked = &rankedPlayers{}
				topByPosition[canonicalPosition] = ranked
			}
			ranked.insert(player, playerScoreForPosition(player, canonicalPosition, upperNames), positionQuotas[canonicalPosition])
		}
	}

	if nationPlayerCount == 0 {
		return []Player{}
	}

	provisionalPool := make([]Player, 0, limit*2)
	provisionalByUID := make(map[int64]struct{}, limit*2)
	provisionalByName := make(map[string]struct{}, limit*2)

	addProvisionalPlayer := func(player Player) {
		if player.UID != 0 {
			if _, exists := provisionalByUID[player.UID]; exists {
				return
			}
			provisionalByUID[player.UID] = struct{}{}
		} else {
			nameKey := strings.ToLower(strings.TrimSpace(player.Name))
			if _, exists := provisionalByName[nameKey]; exists {
				return
			}
			provisionalByName[nameKey] = struct{}{}
		}
		provisionalPool = append(provisionalPool, player)
	}

	for _, position := range positionOrder {
		ranked := topByPosition[position]
		if ranked == nil {
			continue
		}
		for _, player := range ranked.players {
			addProvisionalPlayer(*player)
		}
	}

	if len(provisionalPool) == 0 {
		return []Player{}
	}

	bestFormation := selectBestNationFormation(provisionalPool)
	requiredRoleDepth := make(map[string]int)
	if len(bestFormation.slots) > 0 {
		for _, slot := range bestFormation.slots {
			requiredRoleDepth[slot]++
		}
		for role, count := range requiredRoleDepth {
			requiredRoleDepth[role] = count * 2
		}
	}

	selected := make([]Player, 0, limit)
	selectedByUID := make(map[int64]struct{}, limit)
	selectedByName := make(map[string]struct{}, limit)

	addPlayer := func(player Player) {
		if len(selected) >= limit {
			return
		}
		if player.UID != 0 {
			if _, exists := selectedByUID[player.UID]; exists {
				return
			}
			selectedByUID[player.UID] = struct{}{}
		} else {
			nameKey := strings.ToLower(strings.TrimSpace(player.Name))
			if _, exists := selectedByName[nameKey]; exists {
				return
			}
			selectedByName[nameKey] = struct{}{}
		}
		selected = append(selected, player)
	}

	for _, player := range bestFormation.starters {
		addPlayer(player)
	}

	positionSideMap, fallbackPositionMap, _, _ := nationSelectionRoleMaps()
	playerCanCoverRole := func(player Player, role string) bool {
		return playerMatchesAnyPosition(player, positionSideMap[role]) ||
			playerMatchesAnyPosition(player, fallbackPositionMap[role])
	}

	countSelectedForRole := func(role string) int {
		count := 0
		for _, player := range selected {
			if playerCanCoverRole(player, role) {
				count++
			}
		}
		return count
	}

	for _, role := range bestFormation.roleOrder {
		requiredDepth := requiredRoleDepth[role]
		if requiredDepth <= 0 {
			continue
		}

		rolePlayers := rankedPlayersForRole(provisionalPool, role)
		for _, player := range rolePlayers {
			if countSelectedForRole(role) >= requiredDepth {
				break
			}
			addPlayer(player)
			if len(selected) >= limit {
				break
			}
		}
	}

	sort.Slice(provisionalPool, func(i, j int) bool {
		return provisionalPool[i].Overall > provisionalPool[j].Overall
	})
	for _, player := range provisionalPool {
		addPlayer(player)
		if len(selected) >= limit {
			break
		}
	}

	if len(selected) < limit {
		fallbackPlayers := make([]Player, 0, nationPlayerCount)
		for i := range players {
			if players[i].Nationality == nationName {
				fallbackPlayers = append(fallbackPlayers, players[i])
			}
		}
		sort.Slice(fallbackPlayers, func(i, j int) bool {
			return fallbackPlayers[i].Overall > fallbackPlayers[j].Overall
		})
		for _, player := range fallbackPlayers {
			addPlayer(player)
			if len(selected) >= limit {
				break
			}
		}
	}

	sort.Slice(selected, func(i, j int) bool {
		return selected[i].Overall > selected[j].Overall
	})

	return selected
}

type nationFormationSelection struct {
	slots     []string
	roleOrder []string
	starters  []Player
	overall   int
}

func selectBestNationFormation(players []Player) nationFormationSelection {
	formations := nationSelectionFormations()
	positionSideMap, fallbackPositionMap, fmSlotRoleMatcher, fmMatcherToRoleKeyPrefix := nationSelectionRoleMaps()

	bestSelection := nationFormationSelection{}
	for _, formationSlots := range formations {
		selection := assignNationFormationPlayers(players, formationSlots, positionSideMap, fallbackPositionMap, fmSlotRoleMatcher, fmMatcherToRoleKeyPrefix)
		if len(selection.starters) > len(bestSelection.starters) ||
			len(selection.starters) == len(bestSelection.starters) && selection.overall > bestSelection.overall {
			bestSelection = selection
		}
	}

	return bestSelection
}

func assignNationFormationPlayers(players []Player, slots []string, positionSideMap, fallbackPositionMap, fmSlotRoleMatcher map[string][]string, fmMatcherToRoleKeyPrefix map[string]string) nationFormationSelection {
	usedPlayers := make(map[string]bool)
	starters := make([]Player, 0, len(slots))
	totalRating := 0

	for _, slot := range slots {
		var bestPlayer Player
		bestSortScore := -1
		bestRating := 0

		for _, player := range players {
			if usedPlayers[playerSelectionKey(player)] {
				continue
			}

			rating := getPlayerOverallForRoleGo(player, slot, positionSideMap, fallbackPositionMap, fmSlotRoleMatcher, fmMatcherToRoleKeyPrefix)
			if rating < 10 {
				continue
			}

			exactMatch := playerMatchesAnyPosition(player, positionSideMap[slot])
			fallbackMatch := playerMatchesAnyPosition(player, fallbackPositionMap[slot])
			if !exactMatch && !fallbackMatch {
				continue
			}

			sortScore := rating
			if exactMatch {
				sortScore += 10000
			} else {
				sortScore -= 5000
			}

			if sortScore > bestSortScore {
				bestSortScore = sortScore
				bestRating = rating
				bestPlayer = player
			}
		}

		if bestPlayer.Name != "" {
			starters = append(starters, bestPlayer)
			usedPlayers[playerSelectionKey(bestPlayer)] = true
			totalRating += bestRating
		}
	}

	overall := 0
	if len(starters) > 0 {
		overall = totalRating / len(starters)
	}

	return nationFormationSelection{
		slots:     slots,
		roleOrder: uniqueRoleOrder(slots),
		starters:  starters,
		overall:   overall,
	}
}

func rankedPlayersForRole(players []Player, role string) []Player {
	positionSideMap, fallbackPositionMap, fmSlotRoleMatcher, fmMatcherToRoleKeyPrefix := nationSelectionRoleMaps()
	ranked := make([]Player, 0, len(players))
	for _, player := range players {
		if playerMatchesAnyPosition(player, positionSideMap[role]) || playerMatchesAnyPosition(player, fallbackPositionMap[role]) {
			ranked = append(ranked, player)
		}
	}
	sort.Slice(ranked, func(i, j int) bool {
		iScore := getPlayerOverallForRoleGo(ranked[i], role, positionSideMap, fallbackPositionMap, fmSlotRoleMatcher, fmMatcherToRoleKeyPrefix)
		jScore := getPlayerOverallForRoleGo(ranked[j], role, positionSideMap, fallbackPositionMap, fmSlotRoleMatcher, fmMatcherToRoleKeyPrefix)
		if iScore != jScore {
			return iScore > jScore
		}
		return ranked[i].Overall > ranked[j].Overall
	})
	return ranked
}

func playerMatchesAnyPosition(player Player, positions []string) bool {
	for _, playerPosition := range player.ShortPositions {
		for _, position := range positions {
			if strings.EqualFold(strings.TrimSpace(playerPosition), strings.TrimSpace(position)) {
				return true
			}
		}
	}
	if player.Position != "" {
		for _, position := range positions {
			if strings.EqualFold(strings.TrimSpace(player.Position), strings.TrimSpace(position)) {
				return true
			}
		}
	}
	return false
}

func playerSelectionKey(player Player) string {
	if player.UID != 0 {
		return strconv.FormatInt(player.UID, 10)
	}
	return strings.ToLower(strings.TrimSpace(player.Name))
}

func uniqueRoleOrder(slots []string) []string {
	seen := make(map[string]struct{}, len(slots))
	roles := make([]string, 0, len(slots))
	for _, slot := range slots {
		if _, exists := seen[slot]; exists {
			continue
		}
		seen[slot] = struct{}{}
		roles = append(roles, slot)
	}
	return roles
}

func nationSelectionFormations() [][]string {
	return [][]string{
		{"GK", "D (R)", "D (C)", "D (C)", "D (L)", "DM (C)", "M (C)", "M (C)", "AM (L)", "ST (C)", "AM (R)"},
		{"GK", "D (R)", "D (C)", "D (C)", "D (L)", "DM (C)", "DM (C)", "AM (L)", "AM (C)", "AM (R)", "ST (C)"},
		{"GK", "D (R)", "D (C)", "D (C)", "D (L)", "M (R)", "M (C)", "M (C)", "M (L)", "ST (C)", "ST (C)"},
		{"GK", "D (R)", "D (C)", "D (C)", "D (L)", "DM (C)", "M (R)", "M (C)", "M (L)", "ST (C)", "ST (C)"},
		{"GK", "D (R)", "D (C)", "D (C)", "D (L)", "M (R)", "M (C)", "M (C)", "M (L)", "AM (C)", "ST (C)"},
		{"GK", "WB (R)", "D (C)", "D (C)", "D (C)", "WB (L)", "M (C)", "M (C)", "M (C)", "ST (C)", "ST (C)"},
		{"GK", "WB (R)", "D (C)", "D (C)", "D (C)", "WB (L)", "M (C)", "M (C)", "AM (L)", "ST (C)", "AM (R)"},
		{"GK", "WB (R)", "D (C)", "D (C)", "D (C)", "WB (L)", "DM (C)", "M (C)", "M (C)", "ST (C)", "ST (C)"},
		{"GK", "D (R)", "D (C)", "D (C)", "D (L)", "M (C)", "M (C)", "AM (L)", "ST (C)", "ST (C)", "AM (R)"},
		{"GK", "D (R)", "D (C)", "D (C)", "D (L)", "DM (C)", "M (C)", "M (C)", "M (C)", "M (L)", "ST (C)"},
	}
}

func nationSelectionRoleMaps() (map[string][]string, map[string][]string, map[string][]string, map[string]string) {
	positionSideMap := map[string][]string{
		"D (R)":  {"DR"},
		"D (L)":  {"DL"},
		"D (C)":  {"DC"},
		"WB (R)": {"WBR"},
		"WB (L)": {"WBL"},
		"DM (C)": {"DM"},
		"M (R)":  {"MR"},
		"M (L)":  {"ML"},
		"M (C)":  {"MC"},
		"AM (R)": {"AMR"},
		"AM (L)": {"AML"},
		"AM (C)": {"AMC"},
		"ST (C)": {"ST"},
		"GK":     {"GK"},
	}
	fallbackPositionMap := map[string][]string{
		"D (R)":  {"DR", "WBR", "MR"},
		"D (L)":  {"DL", "WBL", "ML"},
		"D (C)":  {"DC", "DM"},
		"WB (R)": {"WBR", "DR", "MR"},
		"WB (L)": {"WBL", "DL", "ML"},
		"DM (C)": {"DM", "DC", "MC"},
		"M (R)":  {"MR", "WBR", "AMR"},
		"M (L)":  {"ML", "WBL", "AML"},
		"M (C)":  {"MC", "DM"},
		"AM (R)": {"AMR", "MR"},
		"AM (L)": {"AML", "ML"},
		"AM (C)": {"AMC", "MC"},
		"ST (C)": {"ST", "AMC"},
		"GK":     {"GK"},
	}
	fmSlotRoleMatcher := map[string][]string{
		"GK":     {"Goalkeeper"},
		"D (R)":  {"Defender (Right)", "Right Back"},
		"D (L)":  {"Defender (Left)", "Left Back"},
		"D (C)":  {"Defender (Centre)", "Centre Back"},
		"WB (R)": {"Wing-Back (Right)", "Right Wing-Back"},
		"WB (L)": {"Wing-Back (Left)", "Left Wing-Back"},
		"DM (C)": {"Defensive Midfielder (Centre)", "Centre Defensive Midfielder"},
		"M (R)":  {"Midfielder (Right)", "Right Midfielder"},
		"M (L)":  {"Midfielder (Left)", "Left Midfielder"},
		"M (C)":  {"Midfielder (Centre)", "Centre Midfielder"},
		"AM (R)": {"Attacking Midfielder (Right)", "Right Attacking Midfielder", "Winger (Right)"},
		"AM (L)": {"Attacking Midfielder (Left)", "Left Attacking Midfielder", "Winger (Left)"},
		"AM (C)": {"Attacking Midfielder (Centre)", "Centre Attacking Midfielder"},
		"ST (C)": {"Striker (Centre)", "Striker"},
	}
	fmMatcherToRoleKeyPrefix := map[string]string{
		"GOALKEEPER":                    "GK",
		"SWEEPER":                       "DC",
		"DEFENDER (RIGHT)":              "DR",
		"RIGHT BACK":                    "DR",
		"DEFENDER (LEFT)":               "DL",
		"LEFT BACK":                     "DL",
		"DEFENDER (CENTRE)":             "DC",
		"CENTRE BACK":                   "DC",
		"WING-BACK (RIGHT)":             "WBR",
		"RIGHT WING-BACK":               "WBR",
		"WING-BACK (LEFT)":              "WBL",
		"LEFT WING-BACK":                "WBL",
		"DEFENSIVE MIDFIELDER (CENTRE)": "DM",
		"CENTRE DEFENSIVE MIDFIELDER":   "DM",
		"MIDFIELDER (RIGHT)":            "MR",
		"RIGHT MIDFIELDER":              "MR",
		"MIDFIELDER (LEFT)":             "ML",
		"LEFT MIDFIELDER":               "ML",
		"MIDFIELDER (CENTRE)":           "MC",
		"CENTRE MIDFIELDER":             "MC",
		"ATTACKING MIDFIELDER (RIGHT)":  "AMR",
		"RIGHT ATTACKING MIDFIELDER":    "AMR",
		"WINGER (RIGHT)":                "AMR",
		"ATTACKING MIDFIELDER (LEFT)":   "AML",
		"LEFT ATTACKING MIDFIELDER":     "AML",
		"WINGER (LEFT)":                 "AML",
		"ATTACKING MIDFIELDER (CENTRE)": "AMC",
		"CENTRE ATTACKING MIDFIELDER":   "AMC",
		"STRIKER (CENTRE)":              "ST",
		"STRIKER":                       "ST",
	}
	return positionSideMap, fallbackPositionMap, fmSlotRoleMatcher, fmMatcherToRoleKeyPrefix
}

func prepareNationPlayersForRatings(players []Player, nationName string) []Player {
	nationPlayers := make([]Player, 0, 64)
	for i := range players {
		if players[i].Nationality != nationName {
			continue
		}

		nationPlayers = append(nationPlayers, players[i])
	}

	// Rows share the published Dataset's maps; ratings are already current (GetDataset).
	return nationPlayers
}

func isNationTopPlayerPosition(position string) bool {
	switch position {
	case "GK", "DR", "DL", "DC", "WBR", "WBL", "DM", "MR", "ML", "MC", "AMR", "AML", "AMC", "ST":
		return true
	default:
		return false
	}
}

// playerScoreForPosition is the player's best role overall at position, or their general
// Overall without one. upperNames caches upper-cased role names between calls.
func playerScoreForPosition(player *Player, position string, upperNames map[string]string) int {
	bestScore := 0
	for _, roleOverall := range player.RoleOveralls() {
		if roleOverall.Score <= bestScore {
			continue
		}
		roleName, ok := upperNames[roleOverall.RoleName]
		if !ok {
			roleName = strings.ToUpper(roleOverall.RoleName)
			upperNames[roleOverall.RoleName] = roleName
		}
		if strings.Contains(roleName, position) {
			bestScore = roleOverall.Score
		}
	}
	if bestScore > 0 {
		return bestScore
	}
	return player.Overall
}
