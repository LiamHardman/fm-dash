package main

import (
	"strings"
	"unicode"
)

// The Overall of the players page's "stat summary" view, which rates a player by the card stats.
// It is the browser's getFifaWeightedOverallByPosition (src/utils/playerUtils.js), which the
// pages with a loaded squad use; playerQueryParity.test.js compares the two.

// cardStatWeights are percentages, in the order PAC, SHO, PAS, DRI, DEF, PHY.
type cardStatWeights [6]int

func (w cardStatWeights) rate(p *Player) int {
	sum := w[0]*p.PAC() + w[1]*p.SHO() + w[2]*p.PAS() + w[3]*p.DRI() + w[4]*p.DEF() + w[5]*p.PHY()
	return (sum + 50) / 100
}

// cardArchetypes are the kinds of player in each position. The best fit counts.
var cardArchetypes = map[string][]cardStatWeights{
	"DR":  {{35, 5, 18, 20, 17, 5}, {30, 5, 20, 15, 25, 5}, {25, 5, 15, 5, 30, 20}},
	"DL":  {{35, 5, 18, 20, 17, 5}, {30, 5, 20, 15, 25, 5}, {25, 5, 15, 5, 30, 20}},
	"WBR": {{35, 8, 20, 20, 12, 5}, {28, 5, 12, 15, 30, 10}},
	"WBL": {{35, 8, 20, 20, 12, 5}, {28, 5, 12, 15, 30, 10}},
	"DC":  {{15, 5, 25, 5, 30, 20}, {15, 5, 5, 5, 40, 30}, {20, 5, 15, 5, 35, 20}},
	"DM":  {{10, 5, 35, 15, 20, 15}, {10, 10, 15, 10, 30, 25}, {15, 5, 15, 10, 30, 25}},
	"MR":  {{35, 15, 15, 25, 5, 5}, {25, 10, 30, 25, 5, 5}, {20, 5, 20, 15, 20, 20}},
	"ML":  {{35, 15, 15, 25, 5, 5}, {25, 10, 30, 25, 5, 5}, {20, 5, 20, 15, 20, 20}},
	"MC":  {{10, 10, 35, 20, 15, 10}, {20, 10, 20, 15, 15, 20}, {15, 10, 15, 10, 30, 20}, {12, 2, 47, 32, 2, 5}},
	"AMR": {{30, 20, 20, 25, 2, 3}, {35, 15, 20, 25, 2, 3}, {25, 15, 30, 25, 2, 3}},
	"AML": {{30, 20, 20, 25, 2, 3}, {35, 15, 20, 25, 2, 3}, {25, 15, 30, 25, 2, 3}},
	"AMC": {{10, 25, 30, 25, 5, 5}, {15, 35, 20, 20, 5, 5}, {20, 20, 25, 20, 5, 10}, {18, 10, 37, 28, 2, 5}},
	"ST":  {{30, 40, 3, 15, 2, 10}, {15, 30, 5, 10, 5, 35}, {30, 25, 5, 15, 5, 20}, {25, 35, 3, 20, 2, 15}, {20, 20, 25, 25, 2, 8}},
}

// For players without a position of cardArchetypes.
var (
	cardWingBack = cardStatWeights{35, 25, 5, 20, 0, 15}
	cardAnyone   = cardStatWeights{30, 10, 15, 15, 15, 15}
)

func cardStatOverall(p *Player) int {
	if strings.Contains(p.Position(), "GK") || p.GK() > 0 {
		return (2*(p.GK()+p.DIV()+p.HAN()+p.REF()+p.SPD()+p.POS()) + 6) / 12
	}
	best, placed := 0, false
	consider := func(position string) {
		for _, weights := range cardArchetypes[position] {
			placed = true
			best = max(best, weights.rate(p))
		}
	}
	for _, position := range p.ShortPositions() {
		consider(strings.ToUpper(position))
	}
	wingBack := false
	for word := range strings.FieldsFuncSeq(strings.ToUpper(p.Position()), func(r rune) bool {
		return r != '_' && !unicode.IsDigit(r) && !unicode.IsLetter(r)
	}) {
		consider(word)
		wingBack = wingBack || word == "WB" || word == "WR" || word == "WL"
	}
	switch {
	case placed:
		return best
	case wingBack:
		return cardWingBack.rate(p)
	}
	return cardAnyone.rate(p)
}
