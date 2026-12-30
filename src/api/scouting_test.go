package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

type scoutingAnswer struct {
	Total            int
	Counts           map[string]int
	Roles            []string
	Rows             []scoutRow
	SelectedAt       int
	Chart            scoutChart
	HiddenWithoutFee int
	Relaxations      []scoutRelaxation
	CoverCount       int
	Players          []listedPlayer
}

func (a scoutingAnswer) names() []string {
	names := []string{}
	for _, p := range a.Players {
		names = append(names, p.Name)
	}
	return names
}

// scoutTarget is a striker of Lazio with a fee of 1M.
func scoutTarget(name string, rating int, change func(*Player)) Player {
	p := newPlayer(PlayerFields{
		Name: name, Club: "Lazio", Age: "25", Overall: rating, Position: "ST (C)", ShortPositions: []string{"ST"},
		TransferValueAmount: 1e6, TransferValue: "£1M", WageAmount: 1000, Wage: "£1K p/w", PAC: 70,
	})
	p.SetRoleOveralls([]RoleOverallScore{{RoleName: "ST - Poacher - Attack", Score: rating}})
	if change != nil {
		change(&p)
	}
	return p
}

// askScouting merges the given parts of the need and of the request into the page's defaults.
func askScouting(t *testing.T, id, view, need, request string) scoutingAnswer {
	t.Helper()
	defaults := `"position":"ST","ageFrom":15,"ageTo":50,"ratingTo":99,"gain":1,"tiers":[0,1,2]`
	if !strings.Contains(request, `"sort"`) {
		request += `,"sort":{"key":"rating","descending":true}`
	}
	body := fmt.Sprintf(`{"view":%q,"limit":100%s,"need":{%s%s}}`, view, request, defaults, need)
	return askJSON[scoutingAnswer](t, scoutingHandler, http.MethodPost, "/api/scouting/"+id, body)
}

func publishScouted(t *testing.T, players ...Player) string {
	for i := range players {
		players[i].UID = int64(i + 1)
	}
	return publishForTest(t, players)
}

func TestScoutingFilters(t *testing.T) {
	id := publishScouted(t,
		scoutTarget("paid", 80, nil),
		scoutTarget("free", 70, func(p *Player) { p.SetClub("") }),
		scoutTarget("unknown", 75, func(p *Player) {
			p.TransferValueAmount = 0
			p.SetTransferValue("")
		}),
		scoutTarget("young", 60, func(p *Player) {
			p.SetAge("18")
			p.SetPAC(90)
		}),
		scoutTarget("keeper", 99, func(p *Player) { p.SetShortPositions([]string{"GK"}) }),
		scoutTarget("versatile", 65, func(p *Player) {
			p.SetOverall(90)
			p.SetRoleOveralls([]RoleOverallScore{{RoleName: "AMC - Trequartista", Score: 85}, {RoleName: "ST - Poacher - Attack", Score: 50}, {RoleName: "ST - False Nine", Score: 65}})
		}),
	)
	for _, c := range []struct {
		need string
		want string
	}{
		{``, "paid unknown free versatile young"},
		{`,"role":"ST - Poacher - Attack"`, "paid unknown free young versatile"},
		{`,"fee":0`, "free"},
		{`,"fee":1000000000`, "paid free versatile young"},
		{`,"wage":0`, ""},
		{`,"ageTo":18`, "young"},
		{`,"ratingFrom":65,"ratingTo":75`, "unknown free versatile"},
		{`,"stats":{"pac":80}`, "young"},
	} {
		got := askScouting(t, id, "upgrades", c.need, "")
		if strings.Join(got.names(), " ") != c.want || got.Total != len(got.Players) {
			t.Errorf("%s: %v, want %s", c.need, got.names(), c.want)
		}
	}
	if got := askScouting(t, id, "upgrades", `,"fee":1000000000`, ""); got.HiddenWithoutFee != 1 {
		t.Errorf("a fee limit hides %d without a fee, want 1", got.HiddenWithoutFee)
	}
	if got := askScouting(t, id, "upgrades", "", ""); !slices.Equal(got.Roles, []string{"ST - False Nine", "ST - Poacher - Attack"}) {
		t.Errorf("roles %v", got.Roles)
	}
	if got := askScouting(t, id, "upgrades", `,"position":""`, ""); got.Total != 0 {
		t.Errorf("upgrades without a position: %v", got.names())
	}
}

