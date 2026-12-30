package main

import (
	"fmt"
	"slices"
	"testing"
)

func upgradePlayer(uid int64, score int) Player {
	return newPlayer(PlayerFields{
		UID: uid, Name: fmt.Sprintf("P%d", uid), Club: "Lazio", Overall: 70, ShortPositions: []string{"ST"},
	}).WithRoles([]RoleOverallScore{
		{RoleName: "ST - Poacher", Score: score},
		{RoleName: "ST - Target Man", Score: score - 5},
		{RoleName: "STX - Other", Score: 99},
	})
}

func upgradeNames(players []Player) []string {
	names := make([]string, len(players))
	for i := range players {
		names[i] = players[i].Name
	}
	return names
}

// Ratings used to come from an index that was shared by every dataset with as many players.
func TestFindPlayerUpgradesUsesTheRatingsOfItsOwnDataset(t *testing.T) {
	req := UpgradeFinderRequest{DatasetID: "a", Team: "Roma", Position: "ST", Role: "ST - Poacher", MinOverall: 75}
	first := []Player{upgradePlayer(1, 80), upgradePlayer(2, 60)}
	second := []Player{upgradePlayer(1, 60), upgradePlayer(2, 80)}
	for name, tc := range map[string]struct {
		players []Player
		want    string
	}{"first": {first, "P1"}, "second": {second, "P2"}} {
		if got := upgradeNames(findPlayerUpgrades(tc.players, tc.players, req)); !slices.Equal(got, []string{tc.want}) {
			t.Errorf("%s dataset: got %v, want [%s]", name, got, tc.want)
		}
	}
}

// The search used to stop at 2,000 matches, so it could miss the best players.
func TestFindPlayerUpgradesReturnsTheBestOfManyMatches(t *testing.T) {
	players := make([]Player, 6000)
	for i := range players {
		players[i] = upgradePlayer(int64(i+1), 71+i/300)
	}
	req := UpgradeFinderRequest{DatasetID: "a", Team: "Roma", Position: "ST", MinOverall: 71}
	got := findPlayerUpgrades(players, players, req)
	if len(got) != maxUpgradeResults {
		t.Fatalf("got %d players, want %d", len(got), maxUpgradeResults)
	}
	if first := upgradeRating(&got[0], "", "ST"); first != 90 {
		t.Errorf("best rating is %d, want 90", first)
	}
	if last := upgradeRating(&got[len(got)-1], "", "ST"); last != 87 {
		t.Errorf("last rating is %d, want 87", last)
	}
}

func TestUpgradeRating(t *testing.T) {
	player := upgradePlayer(1, 80)
	for _, tc := range []struct {
		role, position string
		want           int
	}{
		{"ST - Target Man", "ST", 75},
		{"", "ST", 80},
		{"ST - Unknown", "ST", 80},
		{"", "GK", 70},
	} {
		if got := upgradeRating(&player, tc.role, tc.position); got != tc.want {
			t.Errorf("upgradeRating(%q, %q) = %d, want %d", tc.role, tc.position, got, tc.want)
		}
	}
}
