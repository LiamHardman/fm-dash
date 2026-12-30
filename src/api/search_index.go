package main

import (
	"cmp"
	"fmt"
	"iter"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode"
)

// SearchIndex provides fast text search capabilities using inverted indexes
type SearchIndex struct {
	// Inverted indexes for different fields
	nameIndex        map[string][]int // word -> player indices
	clubIndex        map[string][]int
	positionIndex    map[string][]int
	nationalityIndex map[string][]int
	divisionIndex    map[string][]int

	// Pre-processed player data for quick access
	players []Player

	// Pre-computed lowercase strings to avoid repeated ToLower calls
	playerNames         []string
	playerClubs         []string
	playerPositions     []string
	playerNationalities []string
	playerDivisions     []string

	// Aggregated data for teams, leagues, nations
	teams   map[string]TeamInfo
	leagues map[string]LeagueInfo
	nations map[string]NationInfo

	// Trie structures for prefix matching (for autocomplete/fuzzy search)
	nameTrie        *TrieNode
	clubTrie        *TrieNode
	positionTrie    *TrieNode
	nationalityTrie *TrieNode
	divisionTrie    *TrieNode

	mutex sync.RWMutex
}

// TeamInfo stores aggregated team information
type TeamInfo struct {
	Name     string
	Division string
	Players  []int // player indices
}

// LeagueInfo stores aggregated league information
type LeagueInfo struct {
	Name    string
	Players []int // player indices
	Teams   []string
}

// NationInfo stores aggregated nation information
type NationInfo struct {
	Name    string
	Players []int // player indices
}

// TrieNode represents a node in a trie data structure for prefix matching
type TrieNode struct {
	children    map[rune]*TrieNode
	isEndOfWord bool
	playerIds   []int // Store player indices that match this prefix
}

// NewSearchIndex creates a new search index
func NewSearchIndex() *SearchIndex {
	return &SearchIndex{
		nameIndex:        make(map[string][]int),
		clubIndex:        make(map[string][]int),
		positionIndex:    make(map[string][]int),
		nationalityIndex: make(map[string][]int),
		divisionIndex:    make(map[string][]int),
		teams:            make(map[string]TeamInfo),
		leagues:          make(map[string]LeagueInfo),
		nations:          make(map[string]NationInfo),
		nameTrie:         NewTrieNode(),
		clubTrie:         NewTrieNode(),
		positionTrie:     NewTrieNode(),
		nationalityTrie:  NewTrieNode(),
		divisionTrie:     NewTrieNode(),
	}
}

// NewTrieNode creates a new trie node
func NewTrieNode() *TrieNode {
	return &TrieNode{
		children:  make(map[rune]*TrieNode),
		playerIds: make([]int, 0),
	}
}

// BuildIndex constructs the search index from player data
func (si *SearchIndex) BuildIndex(players []Player) {
	si.mutex.Lock()
	defer si.mutex.Unlock()

	si.players = players
	playerCount := len(players)

	// Pre-allocate arrays for better performance
	si.playerNames = make([]string, playerCount)
	si.playerClubs = make([]string, playerCount)
	si.playerPositions = make([]string, playerCount)
	si.playerNationalities = make([]string, playerCount)
	si.playerDivisions = make([]string, playerCount)

	// Clear existing indexes
	si.clearIndexes()

	// Build indexes for each player
	for i := range players {
		player := &players[i]
		// Pre-compute and store lowercase strings
		si.playerNames[i] = strings.ToLower(player.Name)
		si.playerClubs[i] = strings.ToLower(player.Club())
		si.playerPositions[i] = strings.ToLower(player.Position())
		si.playerNationalities[i] = strings.ToLower(player.Nationality())
		si.playerDivisions[i] = strings.ToLower(player.Division())

		// Index player name
		si.indexField(si.playerNames[i], i, si.nameIndex)
		si.addToTrie(si.nameTrie, si.playerNames[i], i)

		// Index club
		if player.Club() != "" {
			si.indexField(si.playerClubs[i], i, si.clubIndex)
			si.addToTrie(si.clubTrie, si.playerClubs[i], i)
		}

		// Index position
		if player.Position() != "" {
			si.indexField(si.playerPositions[i], i, si.positionIndex)
			si.addToTrie(si.positionTrie, si.playerPositions[i], i)
		}

		// Index nationality
		if player.Nationality() != "" {
			si.indexField(si.playerNationalities[i], i, si.nationalityIndex)
			si.addToTrie(si.nationalityTrie, si.playerNationalities[i], i)
		}

		// Index division
		if player.Division() != "" {
			si.indexField(si.playerDivisions[i], i, si.divisionIndex)
			si.addToTrie(si.divisionTrie, si.playerDivisions[i], i)
		}

		// Build aggregated data
		si.buildAggregatedData(player, i)
	}

	// Sort player indices in aggregated data for better performance
	si.sortAggregatedData()
}