func TestScoutingViews(t *testing.T) {
	club := func(name string, days int) func(*Player) {
		return func(p *Player) {
			p.SetClub(name)
			p.SetContractDays(days)
		}
	}
	id := publishScouted(t,
		scoutTarget("same", 80, nil), scoutTarget("better", 81, nil), scoutTarget("worse", 75, nil),
		scoutTarget("clubless", 70, club("", 0)), scoutTarget("soon", 60, club("Lazio", 100)),
		scoutTarget("ends today", 59, func(p *Player) { p.SetContractEnd("2054-06-30") }),
		scoutTarget("called free", 58, club("Free Agents FC", 900)),
	)
	for _, c := range []struct {
		view, need, request string
		want                string
	}{
		{"upgrades", ``, `,"baseRating":80`, "better"},
		{"upgrades", `,"gain":-5`, `,"baseRating":80`, "better same worse"},
		{"free", ``, ``, "clubless"},
		{"free", `,"soon":true`, ``, "clubless soon,ends today"},
		{"scout", ``, ``, ""},
	} {
		got := askScouting(t, id, c.view, c.need, c.request)
		if strings.Join(got.names(), " ") != strings.ReplaceAll(c.want, ",", " ") {
			t.Errorf("%s %s: %v, want %s", c.view, c.need, got.names(), c.want)
		}
	}
}

func TestScoutingWonderkids(t *testing.T) {
	players := []Player{
		scoutTarget("alone", 50, func(p *Player) { p.SetAge("21") }),
		scoutTarget("old", 99, func(p *Player) { p.SetAge("22") }),
		// 60 + 90 × 0.8 / 3 = 84
		scoutTarget("raw", 60, func(p *Player) {
			p.SetAge("17")
			p.SetCA(90)
			p.SetPA(180)
		}),
	}
	for i := range 11 {
		players = append(players, scoutTarget(fmt.Sprintf("k%d", i), 70+i, func(p *Player) { p.SetAge("17") }))
	}
	got := askScouting(t, publishScouted(t, players...), "wonderkids", "", `,"sort":{"key":"peer","descending":true}`)
	names := got.names()
	if len(names) != 11 || names[0] != "raw" || slices.Contains(names, "k1") || slices.Contains(names, "old") {
		t.Fatalf("wonderkids %v", names)
	}
	// The ten of 17 should reach 84 and 72 to 80, which is 76.8 on average.
	if *got.Rows[0].Peer != 7 || got.Rows[0].Rating != 60 || *got.Rows[slices.Index(names, "alone")].Peer != 0 {
		t.Errorf("rows %+v", got.Rows)
	}
}

func TestScoutingValueScores(t *testing.T) {
	fee := func(v int64) func(*Player) { return func(p *Player) { p.TransferValueAmount = v } }
	id := publishScouted(t,
		scoutTarget("dear", 60, fee(9e7)), scoutTarget("cheap", 80, nil), scoutTarget("weak", 20, nil),
		scoutTarget("no fee", 80, func(p *Player) {
			p.TransferValueAmount = 0
			p.SetTransferValue("")
		}),
	)
	got := askScouting(t, id, "bargains", `,"tiers":[0,4]`, `,"sort":{"key":"value","descending":true}`)
	// Very weak players do not stretch the scale.
	if !slices.Equal(got.names(), []string{"cheap", "dear", "weak"}) || *got.Rows[0].Value != 100 || *got.Rows[1].Value != 0 || *got.Rows[2].Value != 0 {
		t.Errorf("bargains %v %+v", got.names(), got.Rows)
	}
	if got := askScouting(t, id, "bargains", ``, ``); !slices.Equal(got.names(), []string{"cheap"}) {
		t.Errorf("the usual tiers give %v", got.names())
	}
}

