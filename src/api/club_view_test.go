package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// known gives a player and their club a reputation.
func known(p Player, club string, clubReputation, reputation int) Player {
	var f PlayerFields
	p.fields(&f)
	f.Club, f.Division, f.ClubReputation, f.Reputation = club, "First", clubReputation, reputation
	return newPlayer(f)
}

// joiners is a market around "Home", a club of reputation 4000. Without a club, 1 to 4 are likely,
// possible, doubtful and unlikely to join; 5 is possible too, with a contract at Lazio.
func joiners() []Player {
	var players []Player
	add := func(name, club string, clubReputation, reputation int) {
		p := known(scoutTarget(name, 70-len(players), nil), club, clubReputation, reputation)
		p.UID = int64(len(players) + 1)
		if club == "" {
			p.TransferValueAmount, p.WageAmount = 0, 0
			p.SetTransferValue("")
			p.SetWage("")
		}
		players = append(players, p)
	}
	add("likely", "", 0, 4500)
	add("possible", "", 0, 4900)
	add("doubtful", "", 0, 5400)
	add("unlikely", "", 0, 7000)
	add("contracted", "Lazio", 4900, 5200)
	add("unknown", "Lazio", 4900, 0)
	add("own", "Home", 4000, 3000)
	return players
}

func TestInterestFollowsTheReputations(t *testing.T) {
	players := joiners()
	ds := publishDataset("joiners", players, "£", RoleSetFM24, "")
	view := ds.viewFor("Home", "First")
	for i, want := range []interestLevel{interestLikely, interestPossible, interestDoubtful, interestUnlikely, interestPossible, interestUnknown, interestUnknown} {
		if got := view.interest(&players[i]); got != want {
			t.Errorf("%s: %q, want %q", players[i].Name, got, want)
		}
	}
	for _, view := range []clubView{ds.viewFor("", ""), ds.viewFor("Home", "Second"), ds.viewFor("Elsewhere", ""), {}} {
		if got := view.interest(&players[0]); got != interestUnknown {
			t.Errorf("%+v: %q without a club's reputation", view.club, got)
		}
	}
	loaned := newPlayer(PlayerFields{Club: "Lazio", ParentClub: "Home", ParentDivision: "First", Reputation: 3000})
	if got := view.interest(&loaned); got != interestUnknown {
		t.Errorf("an own player on loan: %q", got)
	}
}

// A club of reputation 4500 in Brazil whose best five have a CA of 100, and one player of each kind.
func TestInterestCountsMoreThanReputation(t *testing.T) {
	var players []Player
	add := func(name string, f PlayerFields) {
		f.UID, f.Name, f.Reputation = int64(len(players)+1), name, max(f.Reputation, 4500)
		players = append(players, newPlayer(f))
	}
	for i, ca := range []int{120, 110, 100, 90, 80, 30} {
		add(fmt.Sprint("own", i), PlayerFields{Club: "Home", Division: "Second", BasedIn: "Brazil", ClubReputation: 4500, CA: ca, Nationality: "Brazil PR"})
	}
	const abroad = "Portugal"
	for _, c := range []struct {
		name   string
		fields PlayerFields
		want   interestLevel
	}{
		{"as good as the best", PlayerFields{CA: 100, Nationality: "Brazil PR"}, interestLikely},
		{"better", PlayerFields{CA: 105, Nationality: "Brazil PR"}, interestPossible},
		{"far better", PlayerFields{CA: 120, Nationality: "Brazil PR"}, interestUnlikely},
		{"better and long without a club", PlayerFields{CA: 105, Nationality: "Brazil PR", DaysWithoutClub: 180}, interestLikely},
		{"better and just released", PlayerFields{CA: 105, Nationality: "Brazil PR", DaysWithoutClub: 30}, interestPossible},
		{"well known", PlayerFields{Reputation: 5400, Nationality: "Brazil PR"}, interestPossible},
		{"well known and long without a club", PlayerFields{Reputation: 5500, Nationality: "Brazil PR", DaysWithoutClub: 180}, interestLikely},
		{"a star long without a club", PlayerFields{Reputation: 7500, Nationality: "Brazil PR", DaysWithoutClub: 180}, interestUnlikely},
		{"from abroad", PlayerFields{Nationality: abroad}, interestUnlikely},
		{"from abroad, playing here", PlayerFields{Club: "Away", BasedIn: "Brazil", Nationality: abroad}, interestLikely},
		{"with a second nation", PlayerFields{Nationality: abroad, SecondNationalities: []string{"Brazil PR"}}, interestLikely},
	} {
		add(c.name, c.fields)
		ds := publishDataset("factors", players, "£", RoleSetFM24, "")
		if got := ds.viewFor("Home", "Second").interest(&players[len(players)-1]); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}

	famous := clubView{club: clubKey{club: "Home"}, reputation: 8200, nation: "Spain", nationality: "Spain"}
	if p := newPlayer(PlayerFields{Reputation: 8000, Nationality: abroad}); famous.interest(&p) != interestLikely {
		t.Error("a famous club should draw players from abroad")
	}
}

