// Package main provides async processing functionality for the FM24 API
package main

import (
	"cmp"
	"context"
	"runtime"
	"slices"
	"sync"

	"go.opentelemetry.io/otel/attribute"
)

// ConcurrentLeagueProcessor processes league data with parallel team calculations
type ConcurrentLeagueProcessor struct {
	workerCount int
	semaphore   chan struct{}
}

// CreateConcurrentLeagueProcessor creates a new concurrent league processor
func CreateConcurrentLeagueProcessor(workerCount int) *ConcurrentLeagueProcessor {
	if workerCount <= 0 {
		workerCount = runtime.NumCPU()
	}

	return &ConcurrentLeagueProcessor{
		workerCount: workerCount,
		semaphore:   make(chan struct{}, workerCount),
	}
}

// ProcessLeaguesAsync processes league data with concurrent team calculations
func (p *ConcurrentLeagueProcessor) ProcessLeaguesAsync(ctx context.Context, players []Player) []League {
	players = playersWithClubMetadata(players)
	ctx, span := StartSpan(ctx, "async.process_leagues")
	defer span.End()

	// First pass: detect division names that appear with multiple distinct countries.
	// These are "ambiguous" leagues (e.g. two "Premier League"s in different countries)
	// and need a country suffix to disambiguate them.
	divisionCountries := make(map[string]map[string]bool)
	for i := range players {
		div := players[i].Division
		if div == "" {
			continue
		}
		if divisionCountries[div] == nil {
			divisionCountries[div] = make(map[string]bool)
		}
		if players[i].BasedIn != "" {
			divisionCountries[div][players[i].BasedIn] = true
		}
	}
	ambiguous := make(map[string]bool)
	for div, countries := range divisionCountries {
		if len(countries) > 1 {
			ambiguous[div] = true
		}
	}

	// Second pass: group players by (division, country) key.
	// For unambiguous divisions, country is always "".
	type divisionKey struct {
		name    string
		country string
	}
	divMap := make(map[divisionKey][]Player)
	for i := range players {
		div := players[i].Division
		if div == "" {
			continue
		}
		country := ""
		if ambiguous[div] {
			country = players[i].BasedIn
		}
		key := divisionKey{name: div, country: country}
		divMap[key] = append(divMap[key], players[i])
	}

	SetSpanAttributes(ctx, attribute.Int("divisions.count", len(divMap)))

	type leagueResult struct {
		league League
		err    error
	}

	resultCh := make(chan leagueResult, len(divMap))
	var wg sync.WaitGroup

	for key, divisionPlayers := range divMap {
		wg.Add(1)
		go func(k divisionKey, playerList []Player) {
			defer wg.Done()

			p.semaphore <- struct{}{}
			defer func() { <-p.semaphore }()

			league := p.processLeagueSync(k.name, k.country, playerList)
			resultCh <- leagueResult{league: league}
		}(key, divisionPlayers)
	}

	go func() {
		wg.Wait()
		close(resultCh)
	}()

	var leagues []League
	for result := range resultCh {
		if result.err == nil {
			leagues = append(leagues, result.league)
		}
	}

	// Best leagues first; equal ratings by name, so the order is the same on every load.
	slices.SortFunc(leagues, func(a, b League) int {
		return cmp.Or(
			cmp.Compare(b.BestOverall, a.BestOverall),
			cmp.Compare(a.Name, b.Name),
			cmp.Compare(a.Country, b.Country),
		)
	})

	return leagues
}

// processLeagueSync processes a single league synchronously
func (p *ConcurrentLeagueProcessor) processLeagueSync(divisionName, country string, divisionPlayers []Player) League {
	league := League{
		Name:        divisionName,
		Country:     country,
		PlayerCount: len(divisionPlayers),
	}

	// Group players by team within this division
	teamMap := make(map[string][]Player)
	for i := range divisionPlayers {
		if divisionPlayers[i].Club != "" {
			teamMap[divisionPlayers[i].Club] = append(teamMap[divisionPlayers[i].Club], divisionPlayers[i])
		}
	}

	league.TeamCount = len(teamMap)

	// Calculate league ratings based on best teams (concurrent team processing)
	teamRatingsCh := make(chan TeamRatings, len(teamMap))
	var teamWg sync.WaitGroup

	for _, teamPlayers := range teamMap {
		if len(teamPlayers) >= 11 { // Only consider teams with enough players
			teamWg.Add(1)
			go func(players []Player) {
				defer teamWg.Done()
				ratings := calculateTeamRatings(players)
				if ratings.BestOverall > 0 {
					teamRatingsCh <- ratings
				}
			}(teamPlayers)
		}
	}

	go func() {
		teamWg.Wait()
		close(teamRatingsCh)
	}()

	var teams []TeamRatings
	for ratings := range teamRatingsCh {
		teams = append(teams, ratings)
	}
	if len(teams) == 0 {
		return league
	}

	// Best teams first. Teams arrive in any order, so equal overalls are ordered by their
	// section ratings: the same teams' sections must count on every load.
	slices.SortFunc(teams, func(a, b TeamRatings) int {
		return cmp.Or(
			cmp.Compare(b.BestOverall, a.BestOverall),
			cmp.Compare(b.AttRating, a.AttRating),
			cmp.Compare(b.MidRating, a.MidRating),
			cmp.Compare(b.DefRating, a.DefRating),
		)
	})

	// The league is rated on its top 50% of teams, or at least 3 teams.
	topCount := len(teams) / 2
	if topCount < 3 && len(teams) >= 3 {
		topCount = 3
	} else if topCount < 1 {
		topCount = 1
	}
	topTeams := teams[:topCount]
	var sum TeamRatings
	for _, team := range topTeams {
		sum.BestOverall += team.BestOverall
		sum.AttRating += team.AttRating
		sum.MidRating += team.MidRating
		sum.DefRating += team.DefRating
	}
	league.BestOverall = sum.BestOverall / len(topTeams)
	league.AttRating = sum.AttRating / len(topTeams)
	league.MidRating = sum.MidRating / len(topTeams)
	league.DefRating = sum.DefRating / len(topTeams)

	return league
}
