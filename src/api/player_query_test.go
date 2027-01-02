package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// publishForTest makes players available to the handlers until the test ends, with the ratings
// that they have here.
func publishForTest(t *testing.T, players []Player) string {
	t.Helper()
	withTempConfigStorage(t)
	if memCache == nil {
		InitInMemoryCache()
	}
	id := "test-" + strings.ToLower(strings.NewReplacer("/", "-", "_", "-", "#", "-").Replace(t.Name()))
	if err := EnsureConfigInitialized(10 * time.Second); err != nil {
		t.Logf("config: %v (continuing with defaults)", err)
	}
	cacheDataset(id, players, "£", RoleSetFM24, currentRatingsVersion())
	invalidateDatasetCache(id)
	t.Cleanup(func() { DeletePlayerData(id) })
	return id
}

// askJSON calls a handler and decodes its answer into the result.
func askJSON[T any](t *testing.T, handler http.HandlerFunc, method, target, body string) T {
	t.Helper()
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequest(method, target, strings.NewReader(body)))
	if w.Code != http.StatusOK {
		t.Fatalf("%s: HTTP %d %s", target, w.Code, w.Body)
	}
	var got T
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("%s: %v in %s", target, err, w.Body)
	}
	return got
}

type listedPlayer struct {
	UID     int64  `json:"uid"`
	Name    string `json:"name"`
	Overall int    `json:"overall"`
}

func listedUIDs(players []listedPlayer) []int64 {
	uids := []int64{}
	for _, p := range players {
		uids = append(uids, p.UID)
	}
	return uids
}

type queryAnswer struct {
	Total          int            `json:"total"`
	Browsable      int            `json:"browsable"`
	GoalkeeperView bool           `json:"goalkeeperView"`
	MaxTotalStats  int            `json:"maxTotalStats"`
	CurrencySymbol string         `json:"currencySymbol"`
	Players        []listedPlayer `json:"players"`
}

func queryStriker(change func(*Player)) Player {
	p := newPlayer(PlayerFields{
		UID: 1, Name: "Ann Other", Club: "Reds", Division: "First", Position: "AM (RL), ST (C)",
		ShortPositions: []string{"AMR", "AML", "ST"}, Nationality: "Wales", MediaHandling: "Evasive, Reserved",
		Personality: "Driven", Age: "24", TransferValue: "£4.8M - £14.5M", TransferValueAmount: 14_500_000,
		WageAmount: 20_000, Overall: 80,
	})
	p.SetRawAttr("Fin", "15")
	p.SetRawAttr("L Th", "4")
	p.SetStat("Gls/90", 0.5)
	p.SetRoleOveralls([]RoleOverallScore{{RoleName: "ST - Poacher", Score: 88}})
	if change != nil {
		change(&p)
	}
	return p
}