// clearIndexes clears all existing indexes
func (si *SearchIndex) clearIndexes() {
	si.nameIndex = make(map[string][]int)
	si.clubIndex = make(map[string][]int)
	si.positionIndex = make(map[string][]int)
	si.nationalityIndex = make(map[string][]int)
	si.divisionIndex = make(map[string][]int)
	si.teams = make(map[string]TeamInfo)
	si.leagues = make(map[string]LeagueInfo)
	si.nations = make(map[string]NationInfo)
	si.nameTrie = NewTrieNode()
	si.clubTrie = NewTrieNode()
	si.positionTrie = NewTrieNode()
	si.nationalityTrie = NewTrieNode()
	si.divisionTrie = NewTrieNode()
}

// indexField adds words from a field to the inverted index
func (si *SearchIndex) indexField(fieldValue string, playerIndex int, index map[string][]int) {
	words := si.extractSearchableWords(fieldValue)
	for _, word := range words {
		if len(word) >= 2 { // Only index words with 2+ characters
			index[word] = append(index[word], playerIndex)
		}
	}
}

// extractSearchableWords extracts searchable words from text
func (si *SearchIndex) extractSearchableWords(text string) []string {
	var words []string
	var currentWord strings.Builder

	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			currentWord.WriteRune(r)
		} else {
			if currentWord.Len() > 0 {
				words = append(words, currentWord.String())
				currentWord.Reset()
			}
		}
	}

	// Add the last word if any
	if currentWord.Len() > 0 {
		words = append(words, currentWord.String())
	}

	// Also add the full text for substring matching
	if len(text) > 0 {
		words = append(words, text)
	}

	return words
}

// addToTrie adds a term to the trie for prefix matching
func (si *SearchIndex) addToTrie(root *TrieNode, term string, playerIndex int) {
	node := root

	for _, r := range term {
		if _, exists := node.children[r]; !exists {
			node.children[r] = NewTrieNode()
		}
		node = node.children[r]
		node.playerIds = append(node.playerIds, playerIndex)
	}

	node.isEndOfWord = true
}

// buildAggregatedData builds team, league, and nation information
func (si *SearchIndex) buildAggregatedData(player *Player, playerIndex int) {
	// Build team data
	if player.Club() != "" {
		if team, exists := si.teams[player.Club()]; exists {
			team.Players = append(team.Players, playerIndex)
			si.teams[player.Club()] = team
		} else {
			si.teams[player.Club()] = TeamInfo{
				Name:     player.Club(),
				Division: player.Division(),
				Players:  []int{playerIndex},
			}
		}
	}

	// Build league data
	if player.Division() != "" {
		if league, exists := si.leagues[player.Division()]; exists {
			league.Players = append(league.Players, playerIndex)
			if player.Club() != "" {
				// Add team to league if not already present
				teamExists := false
				for _, team := range league.Teams {
					if team == player.Club() {
						teamExists = true
						break
					}
				}
				if !teamExists {
					league.Teams = append(league.Teams, player.Club())
				}
			}
			si.leagues[player.Division()] = league
		} else {
			teams := make([]string, 0, 1)
			if player.Club() != "" {
				teams = append(teams, player.Club())
			}
			si.leagues[player.Division()] = LeagueInfo{
				Name:    player.Division(),
				Players: []int{playerIndex},
				Teams:   teams,
			}
		}
	}

	// Build nation data
	if player.Nationality() != "" {
		if nation, exists := si.nations[player.Nationality()]; exists {
			nation.Players = append(nation.Players, playerIndex)
			si.nations[player.Nationality()] = nation
		} else {
			si.nations[player.Nationality()] = NationInfo{
				Name:    player.Nationality(),
				Players: []int{playerIndex},
			}
		}
	}
}

