package main

import "testing"

func TestCardStatCurvesRiseFromOneToTwenty(t *testing.T) {
	for category := range cardStatCurves {
		previous := 0
		for average := 1.0; average <= 20; average += 0.25 {
			got := cardStatFromAverage(category, average)
			if got < previous || got < 1 || got > 99 {
				t.Fatalf("%s at %.2f = %d after %d", category, average, got, previous)
			}
			previous = got
		}
		if previous < 98 {
			t.Errorf("%s tops out at %d", category, previous)
		}
	}
	if got := cardStatFromAverage("PAC", 0); got != 0 {
		t.Errorf("no attributes = %d, want 0", got)
	}
}

func TestEveryRolePositionHasCardWeights(t *testing.T) {
	for role := range defaultRoleSpecificOverallWeightsGo {
		position := GetShortPositionKeyFromRoleName(role)
		if _, ok := outfieldCardWeights[position]; !ok && position != "GK" {
			t.Errorf("no card weights for %s (%s)", position, role)
		}
	}
}

func TestAlignCardStatsToOverall(t *testing.T) {
	align := func(overall int, stats [6]int) [6]int {
		alignCardStatsToOverall(overall, outfieldCardWeights["DC"],
			[6]*int{&stats[0], &stats[1], &stats[2], &stats[3], &stats[4], &stats[5]})
		return stats
	}
	low := [6]int{70, 40, 60, 55, 74, 75}
	raised := align(84, low)
	if raised[4] != 78 {
		t.Errorf("DEF = %d, want 74 raised by the cap of 4", raised[4])
	}
	if raised[1] != 40 {
		t.Errorf("SHO = %d, want unchanged for a centre-back", raised[1])
	}
	if raised[4]-low[4] <= raised[0]-low[0] {
		t.Errorf("DEF should move more than PAC: %v -> %v", low, raised)
	}
	if lowered := align(60, low); lowered[4] != 70 {
		t.Errorf("DEF = %d, want 74 lowered by the cap of 4", lowered[4])
	}
	if got := align(0, low); got != low {
		t.Errorf("no Overall: %v, want unchanged", got)
	}
	missing := [6]int{70, 40, 60, 55, 0, 75}
	if got := align(84, missing); got != missing {
		t.Errorf("missing DEF: %v, want unchanged", got)
	}
}

func TestStrongCentreBackCardMatchesOverall(t *testing.T) {
	attrs := attrMap(map[string]int{
		"Mar": 16, "Tck": 16, "Hea": 16, "Ant": 15, "Pos": 16, "Str": 16, "Sta": 14, "Agg": 14,
		"Jum": 16, "Acc": 13, "Pac": 14, "Pas": 12, "Vis": 10, "Tec": 11, "Fir": 12, "Dri": 9,
		"Agi": 11, "Bal": 13, "Cmp": 14, "Fin": 6, "Lon": 6, "Cro": 6, "Fre": 5, "OtB": 7, "Pen": 5,
	})
	player := &Player{Overall: 84, BestRoleOverall: "DC - Central Defender - Defend"}
	setCardStats(player, attrs, false)
	if player.DEF < 83 || player.DEF > 92 {
		t.Errorf("DEF = %d, want about the Overall of 84", player.DEF)
	}
	if player.SHO > 40 {
		t.Errorf("SHO = %d, want a centre-back's", player.SHO)
	}
	if player.DIV != 0 || player.GK != 0 {
		t.Error("an outfielder got goalkeeper stats")
	}
}