func TestPlayerFilters(t *testing.T) {
	everything := datasetTraits{saveCA: true, pa: true, inf: true, hidden: true, contracts: true}
	able := func(p *Player) {
		p.SetCA(120)
		p.SetPA(150)
		p.SetInf("Wnt, Inj")
		p.SetHidden("Consistency", 5)
		p.SetHidden("Injury Proneness", 12)
	}
	club := func(name string) func(*Player) { return func(p *Player) { p.SetClub(name) } }
	contract := func(days int) func(*Player) {
		return func(p *Player) { p.SetContractEnd("2050-06-30"); p.SetContractDays(days) }
	}
	value := func(text string) func(*Player) { return func(p *Player) { p.SetTransferValue(text) } }
	for _, c := range []struct {
		filters string
		change  func(*Player)
		traits  datasetTraits
		want    bool
	}{
		{`{}`, nil, everything, true},
		{`{"name":"ann"}`, nil, everything, true},
		{`{"name":"bob"}`, nil, everything, false},
		{`{"club":"Blues"}`, nil, everything, false},
		{`{"club":["Blues","Reds"]}`, nil, everything, true},
		{`{"division":["First"]}`, nil, everything, true},
		{`{"division":["Second"]}`, nil, everything, false},
		{`{"position":["ST","GK"]}`, nil, everything, true},
		{`{"position":["GK"]}`, nil, everything, false},
		{`{"position":["WBR"]}`, func(p *Player) {
			p.SetPosition("D/WB (R)")
			p.SetShortPositions(nil)
		}, everything, true},
		{`{"role":"ST - Poacher"}`, nil, everything, true},
		{`{"role":"ST - Target"}`, nil, everything, false},
		{`{"role":null}`, nil, everything, true},
		{`{"nationality":["England"]}`, nil, everything, false},
		{`{"continentNationalities":["France","Wales"]}`, nil, everything, true},
		{`{"continentNationalities":["Wales"],"nationality":["England"]}`, nil, everything, false},
		{`{"mediaHandling":["Reserved"]}`, nil, everything, true},
		{`{"mediaHandling":["Outspoken"]}`, nil, everything, false},
		{`{"mediaHandling":["Outspoken"]}`, func(p *Player) { p.SetMediaHandling("") }, everything, true},
		{`{"personality":["Slack"]}`, nil, everything, false},
		{`{"ageRange":{"min":25,"max":30}}`, nil, everything, false},
		{`{"ageRange":{"min":15,"max":24}}`, nil, everything, true},
		{`{"ageRange":{"min":25,"max":0}}`, nil, everything, true},
		{`{"ageRange":{"min":15,"max":50}}`, func(p *Player) { p.SetAge("52") }, everything, true},
		{`{"transferValueRangeLocal":{"min":0,"max":1000000}}`, nil, everything, true},
		{`{"transferValueRangeLocal":{"min":0,"max":1000000,"userSet":true}}`, nil, everything, false},
		{`{"transferValueRangeLocal":{"min":1000000,"max":20000000,"userSet":true}}`, nil, everything, true},
		{`{"transferValueRangeLocal":{"min":0,"max":20000000,"userSet":true}}`, value("Not for Sale"), everything, false},
		{`{"transferValueRangeLocal":{"min":0,"max":1000,"userSet":true}}`, func(p *Player) { p.SetClub("") }, everything, true},
		{`{"transferValueRangeLocal":{"min":10,"max":1000,"userSet":true}}`, func(p *Player) { p.SetClub("") }, everything, false},
		{`{"transferValueRangeLocal":{"min":15000000,"max":0,"userSet":true}}`, value("€14.5M"), everything, false},
		{`{"maxSalary":10000}`, nil, everything, false},
		{`{"minSalary":20000,"maxSalary":20000}`, nil, everything, true},
		{`{"minSalary":30000}`, func(p *Player) { p.WageAmount = 0 }, everything, true},
		{`{"contractMonths":{"min":0,"max":6}}`, contract(183), everything, true},
		{`{"contractMonths":{"min":0,"max":6}}`, contract(184), everything, false},
		{`{"contractMonths":{"min":0,"max":6}}`, contract(0), everything, true},
		{`{"contractMonths":{"min":0,"max":12}}`, contract(366), everything, true},
		{`{"contractMonths":{"min":12,"max":24}}`, contract(366), everything, false},
		{`{"contractMonths":{"min":12,"max":24}}`, contract(367), everything, true},
		{`{"contractMonths":{"min":48,"max":0}}`, contract(1500), everything, true},
		{`{"contractMonths":{"min":0,"max":0}}`, nil, everything, true},
		{`{"contractMonths":{"min":0,"max":6}}`, nil, everything, false},
		{`{"contractMonths":{"min":0,"max":6}}`, nil, datasetTraits{}, true},
		{`{"contractMonths":{"min":0,"max":6}}`, func(p *Player) { contract(30)(p); p.SetClub("") }, everything, false},
		{`{"minOverall":81}`, nil, everything, false},
		{`{"minFin":15,"minLTh":4}`, nil, everything, true},
		{`{"minLTh":5}`, nil, everything, false},
		{`{"minAttribute:Fin":16}`, nil, everything, false},
		{`{"maxAttribute:Fin":15}`, nil, everything, true},
		{`{"minStat:Gls/90":0.5}`, nil, everything, true},
		{`{"maxStat:Gls/90":0.4}`, nil, everything, false},
		{`{"minStat:Sv %":1}`, nil, everything, false},
		{`{"nobodyKnows":3}`, nil, everything, true},
		{`{"freeAgentsOnly":true}`, nil, everything, false},
		{`{"freeAgentsOnly":true}`, club(""), everything, true},
		{`{"freeAgentsOnly":true}`, club("Free Agent"), everything, true},
		{`{"freeAgentsOnly":true}`, club("Freedom FC"), everything, false},
		{`{"hideInjured":true}`, able, everything, false},
		{`{"hideInjured":true}`, able, datasetTraits{}, true},
		{`{"loanListedOnly":true}`, able, everything, false},
		{`{"minHiddenConsistency":10}`, able, everything, false},
		{`{"minHiddenConsistency":10}`, able, datasetTraits{}, true},
		{`{"maxHiddenInjuryProneness":11}`, able, everything, false},
		{`{"maxHiddenInjuryProneness":20}`, able, everything, true},
		{`{"minCA":120,"minPA":150}`, able, everything, true},
		{`{"minCA":121}`, able, everything, false},
		{`{"minPA":151}`, able, everything, false},
		{`{"minPA":151}`, able, datasetTraits{}, true},
	} {
		var filters map[string]json.RawMessage
		if err := json.Unmarshal([]byte(c.filters), &filters); err != nil {
			t.Fatal(err)
		}
		checks, err := compilePlayerFilters(filters, c.traits, clubView{})
		if err != nil {
			t.Errorf("%s: %v", c.filters, err)
			continue
		}
		if got := len(matchingPlayers([]Player{queryStriker(c.change)}, checks)) == 1; got != c.want {
			t.Errorf("%s matches: %v, want %v", c.filters, got, c.want)
		}
	}
}