// What free agents of one save, all long without a club, answered in the game.
func TestInterestMatchesAnswersFromTheGame(t *testing.T) {
	view := clubView{club: clubKey{club: "Itabaiana"}, reputation: 4468, level: 96.4, nation: "Brazil", nationality: "Brazil"}
	for _, c := range []struct {
		name                  string
		ca, reputation, world int
		joins                 bool
	}{
		{"Jael", 102, 5400, 0, true}, {"Leandrinho", 104, 5500, 0, true}, {"Bochecha", 104, 5450, 0, true}, {"Magno Cruz", 105, 5600, 0, true},
		{"Pablo", 106, 5750, 0, true}, {"Dener", 99, 5537, 0, true}, {"Róbson", 104, 5500, 2500, true},
		{"Fernando Karanga", 105, 5889, 4500, false}, {"Diego Lopes", 105, 5920, 4100, false}, {"Iago", 104, 5500, 4500, false},
	} {
		p := newPlayer(PlayerFields{CA: c.ca, Reputation: c.reputation, WorldReputation: c.world, Nationality: "Brazil", DaysWithoutClub: 180})
		if got := view.interest(&p); (got >= interestPossible) != c.joins {
			t.Errorf("%s: %q, joins: %t", c.name, got, c.joins)
		}
		// A stronger squad does not win over who refuses for another reason.
		better := view
		better.level = 120
		if got := better.interest(&p); (got >= interestPossible) != c.joins {
			t.Errorf("%s, with a better squad: %q, joins: %t", c.name, got, c.joins)
		}
	}
}

// What players under contract answered the manager of Hull City, in a save of June 2027. The first
// numbers are the club they have their contract with: its reputation and its standard.
func TestInterestMatchesAnswersUnderContract(t *testing.T) {
	const home, abroad = "England", "Elsewhere"
	hull := clubView{club: clubKey{"Hull City", "Premier League"}, reputation: 6230, leagueReputation: 7280, level: 136, nation: home, nationality: home}
	for _, c := range []struct {
		name                string
		clubReputation      int
		standard            float64
		ca, pa, age, rating int
		nationality         string
		onLoan, joins       bool
	}{
		{"Gilberto Mora", 6200, 121, 154, 165, 18, 7474, abroad, false, true},
		{"Harry Gray", 6861, 142, 131, 176, 18, 6789, home, true, true},
		{"Dereck Moncada", 6000, 124, 139, 154, 19, 6051, abroad, false, true},
		{"Gabriel Wesseh", 5600, 110, 132, 166, 19, 6347, abroad, false, true},
		{"Tom Atcheson", 5897, 120, 131, 160, 20, 5757, home, false, true},
		{"Kévin Danois", 6250, 125, 148, 157, 22, 6700, abroad, false, true},
		{"Matteo Prati", 6450, 131, 144, 155, 23, 6467, abroad, true, true},
		{"Luca Weinhandl", 6900, 121, 140, 162, 18, 6372, abroad, false, true},
		{"Everardo López", 6700, 133, 140, 148, 22, 6307, abroad, false, true},
		{"Luca Williams-Barnett", 7652, 152, 125, 169, 18, 5414, home, true, false},
		{"Lennart Karl", 8875, 163, 141, 165, 19, 7360, abroad, false, false},
		{"Ryan McAidoo", 9106, 167, 131, 151, 18, 5801, home, true, false},
		{"Hákon Arnar Haraldsson", 7358, 139, 149, 157, 24, 7330, abroad, false, false},
		{"Jeanuël Belocian", 7750, 149, 145, 155, 22, 6501, abroad, true, false},
		{"Andrés Cuenca", 7103, 147, 137, 150, 20, 6114, abroad, true, false},
	} {
		f := PlayerFields{Club: "Own", CA: c.ca, PA: c.pa, Age: fmt.Sprint(c.age), Reputation: c.rating, Nationality: c.nationality, BasedIn: abroad}
		if c.onLoan {
			f.Club, f.ParentClub = "Borrower", "Own"
		}
		p := newPlayer(f)
		hull.clubs = map[clubKey]clubStanding{{"Own", ""}: {c.clubReputation, c.standard}, {"Borrower", ""}: {reputation: 5000, standard: 110}}
		if got := hull.interest(&p); (got >= interestPossible) != c.joins {
			t.Errorf("%s: %q, joins: %t", c.name, got, c.joins)
		}
	}
}

