package main

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// The chatbot's player tools: search_players, get_managed_squad, squad_status,
// contract_watch and get_player. They render through the shared LLM player view
// (llm_player_view.go), so save-only fields appear only when the Dataset has them and the
// manager's display settings allow them.

// --- search_players ---

type chatSearchPlayersArgs struct {
	Position    string   `json:"position"`
	Club        string   `json:"club"`
	Division    string   `json:"division"`
	Nationality string   `json:"nationality"`
	Personality string   `json:"personality"`
	MinAge      int      `json:"minAge"`
	MaxAge      int      `json:"maxAge"`
	MinOverall  int      `json:"minOverall"`
	MaxOverall  int      `json:"maxOverall"`
	MaxValue    int64    `json:"maxValue"`
	MaxWage     int64    `json:"maxWage"`
	MinInterest string   `json:"minInterest"`
	FreeAgents  bool     `json:"freeAgentsOnly"`
	Attributes  []string `json:"attributes"`
	Include     []string `json:"include"`
	Stats       []string `json:"stats"`
	SortBy      string   `json:"sortBy"`
	SortStat    string   `json:"sortStat"`
	Limit       int      `json:"limit"`
	saveFieldFilter

	// excludeClub is set by contract_watch (never by the model): leave this club's players out.
	excludeClub string
}

var chatSearchSortKeys = []string{
	"overall_desc", "overall_asc", "age_asc", "age_desc", "value_asc", "value_desc", "wage_asc", "wage_desc",
	"contract_days_asc", "stat_desc", "stat_asc", "ca_desc", "pa_desc", "pa_headroom_desc",
}

func numberProp(description string) map[string]any {
	return map[string]any{"type": "number", "description": description}
}

func stringProp(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

func stringListProp(description string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": description}
}

// chatSaveFilterProperties are the save-only search filters, shared by search_players and
// contract_watch's schemas.
func chatSaveFilterProperties() map[string]any {
	hiddenMap := func(description string) map[string]any {
		return map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "number"}, "description": description}
	}
	return map[string]any{
		"minContractDays": numberProp("Only players with at least this many days left on their contract (save data only)."),
		"maxContractDays": numberProp("Only players whose contract ends within this many days of the in-game date (save data only), e.g. 183 for contracts in their final six months."),
		"excludeInjured":  map[string]any{"type": "boolean", "description": "Leave out players injured on the in-game date."},
		"injuredOnly":     map[string]any{"type": "boolean", "description": "Only players injured on the in-game date."},
		"inf":             stringListProp("Info flags every result must have: \"Inj\" (injured), \"Loa\" (listed for loan)."),
		"teamSlot":        numberProp("Which of the club's teams: 1 = first team, 2+ = reserve/youth teams (save data only)."),
		"minCondition":    numberProp("Minimum physical condition % (save data only)."),
		"minCA":           numberProp("Minimum Current Ability (1-200). Only when the manager shows CA."),
		"maxCA":           numberProp("Maximum Current Ability (1-200). Only when the manager shows CA."),
		"minPA":           numberProp("Minimum Potential Ability (1-200). Only when the manager shows PA."),
		"maxPA":           numberProp("Maximum Potential Ability (1-200). Only when the manager shows PA."),
		"minHidden":       hiddenMap("Minimum hidden or personality attributes by name, e.g. {\"Professionalism\": 15}. Only when the manager shows hidden attributes."),
		"maxHidden":       hiddenMap("Maximum hidden or personality attributes by name, e.g. {\"Injury Proneness\": 8}. Only when the manager shows hidden attributes."),
		"clubTrained":     map[string]any{"type": "string", "enum": []string{"yes", "on track", "no"}, "description": "Club-trained (homegrown) status at the player's current club."},
		"eligibleNation":  stringProp("A nation the player holds citizenship of, primary or second nationality (e.g. \"Spain\")."),
	}
}

