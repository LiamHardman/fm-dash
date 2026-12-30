package main

import (
	"context"
	"encoding/json"
	"maps"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// How one player compares with others: performance percentiles and attribute ranges, within a
// scope of divisions, for every group of positions the player belongs to.

// divisionScope is the divisions whose players someone is compared with. The division of a player is
// that of their club, also in its reserve and youth teams, so a scope of divisions leaves those out.
type divisionScope struct {
	filter   DivisionFilter
	division string     // for DivisionFilterSame
	top      topLeagues // for DivisionFilterTop5
}

func (s divisionScope) includes(p *Player) bool {
	switch s.filter {
	case DivisionFilterSame:
		return p.Division() == s.division && playsInFirstTeam(p)
	case DivisionFilterTop5:
		return s.top.contain(p) && playsInFirstTeam(p)
	default:
		return true
	}
}

// divisionScopeFor reads a request's division filter: "top5", "same" (as division), or all.
func divisionScopeFor(ctx context.Context, datasetID string, players []Player, filter, division string) divisionScope {
	switch filter {
	case "same":
		return divisionScope{filter: DivisionFilterSame, division: division}
	case "top5":
		return divisionScope{filter: DivisionFilterTop5, top: topLeaguesOf(ctx, datasetID, players)}
	default:
		return divisionScope{}
	}
}

// comparisonGroup is a group of positions, with the players of the scope who can play there.
type comparisonGroup struct {
	name    string
	members []*Player
}

// comparisonGroupsOf returns the groups that subject belongs to. Subject counts as a member, also
// when their division is out of scope.
func comparisonGroupsOf(players []Player, subject *Player, scope divisionScope) []comparisonGroup {
	broad := func(name string) func(*Player) bool {
		return func(p *Player) bool { return slices.Contains(p.PositionGroups(), name) }
	}
	detailed := func(positions []string) func(*Player) bool {
		return func(p *Player) bool {
			return slices.ContainsFunc(p.ShortPositions(), func(pos string) bool { return slices.Contains(positions, pos) })
		}
	}
	groups := []comparisonGroup{{name: "Global"}}
	tests := []func(*Player) bool{func(*Player) bool { return true }}
	add := func(name string, test func(*Player) bool) {
		if test(subject) {
			groups = append(groups, comparisonGroup{name: name})
			tests = append(tests, test)
		}
	}
	for _, name := range PositionGroupsForPercentiles {
		add(name, broad(name))
	}
	for name, positions := range DetailedPositionGroupsForPercentiles {
		add(name, detailed(positions))
	}
	for i := range players {
		p := &players[i]
		if p != subject && !scope.includes(p) {
			continue
		}
		for g, test := range tests {
			if test(p) {
				groups[g].members = append(groups[g].members, p)
			}
		}
	}
	return groups
}

// standingMinutes is how many minutes make a player's statistics worth comparing. Early in a
// season few have played this much, and then it is the median of those who have played.
const standingMinutes = 400

func minutesToCompare(players []Player, scope divisionScope) float64 {
	var played []float64
	for i := range players {
		if minutes, ok := players[i].Stat("Mins"); ok && minutes > 0 && scope.includes(&players[i]) {
			played = append(played, minutes)
		}
	}
	if len(played) == 0 {
		return 0 // the import has no minutes: compare everyone
	}
	slices.Sort(played)
	return min(standingMinutes, played[len(played)/2])
}

// statRange is how the values of a statistic lie in a group: Low to High is the middle half and
// Min to Max the middle 90%, which leaves the freaks out.
type statRange struct {
	Min  float64 `json:"min"`
	Low  float64 `json:"low"`
	High float64 `json:"high"`
	Max  float64 `json:"max"`
}

func rangeOf(values []float64) statRange {
	slices.Sort(values)
	at := func(share float64) float64 {
		return math.Round(values[int(math.Round(share*float64(len(values)-1)))]*1000) / 1000
	}
	return statRange{Min: at(0.05), Low: at(0.25), High: at(0.75), Max: at(0.95)}
}

// playedEnough reports whether p's statistics are worth comparing, or p's import has no minutes.
func playedEnough(p *Player, minMinutes float64) bool {
	minutes, ok := p.Stat("Mins")
	return !ok || minutes >= minMinutes && minutes > 0
}

// performanceRanges is the range of each of subject's statistics in each of their groups, among
// players with at least minMinutes. Subject need not have played that much.
func performanceRanges(groups []comparisonGroup, subject *Player, minMinutes float64) map[string]map[string]statRange {
	ranges := make(map[string]map[string]statRange, len(groups))
	for _, group := range groups {
		var pool []*Player
		for _, p := range group.members {
			if playedEnough(p, minMinutes) {
				pool = append(pool, p)
			}
		}
		found := make([]*statRange, len(PerformanceStatKeys))
		parallelFor(len(found), 1, func(k int) {
			key := PerformanceStatKeys[k]
			if value, has := subject.Stat(key); !has || math.IsNaN(value) {
				return
			}
			values := make([]float64, 0, len(pool))
			for _, p := range pool {
				if value, ok := p.Stat(key); ok && !math.IsNaN(value) {
					values = append(values, value)
				}
			}
			if len(values) > 0 {
				r := rangeOf(values)
				found[k] = &r
			}
		})
		stats := make(map[string]statRange)
		for k, r := range found {
			if r != nil {
				stats[PerformanceStatKeys[k]] = *r
			}
		}
		ranges[group.name] = stats
	}
	return ranges
}

// divisionNames are the divisions with players, by name.
func divisionNames(players []Player) []string {
	seen := make(map[string]bool)
	for i := range players {
		if division := players[i].Division(); division != "" && division != "-" {
			seen[division] = true
		}
	}
	return slices.Sorted(maps.Keys(seen))
}

// performanceStanding is subject's percentile for each statistic (100 is best) in each of their
// groups, among players with at least minMinutes. It is -1 for a statistic that subject lacks, and
// throughout when subject has not played that much. A group's players tied with subject count half.
func performanceStanding(groups []comparisonGroup, subject *Player, minMinutes float64) map[string]map[string]float64 {
	standing := make(map[string]map[string]float64, len(groups))
	for _, group := range groups {
		var pool []*Player
		if playedEnough(subject, minMinutes) {
			for _, p := range group.members {
				if playedEnough(p, minMinutes) {
					pool = append(pool, p)
				}
			}
		}
		percentiles := make([]float64, len(PerformanceStatKeys))
		parallelFor(len(percentiles), 1, func(k int) {
			percentiles[k] = -1
			key := PerformanceStatKeys[k]
			value, has := subject.Stat(key)
			if !has || math.IsNaN(value) {
				return
			}
			var below, level, total float64
			for _, p := range pool {
				other, ok := p.Stat(key)
				if !ok || math.IsNaN(other) {
					continue
				}
				total++
				if other < value {
					below++
				} else if other == value {
					level++
				}
			}
			if total > 0 {
				percentiles[k] = bestFirstPercentile(key, math.Round((below+level/2)/total*100))
			}
		})
		stats := make(map[string]float64, len(percentiles))
		for k, percentile := range percentiles {
			stats[PerformanceStatKeys[k]] = percentile
		}
		standing[group.name] = stats
	}
	return standing
}

// attributeStanding places an attribute of a player in a group: the range of the middle half of
// the group, and the share of the group that is lower (players level with them count half).
type attributeStanding struct {
	Low        int `json:"low"`
	High       int `json:"high"`
	Percentile int `json:"percentile"`
}

const maxAttribute = 20

func attributeStandings(groups []comparisonGroup, subject *Player) map[string]map[string]attributeStanding {
	standings := make(map[string]map[string]attributeStanding, len(groups))
	for _, group := range groups {
		attributes := make(map[string]attributeStanding)
		for key, value := range subject.Attrs() {
			if value < 1 || value > maxAttribute {
				continue
			}
			var counts [maxAttribute + 1]int
			total := 0
			for _, p := range group.members {
				if other, ok := p.Attr(key); ok && other >= 1 && other <= maxAttribute {
					counts[other]++
					total++
				}
			}
			if total == 0 {
				continue
			}
			quantile := func(share float64) int {
				sum := 0
				for v := 1; v <= maxAttribute; v++ {
					if sum += counts[v]; float64(sum) >= share*float64(total) {
						return v
					}
				}
				return maxAttribute
			}
			below := float64(counts[value]) / 2
			for v := 1; v < value; v++ {
				below += float64(counts[v])
			}
			attributes[key] = attributeStanding{
				Low: quantile(0.25), High: quantile(0.75),
				Percentile: int(math.Round(below / float64(total) * 100)),
			}
		}
		standings[group.name] = attributes
	}
	return standings
}

// roleWeightsOf returns how much each attribute counts in each of the player's roles, those
// without the ball included.
func roleWeightsOf(p *Player) map[string]map[string]int {
	// A role's name is in one RoleSet only.
	fm24, fm27 := roleWeightsOfSet(RoleSetFM24), roleWeightsOfSet(RoleSetFM27)
	weights := make(map[string]map[string]int)
	for _, role := range slices.Concat(p.RoleOverallsCopy(), p.OutOfPossessionRolesCopy()) {
		if w, ok := fm24[role.RoleName]; ok {
			weights[role.RoleName] = w
		} else if w, ok := fm27[role.RoleName]; ok {
			weights[role.RoleName] = w
		}
	}
	return weights
}

// playerStandingResponse is the JSON of GET /api/player-standing/{datasetId}/{uid}.
type playerStandingResponse struct {
	// Divisions is the scope compared with: "top5", "all" or the name of a division.
	Divisions  string   `json:"divisions"`
	TopLeagues []string `json:"topLeagues"`
	// Leagues are the names that divisions can take.
	Leagues     []string                      `json:"leagues"`
	MinMinutes  int                           `json:"minMinutes"`
	Performance map[string]map[string]float64 `json:"performance"`
	// Ranges are those of the statistics.
	Ranges      map[string]map[string]statRange         `json:"ranges"`
	Attributes  map[string]map[string]attributeStanding `json:"attributes"`
	RoleWeights map[string]map[string]int               `json:"roleWeights"`
}

// playerStandingHandler serves GET /api/player-standing/{datasetId}/{uid}?divisions=, where
// divisions is "top5" (the default), "all" or the name of a division.
func playerStandingHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if r.Method != http.MethodGet {
		WriteErrorResponse(w, r, "method_not_allowed", "Only GET method is allowed", nil, http.StatusMethodNotAllowed)
		return
	}
	datasetID, uidText, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/api/player-standing/"), "/")
	uid, err := strconv.ParseInt(uidText, 10, 64)
	if datasetID == "" || err != nil {
		WriteErrorResponse(w, r, "invalid_url", "Expected /api/player-standing/{datasetId}/{playerUid}", nil, http.StatusBadRequest)
		return
	}
	if derivedNotModified(w, r, datasetID) {
		return
	}
	players, _, err := GetPlayerDataContext(ctx, datasetID)
	if err != nil {
		writeDatasetError(w, r, err, "dataset_not_found", "Player data not found for the given ID.")
		return
	}
	i := slices.IndexFunc(players, func(p Player) bool { return p.UID == uid })
	if i < 0 {
		WriteErrorResponse(w, r, "player_not_found", "Player not found in dataset", nil, http.StatusNotFound)
		return
	}
	subject := &players[i]

	top := topLeaguesOf(ctx, datasetID, players)
	divisions := r.URL.Query().Get("divisions")
	var scope divisionScope
	switch {
	case divisions == "all" || (divisions == "" || divisions == "top5") && len(top) == 0:
		divisions = "all"
	case divisions == "" || divisions == "top5":
		divisions = "top5"
		scope = divisionScope{filter: DivisionFilterTop5, top: top}
	default:
		scope = divisionScope{filter: DivisionFilterSame, division: divisions}
	}
	groups := comparisonGroupsOf(players, subject, scope)
	minMinutes := minutesToCompare(players, scope)

	w.Header().Set("Content-Type", "application/json")
	setCORSHeaders(w, r)
	if err := json.NewEncoder(w).Encode(playerStandingResponse{
		Divisions:   divisions,
		TopLeagues:  top.names(),
		Leagues:     divisionNames(players),
		MinMinutes:  int(math.Ceil(minMinutes)),
		Performance: performanceStanding(groups, subject, minMinutes),
		Ranges:      performanceRanges(groups, subject, minMinutes),
		Attributes:  attributeStandings(groups, subject),
		RoleWeights: roleWeightsOf(subject),
	}); err != nil {
		logError(ctx, "Error encoding player standing", "dataset_id", sanitizeForLogging(datasetID), "error", err)
	}
}
