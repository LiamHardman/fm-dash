package main

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestCreateConcurrentLeagueProcessor(t *testing.T) {
	numWorkers := 4
	processor := CreateConcurrentLeagueProcessor(numWorkers)

	if processor == nil {
		t.Fatal("CreateConcurrentLeagueProcessor returned nil")
	}

	// Test functionality with sample data
	ctx := context.Background()
	testPlayers := []Player{
		newPlayer(PlayerFields{Name: "Player1", Division: "League1", Overall: 75}),
		newPlayer(PlayerFields{Name: "Player2", Division: "League1", Overall: 80}),
		newPlayer(PlayerFields{Name: "Player3", Division: "League2", Overall: 85}),
	}

	leagues := processor.ProcessLeaguesAsync(ctx, testPlayers)

	if len(leagues) == 0 {
		t.Error("ProcessLeaguesAsync returned no leagues")
	}

	// Should have 2 leagues based on test data
	if len(leagues) != 2 {
		t.Errorf("ProcessLeaguesAsync returned %d leagues; want 2", len(leagues))
	}
}

func TestProcessLeaguesAsync(t *testing.T) {
	processor := CreateConcurrentLeagueProcessor(2)
	ctx := context.Background()

	// Create test players with enough players per team (11+ for each team)
	testPlayers := make([]Player, 0)

	// Arsenal players (Premier League)
	for i := 1; i <= 11; i++ {
		testPlayers = append(testPlayers, newPlayer(PlayerFields{
			Name:     fmt.Sprintf("Arsenal Player %d", i),
			Division: "Premier League",
			Club:     "Arsenal",
			Overall:  75 + i,
		}))
	}

	// Chelsea players (Premier League)
	for i := 1; i <= 11; i++ {
		testPlayers = append(testPlayers, newPlayer(PlayerFields{
			Name:     fmt.Sprintf("Chelsea Player %d", i),
			Division: "Premier League",
			Club:     "Chelsea",
			Overall:  80 + i,
		}))
	}

	// Leeds United players (Championship)
	for i := 1; i <= 11; i++ {
		testPlayers = append(testPlayers, newPlayer(PlayerFields{
			Name:     fmt.Sprintf("Leeds Player %d", i),
			Division: "Championship",
			Club:     "Leeds United",
			Overall:  70 + i,
		}))
	}

	leagues := processor.ProcessLeaguesAsync(ctx, testPlayers)

	// Should return 2 leagues
	if len(leagues) != 2 {
		t.Errorf("ProcessLeaguesAsync returned %d leagues; want 2", len(leagues))
	}

	// Verify league data structure
	for _, league := range leagues {
		if league.Name == "" {
			t.Error("League name should not be empty")
		}
		if league.PlayerCount <= 0 {
			t.Error("League should have players")
		}
		if league.TeamCount <= 0 {
			t.Error("League should have teams")
		}
	}
}

// Test concurrent access and race conditions
func TestConcurrentProcessing(t *testing.T) {
	processor := CreateConcurrentLeagueProcessor(4)
	ctx := context.Background()

	// Create test players with enough players per team
	testPlayers := make([]Player, 0)

	// Team1 players (League1)
	for i := 1; i <= 11; i++ {
		testPlayers = append(testPlayers, newPlayer(PlayerFields{
			Name:           fmt.Sprintf("Team1 Player %d", i),
			Division:       "League1",
			Club:           "Team1",
			Position:       "ST",
			ShortPositions: []string{"ST"},
			Overall:        75 + i,
		}))
	}

	// Team2 players (League1)
	for i := 1; i <= 11; i++ {
		testPlayers = append(testPlayers, newPlayer(PlayerFields{
			Name:           fmt.Sprintf("Team2 Player %d", i),
			Division:       "League1",
			Club:           "Team2",
			Position:       "GK",
			ShortPositions: []string{"GK"},
			Overall:        80 + i,
		}))
	}

	// Team3 players (League2)
	for i := 1; i <= 11; i++ {
		testPlayers = append(testPlayers, newPlayer(PlayerFields{
			Name:           fmt.Sprintf("Team3 Player %d", i),
			Division:       "League2",
			Club:           "Team3",
			Position:       "ST",
			ShortPositions: []string{"ST"},
			Overall:        85 + i,
		}))
	}

	// Run multiple operations concurrently
	const numGoroutines = 10
	done := make(chan bool, numGoroutines)

	for i := 0; i < numGoroutines; i++ {
		go func() {
			defer func() { done <- true }()

			// Process leagues
			leagues := processor.ProcessLeaguesAsync(ctx, testPlayers)
			if len(leagues) == 0 {
				t.Error("Concurrent ProcessLeaguesAsync returned no results")
				return
			}
		}()
	}

	// Wait for all goroutines to complete
	timeoutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	for i := 0; i < numGoroutines; i++ {
		select {
		case <-done:
			// Goroutine completed successfully
		case <-timeoutCtx.Done():
			t.Fatal("Concurrent processing test timed out")
		}
	}
}