// The browser sorts squads and rates by card stats too: src/utils/playerQueryParity.test.js checks
// it against the same file.
func TestSortingAndCardStatsAreTheBrowsers(t *testing.T) {
	file, err := os.ReadFile("testdata/player_query.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Players []struct {
			UID                                                            int64
			Name, Position, Age, Inf, ContractEnd                          string
			ShortPositions                                                 []string
			PA, Overall, CardOverall                                       int
			TransferValueAmount                                            int64
			PAC, SHO, PAS, DRI, DEF, PHY, GK, DIV, HAN, REF, KIC, SPD, POS int
			HiddenAttributes                                               map[string]int
			PerformanceStatsNumeric                                        map[string]float64
		}
		Sorts []struct {
			Field, Direction string
			GoalkeeperView   bool
			UIDs             []int64
		}
	}
	if err := json.Unmarshal(file, &fixture); err != nil {
		t.Fatal(err)
	}
	var players []Player
	for _, f := range fixture.Players {
		p := newPlayer(PlayerFields{
			UID: f.UID, Name: f.Name, Position: f.Position, Age: f.Age, Inf: f.Inf, ContractEnd: f.ContractEnd, ShortPositions: f.ShortPositions,
			PA: f.PA, Overall: f.Overall, TransferValueAmount: f.TransferValueAmount,
			PAC: f.PAC, SHO: f.SHO, PAS: f.PAS, DRI: f.DRI, DEF: f.DEF, PHY: f.PHY,
			GK: f.GK, DIV: f.DIV, HAN: f.HAN, REF: f.REF, KIC: f.KIC, SPD: f.SPD, POS: f.POS,
		})
		for key, v := range f.HiddenAttributes {
			p.SetHidden(key, v)
		}
		for key, v := range f.PerformanceStatsNumeric {
			p.SetStat(key, v)
		}
		if got := cardStatOverall(&p); got != f.CardOverall || got == 0 {
			t.Errorf("player %d is rated %d by card stats, want %d", p.UID, got, f.CardOverall)
		}
		players = append(players, p)
	}
	if len(players) == 0 || len(fixture.Sorts) == 0 {
		t.Fatal("the file is empty")
	}
	for _, sort := range fixture.Sorts {
		rows := matchingPlayers(players, nil)
		sortPlayerRows(players, rows, playerSort{sort.Field, sort.Direction}, sort.GoalkeeperView, func(p *Player) int { return p.Overall() }, clubView{})
		var got []int64
		for _, i := range rows {
			got = append(got, players[i].UID)
		}
		if !slices.Equal(got, sort.UIDs) {
			t.Errorf("by %s %s: %v, want %v", sort.Field, sort.Direction, got, sort.UIDs)
		}
	}
}

