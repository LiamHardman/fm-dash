package main

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// The filters of the players page (src/composables/usePlayerFilters.js), applied to a shared
// Dataset. The keys, and what a missing value means for each, are the page's: saved and shared
// searches store them.

const (
	anyAgeFrom = 15 // the ends of the age filter stand for "any age"
	anyAgeTo   = 50
)

// playerFilterStats are the rating filters: a player without the value counts as 0.
var playerFilterStats = map[string]func(*Player) int{
	"minOverall":    func(p *Player) int { return p.Overall() },
	"minCA":         func(p *Player) int { return p.CA() },
	"minPAC":        func(p *Player) int { return p.PAC() },
	"minSHO":        func(p *Player) int { return p.SHO() },
	"minPAS":        func(p *Player) int { return p.PAS() },
	"minDRI":        func(p *Player) int { return p.DRI() },
	"minDEF":        func(p *Player) int { return p.DEF() },
	"minPHY":        func(p *Player) int { return p.PHY() },
	"minGK":         func(p *Player) int { return p.GK() },
	"minDIV":        func(p *Player) int { return p.DIV() },
	"minHAN":        func(p *Player) int { return p.HAN() },
	"minREF":        func(p *Player) int { return p.REF() },
	"minKIC":        func(p *Player) int { return p.KIC() },
	"minSPD":        func(p *Player) int { return p.SPD() },
	"minPOS":        func(p *Player) int { return p.POS() },
	"minMBR":        func(p *Player) int { return p.MBR() },
	"minTotalStats": func(p *Player) int { return p.TotalStats() },
	"minCondition":  func(p *Player) int { return p.Condition() },
	"minSharpness":  func(p *Player) int { return p.Sharpness() },
}

// playerFilterAttributes are the filter keys of FM's own attributes: "minLTh" is "L Th".
var playerFilterAttributes = func() map[string]string {
	keys := map[string]string{}
	for _, a := range []string{
		"Cor", "Cro", "Dri", "Fin", "Fir", "Fre", "Hea", "Lon", "L Th", "Mar", "Pas", "Pen", "Tck", "Tec",
		"Agg", "Ant", "Bra", "Cmp", "Cnt", "Dec", "Det", "Fla", "Ldr", "OtB", "Pos", "Tea", "Vis", "Wor",
		"Acc", "Agi", "Bal", "Jum", "Nat", "Pac", "Sta", "Str",
		"Aer", "Cmd", "Com", "Ecc", "Han", "Kic", "1v1", "Pun", "Ref", "TRO", "Thr",
	} {
		keys["min"+strings.ReplaceAll(a, " ", "")] = a
	}
	return keys
}()

// playerFilterHidden are the filter keys of hidden attributes. Lower is better for some, and
// their filter is a maximum.
var playerFilterHidden = func() map[string]string {
	keys := map[string]string{}
	for _, a := range HiddenAttributeHeaders {
		bound := "min"
		if a == "Injury Proneness" || a == "Dirtiness" || a == "Controversy" {
			bound = "max"
		}
		keys[bound+"Hidden"+strings.ReplaceAll(a, " ", "")] = a
	}
	return keys
}()

const hiddenAttributeHighest = 20

// playerPredicate is one switched-on filter. It is called from several goroutines at once.
type playerPredicate func(*Player) bool

type filterRange struct {
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
	UserSet bool    `json:"userSet"`
}

