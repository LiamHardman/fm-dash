package main

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"strings"
)

// RoleSet names the game whose roles a Dataset's players are rated on. It is chosen once, when a
// Dataset is imported, and kept with it. The zero value means "not recorded".
type RoleSet string

const (
	// RoleSetFM24 has one role per player, with a duty: "DC - Central Defender - Defend".
	RoleSetFM24 RoleSet = "fm24"
	// RoleSetFM27 has a role with the ball and one without it, and no duties. The phase takes the
	// duty's place in the name: "DC - Centre-Back - In Possession".
	RoleSetFM27 RoleSet = "fm27"
)

// fm27PositionScales turn the average attribute (1-20) of an in-possession FM27 role into its rating
// before the curve, like overallScalingFactor does for all other roles. They differ by position
// so that players with the same Current Ability get about the same Overall in each.
var fm27PositionScales = map[string]float64{
	"GK": 5.67, "DC": 5.69, "DR": 5.81, "DL": 5.81, "WBR": 5.89, "WBL": 5.89, "DM": 5.75, "MC": 5.74,
	"MR": 5.76, "ML": 5.76, "AMC": 5.72, "AMR": 5.77, "AML": 5.77, "ST": 5.73,
}

// weakerFootKey is the attribute that role weights know the player's weaker foot by.
const weakerFootKey = "Weaker Foot"

// weakerFoot is the lower of the player's ratings for each foot (1-20). ok is false unless both
// are known. The feet are only kept as text: they are not among the numeric attributes.
func weakerFoot(p *Player) (value int, ok bool) {
	left, knownLeft := p.RawAttrInt("Left Foot")
	right, knownRight := p.RawAttrInt("Right Foot")
	return min(left, right), knownLeft && knownRight
}

// withWeakerFoot adds the weaker foot to the attributes, for the role weights.
type withWeakerFoot struct {
	attrSource
	foot int
}

func (a withWeakerFoot) Attr(key string) (int, bool) {
	if key == weakerFootKey {
		return a.foot, true
	}
	return a.attrSource.Attr(key)
}

// overallFormulaVersion is part of currentRatingsVersion. Bump it whenever the scales above, or how
// Overall follows from the role ratings, change, so stored Datasets are re-rated.
const overallFormulaVersion = 4

const outOfPossessionSuffix = " - Out of Possession"

// roleSetOfSave is the RoleSet of a Dataset with this Save context (nil when it has none). Only
// a Football Manager 27 save gets the FM27 roles: exports of any game get the FM24 ones.
func roleSetOfSave(c *SaveContext) RoleSet {
	if c != nil && strings.HasPrefix(c.Build, "27.") {
		return RoleSetFM27
	}
	return RoleSetFM24
}

// roleSetOfStored is the RoleSet of a stored Dataset. One stored before RoleSets were recorded
// gets that of its Save context.
func roleSetOfStored(datasetID string, recorded RoleSet) RoleSet {
	if recorded == RoleSetFM24 || recorded == RoleSetFM27 {
		return recorded
	}
	return roleSetOfSave(getSaveContext(datasetID))
}

// weightedRole is a role and how much each attribute counts in it.
type weightedRole struct {
	name    string
	weights map[string]int
}

// positionRoles are the roles of one position. Only those in possession count towards Overall
// and the best role. FM24 roles cover both phases, and are all listed as in possession.
type positionRoles struct {
	inPossession, outOfPossession []weightedRole
}

// inPossessionScale is the scale of the position's roles that count towards Overall.
func inPossessionScale(set RoleSet, position string) float64 {
	if scale, ok := fm27PositionScales[position]; ok && set == RoleSetFM27 {
		return scale
	}
	return overallScalingFactor
}

// roleIndex holds the roles of a RoleSet by short position ("DC").
type roleIndex map[string]*positionRoles

func newRoleIndex(weights map[string]map[string]int) roleIndex {
	index := make(roleIndex)
	for name, w := range weights {
		position := GetShortPositionKeyFromRoleName(name)
		if position == "" {
			continue
		}
		roles := index[position]
		if roles == nil {
			roles = &positionRoles{}
			index[position] = roles
		}
		if role := (weightedRole{name, w}); strings.HasSuffix(name, outOfPossessionSuffix) {
			roles.outOfPossession = append(roles.outOfPossession, role)
		} else {
			roles.inPossession = append(roles.inPossession, role)
		}
	}
	return index
}

