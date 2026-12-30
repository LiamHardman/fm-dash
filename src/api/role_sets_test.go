package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
)

const fm27SaveContext = `{"saveName":"Career","build":"27.2.0+2531741"}`

// roleTestPlayers are a goalkeeper, a centre-back and a forward who plays in two positions.
func roleTestPlayers() []Player {
	attrs := func(base int) map[string]int {
		m := map[string]int{}
		for i, key := range slices.Sorted(func(yield func(string) bool) {
			for key := range fmAttributeKeys {
				if !yield(key) {
					return
				}
			}
		}) {
			m[key] = 1 + (base+i*7)%20
		}
		return m
	}
	return []Player{
		newPlayer(PlayerFields{UID: 1, Name: "Keeper", Position: "GK", ShortPositions: []string{"GK"}, PositionGroups: []string{"Goalkeepers"}}).WithMaps(PlayerMaps{Attrs: attrs(3), Stats: map[string]float64{}}),
		newPlayer(PlayerFields{UID: 2, Name: "Defender", Position: "D (C)", ShortPositions: []string{"DC"}, PositionGroups: []string{"Defenders"}}).WithMaps(PlayerMaps{Attrs: attrs(9), Stats: map[string]float64{}}),
		newPlayer(PlayerFields{UID: 3, Name: "Forward", Position: "AM (R), ST (C)", ShortPositions: []string{"AMR", "ST"}, PositionGroups: []string{"Attackers"}}).WithMaps(PlayerMaps{Attrs: attrs(14), Stats: map[string]float64{}}),
	}
}

func rolesEndIn(roles []RoleOverallScore, suffix string) bool {
	return len(roles) > 0 && !slices.ContainsFunc(roles, func(r RoleOverallScore) bool { return !strings.HasSuffix(r.RoleName, suffix) })
}

// checkRoleSet checks that players are rated on the roles of set.
func checkRoleSet(t *testing.T, where string, players []Player, set RoleSet) {
	t.Helper()
	if len(players) == 0 {
		t.Fatalf("%s: no players", where)
	}
	for i := range players {
		p := &players[i]
		in, out := p.RoleOverallsCopy(), p.OutOfPossessionRolesCopy()
		if set == RoleSetFM27 {
			if !rolesEndIn(in, " - In Possession") || !rolesEndIn(out, outOfPossessionSuffix) {
				t.Errorf("%s: %s is not on FM27 roles: %v, %v", where, p.Name, in, out)
			}
		} else if len(in) == 0 || rolesEndIn(in, " Possession") || out != nil {
			t.Errorf("%s: %s is not on FM24 roles: %v, %v", where, p.Name, in, out)
		}
		if p.BestRoleOverall() != in[0].RoleName {
			t.Errorf("%s: %s: best role %q, want %q", where, p.Name, p.BestRoleOverall(), in[0].RoleName)
		}
		want := CalculateMeanCategoryOverall(in)
		if set == RoleSetFM27 {
			want = bestPositionOverall(in)
		}
		if p.Overall() != want {
			t.Errorf("%s: %s: Overall %d, want %d", where, p.Name, p.Overall(), want)
		}
	}
}