// compilePlayerFilters turns the page's filters into the checks they switch on. Filters for what
// the Dataset does not have are left out, as nobody would match.
func compilePlayerFilters(filters map[string]json.RawMessage, traits datasetTraits, view clubView) ([]playerPredicate, error) {
	var checks []playerPredicate
	add := func(check playerPredicate) { checks = append(checks, check) }
	// Fees and wages are limits like the stats, but go together with others.
	var minSalary, maxSalary float64

	for key, raw := range filters {
		var err error
		switch key {
		case "name":
			var name string
			if err = json.Unmarshal(raw, &name); err == nil && name != "" {
				needle := strings.ToLower(name)
				add(func(p *Player) bool { return strings.Contains(strings.ToLower(p.Name), needle) })
			}
		case "role":
			var role *string
			if err = json.Unmarshal(raw, &role); err == nil && role != nil && *role != "" {
				add(func(p *Player) bool { _, ok := roleOverallOf(p, *role); return ok })
			}
		case "freeAgentsOnly", "hideInjured", "loanListedOnly":
			var on bool
			if err = json.Unmarshal(raw, &on); err != nil || !on {
				break
			}
			switch {
			case key == "freeAgentsOnly":
				add(hasNoClub)
			case !traits.inf:
			case key == "hideInjured":
				add(func(p *Player) bool { return !slices.Contains(infCodes(p.Inf()), "Inj") })
			default:
				add(func(p *Player) bool { return slices.Contains(infCodes(p.Inf()), "Loa") })
			}
		case "club", "position", "nationality", "continentNationalities", "division", "mediaHandling", "personality":
			var names []string
			if names, err = stringsOf(raw); err == nil && len(names) > 0 {
				add(choiceFilter(key, names))
			}
		case "ageRange", "transferValueRangeLocal":
			var limits filterRange
			if err = json.Unmarshal(raw, &limits); err == nil {
				if check := rangeFilter(key, limits); check != nil {
					add(check)
				}
			}
		case "contractMonths":
			var limits filterRange
			if err = json.Unmarshal(raw, &limits); err == nil && traits.contracts {
				if check := contractFilter(limits); check != nil {
					add(check)
				}
			}
		case "minInterest":
			var name string
			if err = json.Unmarshal(raw, &name); err == nil && interestLevelOf(name) != interestUnknown {
				least := interestLevelOf(name)
				add(func(p *Player) bool { return view.allows(p, least) })
			}
		case "minSalary":
			err = json.Unmarshal(raw, &minSalary)
		case "maxSalary":
			err = json.Unmarshal(raw, &maxSalary)
		default:
			var limit *float64
			if err = json.Unmarshal(raw, &limit); err == nil && limit != nil {
				if check := statFilter(key, *limit, traits); check != nil {
					add(check)
				}
			}
		}
		if err != nil {
			return nil, fmt.Errorf("filter %q: %w", key, err)
		}
	}

	if minSalary > 0 || maxSalary > 0 {
		// Players without a known wage are never left out.
		add(func(p *Player) bool {
			known, _ := view.wage(p)
			wage := float64(known)
			return wage <= 0 || ((minSalary <= 0 || wage >= minSalary) && (maxSalary <= 0 || wage <= maxSalary))
		})
	}
	return checks, nil
}

// stringsOf reads a list of names, or a single one.
func stringsOf(raw json.RawMessage) ([]string, error) {
	var names []string
	if err := json.Unmarshal(raw, &names); err == nil {
		return names, nil
	}
	var name string
	if err := json.Unmarshal(raw, &name); err != nil {
		return nil, err
	}
	if name == "" {
		return nil, nil
	}
	return []string{name}, nil
}

func setOf(names []string) map[string]bool {
	set := make(map[string]bool, len(names))
	for _, name := range names {
		set[name] = true
	}
	return set
}

func choiceFilter(key string, names []string) playerPredicate {
	wanted := setOf(names)
	switch key {
	case "club":
		return func(p *Player) bool { return wanted[p.Club()] }
	case "division":
		return func(p *Player) bool { return wanted[p.Division()] }
	case "personality":
		return func(p *Player) bool { return p.Personality() == "" || wanted[p.Personality()] }
	case "mediaHandling":
		return func(p *Player) bool {
			if p.MediaHandling() == "" {
				return true
			}
			for style := range strings.SplitSeq(p.MediaHandling(), ",") {
				if wanted[strings.TrimSpace(style)] {
					return true
				}
			}
			return false
		}
	case "position":
		var texts sync.Map // many players share a position text
		return func(p *Player) bool {
			for _, name := range names {
				if slices.Contains(p.ShortPositions(), name) || slices.Contains(p.ParsedPositions(), name) {
					return true
				}
			}
			if known, ok := texts.Load(p.Position()); ok {
				return known.(bool)
			}
			derived := shortPositionsOfText(p.Position())
			matches := slices.ContainsFunc(names, func(name string) bool {
				return slices.Contains(derived, name) || strings.Contains(p.Position(), name)
			})
			texts.Store(p.Position(), matches)
			return matches
		}
	default: // nationality, and the countries of a region
		return func(p *Player) bool { return wanted[p.Nationality()] }
	}
}

