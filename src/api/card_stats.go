package main

import (
	"math"
)

// Card stats are the FIFA-style numbers on a player's card (PAC, SHO, PAS, DRI, DEF, PHY, and DIV,
// HAN, KIC, REF, SPD, POS for goalkeepers). In the default (scaled) mode they are built in three
// steps, so that a card reads like a real one at the same overall:
//
//  1. a weighted average (1-20) of the FM attributes behind the stat (attribute_weights.json);
//  2. cardStatCurves maps that average to 0-99;
//  3. alignCardStatsToOverall moves the stats that matter for the position, by a few points at
//     most, until FIFA's own formula (fifaOverallModel) gives the card the player's Overall.
//
// The curves were fitted to FIFA 23 cards: for each position and Overall, an
// FM save's average attributes were matched to the stats real cards carry at that Overall.

// cardStatsFormulaVersion is part of currentRatingsVersion. Bump it whenever the curves, FIFA's
// formula or the alignment below change, so stored Datasets are re-rated.
const cardStatsFormulaVersion = 3

// maxCardStatAlignment caps how far step 3 may move one stat. Higher makes cards agree with
// Overall more closely, but tells the player's actual attributes less faithfully.
const maxCardStatAlignment = 5.0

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

// fifaOverallModel is how FIFA 23 turns the six numbers on a card into its overall, for a
// position: a weighted sum, plus a little extra above 75 (bonus).
type fifaOverallModel struct {
	weights     [6]float64 // PAC, SHO, PAS, DRI, DEF, PHY; for goalkeepers DIV, HAN, KIC, REF, SPD, POS
	base, bonus float64
}

func (m fifaOverallModel) rate(stats [6]int) float64 {
	sum := m.base
	for i, weight := range m.weights {
		sum += weight * float64(stats[i])
	}
	return sum + m.bonus*max(0, sum-75)
}

// sumFor is the weighted sum, base included, that rate turns into this overall.
func (m fifaOverallModel) sumFor(overall float64) float64 {
	if overall <= 75 {
		return overall
	}
	return 75 + (overall-75)/(1+m.bonus)
}

// Least-squares fits, without negative weights, to the 18,533 male players of FIFA 23 (sofifa
// data), by first position. They are off by under 1 on average, and by 2 to 3.5 for the worst 1%.
// No card in FIFA 23 is below 46, so for lower ratings the same line is continued.
var (
	fifaFullBack   = fifaOverallModel{[6]float64{.147, 0, .155, .103, .58, .039}, 1.56, .08}
	fifaWingBack   = fifaOverallModel{[6]float64{.118, 0, .183, .196, .476, .064}, .96, .02}
	fifaWideMid    = fifaOverallModel{[6]float64{.12, .084, .375, .381, .005, .059}, -.37, .1}
	fifaWinger     = fifaOverallModel{[6]float64{.118, .2, .258, .427, 0, .026}, -1.7, .06}
	fifaGoalkeeper = fifaOverallModel{[6]float64{.228, .229, .05, .259, .015, .243}, -.75, .02}

	fifaOutfieldModels = map[string]fifaOverallModel{
		"DC": {[6]float64{.007, 0, .041, .039, .748, .177}, -.32, .04},
		"DR": fifaFullBack, "DL": fifaFullBack,
		"WBR": fifaWingBack, "WBL": fifaWingBack,
		"DM": {[6]float64{.004, 0, .234, .134, .536, .113}, 1.53, .04},
		"MC": {[6]float64{0, .063, .373, .359, .16, .062}, .58, .14},
		"MR": fifaWideMid, "ML": fifaWideMid,
		"AMC": {[6]float64{.053, .174, .331, .409, .007, .035}, .22, .1},
		"AMR": fifaWinger, "AML": fifaWinger,
		"ST": {[6]float64{.031, .582, .027, .253, .009, .108}, .44, .08},
	}
)

// fifaOverall is the overall FIFA would give these stats in the best of the positions, and that
// position. ok is false for a player without a known position.
func fifaOverall(stats [6]int, positions []string, goalkeeper bool) (overall float64, position string, ok bool) {
	if goalkeeper {
		return fifaGoalkeeper.rate(stats), "GK", true
	}
	for _, p := range positions {
		model, known := fifaOutfieldModels[p]
		if !known {
			continue
		}
		if rating := model.rate(stats); !ok || rating > overall {
			overall, position, ok = rating, p, true
		}
	}
	return overall, position, ok
}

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

// setCardStats computes the card stats from attrs. It must run after Overall is set, which
// the alignment reads. Linear mode is the plain weighted average, unaligned.
func setCardStats(player *Player, attrs attrSource, isGoalkeeper bool) {
	scaled := GetUseScaledRatings()
	calculate := CalculateFifaStatGoLinear
	if scaled {
		calculate = CalculateFifaStatGo
	}

	var goalkeeping int
	var outfield, keeper [6]int // in the order of fifaOverallModel's weights
	if isGoalkeeper {
		goalkeeping = calculate(attrs, "GK")
		for i, name := range [6]string{"DIV", "HAN", "KIC", "REF", "SPD", "POS"} {
			keeper[i] = calculate(attrs, name)
		}
		if scaled {
			alignCardStatsToOverall(player.Overall(), fifaGoalkeeper, &keeper)
		}
	} else {
		for i, name := range [6]string{"PAC", "SHO", "PAS", "DRI", "DEF", "PHY"} {
			outfield[i] = calculate(attrs, name)
		}
		if _, position, ok := fifaOverall(outfield, player.ShortPositions(), false); ok && scaled {
			alignCardStatsToOverall(player.Overall(), fifaOutfieldModels[position], &outfield)
		}
	}
	player.SetPAC(outfield[0])
	player.SetSHO(outfield[1])
	player.SetPAS(outfield[2])
	player.SetDRI(outfield[3])
	player.SetDEF(outfield[4])
	player.SetPHY(outfield[5])
	player.SetGK(goalkeeping)
	player.SetDIV(keeper[0])
	player.SetHAN(keeper[1])
	player.SetKIC(keeper[2])
	player.SetREF(keeper[3])
	player.SetSPD(keeper[4])
	player.SetPOS(keeper[5])
}

// alignCardStatsToOverall closes the gap between Overall and the one FIFA would give the stats, by
// the smallest change to the stats: each moves in proportion to its weight, up to
// maxCardStatAlignment. Players without an Overall, or missing a weighted stat, are left alone.
func alignCardStatsToOverall(overall int, model fifaOverallModel, stats *[6]int) {
	if overall <= 0 {
		return
	}
	sum, squares := model.base, 0.0
	for i, weight := range model.weights {
		if weight > 0 && stats[i] == 0 {
			return
		}
		sum += weight * float64(stats[i])
		squares += weight * weight
	}
	gap := model.sumFor(float64(overall)) - sum
	for i, weight := range model.weights {
		if weight == 0 {
			continue
		}
		move := min(max(gap*weight/squares, -maxCardStatAlignment), maxCardStatAlignment)
		stats[i] = Clamp(int(math.Round(float64(stats[i])+move)), 1, 99)
	}
}