func chatSearchPlayersToolSchema() map[string]any {
	props := map[string]any{
		"position":       stringProp("Short position code to filter by, e.g. \"ST\", \"DC\", \"DL\", \"MC\". Omit for any position."),
		"club":           stringProp("Exact club name to scope the search to that club's own players. Omit to search the wider transfer market."),
		"division":       stringProp("League/division name to filter by. Omit for any division."),
		"nationality":    stringProp("Primary nationality to filter by. Use eligibleNation to include dual nationals."),
		"personality":    stringProp("Personality label to filter by, e.g. \"Model Professional\"."),
		"minAge":         numberProp("Minimum age. 0 or omitted means no minimum."),
		"maxAge":         numberProp("Maximum age. 0 or omitted means no maximum."),
		"minOverall":     numberProp("Minimum overall rating. 0 or omitted means no minimum."),
		"maxOverall":     numberProp("Maximum overall rating. 0 or omitted means no maximum."),
		"maxValue":       numberProp("Maximum transfer value, in the dataset's currency. 0 or omitted means no maximum."),
		"maxWage":        numberProp("Maximum weekly wage, in the dataset's currency. Players without a club count with the wage they are expected to ask for. 0 or omitted means no maximum."),
		"minInterest":    minInterestProp,
		"freeAgentsOnly": map[string]any{"type": "boolean", "description": "Only players without a club, who cost no transfer fee."},
		"attributes":     stringListProp("Up to 5 attribute names (long form, e.g. \"Finishing\", \"Pace\") to add as columns."),
		"include":        map[string]any{"type": "array", "items": map[string]any{"type": "string", "enum": llmColumnGroups}, "description": llmColumnGroupDescription},
		"stats":          stringListProp("Current-season stats to add as columns (up to 8), by key: e.g. \"Av Rat\", \"Gls/90\", \"xG/90\", \"Asts/90\", \"Mins\", \"Apps\", \"Pas %\", \"Tck/90\"."),
		"sortBy": map[string]any{
			"type": "string", "enum": chatSearchSortKeys,
			"description": "Sort order. Defaults to overall_desc. stat_desc/stat_asc sort by sortStat. contract_days_asc puts the soonest-expiring contracts first. ca_desc, pa_desc and pa_headroom_desc (PA minus CA) need the manager to show CA/PA.",
		},
		"sortStat": stringProp("The stat key stat_desc/stat_asc sort by, e.g. \"xG/90\"."),
		"limit":    numberProp("Max results to return. Defaults to 15; capped at 100 regardless of what's requested."),
	}
	for k, v := range chatSaveFilterProperties() {
		props[k] = v
	}
	return map[string]any{"type": "object", "properties": props}
}

// chatSearchResult is one search's matches (sorted, truncated) and the view to render them.
type chatSearchResult struct {
	Players []*Player
	Total   int // matches before the limit
	View    llmView
	Message string // set instead of results when the arguments can't run
}