// sortAggregatedData sorts player indices in aggregated data for better performance
func (si *SearchIndex) sortAggregatedData() {
	for teamName, team := range si.teams {
		sort.Ints(team.Players)
		si.teams[teamName] = team
	}

	for leagueName, league := range si.leagues {
		sort.Ints(league.Players)
		sort.Strings(league.Teams)
		si.leagues[leagueName] = league
	}

	for nationName, nation := range si.nations {
		sort.Ints(nation.Players)
		si.nations[nationName] = nation
	}
}

// FastSearch searches by name with the built indexes. It returns clubs, then leagues, then
// nations, each with the best name matches first, then players by overall, highest first. At
// most maxPerType of each are returned, so that no type crowds out another.
func (si *SearchIndex) FastSearch(query string, maxPerType int) []SearchResult {
	si.mutex.RLock()
	defer si.mutex.RUnlock()

	if query == "" {
		return []SearchResult{}
	}

	queryLower := strings.ToLower(query)
	containsQuery := func(name string) bool {
		return strings.Contains(strings.ToLower(name), queryLower)
	}
	var results []SearchResult

	for _, teamName := range bestNames(si.teams, queryLower, containsQuery, maxPerType) {
		results = append(results, SearchResult{
			ID:          teamName,
			Name:        teamName,
			Type:        "team",
			Description: si.formatTeamDescription(si.teams[teamName]),
			URL:         si.formatTeamURL(teamName),
			Overall:     0,
		})
	}

	for _, leagueName := range bestNames(si.leagues, queryLower, containsQuery, maxPerType) {
		results = append(results, SearchResult{
			ID:          leagueName,
			Name:        leagueName,
			Type:        "league",
			Description: si.formatLeagueDescription(si.leagues[leagueName]),
			URL:         si.formatLeagueURL(leagueName),
			Overall:     0,
		})
	}

	matchesNation := func(name string) bool { return si.matchesNationality(name, queryLower) }
	for _, nationName := range bestNames(si.nations, queryLower, matchesNation, maxPerType) {
		results = append(results, SearchResult{
			ID:          nationName,
			Name:        nationName,
			Type:        "nation",
			Description: si.formatNationDescription(si.nations[nationName]),
			URL:         si.formatNationURL(nationName),
			Overall:     0,
		})
	}

	// For PLAYERS: Only search by name (not nationality, club, etc.)
	playerResultSet := make(map[int]bool)
	si.searchInIndex(queryLower, si.nameIndex, playerResultSet)
	return append(results, topPlayerResults(si.players, maps.Keys(playerResultSet), maxPerType)...)
}

// bestNames returns up to limit matching keys of entities: the exact match, then names that
// start with the query, then the others, each alphabetically.
func bestNames[V any](entities map[string]V, queryLower string, matches func(string) bool, limit int) []string {
	rank := func(name string) int {
		switch {
		case name == queryLower:
			return 0
		case strings.HasPrefix(name, queryLower):
			return 1
		default:
			return 2
		}
	}
	compare := func(a, b string) int {
		aLower, bLower := strings.ToLower(a), strings.ToLower(b)
		return cmp.Or(cmp.Compare(rank(aLower), rank(bLower)), cmp.Compare(aLower, bLower), cmp.Compare(a, b))
	}
	var best []string
	for name := range entities {
		if matches(name) {
			best = insertBest(best, name, limit, compare)
		}
	}
	return best
}

// topPlayerResults returns the limit best of the players at indices by overall, then by name.
func topPlayerResults(players []Player, indices iter.Seq[int], limit int) []SearchResult {
	compare := func(a, b int) int {
		pa, pb := &players[a], &players[b]
		if c := cmp.Compare(pb.Overall(), pa.Overall()); c != 0 {
			return c
		}
		return cmp.Or(
			cmp.Compare(strings.ToLower(pa.Name), strings.ToLower(pb.Name)),
			cmp.Compare(pa.UID, pb.UID),
			cmp.Compare(a, b))
	}
	var best []int
	for i := range indices {
		best = insertBest(best, i, limit, compare)
	}
	results := make([]SearchResult, 0, len(best))
	for _, i := range best {
		player := &players[i]
		results = append(results, SearchResult{
			ID:          player.Name,
			UID:         player.UID,
			Name:        player.Name,
			Type:        "player",
			Description: formatPlayerDescriptionFromPtr(player),
			URL:         formatPlayerURLFromPtr(player),
			Overall:     player.Overall(),
		})
	}
	return results
}

