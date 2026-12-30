package main

import "testing"

// Names are not unique, so a player is opened by UID.
func TestSearchResultsTellNamesakesApart(t *testing.T) {
	const id = "search-namesakes"
	publishPlayers(id, []Player{
		newPlayer(PlayerFields{UID: 11, Name: "João Silva", Club: "A"}),
		newPlayer(PlayerFields{UID: 12, Name: "João Silva", Club: "B"}),
	}, "£")
	t.Cleanup(func() { DeletePlayerData(id) })
	for _, query := range []string{"sil", "silva"} { // by the index, then by the wider search
		results, err := NewHybridSearchService().Search(t.Context(), id, query, 100)
		if err != nil {
			t.Fatal(err)
		}
		found := map[int64]bool{}
		for _, r := range results {
			if r.Type == "player" {
				found[r.UID] = true
			}
		}
		if len(found) != 2 || !found[11] || !found[12] {
			t.Errorf("%q finds UIDs %v, want 11 and 12", query, found)
		}
	}
}