func TestFM27RoleWeights(t *testing.T) {
	if err := EnsureConfigInitialized(configLoadTimeout); err != nil {
		t.Fatal(err)
	}
	weights := roleWeightsOfSet(RoleSetFM27)
	if len(weights) != 119 || len(embeddedFM27RoleWeights()) != 119 {
		t.Fatalf("%d weights, %d built in; want 119", len(weights), len(embeddedFM27RoleWeights()))
	}
	for name, w := range weights {
		parts := strings.Split(name, " - ")
		if len(parts) != 3 || parts[2] != "In Possession" && parts[2] != "Out of Possession" {
			t.Errorf("%q is not position - role - phase", name)
		}
		for key, v := range w {
			if !fmAttributeKeys[key] && key != weakerFootKey || v < 0 || v > 100 {
				t.Errorf("%s: %s = %d", name, key, v)
			}
		}
		// Left and right are rated alike.
		if right := strings.NewReplacer("DL - ", "DR - ", "WBL - ", "WBR - ", "ML - ", "MR - ", "AML - ", "AMR - ").Replace(name); right != name {
			a, _ := json.Marshal(w)
			b, _ := json.Marshal(weights[right])
			if !bytes.Equal(a, b) {
				t.Errorf("%s and %s differ", name, right)
			}
		}
	}
	names := roleNamesOfSet(RoleSetFM27)
	if len(names) != 67 || slices.ContainsFunc(names, func(n string) bool { return strings.HasSuffix(n, outOfPossessionSuffix) }) {
		t.Errorf("the roles to filter by are %d, want the 67 in possession", len(names))
	}
	// Every position rated on FM24 roles has FM27 roles for both phases.
	for position := range roleIndexOf(RoleSetFM24) {
		roles := roleIndexOf(RoleSetFM27)[position]
		if roles == nil || len(roles.inPossession) == 0 || len(roles.outOfPossession) == 0 {
			t.Errorf("%s lacks FM27 roles", position)
		}
	}
}

func TestRoleSetOfSave(t *testing.T) {
	for build, want := range map[string]RoleSet{"27.0.0+2493426": RoleSetFM27, "27.2.0": RoleSetFM27, "": RoleSetFM24, "26.1.0": RoleSetFM24, "270.1": RoleSetFM24} {
		if got := roleSetOfSave(&SaveContext{Build: build}); got != want {
			t.Errorf("build %q: %s, want %s", build, got, want)
		}
	}
	if got := roleSetOfSave(nil); got != RoleSetFM24 {
		t.Errorf("no save context: %s", got)
	}
}

func TestOutOfPossessionRolesDoNotCount(t *testing.T) {
	players := roleTestPlayers()
	for i := range players {
		EnhancePlayerWithCalculations(&players[i], RoleSetFM27)
	}
	checkRoleSet(t, "enhanced", players, RoleSetFM27)
	overalls := []int{players[0].Overall(), players[1].Overall(), players[2].Overall()}
	for i := range players {
		recalculateRatingFields(&players[i], RoleSetFM27)
	}
	checkRoleSet(t, "recalculated", players, RoleSetFM27)
	if again := []int{players[0].Overall(), players[1].Overall(), players[2].Overall()}; !slices.Equal(overalls, again) {
		t.Errorf("recalculating changed Overall from %v to %v", overalls, again)
	}
	// Rating a player on FM24 roles again leaves nothing of the FM27 ones.
	recalculateRatingFields(&players[2], RoleSetFM24)
	checkRoleSet(t, "back on FM24", players[2:], RoleSetFM24)
}

