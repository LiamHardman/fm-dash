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
		{"elite prospect", 17, 90, 170, 15},
		{"low-PA youngster", 17, 60, 90, 1},
		{"low-PA youngster with no headroom", 18, 85, 85, -3},
		{"developing 21-year-old", 21, 130, 150, 5},
		{"established 25-year-old", 25, 150, 155, 2},
		{"27 and over get nothing", 27, 120, 180, 0},
		{"CA above PA counts as no headroom", 19, 150, 140, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := getPotentialModifier(tc.age, tc.ca, tc.pa); got != tc.want {
				t.Errorf("getPotentialModifier(%d, %d, %d) = %d, want %d", tc.age, tc.ca, tc.pa, got, tc.want)
			}
		})
	}
}

func TestMoneyballRatingUsesPotential(t *testing.T) {
	base := Player{Age: "18", Overall: 60, CA: 90, TransferValueAmount: 1_000_000, WageAmount: 2_000}
	withPA := base
	withPA.PA = 170
	if diff := CalculateMoneyballRating(&withPA) - CalculateMoneyballRating(&base); diff != 15 {
		t.Errorf("PA 170 should add 15 to an 18-year-old CA 90's raw MBR, added %d", diff)
	}
}
