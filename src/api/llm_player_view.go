package main

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The LLM player view: how the LLM features show players to the model. A tool result is a
// pipe-delimited table (about half the tokens of JSON for uniform rows) whose base columns are
// always present and whose optional column groups the caller asks for. Save-only values the
// manager has chosen not to see (true CA/PA, hidden and personality attributes) never reach a
// table unless the request's llmReveal allows them, matching the GUI's own display settings.

// llmRevealHeader carries the manager's display settings to the LLM features: a comma list
// of "ca", "pa" and "hidden" (hidden and personality attributes), as Settings > Display has them.
const llmRevealHeader = "X-FMDash-LLM-Reveal"

type llmReveal struct {
	CA, PA, Hidden bool
}

func readLLMReveal(r *http.Request) llmReveal {
	var reveal llmReveal
	for _, part := range strings.Split(r.Header.Get(llmRevealHeader), ",") {
		switch strings.ToLower(strings.TrimSpace(part)) {
		case "ca":
			reveal.CA = true
		case "pa":
			reveal.PA = true
		case "hidden":
			reveal.Hidden = true
		}
	}
	return reveal
}

// llmPromptContext is what the LLM features know about the Dataset beyond its players.
type llmPromptContext struct {
	SaveContext *SaveContext
	GameDate    string // ISO in-game date, or ""
	Partial     bool   // only the managed squad of a save import has loaded so far
	Reveal      llmReveal
	Coverage    saveFieldCoverage
	Club        clubView    // the managed club's
	Budgets     ManagedTeam // what the managed club can spend, where known
}

func loadLLMPromptContext(datasetID string, players []Player, reveal llmReveal) llmPromptContext {
	saveCtx := getSaveContext(datasetID)
	team, _ := getManagedTeam(datasetID)
	var view clubView
	if ds, err := GetDatasetContext(context.Background(), datasetID); err == nil {
		view = ds.viewFor(team.Club, team.Division)
	}
	return llmPromptContext{
		Club:        view,
		Budgets:     team,
		SaveContext: saveCtx,
		GameDate:    datasetGameDate(saveCtx, players),
		Partial:     isPartialDataset(datasetID),
		Reveal:      reveal,
		Coverage:    measureSaveFieldCoverage(players),
	}
}

// saveFieldCoverage says which save-only fields a Dataset has at all, so a tool can tell the
// model "this data has no contracts" instead of returning an empty, misleading result.
type saveFieldCoverage struct {
	Contract, Fitness, Inf, TeamSlot, SaveCA, PA, Hidden, ClubJoin bool
}

func measureSaveFieldCoverage(players []Player) saveFieldCoverage {
	var c saveFieldCoverage
	for i := range players {
		p := &players[i]
		c.Contract = c.Contract || p.ContractEnd() != ""
		c.Fitness = c.Fitness || p.Condition() > 0 || p.Sharpness() > 0
		c.Inf = c.Inf || p.Inf() != ""
		c.TeamSlot = c.TeamSlot || p.TeamSlot() > 0
		c.SaveCA = c.SaveCA || p.SaveCA() > 0
		c.PA = c.PA || p.PA() > 0
		c.Hidden = c.Hidden || p.HasHidden()
		c.ClubJoin = c.ClubJoin || p.ClubJoinDate() != ""
	}
	return c
}

// IsSave reports whether the Dataset looks like a save import (any save-only squad field).
func (c saveFieldCoverage) IsSave() bool { return c.Contract || c.TeamSlot || c.Fitness || c.ClubJoin }

// --- Column groups ---

const (
	llmGroupContract    = "contract"
	llmGroupFitness     = "fitness"
	llmGroupPersonality = "personality"
	llmGroupHidden      = "hidden"
	llmGroupAbility     = "ability"
	llmGroupIdentity    = "identity"
	llmGroupStats       = "stats"
)

var llmColumnGroups = []string{llmGroupContract, llmGroupFitness, llmGroupPersonality, llmGroupHidden, llmGroupAbility, llmGroupIdentity, llmGroupStats}

