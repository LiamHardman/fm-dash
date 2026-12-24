package main

import (
	"math"
	"strings"
)

// Card stats are the FIFA-style numbers on a player's card (PAC, SHO, PAS, DRI, DEF, PHY, and DIV,
// HAN, KIC, REF, SPD, POS for goalkeepers). In the default (scaled) mode they are built in three
// steps, so that a card reads like a real one at the same overall:
//
//  1. a weighted average (1-20) of the FM attributes behind the stat (attribute_weights.json);
//  2. cardStatCurves maps that average to 0-99;
//  3. alignCardStatsToOverall moves the stats that matter for the position, by a few points at
//     most, towards the player's Overall.
//
// The curves and position weights were fitted to FIFA 23 cards: for each position and Overall, an
// FM save's average attributes were matched to the stats real cards carry at that Overall.

// cardStatsFormulaVersion is part of currentRatingsVersion. Bump it whenever the curves, position
// weights or alignment below change, so stored Datasets are re-rated.
const cardStatsFormulaVersion = 2

// maxCardStatAlignment caps how far step 3 may move one stat. Higher makes cards agree with
// Overall more closely, but tells the player's actual attributes less faithfully.
const maxCardStatAlignment = 4.0

// cardStatCurveKnots are the attribute averages the curves are defined at; between them the
// curves are linear.
var cardStatCurveKnots = [8]float64{1, 6, 9, 11, 13, 15, 17, 20}

var cardStatCurves = map[string][8]float64{
	"PAC": {4, 27, 40, 49, 68, 80, 88, 99},
	"SHO": {2, 21, 39, 53, 67, 81, 88, 99},
	"PAS": {1, 17, 35, 48, 61, 75, 83, 98},
	"DRI": {3, 24, 42, 55, 69, 82, 89, 99},
	"DEF": {3, 21, 35, 50, 67, 83, 91, 99},
	"PHY": {3, 21, 43, 62, 76, 84, 91, 99},

	"GK":  {3, 9, 29, 45, 64, 81, 90, 99},
	"DIV": {3, 12, 27, 43, 59, 76, 87, 99},
	"HAN": {3, 8, 21, 41, 66, 83, 93, 99},
	"KIC": {4, 32, 46, 55, 65, 75, 84, 99},
	"REF": {3, 10, 23, 40, 60, 78, 87, 99},
	"SPD": {2, 14, 48, 65, 77, 86, 92, 99},
	"POS": {4, 23, 37, 49, 65, 80, 89, 99},
}

// outfieldCardWeights is how much each stat (PAC, SHO, PAS, DRI, DEF, PHY) says about the overall
// of a real card, by position.
var outfieldCardWeights = map[string][6]float64{
	"DC":  {1, 0, 4, 3, 75, 17},
	"DR":  {14, 0, 16, 12, 54, 4},
	"DL":  {14, 0, 16, 12, 54, 4},
	"WBR": {14, 0, 16, 12, 54, 4},
	"WBL": {14, 0, 16, 12, 54, 4},
	"DM":  {0, 0, 25, 13, 50, 12},
	"MC":  {0, 7, 34, 38, 16, 6},
	"MR":  {12, 11, 34, 38, 1, 5},
	"ML":  {12, 11, 34, 38, 1, 5},
	"AMC": {5, 17, 33, 41, 1, 3},
	"AMR": {12, 11, 34, 38, 1, 5},
	"AML": {12, 11, 34, 38, 1, 5},
	"ST":  {3, 58, 2, 25, 1, 11},
}

// goalkeeperCardWeights is the same for DIV, HAN, KIC, REF, SPD, POS.
var goalkeeperCardWeights = [6]float64{21, 22, 5, 27, 1, 24}

// cardStatFromAverage maps a 1-20 attribute average to a card stat. A category without a curve
// keeps the general rating curve.
func cardStatFromAverage(categoryName string, average float64) int {
	if average <= 0 {
		return 0
	}
	curve, ok := cardStatCurves[categoryName]
	if !ok {
		return Clamp(applyNonLinearScaling(average*5.3), 0, 99)
	}
	last := len(cardStatCurveKnots) - 1
	average = min(max(average, cardStatCurveKnots[0]), cardStatCurveKnots[last])
	for i := 1; i <= last; i++ {
		if average <= cardStatCurveKnots[i] {
			from, to := cardStatCurveKnots[i-1], cardStatCurveKnots[i]
			share := (average - from) / (to - from)
			return int(math.Round(curve[i-1] + share*(curve[i]-curve[i-1])))
		}
	}
	return int(curve[last])
}

// setCardStats computes the card stats from attrs. It must run after Overall and BestRoleOverall
// are set, which the alignment reads. Linear mode is the plain weighted average, unaligned.
func setCardStats(player *Player, attrs attrSource, isGoalkeeper bool) {
	scaled := GetUseScaledRatings()
	calculate := CalculateFifaStatGoLinear
	if scaled {
		calculate = CalculateFifaStatGo
	}

	player.PAC, player.SHO, player.PAS, player.DRI, player.DEF, player.PHY = 0, 0, 0, 0, 0, 0
	player.GK, player.DIV, player.HAN, player.REF, player.KIC, player.SPD, player.POS = 0, 0, 0, 0, 0, 0, 0

	if isGoalkeeper {
		player.GK = calculate(attrs, "GK")
		player.DIV = calculate(attrs, "DIV")
		player.HAN = calculate(attrs, "HAN")
		player.KIC = calculate(attrs, "KIC")
		player.REF = calculate(attrs, "REF")
		player.SPD = calculate(attrs, "SPD")
		player.POS = calculate(attrs, "POS")
		if scaled {
			alignCardStatsToOverall(player.Overall, goalkeeperCardWeights,
				[6]*int{&player.DIV, &player.HAN, &player.KIC, &player.REF, &player.SPD, &player.POS})
		}
		return
	}

	player.PAC = calculate(attrs, "PAC")
	player.SHO = calculate(attrs, "SHO")
	player.PAS = calculate(attrs, "PAS")
	player.DRI = calculate(attrs, "DRI")
	player.DEF = calculate(attrs, "DEF")
	player.PHY = calculate(attrs, "PHY")
	if scaled {
		position, _, _ := strings.Cut(player.BestRoleOverall, " - ")
		if weights, ok := outfieldCardWeights[position]; ok {
			alignCardStatsToOverall(player.Overall, weights,
				[6]*int{&player.PAC, &player.SHO, &player.PAS, &player.DRI, &player.DEF, &player.PHY})
		}
	}
}

// alignCardStatsToOverall closes the gap between Overall and the overall the stats imply, by the
// smallest change to the stats: each moves in proportion to its weight, up to
// maxCardStatAlignment. Players without an Overall, or missing a weighted stat, are left alone.
func alignCardStatsToOverall(overall int, weights [6]float64, stats [6]*int) {
	if overall <= 0 {
		return
	}
	var total, implied, squares float64
	for i, weight := range weights {
		if weight > 0 && *stats[i] == 0 {
			return
		}
		total += weight
		implied += weight * float64(*stats[i])
		squares += weight * weight
	}
	gap := float64(overall) - implied/total
	for i, weight := range weights {
		if weight == 0 {
			continue
		}
		move := gap * weight * total / squares
		move = min(max(move, -maxCardStatAlignment), maxCardStatAlignment)
		*stats[i] = Clamp(int(math.Round(float64(*stats[i])+move)), 1, 99)
	}
}