func TestRoleSetSurvivesStorageAndRebuild(t *testing.T) {
	withTempConfigStorage(t)
	originalStorage := storage
	storage = CreateInMemoryStorage()
	t.Cleanup(func() { storage = originalStorage })
	ctx := context.Background()

	id := uuid.NewString()
	ds := publishOwnedPlayers(id, roleTestPlayers(), "£", RoleSetFM27)
	t.Cleanup(func() { datasetCache.remove(id) })
	// publishOwnedPlayers only rates players without numeric attributes.
	ds = rebuildRatingsLayer(ds, ds.RatingsVersion)
	checkRoleSet(t, "rebuilt", ds.Players, RoleSetFM27)
	if err := StoreDataset(ctx, ds); err != nil {
		t.Fatal(err)
	}
	opened, err := OpenDataset(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	checkRoleSet(t, "opened", opened.Players, RoleSetFM27)
	assertSamePlayers(t, ds.Players, opened.Players)

	stale := *ds
	stale.RatingsVersion = "stale"
	if err := StoreDataset(ctx, &stale); err != nil {
		t.Fatal(err)
	}
	if opened, err = OpenDataset(ctx, id); err != nil {
		t.Fatal(err)
	}
	if opened.RoleSet != RoleSetFM27 {
		t.Errorf("the role set is %q", opened.RoleSet)
	}
	checkRoleSet(t, "opened under other settings", opened.Players, RoleSetFM27)
}

// A Dataset stored before role sets were recorded gets that of its Save context.
func TestUnrecordedRoleSetFollowsTheSaveContext(t *testing.T) {
	withTempConfigStorage(t)
	originalStorage := storage
	storage = CreateInMemoryStorage()
	t.Cleanup(func() { storage = originalStorage })
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		save *SaveContext
		want RoleSet
	}{
		{"an FM27 save", &SaveContext{Build: "27.0.0+2493426"}, RoleSetFM27},
		{"a save context without a build", &SaveContext{SaveName: "S"}, RoleSetFM24},
		{"an export", nil, RoleSetFM24},
	} {
		id := uuid.NewString()
		old := rebuildRatingsLayer(publishDataset(id, roleTestPlayers(), "£", RoleSetFM24, ""), currentRatingsVersion())
		old.RoleSet = ""
		if err := StoreDataset(ctx, old); err != nil {
			t.Fatal(err)
		}
		if tc.save != nil {
			if err := storeSaveContext(id, tc.save); err != nil {
				t.Fatal(err)
			}
		}
		opened, err := OpenDataset(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if opened.RoleSet != tc.want {
			t.Errorf("%s: role set %q, want %q", tc.name, opened.RoleSet, tc.want)
		}
		checkRoleSet(t, tc.name, opened.Players, tc.want)
	}
}

func TestImportsPickTheirRoleSet(t *testing.T) {
	withTempConfigStorage(t)
	originalStorage := storage
	backend := newWaitableStorage()
	storage = backend
	t.Cleanup(func() { storage = originalStorage })
	csv := saveImportCSV("71;Role A;FC;First League;England;M (C);24", "72;Role B;FC;First League;England;D (C);27")
	upload := func(fields map[string]string) UploadResponse {
		t.Helper()
		w := postSaveImportUpload(t, "roles.csv", csv, fields)
		if w.Code != http.StatusOK {
			t.Fatalf("upload: %d %s", w.Code, w.Body)
		}
		var response UploadResponse
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { removeDuplicateMapping(response.DatasetID); datasetCache.remove(response.DatasetID) })
		return response
	}
	check := func(where, id string, want RoleSet) {
		t.Helper()
		ds, err := GetDatasetContext(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if ds.RoleSet != want {
			t.Errorf("%s: role set %q, want %q", where, ds.RoleSet, want)
		}
		checkRoleSet(t, where, ds.Players, want)
	}

	squad := upload(map[string]string{"importPhase": "squad", "echo": "none", "saveContext": fm27SaveContext})
	check("squad phase", squad.DatasetID, RoleSetFM27)
	if !strings.Contains(strings.Join(squad.Roles, "|"), "In Possession") || strings.Contains(strings.Join(squad.Roles, "|"), "Out of Possession") {
		t.Errorf("the roles to filter by are %v", squad.Roles)
	}
	whole := upload(map[string]string{"echo": "none", "saveContext": fm27SaveContext, "replaceDatasetId": squad.DatasetID, "replaceToken": squad.ReplaceToken})
	if whole.DatasetID != squad.DatasetID {
		t.Fatal("the whole import did not replace the squad")
	}
	check("whole save", whole.DatasetID, RoleSetFM27)
	waitForPendingPercentileCalc(whole.DatasetID)
	check("whole save with percentiles", whole.DatasetID, RoleSetFM27)
	<-backend.stored
	waitFor(t, func() bool { return hasDuplicateMapping(whole.DatasetID) })

	// The same bytes as a plain file are an export: they get a Dataset of their own.
	file := upload(map[string]string{"echo": "none"})
	if file.DatasetID == whole.DatasetID {
		t.Error("an export was answered with the save's Dataset")
	}
	check("export", file.DatasetID, RoleSetFM24)
	waitForPendingPercentileCalc(file.DatasetID)
	<-backend.stored
}

func TestRolesAndWeightsFollowTheDataset(t *testing.T) {
	id, export := uuid.NewString(), uuid.NewString()
	ds := publishDataset(id, roleTestPlayers(), "£", RoleSetFM27, currentRatingsVersion())
	datasetCache.put(rebuildRatingsLayer(ds, ds.RatingsVersion))
	publishPlayers(export, roleTestPlayers(), "£")
	t.Cleanup(func() { datasetCache.remove(id); datasetCache.remove(export) })

	roles := func(query string) []string {
		w := httptest.NewRecorder()
		cachedRolesHandler(w, httptest.NewRequest(http.MethodGet, "/api/roles"+query, nil))
		var names []string
		if err := json.Unmarshal(w.Body.Bytes(), &names); err != nil {
			t.Fatalf("%s: %v: %s", query, err, w.Body)
		}
		return names
	}
	for range 2 { // computed, then cached
		if got := roles("?datasetId=" + id); len(got) != 67 || !strings.HasSuffix(got[0], " - In Possession") {
			t.Errorf("%d roles for an FM27 Dataset: %v", len(got), got)
		}
		for _, query := range []string{"", "?datasetId=" + export} {
			if got := roles(query); len(got) != len(roleWeightsOfSet(RoleSetFM24)) || strings.HasSuffix(got[0], " Possession") {
				t.Errorf("%d roles for %q", len(got), query)
			}
		}
	}

	published, err := GetDatasetContext(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	p := &published.Players[1]
	if got, want := len(roleWeightsOf(p)), len(p.RoleOverallsCopy())+len(p.OutOfPossessionRolesCopy()); got != want || want == 0 {
		t.Errorf("weights for %d roles, want %d", got, want)
	}

	// Lists leave the roles out of possession out; a player's details have them.
	list, err := newRowEncoder(playerList{players: published.Players}, defaultRawFormats).chunk(context.Background(), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(list, []byte("Out of Possession")) || !bytes.Contains(list, []byte("In Possession")) {
		t.Error("a list row should have only the roles in possession")
	}
	details := httptest.NewRecorder()
	fullPlayerStatsHandler(details, httptest.NewRequest(http.MethodGet, "/api/fullplayerstats/"+id+"/2", nil))
	if body := strings.ReplaceAll(details.Body.String(), `\"`, `"`); !strings.Contains(body, `"outOfPossessionRoles":[{"roleName":"DC - `) {
		t.Errorf("the details lack the roles out of possession: %d %s", details.Code, details.Body)
	}
}

func TestOutOfPossessionRolesInProtobuf(t *testing.T) {
	players := roleTestPlayers()
	for i, set := range []RoleSet{RoleSetFM27, RoleSetFM24} {
		p := players[i]
		EnhancePlayerWithCalculations(&p, set)
		message, err := p.ToProto(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		back, err := playerFromProto(context.Background(), message, defaultRawFormats)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(p.OutOfPossessionRolesCopy(), back.OutOfPossessionRolesCopy()) {
			t.Errorf("%s: %v came back as %v", set, p.OutOfPossessionRolesCopy(), back.OutOfPossessionRolesCopy())
		}
	}
}

func TestCLIRoleSets(t *testing.T) {
	dir := t.TempDir()
	contextPath := filepath.Join(dir, "save-context.json")
	if err := atomicConfigWrite(contextPath, []byte(fm27SaveContext)); err != nil {
		t.Fatal(err)
	}
	read := func(e cliEnvelope) cliDataset {
		t.Helper()
		data, _ := json.Marshal(e.Data)
		var d cliDataset
		if err := json.Unmarshal(data, &d); err != nil {
			t.Fatal(err)
		}
		return d
	}
	for _, tc := range []struct {
		flags []string
		want  RoleSet
	}{{nil, RoleSetFM24}, {[]string{"--save-context", contextPath}, RoleSetFM27}} {
		code, e, _ := runTestCLI(t, "", append([]string{"datasets", "import", "testdata/cli/players.csv", "--workspace", dir}, tc.flags...)...)
		if code != 0 {
			t.Fatalf("import: %+v", e)
		}
		d := read(e)
		checkRoleSet(t, "imported", d.Result.Players, tc.want)
		code, e, _ = runTestCLI(t, "", "ratings", "recalculate", "--dataset", d.ID, "--workspace", dir)
		if code != 0 {
			t.Fatalf("recalculate: %+v", e)
		}
		checkRoleSet(t, "recalculated", read(e).Result.Players, tc.want)
	}
}

func TestFM27OverallOfAnEliteForward(t *testing.T) {
	if err := EnsureConfigInitialized(configLoadTimeout); err != nil {
		t.Fatal(err)
	}
	forward := map[string]int{
		"Cor": 14, "Cro": 15, "Dri": 17, "Fin": 19, "Fir": 18, "Fre": 12, "Hea": 10, "Lon": 15, "Mar": 4, "Pas": 16,
		"Pen": 18, "Tck": 4, "Tec": 17, "Agg": 6, "Ant": 16, "Bra": 12, "Cmp": 17, "Cnt": 15, "Dec": 15, "Det": 18,
		"Fla": 18, "Ldr": 13, "OtB": 16, "Pos": 4, "Tea": 8, "Vis": 15, "Wor": 13, "Acc": 20, "Agi": 16, "Bal": 17,
		"Jum": 8, "Nat": 15, "Pac": 19, "Sta": 15, "Str": 12, "Left Foot": 14, "Right Foot": 20,
	}
	// As an import does, from the text of an export.
	overall := func(position, changed string, by int) int {
		raw := map[string]string{}
		for key, value := range forward {
			raw[key] = strconv.Itoa(value)
		}
		if value, ok := forward[changed]; ok {
			raw[changed] = strconv.Itoa(value + by)
		}
		player := newPlayer(PlayerFields{Position: position}).WithMaps(PlayerMaps{Raw: raw})
		EnhancePlayerWithCalculations(&player, RoleSetFM27)
		imported := player.Overall()
		if recalculateRatingFields(&player, RoleSetFM27); player.Overall() != imported {
			t.Errorf("rated %d on import and %d again", imported, player.Overall())
		}
		return imported
	}
	if got := overall("AM (L), ST (C)", "Fin", 0); got < 88 || got > 92 {
		t.Errorf("Overall %d, want about 90", got)
	}
	striker := overall("ST (C)", "Fin", 0)
	if got := overall("ST (C)", "Tck", 10); got-striker > 1 {
		t.Errorf("10 more Tackling moves a striker from %d to %d", striker, got)
	}
	if got := overall("ST (C)", "Fin", -8); striker-got < 3 {
		t.Errorf("8 less Finishing moves a striker from %d to %d", striker, got)
	}
	if got := overall("D (C), ST (C)", "Fin", 0); got != striker {
		t.Errorf("also playing in defence moves a striker from %d to %d", striker, got)
	}
	if got := overall("ST (C)", "Left Foot", -10); striker-got < 2 {
		t.Errorf("a much weaker left foot moves a striker from %d to %d", striker, got)
	}
	if got := overall("ST (C)", "Right Foot", -3); got != striker {
		t.Errorf("a weaker strong foot moves a striker from %d to %d", striker, got)
	}
	// An export without feet rates players on the rest.
	delete(forward, "Left Foot")
	if got := overall("ST (C)", "Fin", 0); got < striker-2 || got > striker+3 {
		t.Errorf("without a known left foot a striker moves from %d to %d", striker, got)
	}
	for position := range roleIndexOf(RoleSetFM27) {
		if fm27PositionScales[position] == 0 {
			t.Errorf("%s has no scale", position)
		}
	}
}

func TestBestPositionOverall(t *testing.T) {
	roles := []RoleOverallScore{
		{RoleName: "ST - Poacher - In Possession", Score: 81}, {RoleName: "ST - Target Forward - In Possession", Score: 78},
		{RoleName: "DC - Centre-Back - In Possession", Score: 40},
	}
	if got := bestPositionOverall(roles); got != 80 { // 79.5, rounded
		t.Errorf("got %d, want 80", got)
	}
	if got := bestPositionOverall(nil); got != 0 {
		t.Errorf("without roles: %d, want 0", got)
	}
}