func TestInterestInASmallerClub(t *testing.T) {
	view := clubView{club: clubKey{club: "Home"}, reputation: 6000, leagueReputation: 7000, nation: "England", nationality: "England",
		clubs: map[clubKey]clubStanding{{"Big", ""}: {8000, 150}, {"Peer", ""}: {6500, 130}}}
	for _, c := range []struct {
		name   string
		fields PlayerFields
		league int
		want   interestLevel
	}{
		{"one the big club needs", PlayerFields{Club: "Big", CA: 150, Age: "27"}, 7000, interestUnlikely},
		{"one it can spare", PlayerFields{Club: "Big", CA: 118, Age: "27"}, 7000, interestLikely},
		{"a talent it can spare today", PlayerFields{Club: "Big", CA: 118, PA: 160, Age: "19"}, 7000, interestUnlikely},
		{"one it has listed", PlayerFields{Club: "Big", CA: 130, Age: "27", Inf: "Inj, Wnt"}, 7000, interestPossible},
		{"on loan from it", PlayerFields{Club: "Peer", ParentClub: "Big", CA: 150, Age: "27"}, 7000, interestUnlikely},
		{"on loan at it", PlayerFields{Club: "Big", ParentClub: "Peer", CA: 130, Age: "27"}, 7000, interestLikely},
		{"from a peer", PlayerFields{Club: "Peer", CA: 130, Age: "27"}, 7000, interestLikely},
		{"from a peer, to a weak league", PlayerFields{Club: "Peer", CA: 130, Age: "27"}, 5000, interestUnlikely},
		{"from a club not known", PlayerFields{Club: "Who", CA: 130, Age: "27"}, 7000, interestLikely},
	} {
		c.fields.Reputation, c.fields.Nationality, c.fields.BasedIn = 6000, "Spain", "Spain"
		p := newPlayer(c.fields)
		view.leagueReputation = c.league
		if got := view.interest(&p); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestClubStandings(t *testing.T) {
	players := []Player{
		newPlayer(PlayerFields{Club: "Big", Division: "First", BasedIn: "Spain", ClubReputation: 8000, CA: 150}),
		newPlayer(PlayerFields{Club: "Small", Division: "First", BasedIn: "Spain", ClubReputation: 6000, CA: 130, ParentClub: "Big", ParentDivision: "First"}),
		newPlayer(PlayerFields{Club: "Small", Division: "First", BasedIn: "Spain", ClubReputation: 6000, CA: 100}),
		newPlayer(PlayerFields{Club: "Other", Division: "First", BasedIn: "Italy", ClubReputation: 1000, CA: 50}),
		newPlayer(PlayerFields{CA: 199, Reputation: 9000}),
	}
	ds := publishDataset("standings", players, "£", RoleSetFM24, "")
	got := ds.clubStandings()
	if len(got) != 3 || got[clubKey{"Big", "First"}] != (clubStanding{8000, 140}) || got[clubKey{"Small", "First"}] != (clubStanding{6000, 100}) {
		t.Errorf("standings %+v", got)
	}
	if view := ds.viewFor("Small", ""); view.leagueReputation != 7000 {
		t.Errorf("the league's reputation is %d, want 7000", view.leagueReputation)
	}
}

func TestInterestNeverGrowsWithReputation(t *testing.T) {
	for club := 1; club <= maxReputation; club += 333 {
		view := clubView{club: clubKey{club: "Home"}, reputation: club}
		for _, of := range []string{"", "Lazio"} {
			before := interestLikely
			for reputation := 1; reputation <= maxReputation; reputation += 50 {
				p := newPlayer(PlayerFields{Club: of, Reputation: reputation})
				level := view.interest(&p)
				if level > before || level == interestUnknown {
					t.Fatalf("club %d, player %d of %q: %q after %q", club, reputation, of, level, before)
				}
				if reputation <= club && level != interestLikely {
					t.Fatalf("club %d, player %d of %q: only %q", club, reputation, of, level)
				}
				before = level
			}
		}
	}
}

func TestPlayersAreFilteredByInterest(t *testing.T) {
	id := publishForTest(t, joiners())
	type answer struct {
		Players []struct {
			Name     string `json:"name"`
			Interest string `json:"interest"`
		} `json:"players"`
	}
	ask := func(filters, without string) string {
		body := fmt.Sprintf(`{"filters":%s%s,"sort":{"field":"interest","direction":"desc"}}`, filters, without)
		var rows []string
		for _, p := range askJSON[answer](t, playerQueryHandler, http.MethodPost, "/api/player-query/"+id, body).Players {
			rows = append(rows, p.Name+":"+p.Interest)
		}
		return strings.Join(rows, " ")
	}
	home := `,"without":{"club":"Home","division":"First"}`
	if got, want := ask(`{"minInterest":"possible"}`, home), "likely:likely possible:possible contracted:possible unknown:"; got != want {
		t.Errorf("possible or better: %s, want %s", got, want)
	}
	if got := strings.Fields(ask(`{}`, home)); len(got) != 6 || got[4] != "unlikely:unlikely" {
		t.Errorf("everyone: %v", got)
	}
	if got := ask(`{"minInterest":"likely"}`, ""); strings.Count(got, ":") != 7 || strings.Contains(got, ":l") {
		t.Errorf("without a club: %s", got)
	}

	squad := `,"squad":{"club":"Home","division":"First"}`
	if got := askScouting(t, id, "free", `,"interest":"possible"`, squad).names(); !slices.Equal(got, []string{"likely", "possible"}) {
		t.Errorf("scouting: %v", got)
	}
	none := askScouting(t, id, "free", `,"interest":"likely","ratingTo":69`, squad)
	if !slices.Contains(none.Relaxations, scoutRelaxation{"interest", 3}) {
		t.Errorf("offers %+v", none.Relaxations)
	}
}

// ---- The AI features and the Bargain Hunter ----

// manage makes a club of the Dataset the managed one.
func manage(t *testing.T, id string, team ManagedTeam) {
	t.Helper()
	encoded, err := json.Marshal(team)
	if err != nil {
		t.Fatal(err)
	}
	if err := configStorage.StoreConfig(managedTeamStorageKey(id), encoded); err != nil {
		t.Fatal(err)
	}
}

func TestScoutSearchCountsExpectedWages(t *testing.T) {
	id := publishForTest(t, wageWorld())
	ds, err := GetDatasetContext(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	market := scoutMarket{datasetID: id, view: ds.viewFor("Club 20", ""), freeAgentsOnly: true}
	found := findPlayersForScout(market, whoToSignFindPlayersArgs{ShortPosition: "ST", MaxSalary: 1000})
	slices.SortFunc(found, func(a, b ScoutPlayerSummary) int { return int(a.UID - b.UID) })
	if len(found) != 2 || found[0].UID != 5001 || found[1].UID != 5003 {
		t.Fatalf("with 1000 a week: %+v", found)
	}
	if !found[0].WageIsEstimate || found[0].WageAmount <= 0 || found[1].WageIsEstimate || found[1].WageAmount != 700 {
		t.Errorf("wages: %+v", found)
	}
	if table := renderPlayerTable(found); !strings.Contains(table, fmt.Sprintf("|~%d|", found[0].WageAmount)) || !strings.Contains(table, "|700|") || strings.Contains(table, "interest") {
		t.Errorf("table:\n%s", table)
	}
	var rec ScoutPlayerRecommendation
	overwriteRecommendationFields(&rec, found[0])
	if !rec.WageIsEstimate || rec.WageAmount != found[0].WageAmount {
		t.Errorf("recommendation: %+v", rec)
	}
	if everyone := findPlayersForScout(scoutMarket{datasetID: id, view: market.view}, whoToSignFindPlayersArgs{ShortPosition: "ST"}); len(everyone) != whoToSignFindPlayersN {
		t.Errorf("%d found on the whole market", len(everyone))
	}
	if p := &ds.Players[len(ds.Players)-3]; p.WageAmount != 0 || p.Wage() != "" {
		t.Error("the estimate was written into the Dataset")
	}
}

func TestScoutSearchByInterest(t *testing.T) {
	id := publishForTest(t, joiners())
	ds, err := GetDatasetContext(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	market := scoutMarket{datasetID: id, view: ds.viewFor("Home", ""), freeAgentsOnly: true}
	found := findPlayersForScout(market, whoToSignFindPlayersArgs{ShortPosition: "ST", MinInterest: "doubtful"})
	if len(found) != 3 {
		t.Fatalf("found %+v", found)
	}
	table := renderPlayerTable(found)
	if !strings.Contains(table, "|nat|interest\n") || !strings.Contains(table, "|doubtful") {
		t.Errorf("table:\n%s", table)
	}
}

func TestWhoToSignPromptWithoutTransferMoney(t *testing.T) {
	poor := buildWhoToSignSystemPrompt(WhoToSignRequest{Team: "Home", MaxWageBudget: 500}, nil, true)
	if !strings.Contains(poor, "only players without a club") || !strings.Contains(poor, "- interest (likely") {
		t.Error("the prompt lacks the free agents rule or interest")
	}
	rich := buildWhoToSignSystemPrompt(WhoToSignRequest{Team: "Home", MaxTransferBudget: 5, MaxWageBudget: 500}, nil, false)
	if strings.Contains(rich, "only players without a club can be signed") || strings.Contains(rich, "- interest (") || !strings.Contains(rich, "starting with \"~\"") {
		t.Error("the prompt of a club with money is wrong")
	}
}

func TestChatKnowsWagesInterestAndBudgets(t *testing.T) {
	id := publishForTest(t, append(wageWorld(), joiners()...))
	fee, wages := int64(0), int64(486)
	manage(t, id, ManagedTeam{Club: "Home", Division: "First", TransferBudget: &fee, SpareWages: &wages})
	players, _, err := GetPlayerData(id)
	if err != nil {
		t.Fatal(err)
	}
	pc := loadLLMPromptContext(id, players, llmReveal{})
	search := func(args chatSearchPlayersArgs) chatSearchResult { return chatSearchPlayers(players, pc, args) }

	all := search(chatSearchPlayersArgs{FreeAgents: true, SortBy: "wage_desc"})
	if all.Total != 7 || all.Players[0].UID != 5002 {
		t.Fatalf("%d free agents, the dearest is %d", all.Total, all.Players[0].UID)
	}
	table := all.render(pc, false)
	if !strings.Contains(table, "|~") || !strings.Contains(table, "|nat|interest\n") {
		t.Errorf("table:\n%s", table)
	}
	limit, _ := pc.Club.wage(all.Players[0])
	if got := search(chatSearchPlayersArgs{FreeAgents: true, MaxWage: limit - 1}); got.Total != 6 {
		t.Errorf("%d free agents under the highest demand, want 6", got.Total)
	}
	// Those of wageWorld have no reputation, so they stay.
	if got := search(chatSearchPlayersArgs{FreeAgents: true, MinInterest: "possible"}); got.Total != 5 {
		t.Errorf("%d possible or better, want 5", got.Total)
	}
	if got := chatGetPlayer(players, pc, 5002); !strings.Contains(got, fmt.Sprintf("\nwage|~%d\n", limit)) {
		t.Errorf("player 5002:\n%s", got)
	}
	prompt := buildChatbotSystemPrompt("Home", pc)
	if !strings.Contains(prompt, "had 0 left to spend on transfers and room for 486 more") || !strings.Contains(prompt, "- interest (likely") {
		t.Error("the prompt lacks the budgets or interest")
	}

	pc.Club.reputation = 0
	if got := search(chatSearchPlayersArgs{MinInterest: "likely"}); got.Message == "" {
		t.Error("minInterest ran without reputations")
	}
}

func TestBargainHunterHasFreeAgents(t *testing.T) {
	id := publishForTest(t, wageWorld())
	originalStorage := storage
	store := newWaitableStorage()
	storage = store
	t.Cleanup(func() { storage = originalStorage })
	type bargain struct {
		Player struct {
			UID        int64  `json:"uid"`
			Wage       string `json:"wage"`
			WageAmount int64  `json:"wageAmount"`
		} `json:"player"`
		ValueScore float64 `json:"valueScore"`
	}
	askOnce := func() []int64 {
		var uids []int64
		for _, b := range askJSON[[]bargain](t, bargainHunterHandler, http.MethodPost, "/api/bargain-hunter/"+id, `{"maxSalary":1000}`) {
			uids = append(uids, b.Player.UID)
			if b.Player.UID == 5001 && (!strings.HasPrefix(b.Player.Wage, "~") || b.Player.WageAmount <= 0) {
				t.Errorf("the estimate is not shown: %+v", b.Player)
			}
		}
		slices.Sort(uids)
		return uids
	}
	ask := func(club string) []int64 {
		manage(t, id, ManagedTeam{Club: club, Division: "First"})
		uids := askOnce()
		<-store.stored
		if again := askOnce(); !slices.Equal(again, uids) {
			t.Errorf("from the cache: %v, first %v", again, uids)
		}
		return uids
	}
	if got := ask("Club 20"); !slices.Equal(got, []int64{5001, 5003}) {
		t.Errorf("at an average club: %v", got)
	}
	// What was stored for one club must not be the answer for another.
	if got := ask("Club 39"); !slices.Equal(got, []int64{5001, 5003}) && !slices.Equal(got, []int64{5003}) {
		t.Errorf("at the richest club: %v", got)
	}
}

func TestBargainsRateFreeAgentsAsFree(t *testing.T) {
	free := func(p *Player) { p.SetClub(""); p.TransferValueAmount = 0 }
	unpriced := func(p *Player) { p.TransferValueAmount = 0; p.SetTransferValue("") }
	players := []Player{scoutTarget("paid", 70, nil), scoutTarget("free", 70, free), scoutTarget("unpriced", 90, unpriced), scoutTarget("unrated", 0, free)}
	found := processBargainHunter(players, clubView{}, 0, 0, 0, 0, 0, interestUnknown)
	if len(found) != 2 || found[0].Player.Name != "free" || found[1].Player.Name != "paid" {
		t.Errorf("bargains %v", found)
	}
	view := clubView{club: clubKey{club: "Ours"}, reputation: 3000}
	players[0].setNum(numReputation, 3000)
	players[1].setNum(numReputation, 9000)
	if found := processBargainHunter(players, view, 0, 0, 0, 0, 0, interestLikely); len(found) != 1 || found[0].Player.Name != "paid" {
		t.Errorf("likely bargains %v", found)
	}
	id := publishScouted(t, players...)
	if got := askScouting(t, id, "bargains", `,"tiers":[0,1,2,3,4]`, `,"sort":{"key":"value","descending":true}`).names(); !slices.Equal(got, []string{"free", "paid"}) {
		t.Errorf("scouting bargains %v", got)
	}
}