func TestPlayerQueryHandler(t *testing.T) {
	keeper := func(uid int64, overall int) Player {
		return newPlayer(PlayerFields{UID: uid, Name: "Keeper", Club: "Blues", Position: "GK", ShortPositions: []string{"GK"}, Overall: overall, GK: 50, TotalStats: 300})
	}
	of := func(uid int64, club, division string, overall int) Player {
		return queryStriker(func(p *Player) {
			p.UID = uid
			p.SetClub(club)
			p.SetDivision(division)
			p.SetOverall(overall)
			p.SetTotalStats(400 + int(uid))
			p.SetPAC(50)
			p.SetSHO(50)
			p.SetPHY(50)
		})
	}
	noRole := of(3, "Blues", "First", 99)
	noRole.SetRoleOveralls(nil)
	id := publishForTest(t, []Player{of(1, "Reds", "First", 70), of(2, "Reds", "Second", 75), noRole, keeper(4, 60), keeper(5, 65)})
	ask := func(body string) queryAnswer {
		return askJSON[queryAnswer](t, playerQueryHandler, http.MethodPost, "/api/player-query/"+id, body)
	}
	byOverall := `"sort":{"field":"Overall","direction":"desc"}`
	for _, c := range []struct {
		body      string
		uids      []int64
		total     int
		browsable int
		keepers   bool
	}{
		{`{` + byOverall + `}`, []int64{3, 2, 1, 5, 4}, 5, 5, false},
		{`{"limit":2,` + byOverall + `}`, []int64{3, 2}, 5, 5, false},
		{`{"uids":[4,1,77]}`, []int64{1, 4}, 2, 5, false},
		{`{"without":{"club":"Reds","division":"First"}}`, []int64{2, 3, 4, 5}, 4, 4, false},
		{`{"without":{"club":"Reds"}}`, []int64{3, 4, 5}, 3, 3, true},
		{`{"without":null,"filters":{"position":["GK"]},` + byOverall + `}`, []int64{5, 4}, 2, 5, true},
		{`{"filters":{"name":"nobody"}}`, []int64{}, 0, 5, false},
		// The rating in the role is what the players are sorted by.
		{`{"role":"ST - Poacher",` + byOverall + `}`, []int64{3, 1, 2, 5, 4}, 5, 5, false},
	} {
		got := ask(c.body)
		if !slices.Equal(listedUIDs(got.Players), c.uids) || got.Total != c.total || got.Browsable != c.browsable || got.GoalkeeperView != c.keepers {
			t.Errorf("%s: %+v, want %+v", c.body, got, c)
		}
	}
	if got := ask(`{"filters":{"club":["Reds"]},"role":"ST - Poacher"}`); got.Players[0].Overall != 88 || got.MaxTotalStats != 402 || got.CurrencySymbol != "£" {
		t.Errorf("a role's query answers %+v", got)
	}
	if got := ask(`{"uids":[1,3],"role":"ST - Poacher","statSummary":true}`); got.Players[0].Overall != 88 || got.Players[1].Overall >= 88 {
		t.Errorf("without the role, players go by their card stats: %+v", got)
	}

	for _, c := range []struct {
		method, path, body string
		status             int
	}{
		{http.MethodGet, id, ``, http.StatusMethodNotAllowed},
		{http.MethodPost, id, `{`, http.StatusBadRequest},
		{http.MethodPost, id, `{"filters":{"minOverall":"high"}}`, http.StatusBadRequest},
		{http.MethodPost, "", `{}`, http.StatusBadRequest},
		{http.MethodPost, "no-such-dataset", `{}`, http.StatusNotFound},
	} {
		w := httptest.NewRecorder()
		playerQueryHandler(w, httptest.NewRequest(c.method, "/api/player-query/"+c.path, strings.NewReader(c.body)))
		if w.Code != c.status {
			t.Errorf("%s %q %s: HTTP %d, want %d", c.method, c.path, c.body, w.Code, c.status)
		}
	}
}