func TestScoutingSortsAndPages(t *testing.T) {
	fee := func(v int64) func(*Player) { return func(p *Player) { p.TransferValueAmount = v } }
	id := publishScouted(t,
		scoutTarget("Zed", 70, fee(5e6)),
		scoutTarget("unknown", 70, func(p *Player) {
			p.TransferValueAmount = 0
			p.SetTransferValue("")
		}),
		scoutTarget("Álvaro", 70, fee(1e6)), scoutTarget("best", 90, fee(9e6)),
	)
	sorted := func(key string, descending bool) string {
		return strings.Join(askScouting(t, id, "upgrades", "", fmt.Sprintf(`,"sort":{"key":%q,"descending":%v}`, key, descending)).names(), " ")
	}
	for _, c := range []struct {
		key        string
		descending bool
		want       string
	}{
		{"rating", true, "best Álvaro Zed unknown"}, // the cheaper of equals first
		{"fee", false, "Álvaro Zed best unknown"},   // unknown last either way
		{"fee", true, "best Zed Álvaro unknown"},
		{"name", false, "Álvaro best unknown Zed"},
	} {
		if got := sorted(c.key, c.descending); got != c.want {
			t.Errorf("by %s: %s, want %s", c.key, got, c.want)
		}
	}
	got := askScouting(t, id, "upgrades", "", `,"limit":1,"selected":1`)
	if got.Total != 4 || !slices.Equal(got.names(), []string{"best", "Zed"}) || got.SelectedAt != 2 {
		t.Errorf("one row and a selected player: %v at %d of %d", got.names(), got.SelectedAt, got.Total)
	}
	if got := askScouting(t, id, "upgrades", "", `,"limit":3,"selected":1`); len(got.Players) != 3 || got.SelectedAt != -1 {
		t.Errorf("a selected player among the rows is sent twice: %v", got.names())
	}
	// Those without a fee are not in the chart, but keep their place in the results.
	if c := got.Chart; !slices.Equal(c.UIDs, []int64{4, 3, 1}) || !slices.Equal(c.At, []int{0, 1, 2}) {
		t.Errorf("chart %+v", c)
	}
}

func TestScoutingOffers(t *testing.T) {
	fee := func(v int64) func(*Player) { return func(p *Player) { p.TransferValueAmount = v } }
	id := publishScouted(t, scoutTarget("dear", 85, fee(5e7)), scoutTarget("cheap", 79, fee(1e5)))
	got := askScouting(t, id, "upgrades", `,"fee":1000000`, `,"baseRating":80,"coverRating":70`)
	if want := []scoutRelaxation{{"gain", 1}, {"fee", 1}}; !slices.Equal(got.Relaxations, want) || got.CoverCount != 1 || got.Total != 0 {
		t.Errorf("offers %+v and %d for the cover", got.Relaxations, got.CoverCount)
	}
}

func TestScoutingLeavesTheSquadOut(t *testing.T) {
	in := func(club, division string) func(*Player) {
		return func(p *Player) {
			p.SetClub(club)
			p.SetDivision(division)
		}
	}
	id := publishScouted(t,
		scoutTarget("Own", 80, in("Nacional", "Liga")), scoutTarget("Own", 79, in("Lazio", "Serie A")),
		scoutTarget("Other", 78, in("Nacional", "")),
	)
	for _, c := range []struct {
		squad string
		want  []int64
	}{
		{`null`, []int64{1, 2, 3}},
		{`{"club":"Nacional","division":"Liga"}`, []int64{2, 3}},
		{`{"club":"Nacional","division":"Renamed"}`, []int64{2}},
		{`{"club":"Nacional"}`, []int64{2}},
	} {
		if got := askScouting(t, id, "upgrades", "", `,"squad":`+c.squad); !slices.Equal(listedUIDs(got.Players), c.want) {
			t.Errorf("without %s: %v, want %v", c.squad, listedUIDs(got.Players), c.want)
		}
	}
	// A squad from another file has ids of its own.
	cacheDataset("squad-file", []Player{scoutTarget("Own", 50, in("Nacional", "Liga"))}, "£", RoleSetFM24, currentRatingsVersion())
	t.Cleanup(func() { DeletePlayerData("squad-file") })
	if got := askScouting(t, id, "upgrades", "", `,"squad":{"datasetId":"squad-file","club":"Nacional"}`); !slices.Equal(listedUIDs(got.Players), []int64{2, 3}) {
		t.Errorf("with a squad file: %v", listedUIDs(got.Players))
	}
	for body, want := range map[string]int{`{`: http.StatusBadRequest, `{"squad":{"datasetId":"gone","club":"A"}}`: http.StatusNotFound} {
		w := httptest.NewRecorder()
		scoutingHandler(w, httptest.NewRequest(http.MethodPost, "/api/scouting/"+id, strings.NewReader(body)))
		if w.Code != want {
			t.Errorf("%s: HTTP %d, want %d", body, w.Code, want)
		}
	}
}