// llmColumnGroupDescription documents the groups for tool schemas.
const llmColumnGroupDescription = "Optional extra column groups: " +
	"\"contract\" (contractEnd, contractDays left, inf flags), " +
	"\"fitness\" (condition %, sharpness %, injured), " +
	"\"personality\" (personality, media handling; plus the 8 personality attributes when the manager shows hidden attributes), " +
	"\"hidden\" (consistency, dirtiness, important matches, injury proneness, versatility — only when the manager shows hidden attributes), " +
	"\"ability\" (ca/pa — only the ones the manager has chosen to show), " +
	"\"identity\" (secondNats, basedIn, division, teamSlot, clubJoinDate, clubTrained), " +
	"\"stats\" (current-season apps, mins, average rating, goals/assists/xG per 90; or name stats explicitly). " +
	"Ask only for the groups the question needs — each adds columns to every row."

// The hidden attributes proper and the personality attributes, as HiddenAttributeHeaders names them.
var (
	llmHiddenKeys      = []string{"Consistency", "Dirtiness", "Important Matches", "Injury Proneness", "Versatility"}
	llmPersonalityKeys = []string{"Adaptability", "Ambition", "Controversy", "Loyalty", "Pressure", "Professionalism", "Sportsmanship", "Temperament"}
	llmDefaultStats    = []string{"Apps", "Mins", "Av Rat", "Gls/90", "Asts/90", "xG/90"}
)

const llmMaxStatColumns = 8

// llmView selects the columns of one tool result.
type llmView struct {
	Groups     []string
	Attributes []string // FM long attribute names, e.g. "Finishing"
	Stats      []string // performance stat keys; with the stats group and none named, llmDefaultStats
	Reveal     llmReveal
	GameDate   string
	Club       clubView // whose estimates the wage and interest columns have
}

func (v llmView) has(group string) bool { return slices.Contains(v.Groups, group) }

type llmColumn struct {
	name  string
	value func(p *Player) string
}

