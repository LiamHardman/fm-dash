package main

import (
	"encoding/json"
	"math"
	"net/http"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// The Scouting page: who on the market fits what a squad needs. The page itself works out the
// squad and its lineup, which it has the players of.

const (
	scoutMinAge       = 15 // the ends of the page's filters, which mean "any"
	scoutMaxAge       = 50
	scoutMaxRating    = 99
	scoutSoonDays     = 183 // contracts that end soon
	wonderkidAge      = 21
	wonderkidsPerAge  = 10
	scoutRowsMax      = 1000
	scoutChartColumns = 300 // as many as the chart is wide, more or less
	// Players below this are cheap whatever they are like, so they do not set the value scale.
	lowestValuedRating = 55
)

// scoutTiers are the lowest value scores of each tier of bargains, best tier first.
var scoutTiers = []int{80, 60, 40, 20, 0}

// scoutNeed is what the user looks for (defaultNeed in src/pages/scouting/need.js).
type scoutNeed struct {
	Position   string         `json:"position"` // empty for any
	Role       string         `json:"role"`
	Fee        *int64         `json:"fee"` // nil for no limit; 0 means free
	Wage       *int64         `json:"wage"`
	AgeFrom    int            `json:"ageFrom"`
	AgeTo      int            `json:"ageTo"`
	Gain       int            `json:"gain"`
	Stats      map[string]int `json:"stats"` // lowest values, such as {"pac": 70}
	RatingFrom int            `json:"ratingFrom"`
	RatingTo   int            `json:"ratingTo"`
	Tiers      []int          `json:"tiers"`
	Soon       bool           `json:"soon"`
	Interest   string         `json:"interest"` // the lowest interestLevel; empty for any
}

// scoutingRequest is the body of POST /api/scouting/{id}.
type scoutingRequest struct {
	Need scoutNeed `json:"need"`
	View string    `json:"view"`
	Sort struct {
		Key        string `json:"key"`
		Descending bool   `json:"descending"`
	} `json:"sort"`
	// Squad is left out of the market. Its players may be in a Dataset of their own.
	Squad *struct {
		DatasetID string `json:"datasetId"`
		Club      string `json:"club"`
		Division  string `json:"division"`
	} `json:"squad"`
	BaseRating  *int   `json:"baseRating"`  // of the player to improve on
	CoverRating *int   `json:"coverRating"` // of the best cover, to offer comparing with instead
	Limit       int    `json:"limit"`
	Selected    *int64 `json:"selected"` // a player to send too when they are not among the first
}

type scoutCandidate struct {
	row       int32
	rating    int
	value     int // -1 when the player's fee is not known
	projected int // wonderkids: the rating they should reach
	peer      int // and against the others of their age
}

// scoutRow goes with a player of the answer.
type scoutRow struct {
	Rating int  `json:"rating"`
	Value  *int `json:"value"`
	Peer   *int `json:"peer,omitempty"`
}

type scoutRelaxation struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

// scoutChart is the results as points, one of each that would be drawn in the same place. At is a
// player's index in the results.
type scoutChart struct {
	UIDs    []int64  `json:"uids"`
	Names   []string `json:"names"`
	Ratings []int    `json:"ratings"`
	Ages    []int    `json:"ages"`
	Fees    []*int64 `json:"fees"`
	Free    []int    `json:"free"` // the points of players without a club
	At      []int    `json:"at"`
}

// scouting is one request at work.
type scouting struct {
	scoutingRequest
	players    []Player
	market     []int32
	view       clubView // of the squad's club
	low, high  float64  // the value scale
	candidates []scoutCandidate
}

// ---- Facts about one player ----

func hasDigit(text string) bool { return strings.ContainsFunc(text, unicode.IsDigit) }

// scoutFee is 0 for a free agent, and unknown when the player's club has set none.
func scoutFee(p *Player) (int64, bool) {
	switch {
	case hasNoClub(p):
		return 0, true
	case p.TransferValueAmount > 0:
		return p.TransferValueAmount, true
	}
	return 0, hasDigit(p.TransferValue())
}

func (s *scouting) wage(p *Player) (int64, bool) {
	wage, _ := s.view.wage(p)
	return wage, wage > 0 || hasDigit(p.Wage())
}

func scoutContractDays(p *Player) (int, bool) {
	return p.ContractDays(), p.ContractDays() != 0 || p.ContractEnd() != ""
}

// scoutRawValue is the formula of the bargain hunter (processBargainHunter), before scaling.
func scoutRawValue(p *Player) (float64, bool) {
	fee, _ := scoutFee(p)
	if (fee == 0 && !hasNoClub(p)) || p.Overall() == 0 {
		return 0, false
	}
	rating := float64(p.Overall())
	lookUp := func(table [][2]float64) float64 {
		for _, entry := range table {
			if rating >= entry[0] {
				return entry[1]
			}
		}
		return 0
	}
	perPoint := float64(fee) / 1e6 / rating
	typical := lookUp(scoutTypicalFees)
	bonus := 1.0
	if perPoint < typical*0.7 {
		bonus = 1.3
	} else if perPoint < typical*0.85 {
		bonus = 1.15
	}
	return rating / (math.Log10(perPoint+1) + 1) * lookUp(scoutRatingWeights) * bonus, true
}

var (
	// Typical fee per rating point, in millions, from a rating.
	scoutTypicalFees   = [][2]float64{{85, 1.2}, {80, 0.8}, {75, 0.5}, {70, 0.3}, {65, 0.2}, {60, 0.15}, {0, 0.1}}
	scoutRatingWeights = [][2]float64{{80, 1.2}, {70, 1}, {60, 0.9}, {55, 0.8}, {0, 0.6}}
)

func roundHalfUp(v float64) int { return int(math.Floor(v + 0.5)) }

// valueScore is 0 to 100, or -1 when the fee is not known. Its scale is the whole market's, so a player keeps
// the same score whatever the filters are.
func (s *scouting) valueScore(p *Player) int {
	value, ok := scoutRawValue(p)
	switch {
	case !ok || s.low > s.high:
		return -1
	case s.low == s.high:
		return 100
	}
	return roundHalfUp(min(1, max(0, (value-s.low)/(s.high-s.low))) * 100)
}

// ---- The market ----

func squadIdentity(p *Player) string { return p.Name + "|" + p.Position() + "|" + p.Club() }

// clubSquad returns the players of a club. A name shared by clubs of several divisions needs the
// division; one that no player of the club has is ignored.
func clubSquad(players []Player, club, division string) []int32 {
	if club == "" {
		return nil
	}
	named := matchingPlayers(players, []playerPredicate{func(p *Player) bool { return p.Club() == club }})
	exact := slices.DeleteFunc(slices.Clone(named), func(i int32) bool { return players[i].Division() != division })
	if division != "" && len(exact) > 0 {
		return exact
	}
	return named
}

// newScouting sets the market: everyone but the squad, also when it comes from another file.
func newScouting(q scoutingRequest, players, squadPlayers []Player, view clubView) *scouting {
	s := &scouting{scoutingRequest: q, players: players, view: view, low: math.Inf(1), high: math.Inf(-1)}
	own := map[string]bool{}
	if q.Squad != nil {
		for _, i := range clubSquad(squadPlayers, q.Squad.Club, q.Squad.Division) {
			own[squadIdentity(&squadPlayers[i])] = true
		}
	}
	s.market = matchingPlayers(players, []playerPredicate{func(p *Player) bool {
		return len(own) == 0 || !own[squadIdentity(p)]
	}})
	for _, i := range s.market {
		if p := &players[i]; p.Overall() >= lowestValuedRating {
			if value, ok := scoutRawValue(p); ok {
				s.low, s.high = min(s.low, value), max(s.high, value)
			}
		}
	}
	for _, i := range s.market {
		p := &players[i]
		rating := p.Overall()
		if q.Need.Position != "" {
			if !slices.Contains(p.ShortPositions(), q.Need.Position) {
				continue
			}
			rating = upgradeRating(p, q.Need.Role, q.Need.Position)
		}
		s.candidates = append(s.candidates, scoutCandidate{row: i, rating: rating, value: s.valueScore(p)})
	}
	return s
}

// ---- Who fits ----

// fitting applies the filters that every view shares.
func (s *scouting) fitting(need *scoutNeed) []scoutCandidate {
	type minimum struct {
		read  func(*Player) int
		value int
	}
	var minimums []minimum
	for key, value := range need.Stats {
		if read := playerFilterStats["min"+strings.ToUpper(key)]; read != nil && value > 0 {
			minimums = append(minimums, minimum{read, value})
		}
	}
	interest := interestLevelOf(need.Interest)
	anyAge := need.AgeFrom <= scoutMinAge && need.AgeTo >= scoutMaxAge
	fit := make([]scoutCandidate, 0, 256)
	for _, c := range s.candidates {
		p := &s.players[c.row]
		if need.Fee != nil {
			if fee, ok := scoutFee(p); !ok || fee > *need.Fee {
				continue
			}
		}
		if need.Wage != nil {
			if wage, _ := s.wage(p); wage > *need.Wage {
				continue
			}
		}
		if !s.view.allows(p, interest) {
			continue
		}
		if !anyAge {
			if age := ageOf(p); age < need.AgeFrom || age > need.AgeTo {
				continue
			}
		}
		if c.rating < need.RatingFrom || (need.RatingTo < scoutMaxRating && c.rating > need.RatingTo) {
			continue
		}
		if slices.ContainsFunc(minimums, func(m minimum) bool { return m.read(p) < m.value }) {
			continue
		}
		fit = append(fit, c)
	}
	return fit
}

// pick returns the candidates that belong in a view, in no particular order.
func (s *scouting) pick(view string, fit []scoutCandidate, need *scoutNeed, base *int) []scoutCandidate {
	keep := func(wanted func(c *scoutCandidate) bool) []scoutCandidate {
		var kept []scoutCandidate
		for i := range fit {
			if wanted(&fit[i]) {
				kept = append(kept, fit[i])
			}
		}
		return kept
	}
	switch view {
	case "upgrades":
		if need.Position == "" {
			return nil
		}
		if base == nil {
			return fit
		}
		return keep(func(c *scoutCandidate) bool { return c.rating-*base >= need.Gain })
	case "bargains":
		return keep(func(c *scoutCandidate) bool {
			return c.value >= 0 && slices.Contains(need.Tiers, slices.IndexFunc(scoutTiers, func(from int) bool { return c.value >= from }))
		})
	case "wonderkids":
		return s.pickWonderkids(fit)
	case "free":
		return keep(func(c *scoutCandidate) bool {
			p := &s.players[c.row]
			if hasNoClub(p) {
				return true
			}
			days, ok := scoutContractDays(p)
			return need.Soon && ok && days <= scoutSoonDays
		})
	}
	return nil
}

// pickWonderkids returns the best of each age, by the rating they should reach.
func (s *scouting) pickWonderkids(fit []scoutCandidate) []scoutCandidate {
	byAge := map[int][]scoutCandidate{}
	var ages []int
	for _, c := range fit {
		p := &s.players[c.row]
		age := ageOf(p)
		if age <= 0 || age > wonderkidAge {
			continue
		}
		c.projected = c.rating
		if p.CA() > 0 && p.PA() > p.CA() {
			c.projected = projectedOverall(age, c.rating, p.CA(), p.PA())
		}
		if byAge[age] == nil {
			ages = append(ages, age)
		}
		byAge[age] = append(byAge[age], c)
	}
	var picked []scoutCandidate
	for _, age := range ages {
		peers := byAge[age]
		slices.SortStableFunc(peers, func(a, b scoutCandidate) int {
			if a.projected != b.projected {
				return b.projected - a.projected
			}
			return b.rating - a.rating
		})
		peers = peers[:min(len(peers), wonderkidsPerAge)]
		sum := 0
		for _, c := range peers {
			sum += c.projected
		}
		mean := float64(sum) / float64(len(peers))
		for _, c := range peers {
			c.peer = roundHalfUp(float64(c.projected) - mean)
			picked = append(picked, c)
		}
	}
	return picked
}

// sort puts unknown values last either way, and the better, cheaper player first among equals.
func (s *scouting) sort(results []scoutCandidate) {
	type keyed struct {
		scoutCandidate
		known bool
		key   float64
		name  []byte
		fee   float64
	}
	names := collate.New(language.Und)
	var buffer collate.Buffer
	keys := make([]keyed, len(results))
	for i, c := range results {
		p := &s.players[c.row]
		k := keyed{scoutCandidate: c, known: true, fee: math.Inf(1)}
		if fee, ok := scoutFee(p); ok {
			k.fee = float64(fee)
		}
		number := func(v int, known bool) { k.key, k.known = float64(v), known }
		switch s.Sort.Key {
		case "name":
			k.name = names.KeyFromString(&buffer, p.Name)
		case "age":
			age := ageOf(p)
			number(age, age != 0)
		case "mbr":
			number(p.MBR(), p.MBR() != 0)
		case "fee":
			k.key, k.known = k.fee, !math.IsInf(k.fee, 1)
		case "wage":
			wage, known := s.wage(p)
			number(int(wage), known)
		case "contract":
			number(scoutContractDays(p))
		case "value":
			number(c.value, c.value >= 0)
		case "peer":
			number(c.peer, true)
		default:
			number(c.rating, true)
		}
		keys[i] = k
	}
	compare := func(a, b float64) int {
		switch {
		case a < b:
			return -1
		case a > b:
			return 1
		}
		return 0
	}
	slices.SortStableFunc(keys, func(a, b keyed) int {
		if a.known != b.known {
			if a.known {
				return -1
			}
			return 1
		}
		if a.known {
			order := compare(a.key, b.key)
			if s.Sort.Key == "name" {
				order = slices.Compare(a.name, b.name)
			}
			if order != 0 {
				if s.Sort.Descending {
					return -order
				}
				return order
			}
		}
		if a.rating != b.rating {
			return b.rating - a.rating
		}
		return compare(a.fee, b.fee)
	})
	for i := range keys {
		results[i] = keys[i].scoutCandidate
	}
}

// relaxations are the single changes that would find someone; the page has their texts and what
// they change (RELAXATIONS in need.js).
func (s *scouting) relaxations() []scoutRelaxation {
	found := []scoutRelaxation{}
	for _, change := range []struct {
		key   string
		apply func(*scoutNeed)
	}{
		{"gain", func(n *scoutNeed) { n.Gain = -10 }},
		{"fee", func(n *scoutNeed) { n.Fee = nil }},
		{"wage", func(n *scoutNeed) { n.Wage = nil }},
		{"interest", func(n *scoutNeed) { n.Interest = "" }},
		{"age", func(n *scoutNeed) { n.AgeFrom, n.AgeTo = scoutMinAge, scoutMaxAge }},
		{"rating", func(n *scoutNeed) { n.RatingFrom, n.RatingTo = 0, scoutMaxRating }},
		{"stats", func(n *scoutNeed) { n.Stats = nil }},
		{"tiers", func(n *scoutNeed) { n.Tiers = []int{0, 1, 2, 3, 4} }},
	} {
		need := s.Need
		change.apply(&need)
		if n := len(s.pick(s.View, s.fitting(&need), &need, s.BaseRating)); n > 0 {
			found = append(found, scoutRelaxation{change.key, n})
		}
	}
	return found
}

// roles are those that players of the market are rated in, in the position.
func (s *scouting) roles() []string {
	names := map[string]bool{}
	if s.Need.Position != "" {
		prefix := s.Need.Position + " - "
		for _, c := range s.candidates {
			for _, r := range s.players[c.row].RoleOveralls() {
				if strings.HasPrefix(r.RoleName, prefix) {
					names[r.RoleName] = true
				}
			}
		}
	}
	return sortedNames(names)
}

// chart draws by age for the views about it, otherwise by fee, on a logarithmic axis.
func (s *scouting) chart(results []scoutCandidate) scoutChart {
	byAge := s.View == "wonderkids" || s.View == "free"
	at := func(c scoutCandidate) (float64, bool) {
		p := &s.players[c.row]
		if byAge {
			age := ageOf(p)
			return float64(age), age > 0
		}
		fee, ok := scoutFee(p)
		return math.Log10(float64(max(1, fee))), ok
	}
	low, high := math.Inf(1), math.Inf(-1)
	for _, c := range results {
		if v, ok := at(c); ok && v > 0 {
			low, high = min(low, v), max(high, v)
		}
	}
	chart := scoutChart{UIDs: []int64{}, Names: []string{}, Ratings: []int{}, Ages: []int{}, Fees: []*int64{}, Free: []int{}, At: []int{}}
	type place struct{ column, rating int }
	taken := map[place]bool{}
	for i, c := range results {
		v, ok := at(c)
		if !ok {
			continue
		}
		p := &s.players[c.row]
		where := place{rating: c.rating}
		if v > low && high > low {
			where.column = int((v - low) / (high - low) * scoutChartColumns)
		}
		if taken[where] {
			continue
		}
		taken[where] = true
		if hasNoClub(p) {
			chart.Free = append(chart.Free, len(chart.At))
		}
		var fee *int64
		if f, ok := scoutFee(p); ok {
			fee = &f
		}
		chart.UIDs, chart.Names = append(chart.UIDs, p.UID), append(chart.Names, p.Name)
		chart.Ratings, chart.Ages = append(chart.Ratings, c.rating), append(chart.Ages, ageOf(p))
		chart.Fees, chart.At = append(chart.Fees, fee), append(chart.At, i)
	}
	return chart
}

// scoutingHandler serves POST /api/scouting/{datasetId}.
func scoutingHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	datasetID, ok := datasetIDOfPath(w, r, "/api/scouting/", http.MethodPost)
	if !ok {
		return
	}
	var q scoutingRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxQueryBodySize)).Decode(&q); err != nil {
		WriteErrorResponse(w, r, "invalid_request", "The request could not be read", nil, http.StatusBadRequest)
		return
	}
	ds, err := GetDatasetContext(ctx, datasetID)
	if err != nil {
		writeDatasetError(w, r, err, "dataset_not_found", "Player data not found for the given ID.")
		return
	}
	squadPlayers := ds.Players
	if q.Squad != nil && q.Squad.DatasetID != "" && q.Squad.DatasetID != datasetID {
		squad, err := GetDatasetContext(ctx, q.Squad.DatasetID)
		if err != nil {
			writeDatasetError(w, r, err, "squad_not_found", "The squad's file was not found. Load it again.")
			return
		}
		squadPlayers = squad.Players
	}
	view := ds.viewFor("", "")
	if q.Squad != nil {
		view = ds.viewFor(q.Squad.Club, q.Squad.Division)
	}
	s := newScouting(q, ds.Players, squadPlayers, view)
	fit := s.fitting(&s.Need)

	counts := map[string]int{}
	var results []scoutCandidate
	for _, view := range []string{"upgrades", "bargains", "wonderkids", "free"} {
		picked := s.pick(view, fit, &s.Need, s.BaseRating)
		counts[view] = len(picked)
		if view == s.View {
			results = slices.Clone(picked)
		}
	}
	s.sort(results)

	// Those a fee limit hides only because the save has no fee for them.
	withoutFee := 0
	if s.Need.Fee != nil {
		need := s.Need
		need.Fee = nil
		for _, c := range s.pick(s.View, s.fitting(&need), &need, s.BaseRating) {
			if _, ok := scoutFee(&s.players[c.row]); !ok {
				withoutFee++
			}
		}
	}
	relaxations, coverCount := []scoutRelaxation{}, 0
	if len(results) == 0 {
		relaxations = s.relaxations()
		if s.View == "upgrades" && s.CoverRating != nil {
			coverCount = len(s.pick("upgrades", fit, &s.Need, s.CoverRating))
		}
	}

	limit := min(len(results), scoutRowsMax, max(1, q.Limit))
	shown := slices.Clone(results[:limit])
	selectedAt := -1
	if q.Selected != nil {
		if i := slices.IndexFunc(results, func(c scoutCandidate) bool { return ds.Players[c.row].UID == *q.Selected }); i >= limit {
			shown = append(shown, results[i])
			selectedAt = i
		}
	}
	rows := make([]int32, len(shown))
	facts := make([]scoutRow, len(shown))
	for i, c := range shown {
		rows[i], facts[i].Rating = c.row, c.rating
		if c.value >= 0 {
			facts[i].Value = &shown[i].value
		}
		if s.View == "wonderkids" {
			facts[i].Peer = &shown[i].peer
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writePlayers(w, r, ds, rows, view, map[string]any{
		"total":            len(results),
		"counts":           counts,
		"roles":            s.roles(),
		"rows":             facts,
		"selectedAt":       selectedAt,
		"chart":            s.chart(results),
		"hiddenWithoutFee": withoutFee,
		"relaxations":      relaxations,
		"coverCount":       coverCount,
	})
}