// chatSearchPlayers runs a search over the Dataset's players.
func chatSearchPlayers(players []Player, pc llmPromptContext, args chatSearchPlayersArgs) chatSearchResult {
	f := args.saveFieldFilter
	if msg := f.validate(pc.Reveal, pc.Coverage); msg != "" {
		return chatSearchResult{Message: msg}
	}
	if len(args.Attributes) > 5 {
		args.Attributes = args.Attributes[:5]
	}
	view := llmView{Groups: slices.Clone(args.Include), Attributes: args.Attributes, Stats: slices.Clone(args.Stats), Reveal: pc.Reveal, GameDate: pc.GameDate, Club: pc.Club}
	switch args.SortBy {
	case "", "overall_desc", "overall_asc", "age_asc", "age_desc", "value_asc", "value_desc", "wage_asc", "wage_desc", "contract_days_asc":
	case "stat_desc", "stat_asc":
		if !slices.Contains(PerformanceStatKeys, args.SortStat) {
			return chatSearchResult{Message: fmt.Sprintf("sortBy %s needs sortStat set to a stat key, one of: %s.", args.SortBy, strings.Join(PerformanceStatKeys, ", "))}
		}
		if !slices.Contains(view.Stats, args.SortStat) {
			view.Stats = append(view.Stats, args.SortStat)
		}
	case "ca_desc":
		if !pc.Reveal.CA {
			return chatSearchResult{Message: "The manager has chosen not to show CA, so you can't sort by it — sort by overall instead."}
		}
	case "pa_desc", "pa_headroom_desc":
		if !pc.Reveal.PA || (args.SortBy == "pa_headroom_desc" && !pc.Reveal.CA) {
			return chatSearchResult{Message: "The manager has chosen not to show PA (or CA), so you can't sort by potential — judge it from age and attributes instead."}
		}
	default:
		return chatSearchResult{Message: fmt.Sprintf("Unknown sortBy %q — use one of: %s.", args.SortBy, strings.Join(chatSearchSortKeys, ", "))}
	}
	// Show the columns a filter or sort used, so the model can quote what it filtered on.
	addGroup := func(on bool, group string) {
		if on && !view.has(group) {
			view.Groups = append(view.Groups, group)
		}
	}
	addGroup(f.usesContract() || len(f.Inf) > 0 || args.SortBy == "contract_days_asc", llmGroupContract)
	addGroup(f.ExcludeInjured || f.InjuredOnly || f.MinCondition > 0, llmGroupFitness)
	addGroup(f.TeamSlot > 0 || f.ClubTrained != "" || f.EligibleNation != "", llmGroupIdentity)
	addGroup(f.MinCA+f.MaxCA+f.MinPA+f.MaxPA > 0 || strings.HasPrefix(args.SortBy, "ca_") || strings.HasPrefix(args.SortBy, "pa_"), llmGroupAbility)
	addGroup(args.Personality != "", llmGroupPersonality)
	for _, m := range []map[string]int{f.MinHidden, f.MaxHidden} {
		for key := range m {
			addGroup(slices.Contains(llmPersonalityKeys, key), llmGroupPersonality)
			addGroup(slices.Contains(llmHiddenKeys, key), llmGroupHidden)
		}
	}
	if msg := validateLLMView(view.Groups, view.Stats, pc.Reveal); msg != "" {
		return chatSearchResult{Message: msg}
	}

	least := interestLevelOf(args.MinInterest)
	if least != interestUnknown && pc.Club.reputation == 0 {
		return chatSearchResult{Message: "This data doesn't say how well known players and clubs are, so minInterest can't be applied."}
	}
	wage := func(p *Player) int64 { w, _ := pc.Club.wage(p); return w }
	matches := make([]*Player, 0, 32)
	for i := range players {
		p := &players[i]
		if args.Position != "" && !slices.ContainsFunc(p.ShortPositions(), func(pos string) bool { return strings.EqualFold(pos, args.Position) }) {
			continue
		}
		if args.Club != "" && !strings.EqualFold(p.Club(), args.Club) {
			continue
		}
		if args.excludeClub != "" && strings.EqualFold(p.Club(), args.excludeClub) {
			continue
		}
		if args.Division != "" && !strings.EqualFold(p.Division(), args.Division) {
			continue
		}
		if args.Nationality != "" && !strings.EqualFold(p.Nationality(), args.Nationality) {
			continue
		}
		if args.Personality != "" && !strings.EqualFold(p.Personality(), args.Personality) {
			continue
		}
		if args.MinAge > 0 || args.MaxAge > 0 {
			age, err := strconv.Atoi(p.Age())
			if err != nil || (args.MinAge > 0 && age < args.MinAge) || (args.MaxAge > 0 && age > args.MaxAge) {
				continue
			}
		}
		if (args.MinOverall > 0 && p.Overall() < args.MinOverall) || (args.MaxOverall > 0 && p.Overall() > args.MaxOverall) {
			continue
		}
		if args.MaxValue > 0 && !hasNoClub(p) && p.TransferValueAmount > args.MaxValue {
			continue
		}
		if args.MaxWage > 0 && wage(p) > args.MaxWage {
			continue
		}
		if (args.FreeAgents && !hasNoClub(p)) || !pc.Club.allows(p, least) {
			continue
		}
		if !f.matches(p, pc.GameDate) {
			continue
		}
		matches = append(matches, p)
	}

	age := func(p *Player) int { n, _ := strconv.Atoi(p.Age()); return n }
	stat := func(p *Player) float64 { x, _ := p.Stat(args.SortStat); return x }
	var less func(a, b *Player) bool
	switch args.SortBy {
	case "overall_asc":
		less = func(a, b *Player) bool { return a.Overall() < b.Overall() }
	case "age_asc":
		less = func(a, b *Player) bool { return age(a) < age(b) }
	case "age_desc":
		less = func(a, b *Player) bool { return age(a) > age(b) }
	case "value_asc":
		less = func(a, b *Player) bool { return a.TransferValueAmount < b.TransferValueAmount }
	case "value_desc":
		less = func(a, b *Player) bool { return a.TransferValueAmount > b.TransferValueAmount }
	case "wage_asc":
		less = func(a, b *Player) bool { return wage(a) < wage(b) }
	case "wage_desc":
		less = func(a, b *Player) bool { return wage(a) > wage(b) }
	case "contract_days_asc":
		// Unknown contracts (0) last.
		key := func(p *Player) int {
			if p.ContractDays() <= 0 {
				return int(^uint(0) >> 1)
			}
			return p.ContractDays()
		}
		less = func(a, b *Player) bool { return key(a) < key(b) }
	case "stat_desc":
		less = func(a, b *Player) bool { return stat(a) > stat(b) }
	case "stat_asc":
		less = func(a, b *Player) bool { return stat(a) < stat(b) }
	case "ca_desc":
		less = func(a, b *Player) bool { return currentAbility(a) > currentAbility(b) }
	case "pa_desc":
		less = func(a, b *Player) bool { return a.PA() > b.PA() }
	case "pa_headroom_desc":
		headroom := func(p *Player) int {
			if p.PA() == 0 {
				return -1 << 30
			}
			return p.PA() - currentAbility(p)
		}
		less = func(a, b *Player) bool { return headroom(a) > headroom(b) }
	default:
		less = func(a, b *Player) bool { return a.Overall() > b.Overall() }
	}
	sort.SliceStable(matches, func(i, j int) bool { return less(matches[i], matches[j]) })

	limit := args.Limit
	if limit <= 0 {
		limit = chatbotSearchDefaultLimit
	}
	limit = min(limit, chatbotSearchMaxLimit)
	total := len(matches)
	if total > limit {
		matches = matches[:limit]
	}
	return chatSearchResult{Players: matches, Total: total, View: view}
}

