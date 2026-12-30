package main

import "testing"

func TestGetPotentialModifier(t *testing.T) {
	cases := []struct {
		name        string
		age, ca, pa int
		want        int
	}{
		{"no PA (CSV import)", 17, 90, 0, 0},
		{"no CA", 17, 0, 170, 0},
		{"elite prospect", 17, 90, 170, 26},
		{"generational prospect hits both caps", 16, 40, 200, 30},
		{"low-PA youngster", 17, 60, 90, 1},
		{"low-PA youngster with no headroom", 18, 85, 85, -5},
		{"developing 21-year-old", 21, 130, 150, 8},
		{"established 25-year-old", 25, 150, 155, 3},
		{"27 and over get nothing", 27, 120, 180, 0},
		{"CA above PA counts as no headroom", 19, 150, 140, 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := getPotentialModifier(tc.age, tc.ca, tc.pa); got != tc.want {
				t.Errorf("getPotentialModifier(%d, %d, %d) = %d, want %d", tc.age, tc.ca, tc.pa, got, tc.want)
			}
		})
	}
}

func TestProjectedOverall(t *testing.T) {
	cases := []struct {
		name                 string
		age, overall, ca, pa int
		want                 int
	}{
		{"no PA keeps Overall", 18, 60, 90, 0, 60},
		{"18-year-old realises 80% of headroom", 18, 60, 90, 170, 81},
		{"22-year-old realises 55% of headroom", 22, 73, 113, 170, 83},
		{"no headroom keeps Overall", 22, 75, 131, 131, 75},
		{"27 and over keep Overall", 27, 78, 150, 180, 78},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := projectedOverall(tc.age, tc.overall, tc.ca, tc.pa); got != tc.want {
				t.Errorf("projectedOverall(%d, %d, %d, %d) = %d, want %d", tc.age, tc.overall, tc.ca, tc.pa, got, tc.want)
			}
		})
	}
}

func TestMoneyballRatingUsesPotential(t *testing.T) {
	base := newPlayer(PlayerFields{Age: "18", Overall: 60, CA: 90, TransferValueAmount: 1_000_000, WageAmount: 2_000})
	withPA := base
	withPA.SetPA(170)
	// PA adds its bonus and also lifts the value score, since price is judged on projected Overall.
	if diff, bonus := CalculateMoneyballRating(&withPA)-CalculateMoneyballRating(&base), getPotentialModifier(18, 90, 170); diff <= bonus {
		t.Errorf("PA 170 should add more than its %d bonus to an 18-year-old CA 90's raw MBR, added %d", bonus, diff)
	}

	veteran := newPlayer(PlayerFields{Age: "28", Overall: 75, CA: 140, TransferValueAmount: 5_000_000, WageAmount: 20_000})
	veteranWithPA := veteran
	veteranWithPA.SetPA(180)
	if a, b := CalculateMoneyballRating(&veteran), CalculateMoneyballRating(&veteranWithPA); a != b {
		t.Errorf("PA should not change a 28-year-old's MBR: %d without, %d with", a, b)
	}
}

// Ranking on a sample of real save players: high-ceiling prospects must clear no-growth peers
// whose MBR was level with theirs before potential was priced in.
func TestMoneyballRatingRanksCeilingAboveNoGrowth(t *testing.T) {
	mcEwan := newPlayer(PlayerFields{Age: "22", Overall: 73, CA: 113, PA: 170, Personality: "Fairly Determined", TransferValueAmount: 7_800_000, WageAmount: 4_500})
	oravec := newPlayer(PlayerFields{Age: "22", Overall: 75, CA: 131, PA: 132, Personality: "Resolute", TransferValueAmount: 2_400_000, WageAmount: 450})
	kedir := newPlayer(PlayerFields{Age: "18", Overall: 60, CA: 116, PA: 161, Personality: "Fairly Determined", TransferValueAmount: 1_600_000, WageAmount: 1_600})
	fjellheim := newPlayer(PlayerFields{Age: "21", Overall: 73, CA: 126, PA: 127, Personality: "Fairly Determined", TransferValueAmount: 5_200_000, WageAmount: 1_600})

	if a, b := CalculateMoneyballRating(&mcEwan), CalculateMoneyballRating(&oravec); a-b < 20 {
		t.Errorf("CA 113/PA 170 22-year-old (%d) should clear a CA 131/PA 132 one (%d) by 20+", a, b)
	}
	if a, b := CalculateMoneyballRating(&kedir), CalculateMoneyballRating(&fjellheim); a-b < 15 {
		t.Errorf("CA 116/PA 161 18-year-old (%d) should clear a CA 126/PA 127 21-year-old (%d) by 15+", a, b)
	}
}