// insertBest adds item to best, which is sorted and keeps only its first limit items. Matches
// that will not be returned are thus never sorted.
func insertBest[T any](best []T, item T, limit int, compare func(a, b T) int) []T {
	if len(best) >= limit && (limit <= 0 || compare(item, best[limit-1]) >= 0) {
		return best
	}
	i, _ := slices.BinarySearchFunc(best, item, compare)
	best = slices.Insert(best, i, item)
	return best[:min(len(best), limit)]
}

// searchInIndex searches for a query in a specific inverted index
func (si *SearchIndex) searchInIndex(query string, index map[string][]int, resultSet map[int]bool) {
	// Direct word match
	if playerIndices, exists := index[query]; exists {
		for _, idx := range playerIndices {
			resultSet[idx] = true
		}
	}

	// Prefix matching for longer queries
	if len(query) >= 3 {
		for term, playerIndices := range index {
			if strings.HasPrefix(term, query) || strings.Contains(term, query) {
				for _, idx := range playerIndices {
					resultSet[idx] = true
				}
			}
		}
	}
}

// Helper methods for formatting results
func (si *SearchIndex) formatTeamDescription(team TeamInfo) string {
	return team.Division + " • " + formatInt(len(team.Players)) + " players"
}

func (si *SearchIndex) formatTeamURL(teamName string) string {
	return "/dataset/?team=" + teamName
}

func (si *SearchIndex) formatLeagueDescription(league LeagueInfo) string {
	return formatInt(len(league.Players)) + " players"
}

func (si *SearchIndex) formatLeagueURL(leagueName string) string {
	return "/leagues?league=" + leagueName
}

func (si *SearchIndex) formatNationDescription(nation NationInfo) string {
	return formatInt(len(nation.Players)) + " players"
}

func (si *SearchIndex) formatNationURL(nationName string) string {
	return "/nations?nation=" + nationName
}

// matchesNationality provides enhanced nationality matching
func (si *SearchIndex) matchesNationality(nationName, query string) bool {
	nationLower := strings.ToLower(nationName)

	// Direct substring match
	if strings.Contains(nationLower, query) {
		return true
	}

	// Common nationality variations
	switch query {
	case "fra", "france":
		return strings.Contains(nationLower, "fran") || strings.Contains(nationLower, "french")
	case "eng", "england":
		return strings.Contains(nationLower, "eng") || strings.Contains(nationLower, "british")
	case "ger", "germany":
		return strings.Contains(nationLower, "ger") || strings.Contains(nationLower, "deutsch")
	case "spa", "spain":
		return strings.Contains(nationLower, "spa") || strings.Contains(nationLower, "spanish")
	case "ita", "italy":
		return strings.Contains(nationLower, "ita") || strings.Contains(nationLower, "italian")
	case "por", "portugal":
		return strings.Contains(nationLower, "por") || strings.Contains(nationLower, "portuguese")
	case "bra", "brazil":
		return strings.Contains(nationLower, "bra") || strings.Contains(nationLower, "brazilian")
	case "arg", "argentina":
		return strings.Contains(nationLower, "arg") || strings.Contains(nationLower, "argentine")
	case "net", "netherlands":
		return strings.Contains(nationLower, "net") || strings.Contains(nationLower, "dutch")
	case "bel", "belgium":
		return strings.Contains(nationLower, "bel") || strings.Contains(nationLower, "belgian")
	default:
		// For 3-letter queries, also try prefix matching
		if len(query) == 3 && len(nationLower) >= 3 {
			return strings.HasPrefix(nationLower, query)
		}
	}

	return false
}

// Utility functions
func formatOverall(overall int) string {
	if overall > 0 {
		return formatInt(overall)
	}
	return "N/A"
}

func formatInt(value int) string {
	return strings.Replace(strings.Replace(fmt.Sprintf("%d", value), "000000", "M", 1), "000", "K", 1)
}