// render is the tool output: a match count line, then the table.
func (r chatSearchResult) render(pc llmPromptContext, scopedToClub bool) string {
	if r.Message != "" {
		return r.Message
	}
	var b strings.Builder
	if pc.Partial && !scopedToClub {
		b.WriteString("Note: the save is still importing — only the manager's own squad is loaded, so these results don't cover the wider market yet.\n")
	}
	if r.Total > len(r.Players) {
		fmt.Fprintf(&b, "%d matches, showing the first %d.\n", r.Total, len(r.Players))
	} else {
		fmt.Fprintf(&b, "%d matches.\n", r.Total)
	}
	b.WriteString(renderLLMPlayerTable(r.Players, r.View))
	return b.String()
}

// --- get_managed_squad ---

type chatGetManagedSquadArgs struct {
	Include []string `json:"include"`
}

var chatGetManagedSquadToolSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"include": map[string]any{"type": "array", "items": map[string]any{"type": "string", "enum": llmColumnGroups}, "description": llmColumnGroupDescription + " For homegrown or nationality questions include \"identity\"."},
	},
}

func squadOf(players []Player, club string) []*Player {
	var squad []*Player
	for i := range players {
		if players[i].Club() == club {
			squad = append(squad, &players[i])
		}
	}
	return squad
}

func chatManagedSquad(players []Player, managedClub string, pc llmPromptContext, args chatGetManagedSquadArgs) string {
	if msg := validateLLMView(args.Include, nil, pc.Reveal); msg != "" {
		return msg
	}
	squad := squadOf(players, managedClub)
	if len(squad) == 0 {
		return "Could not load the managed squad."
	}
	basedIn := make([]Player, 0, len(squad))
	for _, p := range squad {
		basedIn = append(basedIn, *p)
	}
	view := llmView{Groups: args.Include, Reveal: pc.Reveal, GameDate: pc.GameDate, Club: pc.Club}
	return "basedInNation: " + resolveBasedInNation(basedIn) + "\n" + renderLLMPlayerTable(squad, view)
}

