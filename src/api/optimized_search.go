package main

import (
	"strings"
	"sync"
)

// ParallelSearchPlayers returns the indices of the matching players, in no particular order,
// using parallel processing for large datasets
func ParallelSearchPlayers(players []Player, query string, searchFields []string) []int {
	if len(players) == 0 || query == "" {
		return []int{}
	}

	// Results are cached by the caller, per Dataset (derivedCacheKey).
	if len(players) < 2000 {
		return sequentialSearch(players, query, searchFields)
	}
	return parallelSearch(players, query, searchFields)
}

// parallelSearch performs search using multiple goroutines
func parallelSearch(players []Player, query string, searchFields []string) []int {
	queryLower := strings.ToLower(query)
	numWorkers := Min(8, len(players)/1000+1)
	chunkSize := (len(players) + numWorkers - 1) / numWorkers

	resultsChan := make(chan []int, numWorkers)
	var wg sync.WaitGroup

	for i := 0; i < numWorkers; i++ {
		start := i * chunkSize
		end := Min(start+chunkSize, len(players))

		wg.Add(1)
		go func(start, end int) {
			defer wg.Done()

			var matches []int
			for j := start; j < end; j++ {
				if playerMatchesQuery(&players[j], queryLower, searchFields) {
					matches = append(matches, j)
				}
			}

			if len(matches) > 0 {
				resultsChan <- matches
			}
		}(start, end)
	}

	go func() {
		wg.Wait()
		close(resultsChan)
	}()

	var allResults []int
	for results := range resultsChan {
		allResults = append(allResults, results...)
	}

	return allResults
}

// sequentialSearch performs traditional sequential search
func sequentialSearch(players []Player, query string, searchFields []string) []int {
	queryLower := strings.ToLower(query)
	var results []int

	for i := range players {
		if playerMatchesQuery(&players[i], queryLower, searchFields) {
			results = append(results, i)
		}
	}

	return results
}

// playerMatchesQuery checks if a player matches the search query
func playerMatchesQuery(player *Player, queryLower string, searchFields []string) bool {
	for _, field := range searchFields {
		var fieldValue string

		switch field {
		case "name":
			fieldValue = strings.ToLower(player.Name)
		case "club":
			fieldValue = strings.ToLower(player.Club())
		case "position":
			fieldValue = strings.ToLower(player.Position())
		case "nationality":
			fieldValue = strings.ToLower(player.Nationality())
		case "division":
			fieldValue = strings.ToLower(player.Division())
		default:
			continue
		}

		if strings.Contains(fieldValue, queryLower) {
			return true
		}
	}

	return false
}
