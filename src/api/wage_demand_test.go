package main

import (
	"fmt"
	"math"
	"math/rand/v2"
	"net/http"
	"slices"
	"testing"
)

// wageWorld has 40 clubs, each paying its own multiple of a wage that doubles every 10 CA, and
// three free agents without a wage: 5001 of CA 80, 5002 of CA 120 and 5003, who still has one.
func wageWorld() []Player {
	random := rand.New(rand.NewPCG(1, 2))
	add := func(uid int64, club string, ca int, wage float64) Player {
		p := newPlayer(PlayerFields{
			UID: uid, Name: fmt.Sprint("Player ", uid), Club: club, Division: "First", Age: "25",
			Position: "ST (C)", ShortPositions: []string{"ST"}, Overall: 60, WageAmount: int64(wage),
		})
		p.SetCA(ca)
		return p
	}
	var players []Player
	for club := range 40 {
		for range 25 {
			ca := 50 + random.IntN(100)
			wage := 1000 * math.Exp2(float64(ca-100)/10) * clubPays(club) * math.Exp(random.NormFloat64()*0.1)
			players = append(players, add(int64(len(players)+1), fmt.Sprint("Club ", club), ca, wage))
		}
	}
	return append(players, add(5001, "", 80, 0), add(5002, "", 120, 0), add(5003, "", 120, 700))
}

func clubPays(club int) float64 { return math.Exp2(float64(club-20) / 10) }

func TestWageEstimatesFollowAbilityAndClub(t *testing.T) {
	players := wageWorld()
	ds := publishDataset("wages", players, "£", RoleSetFM24, "")
	free := players[len(players)-3:]
	for _, club := range []int{0, 20, 39} {
		view := ds.viewFor(fmt.Sprint("Club ", club), "First")
		for i, base := range []float64{250, 4000} {
			got, isEstimate := view.wage(&free[i])
			if want := base * clubPays(club); !isEstimate || float64(got) < want*0.7 || float64(got) > want*1.4 {
				t.Errorf("CA %d at club %d: %d (estimate %v), want about %.0f", free[i].CA(), club, got, isEstimate, want)
			}
		}
	}
	atHome := ds.viewFor("Club 39", "First")
	if got, isEstimate := atHome.wage(&free[2]); got != 700 || isEstimate {
		t.Errorf("a known wage became %d", got)
	}
	if got, _ := atHome.wage(&players[0]); got != players[0].WageAmount {
		t.Errorf("a contracted player's wage became %d", got)
	}
	if atHome.wageLevel != ds.viewFor("Club 39", "").wageLevel {
		t.Error("a club is not found without its division")
	}
	if few := publishDataset("few", players[:100], "£", RoleSetFM24, ""); few.viewFor("Club 1", "First").wages != nil {
		t.Error("100 players are enough for an estimate")
	}
}

func TestWageEstimatesNeverFallWithAbility(t *testing.T) {
	ds := publishDataset("wages", wageWorld(), "£", RoleSetFM24, "")
	view := ds.viewFor("", "")
	before := int64(0)
	for ca := 1; ca <= 200; ca++ {
		p := newPlayer(PlayerFields{Age: "25", Position: "ST (C)"})
		p.SetCA(ca)
		got, _ := view.wage(&p)
		if got < before {
			t.Fatalf("CA %d: %d, less than %d", ca, got, before)
		}
		before = got
	}
}

func TestFreeAgentsAreFilteredByWhatTheyMayAskFor(t *testing.T) {
	id := publishForTest(t, wageWorld())
	type row struct {
		UID        int64  `json:"uid"`
		Wage       string `json:"wage"`
		WageAmount int64  `json:"wageAmount"`
	}
	type answer struct {
		Total   int   `json:"total"`
		Players []row `json:"players"`
	}
	uids := func(a answer) []int64 {
		var found []int64
		for _, p := range a.Players {
			found = append(found, p.UID)
		}
		return found
	}
	ask := func(club string, maxSalary int) answer {
		body := fmt.Sprintf(`{"filters":{"freeAgentsOnly":true,"maxSalary":%d,
			"transferValueRangeLocal":{"min":0,"max":5000,"userSet":true}},
			"without":{"club":%q,"division":"First"},"sort":{"field":"wageAmount","direction":"desc"}}`, maxSalary, club)
		return askJSON[answer](t, playerQueryHandler, http.MethodPost, "/api/player-query/"+id, body)
	}
	if got := uids(ask("Club 20", 1000)); !slices.Equal(got, []int64{5003, 5001}) {
		t.Errorf("with 1000 a week: %v", got)
	}
	all := ask("Club 20", 0)
	if got := uids(all); !slices.Equal(got, []int64{5002, 5003, 5001}) {
		t.Errorf("by wage: %v", got)
	}
	if first := all.Players[0]; first.Wage[:1] != "~" || first.WageAmount < 2000 {
		t.Errorf("the estimate is not shown: %+v", first)
	}
	if got := uids(ask("Club 0", 1500)); !slices.Equal(got, []int64{5002, 5003, 5001}) {
		t.Errorf("at a club that pays a quarter: %v", got)
	}

	scouted := func(wage int) []string {
		return askScouting(t, id, "free", fmt.Sprintf(`,"wage":%d`, wage), `,"squad":{"club":"Club 20","division":"First"}`).names()
	}
	if got := scouted(1000); len(got) != 2 {
		t.Errorf("scouting with 1000 a week: %v", got)
	}
	if got := scouted(9000); len(got) != 3 {
		t.Errorf("scouting with 9000 a week: %v", got)
	}
}

func TestShortAmounts(t *testing.T) {
	for v, want := range map[float64]string{3: "10", 486: "490", 1234: "1.2K", 98765: "99K", 1.26e6: "1.3M"} {
		if got := shortAmount(roundEstimate(v)); got != want {
			t.Errorf("%v is %s, want %s", v, got, want)
		}
	}
}