func rangeFilter(key string, limits filterRange) playerPredicate {
	if key == "ageRange" {
		from, to := 0, int(limits.Max)
		if limits.Min > anyAgeFrom {
			from = int(math.Ceil(limits.Min))
		}
		if limits.Max >= anyAgeTo {
			to = math.MaxInt
		}
		if to <= 0 {
			return nil
		}
		return func(p *Player) bool { age := ageOf(p); return age >= from && age <= to }
	}
	if !limits.UserSet || (limits.Min <= 0 && limits.Max <= 0) {
		return nil
	}
	return func(p *Player) bool {
		// Free agents cost no fee, whatever value an export may have for them.
		if hasNoClub(p) {
			return limits.Min <= 0
		}
		if p.TransferValue() == "" || p.TransferValue() == "-" ||
			strings.Contains(strings.ToLower(p.TransferValue()), "not for sale") {
			return false
		}
		value := float64(p.TransferValueAmount)
		return (limits.Min <= 0 || value >= limits.Min) && (limits.Max <= 0 || value <= limits.Max)
	}
}

// contractFilter is the check of the months left on a contract, or nil without limits. Nobody is
// on both sides of a limit: "up to 12" and "from 12" share no players. Free agents, and players
// whose contract is not known, never pass.
func contractFilter(limits filterRange) playerPredicate {
	if limits.Min <= 0 && limits.Max <= 0 {
		return nil
	}
	return func(p *Player) bool {
		if hasNoClub(p) || p.ContractEnd() == "" {
			return false
		}
		days := p.ContractDays()
		return (limits.Min <= 0 || days > daysOfMonths(limits.Min)) &&
			(limits.Max <= 0 || days <= daysOfMonths(limits.Max))
	}
}

// daysOfMonths is the most days that so many months have on average: 183 for 6, 366 for 12.
func daysOfMonths(months float64) int { return int(math.Ceil(months * 365.25 / 12)) }

// statFilter is the check of a stat's bound, or nil when the key names none or it is off.
func statFilter(key string, limit float64, traits datasetTraits) playerPredicate {
	if key == "minPA" {
		if !traits.pa || limit <= 0 {
			return nil
		}
		return func(p *Player) bool { return float64(p.PA()) >= limit }
	}
	if read, ok := playerFilterStats[key]; ok {
		if limit <= 0 {
			return nil
		}
		return func(p *Player) bool { return float64(read(p)) >= limit }
	}
	if attribute, ok := playerFilterAttributes[key]; ok {
		if limit <= 0 {
			return nil
		}
		return func(p *Player) bool { v, _ := p.RawAttrInt(attribute); return float64(v) >= limit }
	}
	if attribute, ok := playerFilterHidden[key]; ok {
		isMaximum := strings.HasPrefix(key, "max")
		if !traits.hidden || (isMaximum && limit >= hiddenAttributeHighest) || (!isMaximum && limit <= 0) {
			return nil
		}
		return boundOf(isMaximum, limit, func(p *Player) (float64, bool) {
			v, ok := p.Hidden(attribute)
			return float64(v), ok
		})
	}
	bound, name, ok := strings.Cut(key, ":")
	if !ok || name == "" {
		return nil
	}
	switch bound {
	case "minStat", "maxStat":
		return boundOf(bound == "maxStat", limit, func(p *Player) (float64, bool) { return statOf(p, name) })
	case "minAttribute", "maxAttribute":
		return boundOf(bound == "maxAttribute", limit, func(p *Player) (float64, bool) {
			v, ok := attributeOf(p, name)
			return float64(v), ok
		})
	}
	return nil
}

// boundOf fails players without the value.
func boundOf(isMaximum bool, limit float64, read func(*Player) (float64, bool)) playerPredicate {
	return func(p *Player) bool {
		v, ok := read(p)
		return ok && ((isMaximum && v <= limit) || (!isMaximum && v >= limit))
	}
}

