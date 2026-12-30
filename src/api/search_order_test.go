package main

import (
	"fmt"
	"slices"
	"testing"
)

// searchNames returns the results of a search as "type:name".
func searchNames(t *testing.T, players []Player, query string, maxPerType int) []string {
	t.Helper()
	id := "search-order-" + t.Name()
	publishPlayers(id, players, "£")
	t.Cleanup(func() { DeletePlayerData(id) })
	results, err := NewHybridSearchService().Search(t.Context(), id, query, maxPerType)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(results))
	for _, r := range results {
		names = append(names, r.Type+":"+r.Name)
	}
	return names
}

func TestSearchPutsClubsThenLeaguesThenNationsThenBestPlayers(t *testing.T) {
	players := []Player{
		newPlayer(PlayerFields{UID: 1, Name: "Low Roma", Overall: 60, Club: "AS Roma", Division: "Liga Roma", Nationality: "Romania"}),
		newPlayer(PlayerFields{UID: 2, Name: "Best Roma", Overall: 90, Club: "Roma", Division: "Roma", Nationality: "New Romania"}),
		newPlayer(PlayerFields{UID: 4, Name: "Tied Roma", Overall: 75, Club: "Romans"}),
		newPlayer(PlayerFields{UID: 3, Name: "Also Roma", Overall: 75, Club: "Romagna"}),
	}
	want := []string{
		"team:Roma", "team:Romagna", "team:Romans", "team:AS Roma",
		"league:Roma", "league:Liga Roma",
		"nation:Romania", "nation:New Romania",
		"player:Best Roma", "player:Also Roma", "player:Tied Roma", "player:Low Roma",
	}
	for _, query := range []string{"rom", "roma"} { // by the index, then by the wider search
		if got := searchNames(t, players, query, 100); !slices.Equal(got, want) {
			t.Errorf("%q: got %v, want %v", query, got, want)
		}
	}
}

// The limit must drop the worst matches, wherever they are in the Dataset, and never let one
// type of result crowd out another.
func TestSearchLimitKeepsBestPlayersAndEveryType(t *testing.T) {
	var players []Player
	for i := range 2500 { // enough for the parallel search
		players = append(players, newPlayer(PlayerFields{
			UID: int64(i + 1), Name: fmt.Sprintf("Smith %04d", i), Overall: 40 + i%20,
			Club: fmt.Sprintf("Union %03d", i%150), Division: "Union League", Nationality: "Soviet Union",
		}))
	}
	players = append(players,
		newPlayer(PlayerFields{UID: 9001, Name: "Zed Smith", Overall: 95, Club: "Smithfield", Division: "Smith League", Nationality: "Union"}),
		newPlayer(PlayerFields{UID: 9002, Name: "Ann Other", Overall: 99, Club: "Union", Division: "Union League"}))

	got := searchNames(t, players, "smith", 100) // by the index
	if len(got) != 102 || !slices.Equal(got[:4], []string{"team:Smithfield", "league:Smith League", "player:Zed Smith", "player:Smith 0019"}) {
		t.Errorf("smith: got %d results starting %v", len(got), got[:min(4, len(got))])
	}

	got = searchNames(t, players, "union", 100) // 151 clubs
	if len(got) != 103 || got[0] != "team:Union" || !slices.Equal(got[100:], []string{"league:Union League", "nation:Union", "nation:Soviet Union"}) {
		t.Errorf("union: got %d results, first %v, after the clubs %v", len(got), got[0], got[min(100, len(got)):])
	}

	got = searchNames(t, players, "soviet", 100) // by nationality, in the wider search
	if len(got) != 101 || !slices.Equal(got[:2], []string{"nation:Soviet Union", "player:Smith 0019"}) {
		t.Errorf("soviet: got %d results starting %v", len(got), got[:min(2, len(got))])
	}
	if again := searchNames(t, players, "soviet", 100); !slices.Equal(got, again) {
		t.Error("a repeated search answered in another order")
	}
}

func BenchmarkSearch(b *testing.B) {
	players := make([]Player, 100_000)
	for i := range players {
		players[i] = newPlayer(PlayerFields{
			UID: int64(i + 1), Name: fmt.Sprintf("Marco Player %d", i), Overall: 40 + i%50, Position: "D (C)",
			Club: fmt.Sprintf("Club %d", i%4000), Division: fmt.Sprintf("Division %d", i%200), Nationality: "England",
		})
	}
	const id = "search-benchmark"
	publishPlayers(id, players, "£")
	b.Cleanup(func() { DeletePlayerData(id) })
	service := NewHybridSearchService()
	for _, query := range []string{"mar", "club", "england"} {
		b.Run(query, func(b *testing.B) {
			for b.Loop() {
				if _, err := service.Search(b.Context(), id, query, 100); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
