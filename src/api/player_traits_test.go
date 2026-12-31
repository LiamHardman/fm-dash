package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
)

// The labels are the contract between the save export and this backend: both lists must agree.
func TestTraitLabelsMatchTheExport(t *testing.T) {
	source, err := os.ReadFile("../utils/fmSave/traits.js")
	if err != nil {
		t.Fatal(err)
	}
	_, list, _ := strings.Cut(string(source), "TRAIT_LABELS = [")
	list, _, _ = strings.Cut(list, "\n]")
	entries := regexp.MustCompile(`(?m)^  (?:undefined|'([^']*)'|"([^"]*)"),`).FindAllStringSubmatch(list, -1)
	if len(entries) != len(traitLabels) {
		t.Fatalf("%d labels in traits.js, want %d", len(entries), len(traitLabels))
	}
	for bit, entry := range entries {
		if label := entry[1] + entry[2]; label != traitLabels[bit] {
			t.Errorf("bit %d is %q in traits.js and %q here", bit, label, traitLabels[bit])
		}
	}
}

func TestTraitsColumn(t *testing.T) {
	player := saveOnlyRow(t, []string{"Traits"}, []string{"Will retire at top, Unknown trait, Curls ball"})
	if player.Traits != 1<<63|1<<11 {
		t.Errorf("Traits = %v", player.Traits.labels())
	}
	if _, ok := player.RawAttr("Traits"); ok {
		t.Error("Traits leaked into Attributes")
	}

	encoded, err := json.Marshal(player)
	if err != nil {
		t.Fatal(err)
	}
	var back Player
	if err := json.Unmarshal(encoded, &back); err != nil || back.Traits != player.Traits {
		t.Errorf("traits after JSON = %v (%v)", back.Traits.labels(), err)
	}
	if encoded, _ = json.Marshal(saveOnlyRow(t, nil, nil)); bytes.Contains(encoded, []byte(`"traits"`)) {
		t.Error("a player without traits should not list any")
	}
}

// Lists are the most of what the app sends, so only a player's details have the traits.
func TestTraitsOnlyInDetails(t *testing.T) {
	const id = "traits-details-test"
	player := newPlayer(PlayerFields{UID: 7, Name: "Bruno Costa", Traits: parseTraits("Curls ball")})
	SetPlayerData(id, []Player{player}, "£")
	t.Cleanup(func() { DeleteDataset(id) })

	list, err := newRowEncoder(playerList{players: []Player{player}}, defaultRawFormats).chunk(context.Background(), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(list, []byte("Bruno Costa")) || bytes.Contains(list, []byte(`"traits"`)) {
		t.Errorf("list row: %s", list)
	}
	w := httptest.NewRecorder()
	fullPlayerStatsHandler(w, httptest.NewRequest(http.MethodGet, "/api/fullplayerstats/"+id+"/7", nil))
	if body := strings.ReplaceAll(w.Body.String(), `\"`, `"`); !strings.Contains(body, `"traits":["Curls ball"]`) {
		t.Errorf("details: %d %s", w.Code, body)
	}
}
