package main

import (
	"context"
	"strings"
	"testing"
)

// A minimal FM-style row: identity, a few attributes, then the save-only columns.
var saveOnlyBaseHeaders = []string{
	"Name", "Position", "Age", "Club",
	"Cor", "Cro", "Dri", "Fin", "Fir", "Pas", "Tec", "Ant", "Dec", "Det", "OtB", "Pos",
	"Acc", "Pac", "Sta", "Str", "Wor", "Tea",
}
var saveOnlyBaseCells = []string{
	"Bruno Costa", "M (C)", "26", "Arsenal",
	"12", "13", "14", "11", "15", "16", "15", "14", "15", "16", "13", "12",
	"14", "13", "15", "12", "16", "15",
}

func saveOnlyRow(t *testing.T, extraHeaders, extraCells []string) Player {
	t.Helper()
	headers := append(append([]string{}, saveOnlyBaseHeaders...), extraHeaders...)
	cells := append(append([]string{}, saveOnlyBaseCells...), extraCells...)
	player, err := parseCellsToPlayer(cells, headers)
	if err != nil {
		t.Fatal(err)
	}
	EnhancePlayerWithCalculations(&player, RoleSetFM24)
	return player
}

var allSaveOnlyHeaders = append([]string{"CA", "PA"}, append(append([]string{}, HiddenAttributeHeaders...), "Inf")...)

func allSaveOnlyCells() []string {
	cells := []string{"152", "171"}
	for i := range HiddenAttributeHeaders {
		cells = append(cells, []string{"3", "17", "12", "5", "9", "14", "18", "4", "11", "15", "16", "13", "7"}[i])
	}
	return append(cells, "Inj, Loa")
}

func TestSaveOnlyColumnsFillNewFields(t *testing.T) {
	player := saveOnlyRow(t, allSaveOnlyHeaders, allSaveOnlyCells())
	if player.SaveCA() != 152 || player.PA() != 171 {
		t.Errorf("SaveCA/PA = %d/%d, want 152/171", player.SaveCA(), player.PA())
	}
	if player.Inf() != "Inj, Loa" {
		t.Errorf("Inf = %q", player.Inf())
	}
	if player.HiddenCount() != 13 || player.HiddenValue("Consistency") != 3 ||
		player.HiddenValue("Temperament") != 7 {
		t.Errorf("HiddenAttributes = %v", player.HiddenCopy())
	}
	for _, key := range append([]string{"CA", "PA", "Inf"}, HiddenAttributeHeaders...) {
		if _, ok := player.Attr(key); ok {
			t.Errorf("%s leaked into NumericAttributes", key)
		}
		if _, ok := player.RawAttr(key); ok {
			t.Errorf("%s leaked into Attributes", key)
		}
	}
}

