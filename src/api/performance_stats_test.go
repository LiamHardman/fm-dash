package main

import "testing"

// A filtered percentile pass once gave each player a single detailed group, picked by map order.
func TestFilteredPercentilesCoverEveryDetailedGroup(t *testing.T) {
	players := make([]Player, 12)
	for i := range players {
		players[i] = newPlayer(PlayerFields{UID: int64(i + 1), Division: "D", ShortPositions: []string{"DC", "DM", "MC"}})
		players[i].InitStats(1)
		players[i].SetStat(PerformanceStatKeys[0], float64(i))
	}
	for range 10 { // map order differs from call to call
		dists := BuildPercentileDistributions(players, divisionScope{filter: DivisionFilterSame, division: "D"})
		rows := append([]Player(nil), players...)
		applyPercentileOverlay(rows, dists)
		for _, group := range []string{"Centre-backs", "Defensive Midfielders", "Central Midfielders"} {
			if got := len(dists[group][PerformanceStatKeys[0]]); got != len(players) {
				t.Fatalf("%s is built from %d players, want %d", group, got, len(players))
			}
			for i := range rows {
				if !rows[i].HasPercentileGroup(group) {
					t.Fatalf("player %d has no %s percentiles", i, group)
				}
			}
		}
	}
}