// roleWeightsOfSet returns the weights of every role in a set. The maps are replaced as a whole
// when the weights change, never written to.
func roleWeightsOfSet(set RoleSet) map[string]map[string]int {
	muRoleSpecificOverallWeights.RLock()
	defer muRoleSpecificOverallWeights.RUnlock()
	if set == RoleSetFM27 {
		return fm27RoleWeights
	}
	return roleSpecificOverallWeights
}

// roleNamesOfSet returns the names of the roles that players of a set are filtered and picked
// by, sorted: those that count towards Overall.
func roleNamesOfSet(set RoleSet) []string {
	weights := roleWeightsOfSet(set)
	names := make([]string, 0, len(weights))
	for name := range weights {
		if !strings.HasSuffix(name, outOfPossessionSuffix) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

func roleIndexOf(set RoleSet) roleIndex {
	muPrecomputedRoleWeights.RLock()
	index := precomputedFM24Roles
	if set == RoleSetFM27 {
		index = precomputedFM27Roles
	}
	muPrecomputedRoleWeights.RUnlock()
	if len(index) == 0 { // the configuration is still loading
		index = newRoleIndex(roleWeightsOfSet(set))
	}
	return index
}

// rateRoles rates a player in every role of their positions, best first. outOfPossession is nil
// for a RoleSet that has no such roles.
func rateRoles(attrs attrSource, shortPositions []string, set RoleSet) (inPossession, outOfPossession []RoleOverallScore) {
	index := roleIndexOf(set)
	score := CalculateOverallForRoleGoLinear
	if GetUseScaledRatings() {
		score = CalculateOverallForRoleGo
	}
	inPossession = make([]RoleOverallScore, 0, 8)
	if set == RoleSetFM27 {
		outOfPossession = make([]RoleOverallScore, 0, 8)
	}
	for i, position := range shortPositions {
		roles := index[position]
		if roles == nil || slices.Contains(shortPositions[:i], position) {
			continue
		}
		scale := inPossessionScale(set, position)
		for _, role := range roles.inPossession {
			inPossession = append(inPossession, RoleOverallScore{RoleName: role.name, Score: score(attrs, role.weights, scale)})
		}
		for _, role := range roles.outOfPossession {
			outOfPossession = append(outOfPossession, RoleOverallScore{RoleName: role.name, Score: score(attrs, role.weights, overallScalingFactor)})
		}
	}
	sortRoleScores(inPossession)
	sortRoleScores(outOfPossession)
	return inPossession, outOfPossession
}

func sortRoleScores(roles []RoleOverallScore) {
	sort.Slice(roles, func(i, j int) bool {
		if roles[i].Score != roles[j].Score {
			return roles[i].Score > roles[j].Score
		}
		return roles[i].RoleName < roles[j].RoleName
	})
}

// setRoleRatings rates the player's roles, and sets the best role and Overall from those in
// possession. On the FM27 roles, Overall is the mean of the player's best position (see
// bestPositionOverall). On the FM24 ones it is the mean of every distinct role-style category, duty
// variants like Cover/Defend/Stopper collapsed to their best score (see CalculateMeanCategoryOverall).
func setRoleRatings(player *Player, attrs attrSource, set RoleSet) {
	if foot, ok := weakerFoot(player); ok {
		attrs = withWeakerFoot{attrs, foot}
	}
	inPossession, outOfPossession := rateRoles(attrs, player.ShortPositions(), set)
	player.SetRoleOveralls(inPossession)
	player.SetOutOfPossessionRoles(outOfPossession)
	player.SetBestRoleOverall("")
	if len(inPossession) > 0 {
		player.SetBestRoleOverall(inPossession[0].RoleName)
	}
	// Preserve imported/precomputed overalls for sparse test or cached records.
	overall := 0
	if set == RoleSetFM27 {
		overall = bestPositionOverall(inPossession)
	} else {
		overall = CalculateMeanCategoryOverall(inPossession)
	}
	if overall > 0 || player.Overall() == 0 {
		player.SetOverall(overall)
	}
}

// roleSetOfDataset is the RoleSet of a published or stored Dataset.
func roleSetOfDataset(ctx context.Context, datasetID string) (RoleSet, error) {
	ds, err := GetDatasetContext(ctx, datasetID)
	if err != nil {
		return "", err
	}
	return ds.RoleSet, nil
}

// embeddedFM27RoleWeights are the weights the program was built with, for when the file in
// public/ cannot be read.
func embeddedFM27RoleWeights() map[string]map[string]int {
	var weights map[string]map[string]int
	if err := json.Unmarshal(mustCLIDefault("public/fm27_role_weights.json"), &weights); err != nil {
		LogWarn("The built-in FM27 role weights are invalid: %v", err)
	}
	return weights
}
