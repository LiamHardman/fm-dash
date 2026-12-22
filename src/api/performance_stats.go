package main

import (
	"context"
	"math"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// Global mutex for protecting concurrent percentile calculations
var percentileCalculationMutex sync.RWMutex

// Global mutex for protecting the entire players slice during percentile calculations
var playersPercentileMutex sync.RWMutex

// PercentileDistributions holds precomputed sorted value arrays per group/stat
// Keyed by group name (e.g., "Global", "Defenders", detailed groups), then stat key.
type PercentileDistributions map[string]map[string][]float64

// detailedGroupMembers lists the players (by index) of each detailed positional group. A player
// belongs to every group that has one of their positions.
func detailedGroupMembers(players []Player) map[string][]int {
	members := make(map[string][]int)
	for i := range players {
		for groupName, positions := range DetailedPositionGroupsForPercentiles {
			if slices.ContainsFunc(players[i].ShortPositions, func(pos string) bool { return slices.Contains(positions, pos) }) {
				members[groupName] = append(members[groupName], i)
			}
		}
	}
	return members
}

// BuildPercentileDistributions constructs sorted value arrays for all percentile groups
// according to the provided division filter. This avoids re-sorting on each request.
func BuildPercentileDistributions(players []Player, divisionFilter DivisionFilter, targetDivision string) PercentileDistributions {
	distributions := make(PercentileDistributions)

	if len(players) == 0 {
		return distributions
	}

	// Filter indices once if needed
	var eligibleIndices []int
	if divisionFilter == DivisionFilterAll {
		eligibleIndices = make([]int, len(players))
		for i := range players {
			eligibleIndices[i] = i
		}
	} else {
		for i := range players {
			if isPlayerInTargetDivision(&players[i], divisionFilter, targetDivision) {
				eligibleIndices = append(eligibleIndices, i)
			}
		}
	}

	// Global distributions
	global := make(map[string][]float64, len(PerformanceStatKeys))
	for _, statKey := range PerformanceStatKeys {
		values := make([]float64, 0, len(eligibleIndices))
		for _, idx := range eligibleIndices {
			if val, ok := players[idx].Stat(statKey); ok && !math.IsNaN(val) {
				values = append(values, val)
			}
		}
		if len(values) > 0 {
			sort.Float64s(values)
			global[statKey] = values
		}
	}
	distributions["Global"] = global

	// Broad positional groups
	playersByGroup := make(map[string][]int)
	for i := range players {
		for _, groupName := range players[i].PositionGroups {
			playersByGroup[groupName] = append(playersByGroup[groupName], i)
		}
	}

	for _, groupName := range PositionGroupsForPercentiles {
		groupIndicesAll := playersByGroup[groupName]
		if len(groupIndicesAll) == 0 {
			continue
		}

		// Respect division filter by intersecting
		groupIndices := make([]int, 0, len(groupIndicesAll))
		if divisionFilter == DivisionFilterAll {
			groupIndices = groupIndicesAll
		} else {
			// Fast mark eligible
			eligible := make(map[int]struct{}, len(eligibleIndices))
			for _, idx := range eligibleIndices {
				eligible[idx] = struct{}{}
			}
			for _, idx := range groupIndicesAll {
				if _, ok := eligible[idx]; ok {
					groupIndices = append(groupIndices, idx)
				}
			}
		}

		if len(groupIndices) == 0 {
			continue
		}

		groupStatValues := make(map[string][]float64, len(PerformanceStatKeys))
		for _, statKey := range PerformanceStatKeys {
			values := make([]float64, 0, len(groupIndices))
			for _, idx := range groupIndices {
				if val, ok := players[idx].Stat(statKey); ok && !math.IsNaN(val) {
					values = append(values, val)
				}
			}
			if len(values) > 0 {
				sort.Float64s(values)
				groupStatValues[statKey] = values
			}
		}
		distributions[groupName] = groupStatValues
	}

	// Detailed positional groups
	playersByDetailedGroup := make(map[string][]int)
	for i := range players {
		for detailedGroupName, shortPositions := range DetailedPositionGroupsForPercentiles {
			for _, playerShortPos := range players[i].ShortPositions {
				for _, requiredShortPos := range shortPositions {
					if playerShortPos == requiredShortPos {
						playersByDetailedGroup[detailedGroupName] = append(playersByDetailedGroup[detailedGroupName], i)
						goto nextDetailedGroupBuild
					}
				}
			}
		}
	nextDetailedGroupBuild:
	}

	for detailedGroupName, groupIndicesAll := range playersByDetailedGroup {
		if len(groupIndicesAll) == 0 {
			continue
		}
		groupIndices := make([]int, 0, len(groupIndicesAll))
		if divisionFilter == DivisionFilterAll {
			groupIndices = groupIndicesAll
		} else {
			eligible := make(map[int]struct{}, len(eligibleIndices))
			for _, idx := range eligibleIndices {
				eligible[idx] = struct{}{}
			}
			for _, idx := range groupIndicesAll {
				if _, ok := eligible[idx]; ok {
					groupIndices = append(groupIndices, idx)
				}
			}
		}
		if len(groupIndices) == 0 {
			continue
		}

		detailedGroupStatValues := make(map[string][]float64, len(PerformanceStatKeys))
		for _, statKey := range PerformanceStatKeys {
			values := make([]float64, 0, len(groupIndices))
			for _, idx := range groupIndices {
				if val, ok := players[idx].Stat(statKey); ok && !math.IsNaN(val) {
					values = append(values, val)
				}
			}
			if len(values) > 0 {
				sort.Float64s(values)
				detailedGroupStatValues[statKey] = values
			}
		}
		distributions[detailedGroupName] = detailedGroupStatValues
	}

	return distributions
}

// ApplyPercentilesFromDistributions applies precomputed distributions to players
// to fill PerformancePercentiles for Global, broad and detailed groups.
func ApplyPercentilesFromDistributions(players []Player, distributions PercentileDistributions) {
	if len(players) == 0 {
		return
	}

	// Initialize maps
	for i := range players {
		if !players[i].HasPercentiles() {
			players[i].InitPercentiles()
		}
		if !players[i].HasPercentileGroup("Global") {
			players[i].EnsurePercentileGroup("Global")
		}
	}

	// Global
	if global, ok := distributions["Global"]; ok {
		for _, statKey := range PerformanceStatKeys {
			sortedValues, has := global[statKey]
			for i := range players {
				if !has {
					players[i].SetPercentile("Global", statKey, -1)
					continue
				}
				if val, ok := players[i].Stat(statKey); ok && !math.IsNaN(val) {
					players[i].SetPercentile("Global", statKey, calculatePercentileValue(val, sortedValues))
				} else {
					players[i].SetPercentile("Global", statKey, -1)
				}
			}
		}
	}

	// Precompute memberships
	playersByGroup := make(map[string][]int)
	for i := range players {
		for _, groupName := range players[i].PositionGroups {
			playersByGroup[groupName] = append(playersByGroup[groupName], i)
		}
	}

	playersByDetailedGroup := make(map[string][]int)
	for i := range players {
		for detailedGroupName, shortPositions := range DetailedPositionGroupsForPercentiles {
			for _, playerShortPos := range players[i].ShortPositions {
				for _, requiredShortPos := range shortPositions {
					if playerShortPos == requiredShortPos {
						playersByDetailedGroup[detailedGroupName] = append(playersByDetailedGroup[detailedGroupName], i)
						goto nextDetailedGroupApply
					}
				}
			}
		}
	nextDetailedGroupApply:
	}

	// Broad groups
	for _, groupName := range PositionGroupsForPercentiles {
		if groupStats, ok := distributions[groupName]; ok {
			// Ensure map exists
			for i := range players {
				if !players[i].HasPercentileGroup(groupName) {
					players[i].EnsurePercentileGroup(groupName)
				}
			}
			indices := playersByGroup[groupName]
			for _, statKey := range PerformanceStatKeys {
				sortedValues, has := groupStats[statKey]
				for _, idx := range indices {
					if !has {
						players[idx].SetPercentile(groupName, statKey, -1)
						continue
					}
					if val, ok := players[idx].Stat(statKey); ok && !math.IsNaN(val) {
						players[idx].SetPercentile(groupName, statKey, calculatePercentileValue(val, sortedValues))
					} else {
						players[idx].SetPercentile(groupName, statKey, -1)
					}
				}
			}
		}
	}

	// Detailed groups
	for detailedGroupName, indices := range playersByDetailedGroup {
		if groupStats, ok := distributions[detailedGroupName]; ok {
			for _, idx := range indices {
				if !players[idx].HasPercentileGroup(detailedGroupName) {
					players[idx].EnsurePercentileGroup(detailedGroupName)
				}
			}
			for _, statKey := range PerformanceStatKeys {
				sortedValues, has := groupStats[statKey]
				for _, idx := range indices {
					if !has {
						players[idx].SetPercentile(detailedGroupName, statKey, -1)
						continue
					}
					if val, ok := players[idx].Stat(statKey); ok && !math.IsNaN(val) {
						players[idx].SetPercentile(detailedGroupName, statKey, calculatePercentileValue(val, sortedValues))
					} else {
						players[idx].SetPercentile(detailedGroupName, statKey, -1)
					}
				}
			}
		}
	}
}

// calculatePercentileValue computes the percentile rank of a specific value within a sorted list of values.
// It uses the formula: (count_smaller + 0.5 * count_equal) / total_count * 100.
// Returns -1 if sortedValues is empty.
func calculatePercentileValue(value float64, sortedValues []float64) float64 {
	n := len(sortedValues)
	if n == 0 {
		return -1 // Undefined for empty list
	}

	// Find the first index where sortedValues[i] >= value
	countSmaller := sort.SearchFloat64s(sortedValues, value)

	// Find the first index where sortedValues[i] > value
	// This helps count how many elements are equal to 'value'
	endRangeIndex := sort.Search(n, func(i int) bool { return sortedValues[i] > value })

	countEqual := endRangeIndex - countSmaller

	// If value is not found, SearchFloat64s returns insertion point.
	// If value is larger than all elements, countSmaller = n.
	// If value is smaller than all elements, countSmaller = 0.
	// If value is found, countSmaller is the index of the first occurrence.

	// Adjust countEqual if value is not actually in the slice
	// (e.g. value is between two elements in sortedValues)
	if countSmaller < n && sortedValues[countSmaller] != value {
		countEqual = 0 // Value itself is not present, so no "equal" elements at its hypothetical position
	} else if countSmaller == n { // Value is greater than all elements
		countEqual = 0
	}

	percentile := (float64(countSmaller) + (0.5 * float64(countEqual))) / float64(n) * 100.0
	return math.Round(percentile)
}

// DivisionFilter represents the different division filtering options
type DivisionFilter int

// DivisionFilter constants define different filtering options for divisions
const (
	DivisionFilterAll DivisionFilter = iota
	DivisionFilterSame
	DivisionFilterTop5
)

// IsTop5League reports whether the given division is one of the top 5 European leagues
// (Premier League, La Liga, Bundesliga, Ligue 1, Serie A).
// basedIn (the FM "Based in" country field) disambiguates leagues that share a name
// across countries. When basedIn is empty, matching falls back to division name only.
func IsTop5League(division, basedIn string) bool {
	switch basedIn {
	case "England":
		return division == "Premier League"
	case "Spain":
		return division == "La Liga" || division == "LaLiga" || division == "Primera División" || division == "Primera Division"
	case "Germany":
		return division == "Bundesliga" || division == "1. Bundesliga"
	case "France":
		return strings.HasPrefix(division, "Ligue 1")
	case "Italy":
		return division == "Serie A"
	default:
		// basedIn absent or unrecognised: match by name only
		return division == "Premier League" ||
			division == "La Liga" || division == "LaLiga" || division == "Primera División" || division == "Primera Division" ||
			division == "Bundesliga" || division == "1. Bundesliga" ||
			strings.HasPrefix(division, "Ligue 1") ||
			division == "Serie A"
	}
}

// isPlayerInTargetDivision checks if a player should be included based on division filter
func isPlayerInTargetDivision(player *Player, divisionFilter DivisionFilter, targetDivision string) bool {
	switch divisionFilter {
	case DivisionFilterAll:
		return true
	case DivisionFilterSame:
		return player.Division == targetDivision
	case DivisionFilterTop5:
		return IsTop5League(player.Division, player.BasedIn)
	default:
		return true
	}
}

// CalculatePlayerPerformancePercentiles computes and populates percentile ranks for all performance stats
// This is a 3-tier system: Global, Broad Positional (e.g., "Defenders"), and Detailed (e.g., "Centre-backs")
// Optimized version with caching and reduced redundant work
func CalculatePlayerPerformancePercentiles(players []Player) {
	_ = CalculatePlayerPerformancePercentilesContext(context.Background(), players)
}

func CalculatePlayerPerformancePercentilesContext(ctx context.Context, players []Player) error {
	if len(players) == 0 {
		return nil
	}

	// Acquire write lock for protecting the entire players slice during percentile calculations
	playersPercentileMutex.Lock()
	defer playersPercentileMutex.Unlock()

	startTime := time.Now()
	LogDebug("🔄 Calculating global percentiles for %d players", len(players))

	// Player-specific ranks cannot be cached as one shared template: the old
	// template contained zero placeholders and corrupted every repeated parse.
	// Every player gets the Global group and every broad positional group (empty ones are
	// dropped at the end); detailed groups go only to their members.
	broadMembers := make(map[string][]int)
	for i := range players {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !players[i].HasPercentiles() {
			players[i].InitPercentiles()
		}
		players[i].EnsurePercentileGroup("Global")
		for _, groupName := range PositionGroupsForPercentiles {
			players[i].EnsurePercentileGroup(groupName)
		}
		for _, groupName := range players[i].PositionGroups {
			broadMembers[groupName] = append(broadMembers[groupName], i)
		}
	}
	detailedMembers := detailedGroupMembers(players)
	for detailedGroupName, members := range detailedMembers {
		if err := ctx.Err(); err != nil {
			return err
		}
		for _, i := range members {
			players[i].EnsurePercentileGroup(detailedGroupName)
		}
	}

	// Each worker takes one stat at a time: it reads the stat into a column, ranks it within
	// every group, then reuses its buffers. So only one stat's values per worker are alive at once
	// (about 3 MB for 112k players), not every group × stat. Workers write different cells of a
	// player's rows, which are sized here so that no write moves them.
	type rankGroup struct {
		index   int
		members []int // nil: every player
	}
	groups := []rankGroup{{index: pctGroupKeys.intern("Global")}}
	for _, groupName := range PositionGroupsForPercentiles {
		if members := broadMembers[groupName]; len(members) > 0 {
			groups = append(groups, rankGroup{pctGroupKeys.intern(groupName), members})
		}
	}
	for groupName, members := range detailedMembers {
		groups = append(groups, rankGroup{pctGroupKeys.intern(groupName), members})
	}
	stats := make([]int, len(PerformanceStatKeys))
	width := 0
	for k, statKey := range PerformanceStatKeys {
		stats[k] = pctStatKeys.intern(statKey)
		width = max(width, stats[k]+1)
	}
	parallelFor(len(players), 1024, func(i int) { players[i].sizePercentiles(width) })

	type buffers struct{ column, sorted []float64 }
	pool := sync.Pool{New: func() any {
		return &buffers{column: make([]float64, len(players)), sorted: make([]float64, 0, len(players))}
	}}
	parallelFor(len(stats), 1, func(k int) {
		if ctx.Err() != nil {
			return
		}
		b := pool.Get().(*buffers)
		defer pool.Put(b)
		source, known := columnKeys.lookup(PerformanceStatKeys[k])
		for i := range players {
			b.column[i] = math.NaN() // absent
			if known {
				if val, ok := players[i].statAt(source); ok {
					b.column[i] = val
				}
			}
		}
		for _, group := range groups {
			count := len(players)
			if group.members != nil {
				count = len(group.members)
			}
			member := func(m int) int {
				if group.members != nil {
					return group.members[m]
				}
				return m
			}
			sorted := b.sorted[:0]
			for m := range count {
				if val := b.column[member(m)]; !math.IsNaN(val) {
					sorted = append(sorted, val)
				}
			}
			slices.Sort(sorted)
			for m := range count {
				i := member(m)
				percentile := -1.0
				if val := b.column[i]; !math.IsNaN(val) {
					percentile = calculatePercentileValue(val, sorted)
				}
				players[i].setSizedPercentile(group.index, stats[k], percentile)
			}
		}
	})
	if err := ctx.Err(); err != nil {
		return err
	}

	// Final cleanup: remove empty percentile groups
	for i := range players {
		if err := ctx.Err(); err != nil {
			return err
		}
		players[i].DropEmptyPercentileGroups()
	}

	duration := time.Since(startTime)
	LogDebug("⚡ Optimized global percentile calculation completed in %v for %d players", duration, len(players))
	return ctx.Err()
}

// CalculatePlayerPerformancePercentilesWithDivisionFilter computes and populates percentile ranks with division filtering
// Optimized version with reduced redundant work and efficient algorithms
func CalculatePlayerPerformancePercentilesWithDivisionFilter(players []Player, divisionFilter DivisionFilter, targetDivision string) {
	if len(players) == 0 {
		return
	}

	// Acquire write lock for protecting the entire players slice during percentile calculations
	playersPercentileMutex.Lock()
	defer playersPercentileMutex.Unlock()

	startTime := time.Now()
	LogInfo("🔄 Calculating percentiles with division filter: %d, target: %s, player count: %d", divisionFilter, sanitizeForLogging(targetDivision), len(players))

	// Pre-filter players once to avoid repeated checks
	var filteredPlayerIndices []int
	for i := range players {
		if isPlayerInTargetDivision(&players[i], divisionFilter, targetDivision) {
			filteredPlayerIndices = append(filteredPlayerIndices, i)
		}
	}
	LogInfo("📊 Division filter will include %d out of %d players", len(filteredPlayerIndices), len(players))

	// Initialize PerformancePercentiles maps for all players if not already done
	for i := range players {
		if !players[i].HasPercentiles() {
			players[i].InitPercentiles()
		}
		// Ensure "Global" map is initialized
		if !players[i].HasPercentileGroup("Global") {
			players[i].EnsurePercentileGroup("Global")
		}
	}

	// Pre-allocate and collect all stat values once to avoid repeated iterations
	statValues := make(map[string][]float64, len(PerformanceStatKeys))

	// Collect all global stat values in one pass
	for _, statKey := range PerformanceStatKeys {
		values := make([]float64, 0, len(filteredPlayerIndices))
		for _, idx := range filteredPlayerIndices {
			if val, ok := players[idx].Stat(statKey); ok && !math.IsNaN(val) {
				values = append(values, val)
			}
		}
		if len(values) > 0 {
			sort.Float64s(values)
			statValues[statKey] = values
		}
	}

	// --- Global Percentiles ---
	for _, statKey := range PerformanceStatKeys {
		sortedValues, hasData := statValues[statKey]

		for i := range players {
			if !hasData {
				players[i].SetPercentile("Global", statKey, -1)
				continue
			}

			if val, ok := players[i].Stat(statKey); ok && !math.IsNaN(val) {
				players[i].SetPercentile("Global", statKey, calculatePercentileValue(val, sortedValues))
			} else {
				players[i].SetPercentile("Global", statKey, -1)
			}
		}
	}

	// --- Broad Positional Group Percentiles ---
	// Pre-group filtered players by position groups to avoid repeated checks
	playersByGroup := make(map[string][]int)
	for _, idx := range filteredPlayerIndices {
		for _, groupName := range players[idx].PositionGroups {
			playersByGroup[groupName] = append(playersByGroup[groupName], idx)
		}
	}

	for _, groupName := range PositionGroupsForPercentiles {
		groupPlayerIndices := playersByGroup[groupName]

		// Initialize percentile maps for this group
		for i := range players {
			if !players[i].HasPercentileGroup(groupName) {
				players[i].EnsurePercentileGroup(groupName)
			}
		}

		// Collect stat values for this group
		groupStatValues := make(map[string][]float64, len(PerformanceStatKeys))
		for _, statKey := range PerformanceStatKeys {
			values := make([]float64, 0, len(groupPlayerIndices))
			for _, idx := range groupPlayerIndices {
				if val, ok := players[idx].Stat(statKey); ok && !math.IsNaN(val) {
					values = append(values, val)
				}
			}
			if len(values) > 0 {
				sort.Float64s(values)
				groupStatValues[statKey] = values
			}
		}

		// Calculate percentiles for this group
		for _, statKey := range PerformanceStatKeys {
			sortedValues, hasData := groupStatValues[statKey]

			// Only process players in this group
			for _, idx := range groupPlayerIndices {
				if !hasData {
					players[idx].SetPercentile(groupName, statKey, -1)
					continue
				}

				if val, ok := players[idx].Stat(statKey); ok && !math.IsNaN(val) {
					players[idx].SetPercentile(groupName, statKey, calculatePercentileValue(val, sortedValues))
				} else {
					players[idx].SetPercentile(groupName, statKey, -1)
				}
			}
		}
	}

	// --- Detailed Positional Group Percentiles ---
	// Pre-group filtered players by detailed position groups
	playersByDetailedGroup := make(map[string][]int)
	for _, idx := range filteredPlayerIndices {
		for detailedGroupName, shortPositions := range DetailedPositionGroupsForPercentiles {
			for _, playerShortPos := range players[idx].ShortPositions {
				for _, requiredShortPos := range shortPositions {
					if playerShortPos == requiredShortPos {
						playersByDetailedGroup[detailedGroupName] = append(playersByDetailedGroup[detailedGroupName], idx)
						goto nextDetailedGroup // Break out of nested loops
					}
				}
			}
		nextDetailedGroup:
		}
	}

	for detailedGroupName, groupPlayerIndices := range playersByDetailedGroup {
		if len(groupPlayerIndices) == 0 {
			continue
		}

		// Initialize percentile maps for this detailed group
		for _, idx := range groupPlayerIndices {
			if !players[idx].HasPercentileGroup(detailedGroupName) {
				players[idx].EnsurePercentileGroup(detailedGroupName)
			}
		}

		// Collect stat values for this detailed group
		detailedGroupStatValues := make(map[string][]float64, len(PerformanceStatKeys))
		for _, statKey := range PerformanceStatKeys {
			values := make([]float64, 0, len(groupPlayerIndices))
			for _, idx := range groupPlayerIndices {
				if val, ok := players[idx].Stat(statKey); ok && !math.IsNaN(val) {
					values = append(values, val)
				}
			}
			if len(values) > 0 {
				sort.Float64s(values)
				detailedGroupStatValues[statKey] = values
			}
		}

		// Calculate percentiles for this detailed group
		for _, statKey := range PerformanceStatKeys {
			sortedValues, hasData := detailedGroupStatValues[statKey]

			for _, idx := range groupPlayerIndices {
				if !hasData {
					players[idx].SetPercentile(detailedGroupName, statKey, -1)
					continue
				}

				if val, ok := players[idx].Stat(statKey); ok && !math.IsNaN(val) {
					players[idx].SetPercentile(detailedGroupName, statKey, calculatePercentileValue(val, sortedValues))
				} else {
					players[idx].SetPercentile(detailedGroupName, statKey, -1)
				}
			}
		}
	}

	// Final cleanup: remove empty percentile groups
	for i := range players {
		players[i].DropEmptyPercentileGroups()
	}

	duration := time.Since(startTime)
	LogInfo("⚡ Optimized percentile calculation completed in %v for %d players (%d included by filter)",
		duration, len(players), len(filteredPlayerIndices))
}