func TestSaveSquadColumns(t *testing.T) {
	headers := []string{"Contract End", "Contract Days", "Condition %", "Sharpness %", "Team Slot", "Club Join Date", "Second Nations",
		"Parent Club", "Parent Division", "Loan End", "Reputation", "Club Reputation", "World Reputation"}
	player := saveOnlyRow(t, headers, []string{"2049-06-30", "378", "92", "74", "3", "2041-07-01", "ESP, Atlantis",
		"Everton", "Premier League", "2049-05-31", "7250", "8600", "6750"})
	check := func(p Player) {
		t.Helper()
		if p.ContractEnd() != "2049-06-30" || p.ContractDays() != 378 || p.Condition() != 92 || p.Sharpness() != 74 || p.TeamSlot() != 3 {
			t.Errorf("got %q %d %d %d %d", p.ContractEnd(), p.ContractDays(), p.Condition(), p.Sharpness(), p.TeamSlot())
		}
		if p.ClubJoinDate() != "2041-07-01" || strings.Join(p.SecondNationalities(), "|") != "Spain|Atlantis" {
			t.Errorf("club join date %q, second nationalities %v", p.ClubJoinDate(), p.SecondNationalities())
		}
		if p.ParentClub() != "Everton" || p.ParentDivision() != "Premier League" || p.LoanEnd() != "2049-05-31" {
			t.Errorf("loan: got %q %q %q", p.ParentClub(), p.ParentDivision(), p.LoanEnd())
		}
	}
	check(player)
	if player.Reputation() != 7250 || player.ClubReputation() != 8600 || player.WorldReputation() != 6750 {
		t.Errorf("reputations %d %d", player.Reputation(), player.ClubReputation())
	}
	check(FastDeepCopyPlayers([]Player{player})[0])
	protoPlayer, err := player.ToProto(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	back, err := PlayerFromProto(context.Background(), protoPlayer)
	if err != nil {
		t.Fatal(err)
	}
	check(*back)

	without := saveOnlyRow(t, nil, nil)
	if player.Overall() != without.Overall() || player.RawAttrCount() != without.RawAttrCount() {
		t.Errorf("squad columns reached the ratings or the raw attributes")
	}
	bad := saveOnlyRow(t, headers, []string{"30/6/2049", "-1", "101", "x", "0", "1/7/2041", " , ", "", "", "31/5/2049", "10001", "0", "x"})
	if bad.ContractEnd() != "" || bad.ContractDays() != 0 || bad.Condition() != 0 || bad.Sharpness() != 0 || bad.TeamSlot() != 0 ||
		bad.ClubJoinDate() != "" || bad.SecondNationalities() != nil || bad.LoanEnd() != "" || bad.Reputation() != 0 || bad.ClubReputation() != 0 || bad.WorldReputation() != 0 {
		t.Errorf("invalid cells were kept: %+v", bad)
	}
}

func TestDaysWithoutClubColumn(t *testing.T) {
	free := saveOnlyRow(t, []string{"Days Without Club"}, []string{"178"})
	if free.DaysWithoutClub() != 178 || free.ContractDays() != 0 {
		t.Errorf("free for %d days, %d left on a contract", free.DaysWithoutClub(), free.ContractDays())
	}
	if contracted := saveOnlyRow(t, []string{"Contract Days"}, []string{"178"}); contracted.DaysWithoutClub() != 0 {
		t.Errorf("a contracted player is free for %d days", contracted.DaysWithoutClub())
	}
	if _, ok := free.RawAttr("Days Without Club"); ok {
		t.Error("Days Without Club leaked into Attributes")
	}
}

func TestSaveOnlyColumnsAbsentFromOrdinaryImports(t *testing.T) {
	player := saveOnlyRow(t, nil, nil)
	if player.SaveCA() != 0 || player.PA() != 0 || player.Inf() != "" || player.HasHidden() {
		t.Errorf("ordinary import got save-only values: %d %d %q %v", player.SaveCA(), player.PA(), player.Inf(), player.HiddenCopy())
	}
}

func TestSaveOnlyColumnsDropOutOfRangeValues(t *testing.T) {
	player := saveOnlyRow(t,
		[]string{"CA", "PA", "Consistency", "Dirtiness", "Ambition", "Inf"},
		[]string{"201", "-5", "21", "0", "x", "  Wnt  "})
	if player.SaveCA() != 0 || player.PA() != 0 {
		t.Errorf("SaveCA/PA = %d/%d, want 0/0", player.SaveCA(), player.PA())
	}
	if player.HiddenCount() != 0 {
		t.Errorf("HiddenAttributes = %v, want none", player.HiddenCopy())
	}
	if player.Inf() != "Wnt" {
		t.Errorf("Inf = %q, want trimmed Wnt", player.Inf())
	}
}

func TestHiddenAttributesDoNotChangeRatings(t *testing.T) {
	without := saveOnlyRow(t, nil, nil)
	hiddenOnly := saveOnlyRow(t, HiddenAttributeHeaders, allSaveOnlyCells()[2:15])
	if hiddenOnly.HiddenCount() != 13 {
		t.Fatalf("hidden attributes not parsed: %v", hiddenOnly.HiddenCopy())
	}
	if without.Overall() != hiddenOnly.Overall() || without.MBR() != hiddenOnly.MBR() || without.CA() != hiddenOnly.CA() {
		t.Errorf("ratings changed: overall %d/%d, MBR %d/%d, CA %d/%d",
			without.Overall(), hiddenOnly.Overall(), without.MBR(), hiddenOnly.MBR(), without.CA(), hiddenOnly.CA())
	}
	if without.RoleOverallCount() != hiddenOnly.RoleOverallCount() {
		t.Fatal("role overall count changed")
	}
	for i := range without.RoleOveralls() {
		if without.RoleOverallAt(i) != hiddenOnly.RoleOverallAt(i) {
			t.Errorf("role %v changed to %v", without.RoleOverallAt(i), hiddenOnly.RoleOverallAt(i))
		}
	}
}

func TestSaveOnlyFieldsProtoRoundTrip(t *testing.T) {
	player := saveOnlyRow(t, allSaveOnlyHeaders, allSaveOnlyCells())
	protoPlayer, err := player.ToProto(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	back, err := PlayerFromProto(context.Background(), protoPlayer)
	if err != nil {
		t.Fatal(err)
	}
	if back.SaveCA() != 152 || back.PA() != 171 || back.Inf() != "Inj, Loa" || back.HiddenCount() != 13 ||
		back.HiddenValue("Ambition") != 18 {
		t.Errorf("round trip lost save-only fields: %d %d %q %v", back.SaveCA(), back.PA(), back.Inf(), back.HiddenCopy())
	}

	empty := saveOnlyRow(t, nil, nil)
	protoEmpty, _ := empty.ToProto(context.Background())
	backEmpty, _ := PlayerFromProto(context.Background(), protoEmpty)
	if backEmpty.SaveCA() != 0 || backEmpty.HasHidden() || backEmpty.Inf() != "" {
		t.Errorf("an ordinary player gained save-only fields: %+v", backEmpty.HiddenCopy())
	}
}

func TestSaveOnlyFieldsSurviveDeepCopies(t *testing.T) {
	player := saveOnlyRow(t, allSaveOnlyHeaders, allSaveOnlyCells())
	for name, copies := range map[string][]Player{
		"FastDeepCopyPlayers": FastDeepCopyPlayers([]Player{player}),
	} {
		c := copies[0]
		if c.SaveCA() != 152 || c.PA() != 171 || c.Inf() != "Inj, Loa" || c.HiddenCount() != 13 {
			t.Errorf("%s lost save-only fields", name)
			continue
		}
		c.SetHidden("Consistency", 20)
		if player.HiddenValue("Consistency") != 3 {
			t.Errorf("%s shares the HiddenAttributes map with the original", name)
		}
	}
}
