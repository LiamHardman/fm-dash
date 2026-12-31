package main

import (
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"
)

// TestPlayerStaysSmall: a Dataset holds hundreds of thousands of these. A field that repeats
// between players, is rarely set or is a small number belongs in one of player.go's packed forms.
// Traits are not packed: up to a third of the players have some, so wideNums would take more.
func TestPlayerStaysSmall(t *testing.T) {
	if size := unsafe.Sizeof(Player{}); size > 608 {
		t.Errorf("Player takes %d bytes, over the limit of 608", size)
	}
}

// TestPlayerSettersLeaveCopiesAlone: a response changes copies of a published Dataset's players.
func TestPlayerSettersLeaveCopiesAlone(t *testing.T) {
	original := newPlayer(PlayerFields{Club: "Blues", Division: "First", Overall: 70, CA: 300, TotalStats: 40_000,
		Position: "ST", ShortPositions: []string{"ST"}, SecondNationalities: []string{"France"}})
	changed := original
	changed.SetClub("Reds")
	changed.SetOverall(400)
	changed.SetCA(301)
	changed.SetTotalStats(5)
	changed.SetShortPositions([]string{})
	changed.SetSecondNationalities(nil)

	if original.Club() != "Blues" || original.Division() != "First" || original.Overall() != 70 || original.CA() != 300 ||
		original.TotalStats() != 40_000 || !slices.Equal(original.ShortPositions(), []string{"ST"}) || len(original.SecondNationalities()) != 1 {
		t.Error("changing a copy changed the original")
	}
	if changed.Club() != "Reds" || changed.Division() != "First" || changed.Overall() != 400 || changed.CA() != 301 || changed.TotalStats() != 5 {
		t.Error("the copy did not take the new values")
	}
	if changed.ShortPositions() == nil || changed.SecondNationalities() != nil || changed.Position() != "ST" {
		t.Error("an empty list and no list must stay different")
	}
	changed.SetOverall(80)
	changed.SetCA(120)
	if changed.hasWideNums() || changed.Overall() != 80 || changed.CA() != 120 {
		t.Error("numbers that fit again must leave the wide list")
	}
}

// TestSharedListsAreSharedAndFreed: equal players share one set of lists, however many goroutines
// build them, and the pool lets go of lists no player uses.
func TestSharedListsAreSharedAndFreed(t *testing.T) {
	const text = "TestSharedListsAreSharedAndFreed"
	players := make([]Player, 64)
	var wg sync.WaitGroup
	for i := range players {
		wg.Go(func() {
			players[i] = newPlayer(PlayerFields{Position: text, ParsedPositions: []string{"Striker"}})
		})
	}
	wg.Wait()
	for i := range players {
		if !players[i].sharesPositions(&players[0]) {
			t.Fatal("equal positions are kept twice")
		}
	}
	pooled := func() bool {
		positionPool.mu.RLock()
		defer positionPool.mu.RUnlock()
		for key := range positionPool.m {
			if strings.HasPrefix(key[1:], text) {
				return true
			}
		}
		return false
	}
	if !pooled() {
		t.Fatal("the lists are not in the pool")
	}
	runtime.KeepAlive(players)
	players = nil
	for range 100 {
		runtime.GC()
		if !pooled() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("the pool still holds lists that no player uses")
}