// --- squad_status ---

var chatSquadStatusToolSchema = map[string]any{"type": "object", "properties": map[string]any{}}

const (
	squadStatusLowCondition = 85
	squadStatusLowSharpness = 70
	squadStatusContractDays = 365
)

// chatSquadStatus is the managed squad's fitness and contract picture: a summary of the
// players that need attention, then the squad table with the fitness, contract and team columns.
func chatSquadStatus(players []Player, managedClub string, pc llmPromptContext) string {
	squad := squadOf(players, managedClub)
	if len(squad) == 0 {
		return "Could not load the managed squad."
	}
	if !pc.Coverage.IsSave() {
		return "This data isn't a save import, so it has no injuries, condition, sharpness or contract dates. Use get_managed_squad for the squad itself."
	}
	sort.SliceStable(squad, func(i, j int) bool {
		if squad[i].TeamSlot() != squad[j].TeamSlot() {
			return squad[i].TeamSlot() < squad[j].TeamSlot()
		}
		return squad[i].Overall() > squad[j].Overall()
	})
	type flagged struct {
		label string
		uids  []string
	}
	groups := []*flagged{
		{label: "injured"},
		{label: fmt.Sprintf("condition below %d%%", squadStatusLowCondition)},
		{label: fmt.Sprintf("sharpness below %d%%", squadStatusLowSharpness)},
		{label: fmt.Sprintf("contract ends within %d days", squadStatusContractDays)},
		{label: "listed for loan"},
	}
	for _, p := range squad {
		uid := strconv.FormatInt(p.UID, 10)
		checks := []bool{
			isInjured(p),
			p.Condition() > 0 && p.Condition() < squadStatusLowCondition,
			p.Sharpness() > 0 && p.Sharpness() < squadStatusLowSharpness,
			p.ContractEnd() != "" && p.ContractDays() <= squadStatusContractDays,
			saveFieldFilter{Inf: []string{"Loa"}}.matches(p, ""),
		}
		for i, on := range checks {
			if on {
				groups[i].uids = append(groups[i].uids, uid)
			}
		}
	}
	var b strings.Builder
	if pc.GameDate != "" {
		b.WriteString("inGameDate: " + pc.GameDate + "\n")
	}
	b.WriteString("needs attention (uids):\n")
	for _, g := range groups {
		list := "none"
		if len(g.uids) > 0 {
			list = strings.Join(g.uids, ",")
		}
		fmt.Fprintf(&b, "%s|%d|%s\n", g.label, len(g.uids), list)
	}
	b.WriteString("\nsquad (first team first):\n")
	view := llmView{Groups: []string{llmGroupContract, llmGroupFitness}, Reveal: pc.Reveal, GameDate: pc.GameDate, Club: pc.Club}
	table := renderLLMPlayerTable(squad, view)
	// teamSlot is the one identity column a status view needs.
	b.WriteString(withTeamSlot(table, squad))
	return b.String()
}

// withTeamSlot appends a teamSlot column to a rendered table (rows in squad order).
func withTeamSlot(table string, squad []*Player) string {
	lines := strings.Split(table, "\n")
	if len(lines) != len(squad)+1 {
		return table
	}
	lines[0] += "|teamSlot"
	for i, p := range squad {
		lines[i+1] += "|" + itoaOrBlank(p.TeamSlot())
	}
	return strings.Join(lines, "\n")
}

// --- contract_watch ---

type chatContractWatchArgs struct {
	Position        string `json:"position"`
	MaxContractDays int    `json:"maxContractDays"`
	MinOverall      int    `json:"minOverall"`
	MaxAge          int    `json:"maxAge"`
	MaxWage         int64  `json:"maxWage"`
	Division        string `json:"division"`
	EligibleNation  string `json:"eligibleNation"`
	MinInterest     string `json:"minInterest"`
	Limit           int    `json:"limit"`
}

const contractWatchDefaultDays = 183

var chatContractWatchToolSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"position":        stringProp("Short position code, e.g. \"DC\". Omit for any position."),
		"maxContractDays": numberProp("Contracts ending within this many days of the in-game date. Defaults to 183 (the final six months)."),
		"minOverall":      numberProp("Minimum overall rating."),
		"maxAge":          numberProp("Maximum age."),
		"maxWage":         numberProp("Maximum current weekly wage."),
		"division":        stringProp("Only players in this division."),
		"eligibleNation":  stringProp("Only players holding this nationality (primary or second)."),
		"minInterest":     minInterestProp,
		"limit":           numberProp("Max results. Defaults to 15, capped at 100."),
	},
}

func chatContractWatch(players []Player, managedClub string, pc llmPromptContext, args chatContractWatchArgs) string {
	days := args.MaxContractDays
	if days <= 0 {
		days = contractWatchDefaultDays
	}
	search := chatSearchPlayersArgs{
		Position: args.Position, Division: args.Division, MinOverall: args.MinOverall, MaxAge: args.MaxAge,
		MaxWage: args.MaxWage, MinInterest: args.MinInterest, Limit: args.Limit, Include: []string{llmGroupContract},
		saveFieldFilter: saveFieldFilter{MaxContractDays: days, EligibleNation: args.EligibleNation},
		excludeClub:     managedClub,
	}
	result := chatSearchPlayers(players, pc, search)
	if result.Message != "" {
		return result.Message
	}
	return fmt.Sprintf("Players at other clubs whose contracts end within %d days of %s:\n", days, orUnknownDate(pc.GameDate)) + result.render(pc, false)
}

func orUnknownDate(date string) string {
	if date == "" {
		return "the in-game date"
	}
	return date
}

// --- get_player ---

type chatGetPlayerArgs struct {
	PlayerUID int64 `json:"playerUid"`
}

var chatGetPlayerToolSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"playerUid": map[string]any{"type": "integer", "description": "The uid of the player — must come from a tool result this conversation."},
	},
	"required": []string{"playerUid"},
}

// attributeLongNames maps the stored short attribute codes back to FM's long names.
var attributeLongNames = func() map[string]string {
	m := make(map[string]string, len(whoToSignAttributeShortCodes))
	for long, short := range whoToSignAttributeShortCodes {
		m[short] = long
	}
	return m
}()

// chatGetPlayer is everything the manager may see about one player, as field|value lines.
func chatGetPlayer(players []Player, pc llmPromptContext, uid int64) string {
	var p *Player
	for i := range players {
		if players[i].UID == uid {
			p = &players[i]
			break
		}
	}
	if p == nil {
		return "No player with that uid in this dataset."
	}
	groups := []string{llmGroupContract, llmGroupFitness, llmGroupPersonality, llmGroupIdentity}
	if pc.Reveal.Hidden {
		groups = append(groups, llmGroupHidden)
	}
	if pc.Reveal.CA || pc.Reveal.PA {
		groups = append(groups, llmGroupAbility)
	}
	var stats []string
	for key := range p.Stats() {
		stats = append(stats, key)
	}
	sort.Strings(stats)
	view := llmView{Groups: groups, Stats: stats, Reveal: pc.Reveal, GameDate: pc.GameDate, Club: pc.Club}

	var b strings.Builder
	b.WriteString("field|value")
	for _, col := range view.columns() {
		if v := col.value(p); v != "" {
			b.WriteString("\n" + col.name + "|" + chatTableFieldSafe(v))
		}
	}
	var attrs []string
	for code, v := range p.Attrs() {
		name := attributeLongNames[code]
		if name == "" {
			name = code
		}
		attrs = append(attrs, fmt.Sprintf("%s %d", name, v))
	}
	sort.Strings(attrs)
	if len(attrs) > 0 {
		b.WriteString("\nattributes|" + strings.Join(attrs, ", "))
	}
	roles := p.RoleOverallsCopy()
	sort.SliceStable(roles, func(i, j int) bool { return roles[i].Score > roles[j].Score })
	if len(roles) > 5 {
		roles = roles[:5]
	}
	if len(roles) > 0 {
		parts := make([]string, len(roles))
		for i, r := range roles {
			parts[i] = fmt.Sprintf("%s %d", r.RoleName, r.Score)
		}
		b.WriteString("\nbestRoles|" + strings.Join(parts, ", "))
	}
	return b.String()
}