func itoaOrBlank(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func hiddenColumn(name, key string) llmColumn {
	return llmColumn{name, func(p *Player) string {
		if v, ok := p.Hidden(key); ok {
			return strconv.Itoa(v)
		}
		return ""
	}}
}

// llmColumnKey turns an FM name into a compact camelCase column name: "Injury Proneness" -> "injuryProneness".
func llmColumnKey(name string) string {
	words := strings.Fields(name)
	for i, w := range words {
		w = strings.ToLower(w)
		if i > 0 && w != "" {
			w = strings.ToUpper(w[:1]) + w[1:]
		}
		words[i] = w
	}
	return strings.Join(words, "")
}

func isInjured(p *Player) bool {
	for _, flag := range strings.Split(p.Inf(), ",") {
		if strings.EqualFold(strings.TrimSpace(flag), "Inj") {
			return true
		}
	}
	return false
}

// llmWage marks an estimate, as the pages do.
func llmWage(wage int64, isEstimate bool) string {
	if isEstimate {
		return estimateMark + strconv.FormatInt(wage, 10)
	}
	return strconv.FormatInt(wage, 10)
}

// columns lists the view's columns in output order. Base columns come first.
func (v llmView) columns() []llmColumn {
	cols := []llmColumn{
		{"uid", func(p *Player) string { return strconv.FormatInt(p.UID, 10) }},
		{"name", func(p *Player) string { return p.Name }},
		{"club", func(p *Player) string { return p.Club() }},
		{"age", func(p *Player) string { return p.Age() }},
		{"pos", func(p *Player) string { return strings.Join(p.ShortPositions(), ",") }},
		{"ovr", func(p *Player) string { return strconv.Itoa(p.Overall()) }},
		{"role", func(p *Player) string { return p.BestRoleOverall() }},
		{"value", func(p *Player) string { return strconv.FormatInt(p.TransferValueAmount, 10) }},
		{"wage", func(p *Player) string { return llmWage(v.Club.wage(p)) }},
		{"nat", func(p *Player) string { return p.Nationality() }},
		// Not one of the base columns: left out when nobody's is known.
		{"interest", func(p *Player) string { return v.Club.interest(p).String() }},
	}
	if v.has(llmGroupContract) {
		cols = append(cols,
			llmColumn{"contractEnd", func(p *Player) string { return p.ContractEnd() }},
			llmColumn{"contractDays", func(p *Player) string { return itoaOrBlank(p.ContractDays()) }},
			llmColumn{"inf", func(p *Player) string { return p.Inf() }},
		)
	}
	if v.has(llmGroupFitness) {
		cols = append(cols,
			llmColumn{"condition", func(p *Player) string { return itoaOrBlank(p.Condition()) }},
			llmColumn{"sharpness", func(p *Player) string { return itoaOrBlank(p.Sharpness()) }},
			llmColumn{"injured", func(p *Player) string {
				if isInjured(p) {
					return "yes"
				}
				return ""
			}},
		)
	}
	if v.has(llmGroupPersonality) {
		cols = append(cols,
			llmColumn{"personality", func(p *Player) string { return p.Personality() }},
			llmColumn{"mediaHandling", func(p *Player) string { return p.MediaHandling() }},
		)
		if v.Reveal.Hidden {
			for _, key := range llmPersonalityKeys {
				cols = append(cols, hiddenColumn(llmColumnKey(key), key))
			}
		}
	}
	if v.has(llmGroupHidden) && v.Reveal.Hidden {
		for _, key := range llmHiddenKeys {
			cols = append(cols, hiddenColumn(llmColumnKey(key), key))
		}
	}
	if v.has(llmGroupAbility) {
		if v.Reveal.CA {
			cols = append(cols, llmColumn{"ca", func(p *Player) string { return itoaOrBlank(currentAbility(p)) }})
		}
		if v.Reveal.PA {
			cols = append(cols, llmColumn{"pa", func(p *Player) string { return itoaOrBlank(p.PA()) }})
		}
	}
	if v.has(llmGroupIdentity) {
		gameDate := v.GameDate
		cols = append(cols,
			llmColumn{"secondNats", func(p *Player) string { return strings.Join(p.SecondNationalities(), ",") }},
			llmColumn{"basedIn", func(p *Player) string { return p.BasedIn() }},
			llmColumn{"division", func(p *Player) string { return p.Division() }},
			llmColumn{"teamSlot", func(p *Player) string { return itoaOrBlank(p.TeamSlot()) }},
			llmColumn{"clubJoinDate", func(p *Player) string { return p.ClubJoinDate() }},
			llmColumn{"clubTrained", func(p *Player) string { return clubTrainedStatus(p, gameDate) }},
		)
	}
	for _, name := range v.Attributes {
		if code, ok := whoToSignAttributeShortCodes[name]; ok {
			cols = append(cols, llmColumn{name, func(p *Player) string { return strconv.Itoa(p.AttrValue(code)) }})
		}
	}
	stats := v.Stats
	if len(stats) == 0 && v.has(llmGroupStats) {
		stats = llmDefaultStats
	}
	for _, key := range stats {
		cols = append(cols, llmColumn{key, func(p *Player) string {
			if x, ok := p.Stat(key); ok {
				return strconv.FormatFloat(x, 'f', -1, 64)
			}
			return ""
		}})
	}
	return cols
}

const llmBaseColumnCount = 10

// renderLLMPlayerTable renders players as a header row plus one row per player. An optional
// column that is blank for every row is left out, so a group the data lacks costs nothing.
func renderLLMPlayerTable(players []*Player, v llmView) string {
	if len(players) == 0 {
		return "(none)"
	}
	cols := v.columns()
	cells := make([][]string, len(players))
	keep := make([]bool, len(cols))
	for i := range keep[:llmBaseColumnCount] {
		keep[i] = true
	}
	for r, p := range players {
		row := make([]string, len(cols))
		for c, col := range cols {
			row[c] = chatTableFieldSafe(col.value(p))
			keep[c] = keep[c] || row[c] != ""
		}
		cells[r] = row
	}
	var b strings.Builder
	header := make([]string, 0, len(cols))
	for c, col := range cols {
		if keep[c] {
			header = append(header, col.name)
		}
	}
	b.WriteString(strings.Join(header, "|"))
	for _, row := range cells {
		kept := row[:0:0]
		for c, cell := range row {
			if keep[c] {
				kept = append(kept, cell)
			}
		}
		b.WriteByte('\n')
		b.WriteString(strings.Join(kept, "|"))
	}
	return b.String()
}

// validateLLMView checks the model's requested groups and stats, returning a message for the
// model when it asked for something unknown or something the manager keeps hidden.
func validateLLMView(groups, stats []string, reveal llmReveal) string {
	for _, g := range groups {
		if !slices.Contains(llmColumnGroups, g) {
			return fmt.Sprintf("Unknown column group %q — use some of: %s.", g, strings.Join(llmColumnGroups, ", "))
		}
		if g == llmGroupHidden && !reveal.Hidden {
			return "The manager has chosen not to show hidden attributes, so the \"hidden\" group is unavailable — answer without them and don't speculate about them."
		}
		if g == llmGroupAbility && !reveal.CA && !reveal.PA {
			return "The manager has chosen not to show CA or PA, so the \"ability\" group is unavailable — use Overall and attributes instead."
		}
	}
	if len(stats) > llmMaxStatColumns {
		return fmt.Sprintf("Ask for at most %d stats at a time.", llmMaxStatColumns)
	}
	for _, s := range stats {
		if !slices.Contains(PerformanceStatKeys, s) {
			return fmt.Sprintf("Unknown stat %q — available stats: %s.", s, strings.Join(PerformanceStatKeys, ", "))
		}
	}
	return ""
}

// --- Club-trained status ---

// parseFMDob reads the DoB column FM exports ("d/m/yyyy").
func parseFMDob(s string) (time.Time, bool) {
	t, err := time.Parse("2/1/2006", strings.TrimSpace(s))
	return t, err == nil
}

// clubTrainedStatus estimates whether a player is "club-trained" at their current club in FM's
// homegrown sense: three years (36 months) there between their 15th and 21st birthdays.
//
//	"yes"      already has those three years at the current club
//	"on track" under 21 and gets there by staying until 21
//	"no"       cannot get three years at the current club before 21
//	""         unknown (no join date, DoB or in-game date)
//
// Only the current club is known: a "no" player can still be homegrown through an earlier
// club in the same nation ("association-trained").
func clubTrainedStatus(p *Player, gameDate string) string {
	if p.ClubJoinDate() == "" || gameDate == "" {
		return ""
	}
	dob, ok := parseFMDob(p.RawAttrValue("DoB"))
	if !ok {
		return ""
	}
	joined, err1 := time.Parse(time.DateOnly, p.ClubJoinDate())
	now, err2 := time.Parse(time.DateOnly, gameDate)
	if err1 != nil || err2 != nil {
		return ""
	}
	windowStart, windowEnd := dob.AddDate(15, 0, 0), dob.AddDate(21, 0, 0)
	start := laterOf(joined, windowStart)
	needed := func(end time.Time) bool { return !start.AddDate(3, 0, 0).After(end) }
	if needed(earlierOf(now, windowEnd)) {
		return "yes"
	}
	if now.Before(windowEnd) && needed(windowEnd) {
		return "on track"
	}
	return "no"
}

func laterOf(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func earlierOf(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// --- Save-field filters ---

// saveFieldFilter is the save-only part of a player search, shared by the chatbot's tools and
// the CLI's players list. A zero field means no constraint.
type saveFieldFilter struct {
	MinContractDays int            `json:"minContractDays"`
	MaxContractDays int            `json:"maxContractDays"`
	ExcludeInjured  bool           `json:"excludeInjured"`
	InjuredOnly     bool           `json:"injuredOnly"`
	Inf             []string       `json:"inf"` // every listed flag must be present, e.g. ["Loa"]
	TeamSlot        int            `json:"teamSlot"`
	MinCondition    int            `json:"minCondition"`
	MinCA           int            `json:"minCA"`
	MaxCA           int            `json:"maxCA"`
	MinPA           int            `json:"minPA"`
	MaxPA           int            `json:"maxPA"`
	MinHidden       map[string]int `json:"minHidden"` // keyed by FM name, e.g. {"Professionalism": 15}
	MaxHidden       map[string]int `json:"maxHidden"`
	ClubTrained     string         `json:"clubTrained"`    // "yes", "on track" or "no"
	EligibleNation  string         `json:"eligibleNation"` // primary or second nationality
}

func (f saveFieldFilter) usesContract() bool {
	return f.MinContractDays > 0 || f.MaxContractDays > 0
}

// validate checks the filter against the manager's reveal settings and the Dataset's fields.
// The message is for the model (or the CLI user); "" means the filter can run.
func (f saveFieldFilter) validate(reveal llmReveal, coverage saveFieldCoverage) string {
	for _, m := range []map[string]int{f.MinHidden, f.MaxHidden} {
		for key := range m {
			if !slices.Contains(HiddenAttributeHeaders, key) {
				return fmt.Sprintf("Unknown hidden attribute %q — use one of: %s.", key, strings.Join(HiddenAttributeHeaders, ", "))
			}
		}
	}
	if len(f.MinHidden)+len(f.MaxHidden) > 0 && !reveal.Hidden {
		return "The manager has chosen not to show hidden attributes, so you can't filter on them — use the visible personality label instead."
	}
	if (f.MinCA > 0 || f.MaxCA > 0) && !reveal.CA {
		return "The manager has chosen not to show CA, so you can't filter on it — use minOverall instead."
	}
	if (f.MinPA > 0 || f.MaxPA > 0) && !reveal.PA {
		return "The manager has chosen not to show PA, so you can't filter on it — judge potential from age and attributes instead."
	}
	if f.ClubTrained != "" && f.ClubTrained != "yes" && f.ClubTrained != "on track" && f.ClubTrained != "no" {
		return "clubTrained must be \"yes\", \"on track\" or \"no\"."
	}
	switch {
	case f.usesContract() && !coverage.Contract:
		return "This data has no contract information (it isn't a save import), so contract filters can't be applied."
	case (f.ExcludeInjured || f.InjuredOnly || len(f.Inf) > 0) && !coverage.Inf && !coverage.IsSave():
		return "This data has no injury or listing flags (it isn't a save import), so those filters can't be applied."
	case f.TeamSlot > 0 && !coverage.TeamSlot:
		return "This data doesn't say which of a club's teams a player is in, so teamSlot can't be applied."
	case f.MinCondition > 0 && !coverage.Fitness:
		return "This data has no condition values, so minCondition can't be applied."
	case f.ClubTrained != "" && !coverage.ClubJoin:
		return "This data has no club join dates, so clubTrained can't be worked out."
	case (f.MinPA > 0 || f.MaxPA > 0) && !coverage.PA:
		return "This data has no PA values, so PA filters can't be applied."
	case len(f.MinHidden)+len(f.MaxHidden) > 0 && !coverage.Hidden:
		return "This data has no hidden attributes, so hidden-attribute filters can't be applied."
	}
	return ""
}

func (f saveFieldFilter) matches(p *Player, gameDate string) bool {
	if f.MinContractDays > 0 && p.ContractDays() < f.MinContractDays {
		return false
	}
	if f.MaxContractDays > 0 && (p.ContractEnd() == "" || p.ContractDays() > f.MaxContractDays) {
		return false
	}
	injured := isInjured(p)
	if (f.ExcludeInjured && injured) || (f.InjuredOnly && !injured) {
		return false
	}
	for _, flag := range f.Inf {
		found := false
		for _, have := range strings.Split(p.Inf(), ",") {
			found = found || strings.EqualFold(strings.TrimSpace(have), strings.TrimSpace(flag))
		}
		if !found {
			return false
		}
	}
	if f.TeamSlot > 0 && p.TeamSlot() != f.TeamSlot {
		return false
	}
	if f.MinCondition > 0 && p.Condition() < f.MinCondition {
		return false
	}
	ca := 0
	if f.MinCA > 0 || f.MaxCA > 0 {
		ca = currentAbility(p)
	}
	if (f.MinCA > 0 && ca < f.MinCA) || (f.MaxCA > 0 && ca > f.MaxCA) {
		return false
	}
	if (f.MinPA > 0 && p.PA() < f.MinPA) || (f.MaxPA > 0 && (p.PA() == 0 || p.PA() > f.MaxPA)) {
		return false
	}
	for key, minimum := range f.MinHidden {
		if v, ok := p.Hidden(key); !ok || v < minimum {
			return false
		}
	}
	for key, maximum := range f.MaxHidden {
		if v, ok := p.Hidden(key); !ok || v > maximum {
			return false
		}
	}
	if f.ClubTrained != "" && clubTrainedStatus(p, gameDate) != f.ClubTrained {
		return false
	}
	if f.EligibleNation != "" && !holdsNationality(p, f.EligibleNation) {
		return false
	}
	return true
}

func holdsNationality(p *Player, nation string) bool {
	if strings.EqualFold(p.Nationality(), nation) {
		return true
	}
	for _, n := range p.SecondNationalities() {
		if strings.EqualFold(n, nation) {
			return true
		}
	}
	return false
}

// --- Prompt rules ---

var minInterestProp = map[string]any{
	"type": "string", "enum": []string{"unlikely", "doubtful", "possible", "likely"},
	"description": "Lowest interest in joining the manager's club, e.g. \"possible\" for possible and likely. Players whose interest isn't known are kept. Omit for any.",
}

// renderClubViewRules is the instruction lines on the estimates of a clubView in tool results.
func renderClubViewRules(knowsInterest bool) string {
	rules := "- A blank or \"-\" club means the player has no club: they cost no transfer fee, whatever value is shown. A wage starting with \"~\" is this app's estimate of what such a player would ask for at the manager's club, worked out from what the clubs in the data pay: call it an estimate or expected demand, never their wage. Other wages are what players earn now, and one with a higher-paying club may want more.\n"
	if knowsInterest {
		rules += "- interest (likely, possible, doubtful, unlikely) is this app's guess at whether the player would join the manager's club. For players under contract it mostly compares the club they have the contract with to the manager's club: few step down to a much smaller club unless their own can spare them. It also compares the reputation and ability of the player with the club's, and counts whether they are from its nation or play there, how strong its league is, and how long they have been without a club. It knows nothing of the game's own answer, promised playing time or competing offers. Prefer players who are likely or possible, say so when you suggest someone doubtful or unlikely, and always present it as a guess.\n"
	}
	return rules
}

// renderLLMDataRules is the instruction lines (each starting "- ") on CA/PA, hidden attributes
// and save-only fields, shared by the LLM features so they never disagree about what the
// manager has chosen to see.
func renderLLMDataRules(pc llmPromptContext) string {
	var b strings.Builder
	r := pc.Reveal
	switch {
	case !r.CA && !r.PA:
		b.WriteString("- Never mention \"CA\", \"Current Ability\", \"PA\", or \"Potential Ability\" — the manager has chosen not to see those hidden ratings, even if a tool result or your own reasoning touches on them. Talk about players only in terms of Overall and their actual attributes.\n")
	default:
		var shown, hidden []string
		if r.CA {
			if pc.Coverage.SaveCA {
				shown = append(shown, "CA (Current Ability, 1-200, the true value from the save)")
			} else {
				shown = append(shown, "CA (Current Ability, 1-200, this app's estimate from the attributes)")
			}
		} else {
			hidden = append(hidden, "\"CA\"/\"Current Ability\"")
		}
		if r.PA {
			shown = append(shown, "PA (Potential Ability, 1-200, the true value from the save; PA minus CA is the room left to develop)")
		} else {
			hidden = append(hidden, "\"PA\"/\"Potential Ability\"")
		}
		b.WriteString("- The manager has chosen to see " + strings.Join(shown, " and ") + ". Ask for the \"ability\" column group when ability or potential matters, and use the numbers plainly; Overall stays the app's headline rating.\n")
		if len(hidden) > 0 {
			b.WriteString("- Never mention " + strings.Join(hidden, " or ") + " — the manager has chosen not to see it.\n")
		}
	}
	if r.Hidden {
		b.WriteString("- The manager has chosen to see hidden attributes: consistency, dirtiness, important matches, injury proneness and versatility, and the personality attributes adaptability, ambition, controversy, loyalty, pressure, professionalism, sportsmanship and temperament (all 1-20, higher means more of the trait; for dirtiness, injury proneness and controversy higher is worse). Use them where they bear on the question, e.g. injury proneness for a big-money signing, professionalism and ambition for a youngster's development.\n")
	} else {
		b.WriteString("- Hidden attributes (consistency, important matches, injury proneness, etc.) and personality attributes (professionalism, ambition, etc.) are hidden from the manager: never state, estimate or hint at them. The personality label (e.g. \"Model Citizen\") and media handling are visible in-game and fine to use.\n")
	}
	b.WriteString(renderClubViewRules(pc.Club.reputation > 0))
	if pc.Coverage.IsSave() {
		b.WriteString("- Save fields: contractDays is whole days left on the contract as of the in-game date; condition and sharpness are percentages; teamSlot 1 is the first team and higher numbers are the club's other teams (reserves, youth sides). inf flags: Inj = injured on the in-game date, Loa = listed for loan by their club. Wnt is decoded from the save but its in-game meaning is unconfirmed — never draw conclusions from it.\n")
	}
	if pc.Coverage.ClubJoin {
		b.WriteString("- clubTrained estimates FM's homegrown rule at the player's current club (36 months there between ages 15 and 21): \"yes\" already qualifies, \"on track\" qualifies by staying until 21, \"no\" cannot qualify at this club — but may still be homegrown through an earlier club in the same nation, which this data can't see, so say \"not club-trained here\" rather than \"not homegrown\". secondNats lists other nations the player holds citizenship of.\n")
	}
	return b.String()
}