func TestPlayerQueryAnswersWithAThousandAtMost(t *testing.T) {
	players := make([]Player, maxQueryRows+5)
	for i := range players {
		players[i] = Player{UID: int64(i + 1), Name: "P"}
	}
	id := publishForTest(t, players)
	got := askJSON[queryAnswer](t, playerQueryHandler, http.MethodPost, "/api/player-query/"+id, `{"limit":5000}`)
	if got.Total != len(players) || len(got.Players) != maxQueryRows {
		t.Errorf("%d players of %d", len(got.Players), got.Total)
	}
}

func TestSimilarPlayers(t *testing.T) {
	of := func(uid, value int64, change func(*Player)) Player {
		return queryStriker(func(p *Player) {
			p.UID, p.TransferValueAmount = uid, value
			p.SetStat("Mins", 1000)
			if change != nil {
				change(p)
			}
		})
	}
	rated := func(score int) func(*Player) {
		return func(p *Player) { p.SetRoleOveralls([]RoleOverallScore{{RoleName: "ST - Poacher", Score: score}}) }
	}
	id := publishForTest(t, []Player{
		of(1, 1, nil), of(2, 200, nil), of(3, 100, nil), of(4, 100, rated(90)),
		of(5, 0, nil), of(6, 10, rated(77)), of(7, 10, func(p *Player) { p.SetAge("30") }),
		of(8, 10, func(p *Player) { p.SetClub("Mine") }), of(9, 10, func(p *Player) { p.SetStat("Mins", 100) }),
		of(10, 300, func(p *Player) { p.ClearStats() }),
	})
	type answer struct{ Players []listedPlayer }
	path := "/api/similar-players/" + id
	got := askJSON[answer](t, similarPlayersHandler, http.MethodGet,
		path+"?role=ST+-+Poacher&minScore=80&maxAge=26&minMinutes=500&club=Mine&uid=1", "")
	if want := []int64{4, 3, 2, 10}; !slices.Equal(listedUIDs(got.Players), want) {
		t.Errorf("similar players %v, want %v", listedUIDs(got.Players), want)
	}
	got = askJSON[answer](t, similarPlayersHandler, http.MethodGet, path+"?role=ST+-+Poacher", "")
	if len(got.Players) != similarPlayersShown {
		t.Errorf("%d players without limits", len(got.Players))
	}
	w := httptest.NewRecorder()
	similarPlayersHandler(w, httptest.NewRequest(http.MethodGet, path, nil))
	if w.Code != http.StatusBadRequest {
		t.Errorf("without a role: HTTP %d", w.Code)
	}
}

func TestPerformancePlayers(t *testing.T) {
	var players []Player
	for i := range 1100 {
		// 1 is the best and plays most.
		p := standingPlayer(int64(i+1), fmt.Sprintf("D%d", i%2), float64(3300-3*i), nil)
		p.SetOverall(90 - i/20)
		players = append(players, p)
	}
	striker := queryStriker(func(p *Player) {
		p.UID = 5000
		p.SetDivision("")
		p.SetOverall(20)
	})
	id := publishForTest(t, append(players, striker))
	type answer struct {
		PlayerCount                                    int
		Divisions                                      []string
		MinOverall, MinMinutes, MaxOverall, MaxMinutes float64
		Players                                        []listedPlayer
	}
	ask := func(query string) answer {
		return askJSON[answer](t, performancePlayersHandler, http.MethodGet, "/api/performance-players/"+id+query, "")
	}
	got := ask("?position=DC")
	// The 1000 best are at least 41, and the 400 of them who play most 2103 minutes, so 2100.
	if got.MinOverall != 41 || got.MinMinutes != 2100 || len(got.Players) != 401 {
		t.Errorf("chose overall %v and %v minutes for %d players", got.MinOverall, got.MinMinutes, len(got.Players))
	}
	if got.PlayerCount != 1101 || got.MaxOverall != 100 || got.MaxMinutes != 3300 || !slices.Equal(got.Divisions, []string{"D0", "D1", "N/A"}) {
		t.Errorf("the ends of the filters are %+v", got.Divisions)
	}
	if got := ask("?division=D1&position=DC&position=ST&minOverall=90&minMinutes=0"); len(got.Players) != 10 || got.MinOverall != 90 {
		t.Errorf("%d players of a division from 90", len(got.Players))
	}
	if got := ask("?division=N%2FA&minMinutes=0"); !slices.Equal(listedUIDs(got.Players), []int64{5000}) {
		t.Errorf("without a division: %v", listedUIDs(got.Players))
	}
	if got := ask("?position=GK"); len(got.Players) != 0 || got.MinOverall != 0 {
		t.Errorf("no goalkeepers gives %+v", got)
	}
}