func TestSaveAnalysis(t *testing.T) {
	of := func(uid int64, name string, ca, overall int, positions, groups []string) Player {
		return newPlayer(PlayerFields{UID: uid, Name: name, CA: ca, Overall: overall, ShortPositions: positions, PositionGroups: groups, BestRoleOverall: positions[0] + " - Role"})
	}
	st, gk := []string{"ST"}, []string{"GK"}
	attackers, keepers := []string{"Attackers"}, []string{"Goalkeepers"}
	id := publishForTest(t, []Player{
		of(1, "b", 100, 80, st, attackers), of(2, "A", 100, 80, st, attackers), of(3, "c", 160, 60, st, attackers),
		of(4, "d", 100, 80, gk, keepers), of(5, "e", 0, 30, gk, keepers),
	})
	type answer struct {
		Total                 int
		Overrated, Underrated []analysisRow
		Roles                 []analysisRole
		Points                analysisPoints
		Positions             []string
		Rows                  []analysisRow
	}
	ask := func(query string) answer {
		return askJSON[answer](t, saveAnalysisHandler, http.MethodGet, "/api/save-analysis/"+id+query, "")
	}
	got := ask("?part=charts")
	if got.Total != 5 || !slices.Equal(got.Positions, []string{"GK", "ST"}) || !slices.Equal(got.Roles, []analysisRole{{"ST - Role", 3}, {"GK - Role", 2}}) {
		t.Errorf("charts %+v", got)
	}
	// CA 100 is an Overall of 50, and 160 one of 79.
	if o := got.Overrated[0]; o.UID != 1 || o.CAScaled != 50 || o.RatingDiff != 30 || got.Underrated[0].RatingDiff != -19 {
		t.Errorf("outliers %+v and %+v", o, got.Underrated[0])
	}
	// One point for 1 and 2; none without a CA.
	if p := got.Points; !slices.Equal(p.UIDs, []int64{1, 3, 4}) || !slices.Equal(p.Counts, []int{2, 1, 1}) || !slices.Equal(p.Groups, []int{4, 4, 0}) {
		t.Errorf("points %+v", p)
	}
	uids := func(query string) (uids []int64) {
		for _, row := range ask("?part=table&" + query).Rows {
			uids = append(uids, row.UID)
		}
		return uids
	}
	for query, want := range map[string][]int64{
		"":                                      {1, 2, 4, 3, 5},
		"sort=name&direction=asc":               {2, 1, 3, 4, 5},
		"sort=name&direction=asc&rows=2&page=3": {5},
		"rows=2&page=9":                         nil,
		"position=ST&minOverall=60&maxOverall=79": {3},
	} {
		if got := uids(query); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", query, got, want)
		}
	}
	w := httptest.NewRecorder()
	saveAnalysisHandler(w, httptest.NewRequest(http.MethodGet, "/api/save-analysis/"+id+"?sort=secret", nil))
	if w.Code != http.StatusBadRequest {
		t.Errorf("an unknown column: HTTP %d", w.Code)
	}
}
