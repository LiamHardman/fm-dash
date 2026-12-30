package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestFifaOverallOfRealCards(t *testing.T) {
	// FIFA 23 cards: their stats and the overall printed on them.
	for _, card := range []struct {
		name       string
		stats      [6]int
		position   string
		goalkeeper bool
		overall    float64
	}{
		{"Virgil van Dijk", [6]int{81, 60, 71, 72, 91, 86}, "DC", false, 90},
		{"Robert Lewandowski", [6]int{75, 91, 79, 86, 44, 83}, "ST", false, 91},
		{"Kevin De Bruyne", [6]int{74, 88, 93, 87, 64, 77}, "MC", false, 91},
	} {
		got, position, ok := fifaOverall(card.stats, []string{card.position}, card.goalkeeper)
		if !ok || position != card.position || math.Abs(got-card.overall) > 2.5 {
			t.Errorf("%s: %.1f as %q, want about %.0f", card.name, got, position, card.overall)
		}
	}
	defender := [6]int{40, 20, 40, 40, 80, 75}
	if _, position, _ := fifaOverall(defender, []string{"MC", "DC"}, false); position != "DC" {
		t.Errorf("a defender's card was rated as %q, want the best position, DC", position)
	}
	if _, _, ok := fifaOverall(defender, nil, false); ok {
		t.Error("a player without a position was rated")
	}
}

func TestSummarizeCardAudit(t *testing.T) {
	player := func(uid int64, overall int, gap float64) cardAuditPlayer {
		return cardAuditPlayer{UID: uid, CAOverall: 75, Overall: overall, Gap: gap}
	}
	players := []cardAuditPlayer{
		player(1, 79, 6), player(2, 70, -8), player(3, 75, 1), player(4, 75, 9), player(5, 80, 2), player(6, 99, 0),
		{UID: 7, Overall: 65, Gap: 1}, // without a CA
	}
	bands := summarizeCardAudit(players, 1)
	band := bands[5]
	if band.From != 70 || band.Players != 4 || band.TooHighPct != 50 || band.TooLowPct != 25 || band.CADistance != 2.3 {
		t.Errorf("70-80 band: %+v", band)
	}
	for name, got := range map[string][]cardAuditPlayer{"4 too high": band.TooHigh, "2 too low": band.TooLow, "1 above": band.AboveCA, "2 below": band.BelowCA} {
		if len(got) != 1 || got[0].UID != int64(name[0]-'0') {
			t.Errorf("%s: got %+v", name, got)
		}
	}
	if unknown := bands[4]; unknown.Players != 1 || unknown.CADistance != 0 || len(unknown.AboveCA) != 0 {
		t.Errorf("a player without a CA was compared with others: %+v", unknown)
	}
	if bands[8].Players != 1 {
		t.Error("99 belongs in 90+")
	}
	if all := summarizeCardAudit(players, 0); len(all[5].TooHigh) != 3 {
		t.Errorf("limit 0: %+v, want every player", all[5].TooHigh)
	}
}

func TestSetCAOverall(t *testing.T) {
	var players []cardAuditPlayer
	for ca := 100; ca <= 160; ca++ {
		players = append(players, cardAuditPlayer{CA: ca, Overall: ca / 2})
	}
	setCAOverall(players)
	for _, i := range []int{0, 30, 60} {
		if want := float64(players[i].CA) / 2; math.Abs(players[i].CAOverall-want) > 0.5 {
			t.Errorf("CA %d: %.1f, want about %.0f", players[i].CA, players[i].CAOverall, want)
		}
	}
}

func TestCardAuditAttributes(t *testing.T) {
	if len(cardAuditKeys) > len(cardAuditAttributes{}) {
		t.Fatalf("%d attributes do not fit", len(cardAuditKeys))
	}
	player := newPlayer(PlayerFields{Overall: 60})
	player.SetAttr("Tck", 17)
	data, err := json.Marshal(cardAuditAttributesOf(&player))
	if err != nil || string(data) != `{"Tck":17}` {
		t.Errorf("attributes = %s (%v)", data, err)
	}
	shares := cardAuditShares()["DC"]
	if shares["Tck"] < 0.25 || shares["Tck"] > 0.35 || shares["Tck"] <= shares["Pas"] {
		t.Errorf("Tackling is %.2f of a centre-back's rating, want about 0.3", shares["Tck"])
	}
}
