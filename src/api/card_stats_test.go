package main

import (
	"math"
	"testing"
)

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
		if _, ok := fifaOutfieldModels[position]; !ok && position != "GK" {
			t.Errorf("no card weights for %s (%s)", position, role)
		}
	}
}

func TestAlignCardStatsToOverall(t *testing.T) {
	align := func(overall int, stats [6]int) [6]int {
		alignCardStatsToOverall(overall, fifaOutfieldModels["DC"], &stats)
		return stats
	}
	low := [6]int{70, 40, 60, 55, 74, 75}
	raised := align(84, low)
	if raised[4] != 79 {
		t.Errorf("DEF = %d, want 74 raised by the cap of 5", raised[4])
	}
	if raised[1] != 40 {
		t.Errorf("SHO = %d, want unchanged for a centre-back", raised[1])
	}
	if raised[4]-low[4] <= raised[0]-low[0] {
		t.Errorf("DEF should move more than PAC: %v -> %v", low, raised)
	}
	if lowered := align(60, low); lowered[4] != 69 {
		t.Errorf("DEF = %d, want 74 lowered by the cap of 5", lowered[4])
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
	player := new(newPlayer(PlayerFields{Overall: 84, ShortPositions: []string{"DC"}}))
	setCardStats(player, attrs, false)
	if player.DEF() < 83 || player.DEF() > 92 {
		t.Errorf("DEF = %d, want about the Overall of 84", player.DEF())
	}
	if player.SHO() > 40 {
		t.Errorf("SHO = %d, want a centre-back's", player.SHO())
	}
	if player.DIV() != 0 || player.GK() != 0 {
		t.Error("an outfielder got goalkeeper stats")
	}
}

// FIFA gives cards above 75 a bonus, so a playmaker's stats average less than their overall.
func TestAlignedCardHasTheOverallThatFIFAWouldGive(t *testing.T) {
	for _, c := range []struct {
		position string
		overall  int
		stats    [6]int
	}{
		{"AMR", 92, [6]int{82, 85, 90, 95, 32, 74}},
		{"MC", 88, [6]int{75, 78, 88, 88, 72, 78}},
		{"ST", 90, [6]int{92, 92, 66, 81, 45, 90}},
		{"DC", 62, [6]int{60, 35, 45, 48, 62, 66}},
	} {
		stats := c.stats
		alignCardStatsToOverall(c.overall, fifaOutfieldModels[c.position], &stats)
		if got := fifaOutfieldModels[c.position].rate(stats); math.Abs(got-float64(c.overall)) > 1 {
			t.Errorf("%s %d: %v is a %.1f in FIFA", c.position, c.overall, stats, got)
		}
	}
}
