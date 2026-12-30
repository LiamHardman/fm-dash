package main

import (
	"cmp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
)

const maxUpgradeResults = 1000

type upgradeCandidate struct {
	player *Player
	rating int
}

// upgradeRating is what a player is compared by: their rating in role, or their best rating in
// position when they have none for it, or their overall rating.
func upgradeRating(player *Player, role, position string) int {
	best := 0
	for _, roleOverall := range player.RoleOveralls() {
		if role != "" && roleOverall.RoleName == role {
			return roleOverall.Score
		}
		if strings.HasPrefix(roleOverall.RoleName, position) &&
			strings.HasPrefix(roleOverall.RoleName[len(position):], " - ") {
			best = max(best, roleOverall.Score)
		}
	}
	if best > 0 {
		return best
	}
	return player.Overall()
}

// findPlayerUpgrades returns up to maxUpgradeResults players who meet req, best first.
func findPlayerUpgrades(players, teamPlayers []Player, req UpgradeFinderRequest) []Player {
	// With a separate team dataset, its players are also in the market under another club.
	teamPlayerMap := make(map[string]bool)
	if req.TeamDatasetID != "" && req.TeamDatasetID != req.DatasetID {
		for i := range teamPlayers {
			if teamPlayers[i].Club() == req.Team {
				teamPlayerMap[teamPlayers[i].Name+"|"+teamPlayers[i].Position()] = true
			}
		}
	}

	workers := min(runtime.GOMAXPROCS(0), len(players)/1000+1)
	chunkSize := (len(players) + workers - 1) / workers
	found := make([][]upgradeCandidate, workers)
	var wg sync.WaitGroup
	for worker := range workers {
		start := min(worker*chunkSize, len(players))
		end := min(start+chunkSize, len(players))
		wg.Go(func() {
			for i := start; i < end; i++ {
				player := &players[i]
				if !passesEarlyFilters(player, req, teamPlayerMap) {
					continue
				}
				rating := upgradeRating(player, req.Role, req.Position)
				if rating >= req.MinOverall && passesAdvancedFilters(player, req) {
					found[worker] = append(found[worker], upgradeCandidate{player, rating})
				}
			}
		})
	}
	wg.Wait()

	candidates := slices.Concat(found...)
	slices.SortStableFunc(candidates, func(a, b upgradeCandidate) int {
		return cmp.Compare(b.rating, a.rating)
	})
	candidates = candidates[:min(len(candidates), maxUpgradeResults)]
	result := make([]Player, len(candidates))
	for i, candidate := range candidates {
		result[i] = *candidate.player
	}
	return result
}

// passesAttributeFilters checks all attribute filters efficiently
func passesAttributeFilters(player *Player, req UpgradeFinderRequest) bool {
	// Use a slice of checks for better CPU cache performance
	attributeChecks := []struct {
		required int
		actual   int
	}{
		{req.MinPAC, player.PAC()},
		{req.MinDRI, player.DRI()},
		{req.MinSHO, player.SHO()},
		{req.MinPAS, player.PAS()},
		{req.MinDEF, player.DEF()},
		{req.MinPHY, player.PHY()},
		{req.MinGK, player.GK()},
		{req.MinDIV, player.DIV()},
		{req.MinHAN, player.HAN()},
		{req.MinREF, player.REF()},
		{req.MinKIC, player.KIC()},
		{req.MinSPD, player.SPD()},
		{req.MinPOS, player.POS()},
	}

	for _, check := range attributeChecks {
		if check.required > 0 && check.actual < check.required {
			return false
		}
	}

	return true
}

// passesEarlyFilters applies the cheapest filters first with optimizations
func passesEarlyFilters(player *Player, req UpgradeFinderRequest, teamPlayerMap map[string]bool) bool {
	// Skip players from the same team (fastest check)
	if req.Team != "" && player.Club() == req.Team {
		return false
	}

	// Skip players already in team (if using separate datasets)
	if len(teamPlayerMap) > 0 {
		playerKey := player.Name + "|" + player.Position()
		if teamPlayerMap[playerKey] {
			return false
		}
	}

	if !canPlayForUpgrade(player, req.Position) {
		return false
	}

	// Quick overall check (use main overall as approximation for early filtering)
	if player.Overall() < req.MinOverall-10 { // Increased tolerance since we'll check role overall later
		return false
	}

	return true
}

// passesAdvancedFilters applies more expensive filters
func passesAdvancedFilters(player *Player, req UpgradeFinderRequest) bool {
	// Age filter
	if req.MaxAge > 0 {
		if playerAge, err := strconv.Atoi(player.Age()); err == nil {
			if playerAge > req.MaxAge {
				return false
			}
		}
	}

	// Transfer value filter
	if req.MaxTransferValue > 0 {
		if player.TransferValue() == "Not for Sale" ||
			strings.Contains(strings.ToLower(player.TransferValue()), "not for sale") {
			return false
		}
		if player.TransferValueAmount > req.MaxTransferValue {
			return false
		}
	}

	// Salary filter
	if req.MaxSalary > 0 && player.WageAmount > req.MaxSalary {
		return false
	}

	// Attribute filters (batch check for efficiency)
	return passesAttributeFilters(player, req)
}

// canPlayForUpgrade is a pointer-safe version of position matching
func canPlayForUpgrade(player *Player, position string) bool {
	// Check short positions first
	for _, pos := range player.ShortPositions() {
		if pos == position {
			return true
		}
	}

	// Check parsed positions
	for _, pos := range player.ParsedPositions() {
		if pos == position {
			return true
		}
	}

	return false
}