// ---- Reading a player as the pages do ----

// hasNoClub reports a free agent. Whole names only: some clubs are called "Free Agents FC".
func hasNoClub(p *Player) bool {
	return p.Club() == "" || p.Club() == "-" || p.Club() == "Free Agent" || p.Club() == "Unattached"
}

func infCodes(inf string) []string {
	return strings.FieldsFunc(inf, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' })
}

func ageOf(p *Player) int {
	age, _ := leadingInt(p.Age())
	return age
}

// leadingInt is JavaScript's parseInt: the whole number a text starts with.
func leadingInt(text string) (int, bool) {
	text = strings.TrimSpace(text)
	end := 0
	if end < len(text) && (text[end] == '-' || text[end] == '+') {
		end++
	}
	for end < len(text) && text[end] >= '0' && text[end] <= '9' {
		end++
	}
	n, err := strconv.Atoi(text[:end])
	return n, err == nil
}

// leadingFloat is JavaScript's parseFloat, without thousands commas.
func leadingFloat(text string) (float64, bool) {
	text = strings.TrimSpace(strings.ReplaceAll(text, ",", ""))
	end, dot := 0, false
	if end < len(text) && (text[end] == '-' || text[end] == '+') {
		end++
	}
	for ; end < len(text); end++ {
		if text[end] == '.' && !dot {
			dot = true
		} else if text[end] < '0' || text[end] > '9' {
			break
		}
	}
	v, err := strconv.ParseFloat(text[:end], 64)
	return v, err == nil
}

// statOf is a match stat, read from the export's text when it is not a number there.
func statOf(p *Player, key string) (float64, bool) {
	if v, ok := p.Stat(key); ok {
		return v, true
	}
	if text, ok := p.RawAttr(key); ok {
		return leadingFloat(text)
	}
	return 0, false
}

// attributeOf is an attribute by the export's text, or its number where there is no text.
func attributeOf(p *Player, key string) (int, bool) {
	if _, ok := p.RawAttr(key); ok {
		return p.RawAttrInt(key)
	}
	return p.Attr(key)
}

// roleOverallOf is the player's rating in a role, by its exact name.
func roleOverallOf(p *Player, role string) (int, bool) {
	for _, r := range p.RoleOveralls() {
		if r.RoleName == role {
			return r.Score, true
		}
	}
	return 0, false
}

func isGoalkeeper(p *Player) bool {
	return strings.Contains(p.Position(), "GK") || slices.Contains(p.ShortPositions(), "GK")
}

var allShortPositions = []string{
	"GK", "SW", "DR", "DC", "DL", "WBR", "WBL", "DM", "MR", "MC", "ML", "AMR", "AMC", "AML", "ST",
}

// shortPositionsOfText derives short positions from an export's text, such as "D/WB (R), M (C)".
func shortPositionsOfText(text string) []string {
	var found []string
	add := func(short string) {
		if slices.Contains(allShortPositions, short) && !slices.Contains(found, short) {
			found = append(found, short)
		}
	}
	for part := range strings.SplitSeq(strings.ToUpper(text), ",") {
		part = strings.TrimSpace(part)
		sides := ""
		if open := strings.LastIndexByte(part, '('); open > 0 && strings.HasSuffix(part, ")") {
			for _, side := range part[open+1 : len(part)-1] {
				if side == 'R' || side == 'L' || side == 'C' {
					sides += string(side)
				}
			}
			part = strings.TrimSpace(part[:open])
		}
		for base := range strings.SplitSeq(part, "/") {
			base = strings.TrimSpace(base)
			if slices.Contains(allShortPositions, base) {
				add(base)
				continue
			}
			of := sides
			if of == "" {
				if base != "D" && base != "M" && base != "AM" {
					continue // a wing-back needs a side
				}
				of = "C"
			}
			for _, side := range of {
				add(base + string(side))
			}
		}
	}
	return found
}

// ---- Applying ----

// matchingPlayers returns the indices of the players that pass every check, in Dataset order.
func matchingPlayers(players []Player, checks []playerPredicate) []int32 {
	keep := make([]bool, len(players))
	forEachPlayerIndexParallel(len(players), func(i int) {
		for _, check := range checks {
			if !check(&players[i]) {
				return
			}
		}
		keep[i] = true
	})
	rows := make([]int32, 0, 1024)
	for i, ok := range keep {
		if ok {
			rows = append(rows, int32(i))
		}
	}
	return rows
}

// ---- Sorting ----

var positionOrder = []string{
	"GK", "DR", "DC", "DL", "WBR", "WBL", "DM", "MC", "MR", "ML", "AMR", "AMC", "AML", "ST",
}

// positionRank orders players by the first position they play, from goalkeeper to striker.
func positionRank(text string) int {
	if text == "" {
		return len(positionOrder) + 2
	}
	best := len(positionOrder) + 1
	consider := func(short string) {
		if i := slices.Index(positionOrder, short); i >= 0 && i < best {
			best = i
		}
	}
	for part := range strings.SplitSeq(strings.ToUpper(text), ",") {
		part = strings.TrimSpace(part)
		sides := ""
		if open := strings.IndexByte(part, '('); open >= 0 {
			if !strings.HasSuffix(part, ")") {
				continue
			}
			sides = part[open+1 : len(part)-1]
			if sides == "" || strings.Trim(sides, "RLC") != "" {
				continue
			}
			part = strings.TrimSpace(part[:open])
		}
		if part == "" || strings.ContainsFunc(part, func(r rune) bool {
			return (r < 'A' || r > 'Z') && r != '/' && r != ' '
		}) {
			continue
		}
		for base := range strings.SplitSeq(part, "/") {
			base = strings.TrimSpace(base)
			if sides == "" {
				consider(base)
				continue
			}
			for _, side := range sides {
				if side == 'C' && (base == "GK" || base == "ST" || base == "DM") {
					consider(base)
				} else {
					consider(base + string(side))
				}
			}
		}
	}
	return best
}

// playerSortKey is the comparable form of a player's value. Text and numbers are never mixed
// within a column.
type playerSortKey struct {
	missing bool
	number  float64
	text    string
}

type playerSort struct {
	Field     string `json:"field"`
	Direction string `json:"direction"`
}

func textKey(s string) playerSortKey { return playerSortKey{text: strings.ToLower(s)} }

func optionalTextKey(s string) playerSortKey {
	if s == "" {
		return playerSortKey{missing: true}
	}
	return textKey(s)
}

func numberKey[T int | int64 | float64](v T) playerSortKey { return playerSortKey{number: float64(v)} }

func optionalNumberKey(v int) playerSortKey {
	return playerSortKey{missing: v == 0, number: float64(v)}
}

// sortKeyReader reads the values of a column. missingLast tells that players without one come
// last in both directions; otherwise they come last only when ascending. overall gives the rating
// shown as a player's Overall.
func sortKeyReader(field string, goalkeeperView bool, overall func(*Player) int, view clubView) (read func(*Player) playerSortKey, missingLast bool) {
	if kind, name, ok := strings.Cut(field, ":"); ok {
		number := func(v float64, ok bool) playerSortKey { return playerSortKey{missing: !ok, number: v} }
		switch kind {
		case "hidden":
			return func(p *Player) playerSortKey { v, ok := p.Hidden(name); return number(float64(v), ok) }, true
		case "attribute":
			return func(p *Player) playerSortKey { v, ok := attributeOf(p, name); return number(float64(v), ok) }, true
		case "stat":
			return func(p *Player) playerSortKey { return number(statOf(p, name)) }, true
		}
	}
	// Goalkeepers have their own six ratings in the places of the outfield ones.
	rating := func(outfield, goalkeeping func(*Player) int) func(*Player) playerSortKey {
		return func(p *Player) playerSortKey {
			if goalkeeperView || strings.Contains(p.Position(), "GK") {
				return numberKey(goalkeeping(p))
			}
			return numberKey(outfield(p))
		}
	}
	of := playerFilterStats
	switch field {
	case "name":
		return func(p *Player) playerSortKey { return textKey(p.Name) }, false
	case "club":
		return func(p *Player) playerSortKey { return textKey(p.Club()) }, false
	case "division":
		return func(p *Player) playerSortKey { return textKey(p.Division()) }, false
	case "personality":
		return func(p *Player) playerSortKey { return textKey(p.Personality()) }, false
	case "media_handling":
		return func(p *Player) playerSortKey { return textKey(p.MediaHandling()) }, false
	case "nationality":
		return func(p *Player) playerSortKey { return textKey(p.Nationality()) }, false
	case "inf":
		return func(p *Player) playerSortKey { return optionalTextKey(p.Inf()) }, false
	case "loanEnd":
		return func(p *Player) playerSortKey { return optionalTextKey(p.LoanEnd()) }, false
	case "position":
		return func(p *Player) playerSortKey { return numberKey(positionRank(p.Position())) }, false
	case "age":
		return func(p *Player) playerSortKey { return numberKey(ageOf(p)) }, false
	case "transferValueAmount":
		return func(p *Player) playerSortKey { return numberKey(p.TransferValueAmount) }, false
	case "wageAmount":
		return func(p *Player) playerSortKey { wage, _ := view.wage(p); return numberKey(wage) }, false
	case "contractEnd": // an ISO date, so it sorts as text
		return func(p *Player) playerSortKey { return optionalTextKey(p.ContractEnd()) }, true
	case "interest":
		return func(p *Player) playerSortKey { return optionalNumberKey(int(view.interest(p))) }, true
	case "Overall":
		return func(p *Player) playerSortKey { return numberKey(overall(p)) }, false
	case "ca":
		return func(p *Player) playerSortKey { return numberKey(p.CA()) }, false
	case "pa":
		return func(p *Player) playerSortKey { return optionalNumberKey(p.PA()) }, true
	case "condition":
		return func(p *Player) playerSortKey { return optionalNumberKey(p.Condition()) }, true
	case "sharpness":
		return func(p *Player) playerSortKey { return optionalNumberKey(p.Sharpness()) }, true
	case "totalStats":
		return func(p *Player) playerSortKey { return numberKey(p.TotalStats()) }, false
	case "mbr":
		return func(p *Player) playerSortKey { return numberKey(p.MBR()) }, false
	case "pac":
		return rating(of["minPAC"], of["minDIV"]), false
	case "sho":
		return rating(of["minSHO"], of["minHAN"]), false
	case "pas":
		return rating(of["minPAS"], of["minKIC"]), false
	case "dri":
		return rating(of["minDRI"], of["minREF"]), false
	case "def":
		return rating(of["minDEF"], of["minSPD"]), false
	case "phy":
		return rating(of["minPHY"], of["minPOS"]), false
	case "gk", "div", "han", "ref", "kic", "spd", "pos":
		value := of["min"+strings.ToUpper(field)]
		return func(p *Player) playerSortKey { return numberKey(value(p)) }, false
	}
	return nil, false
}

// sortPlayerRows orders rows by a column; ties keep the Dataset's order. A column that players
// do not have leaves the rows as they are.
func sortPlayerRows(players []Player, rows []int32, by playerSort, goalkeeperView bool, overall func(*Player) int, view clubView) {
	read, missingLast := sortKeyReader(by.Field, goalkeeperView, overall, view)
	if read == nil {
		return
	}
	type keyed struct {
		key playerSortKey
		row int32
	}
	keys := make([]keyed, len(rows))
	forEachPlayerIndexParallel(len(rows), func(i int) {
		keys[i] = keyed{read(&players[rows[i]]), rows[i]}
	})
	sign := -1
	if by.Direction == "asc" {
		sign = 1
	}
	slices.SortFunc(keys, func(a, b keyed) int {
		order := 0
		switch {
		case a.key.missing && b.key.missing:
		case a.key.missing || b.key.missing:
			order = -1
			if a.key.missing {
				order = 1
			}
			if !missingLast {
				order *= sign
			}
		case a.key.number != b.key.number:
			order = sign
			if a.key.number < b.key.number {
				order = -sign
			}
		default:
			order = sign * strings.Compare(a.key.text, b.key.text)
		}
		if order == 0 {
			return int(a.row) - int(b.row)
		}
		return order
	})
	for i := range keys {
		rows[i] = keys[i].row
	}
}