func TestDatasetSummary(t *testing.T) {
	id := publishForTest(t, []Player{
		queryStriker(func(p *Player) {
			p.SetInf("Inj")
			p.SetSaveCA(120)
			p.SetPAC(70)
			p.SetHidden("Consistency", 9)
		}),
		newPlayer(PlayerFields{UID: 2, Name: "Clubless", Nationality: "Wales", MediaHandling: "Reserved, Short-tempered"}),
	})
	got := askJSON[datasetSummary](t, datasetSummaryHandler, http.MethodGet, "/api/dataset-summary/"+id, "")
	for _, c := range []struct{ got, want []string }{
		{got.Clubs, []string{"Reds"}},
		{got.Divisions, []string{"First"}},
		{got.Nationalities, []string{"Wales"}},
		{got.MediaHandlings, []string{"Evasive", "Reserved", "Short-tempered"}},
		{got.Ratings, []string{"minOverall", "minPAC"}},
		{got.Attributes, []string{"minFin", "minLTh"}},
		{got.HiddenAttributes, []string{"Consistency"}},
	} {
		if !slices.Equal(c.got, c.want) {
			t.Errorf("got %v, want %v", c.got, c.want)
		}
	}
	if got.PlayerCount != 2 || got.MinTransferValue != 0 || got.MaxTransferValue != 14_500_000 || got.CurrencySymbol != "£" {
		t.Errorf("the summary is %+v", got)
	}
	if !got.SaveCA || got.PA || !got.Inf || got.Stats["Gls/90"] != (statSpread{0.5, 0.5}) {
		t.Errorf("the summary has %+v", got)
	}
}

func worldXiPlayer(uid int64, position string, overall int, rating, minutes float64) Player {
	p := newPlayer(PlayerFields{UID: uid, Name: fmt.Sprint(uid), Division: "Serie A", ShortPositions: []string{position}, Overall: overall})
	p.SetRoleOveralls([]RoleOverallScore{{RoleName: position + " - Role", Score: overall}})
	if rating > 0 {
		p.SetStat("Av Rat", rating)
	}
	if minutes > 0 {
		p.SetStat("Mins", minutes)
	}
	return p
}

func TestWorldXiOffersEnoughForEveryPosition(t *testing.T) {
	var players []Player
	for i := range 20 {
		players = append(players,
			worldXiPlayer(int64(100+i), "ST", 90-i, 6+float64(i)/10, 2000),
			worldXiPlayer(int64(200+i), "GK", 70-i, 7, 2000))
	}
	players = append(players, worldXiPlayer(300, "ST", 40, 9.9, 100))
	id := publishForTest(t, players)
	saveCtx, err := parseSaveContext(`{"leagues":[{"name":"Serie A","reputation":180}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if err := storeSaveContext(id, saveCtx); err != nil {
		t.Fatal(err)
	}
	type answer struct {
		Players        []listedPlayer
		LeagueAverages map[string]leagueAverages
	}
	ask := func(by string) (strikers []int64, got answer) {
		got = askJSON[answer](t, worldXiHandler, http.MethodGet, "/api/world-xi/"+id+"?by="+by, "")
		for _, uid := range listedUIDs(got.Players) {
			if uid < 200 || uid == 300 {
				strikers = append(strikers, uid)
			}
		}
		return strikers, got
	}
	best, got := ask("overall")
	if len(got.Players) != 2*worldXiPerPosition || best[0] != 100 || best[len(best)-1] != 110 {
		t.Errorf("by overall: %v of %d", best, len(got.Players))
	}
	if a := got.LeagueAverages["Serie A|"]; a.Overall < 65 || a.Rating < 6.9 {
		t.Errorf("the league's averages are %+v", got.LeagueAverages)
	}
	// The best rated of the regulars; 300 hardly played.
	if best, _ := ask("performance"); len(best) != worldXiPerPosition || best[0] != 109 || best[len(best)-1] != 119 {
		t.Errorf("by performance: %v", best)
	}
}

func TestRegularsOfTheLeagues(t *testing.T) {
	in := func(division, country string, p Player) Player {
		p.SetDivision(division)
		p.SetBasedIn(country)
		return p
	}
	inTeam := func(slot int, p Player) Player {
		p.setNum(numTeamSlot, slot)
		return p
	}
	withReserves := func(minutes, rating string, p Player) Player {
		p.SetRawAttr(firstTeamMinutesColumn, minutes)
		p.SetRawAttr(firstTeamRatingColumn, rating)
		return p
	}
	seriesA := topLeagues{{Name: "Serie A"}}
	for _, c := range []struct {
		name    string
		players []Player
		leagues topLeagues
		want    []int32
	}{
		{"a quarter of the most minutes", []Player{
			worldXiPlayer(1, "ST", 80, 7, 2000), worldXiPlayer(2, "ST", 80, 7, 500),
			worldXiPlayer(3, "ST", 80, 9, 499), worldXiPlayer(4, "ST", 80, 0, 2000),
			in("Liga I", "", worldXiPlayer(5, "ST", 80, 9, 9000)),
		}, seriesA, []int32{0, 1}},
		{"leagues that share a name", []Player{
			in("Serie A", "Italy", worldXiPlayer(1, "ST", 80, 7, 900)),
			in("Serie A", "Brazil", worldXiPlayer(2, "ST", 80, 7, 900)),
		}, topLeagues{{Name: "Serie A", Country: "Italy"}}, []int32{0}},
		{"first teams only", []Player{
			inTeam(1, worldXiPlayer(1, "ST", 80, 7, 2000)), inTeam(4, worldXiPlayer(2, "ST", 50, 8, 9000)),
			inTeam(1, withReserves("9", "-", worldXiPlayer(3, "ST", 50, 8, 1700))),
			inTeam(1, withReserves("499", "7.00", worldXiPlayer(4, "ST", 50, 8, 9000))),
			inTeam(1, withReserves("500", "7.00", worldXiPlayer(5, "ST", 50, 8, 1700))),
		}, seriesA, []int32{0, 4}},
		{"no minutes at all", []Player{worldXiPlayer(1, "ST", 80, 7, 0), worldXiPlayer(2, "ST", 80, 6.5, 0)}, seriesA, []int32{0, 1}},
	} {
		if got := regularsOf(c.players, c.leagues); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// Most players of a save have no percentiles, as they have not played. That is not a calculation
// that is still going on.
func TestPercentilesStatus(t *testing.T) {
	players := make([]Player, 10)
	for i := range players {
		players[i] = Player{UID: int64(i + 1), Name: "P"}
	}
	players[0].InitPercentiles()
	players[0].SetPercentile("Global", "Gls/90", 50)
	players[1].InitPercentiles()
	players[1].SetPercentile("Global", "Gls/90", -1)
	id := publishForTest(t, players)
	type answer struct {
		Status string
		Ready  bool
		Any    int `json:"players_with_percentiles"`
		Valid  int `json:"players_with_valid_percentiles"`
	}
	ask := func() answer {
		return askJSON[answer](t, percentilesStatusHandler, http.MethodGet, "/api/percentiles-status/"+id, "")
	}
	done := registerPendingPercentileCalc(id)
	if got := ask(); got.Status != "calculating" || got.Ready {
		t.Errorf("during the calculation: %+v", got)
	}
	completePendingPercentileCalc(id, done)
	for range 2 { // counted, then cached
		if got, want := ask(), (answer{"ready", true, 2, 1}); got != want {
			t.Errorf("after the calculation: %+v, want %+v", got, want)
		}
	}
}
