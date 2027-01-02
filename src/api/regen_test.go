package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func lookOf(nation, ethnicity, gender string, others ...string) regenLook {
	look := regenLook{nation: nation, otherNations: others}
	look.appearance.setCell("Ethnicity", ethnicity)
	look.appearance.setCell("Gender", gender)
	return look
}

func TestRegenFolders(t *testing.T) {
	for _, test := range []struct {
		look regenLook
		want string
	}{
		// Without looks, as for an HTML or CSV export, the nation decides. Both codes of Bulgaria count.
		{lookOf("BGR", "", ""), "EastBalkan"},
		{lookOf("BUL", "", ""), "EastBalkan"},
		{lookOf("", "", ""), ""},
		{lookOf("FRA", "Northern European", "Male"), "France"},
		{lookOf("FRA", "African/Caribbean", "Male"), "WestAfrica CentralAfrica"},
		{lookOf("FRA", "North African/Middle Eastern", "Male"), "Maghreb"},
		{lookOf("GER", "North African/Middle Eastern", "Male"), "Turkish Mashriq"},
		// The second nation is a better clue than where most families come from.
		{lookOf("FRA", "African/Caribbean", "Male", "ESP", "SEN"), "SahelianAfrica"},
		{lookOf("BRA", "Mixed Race", "Male"), "BrazilMixed"},
		{lookOf("BRA", "East Asian", "Male"), "Japan"},
		{lookOf("AUS", "African/Caribbean", "Male"), "EastAfrica"},
		{lookOf("IDN", "Native Australian", "Male"), "PacificIslanders"},
		// A nation without a code still has the ethnicity.
		{lookOf("", "East Asian", "Male"), "China"},
		{lookOf("ENG", "Northern European", "Female"), "WF/England"},
		{lookOf("AUS", "Northern European", "Female"), "WF/Australia"},
		{lookOf("AUS", "East Asian", "Female"), "WF/China"},
		{lookOf("FRA", "African/Caribbean", "Female"), "WF/African"},
		{lookOf("TGA", "Pacific Islander", "Female"), "WF/Polynesia"},
	} {
		if got := strings.Join(test.look.folders(), " "); got != test.want {
			t.Errorf("%+v: got %q, want %q", test.look, got, test.want)
		}
	}
}

// A nation or ethnicity without a folder silently loses its regen faces, and so does a folder that
// is misspelt in one of the tables.
func TestEveryLookHasRegenFolders(t *testing.T) {
	homes := 0
	for _, nations := range regenHomes {
		homes += len(strings.Fields(nations))
	}
	if homes != len(regenHome) {
		t.Error("a nation has two home folders")
	}
	known := func(folder string) bool {
		return regenHomes[folder] != "" || folder == "Afroamerican"
	}
	for code, country := range FifaCountryCodes {
		if regenHome[code] == "" {
			t.Errorf("%s (%s) has no home folder", code, country)
		}
		for _, ethnicity := range ethnicityTerms {
			folders := lookOf(code, ethnicity.label, "Male").folders()
			if len(folders) == 0 || !slices.ContainsFunc(folders, known) {
				t.Errorf("%s, %s: folders %v", code, ethnicity.label, folders)
			}
			for _, folder := range folders {
				if !known(folder) || regenWomen[folder] == "" {
					t.Errorf("%s, %s: unknown folder %s, or it has no women's folder", code, ethnicity.label, folder)
				}
			}
		}
	}
	for _, folders := range regenShows {
		for _, folder := range folders {
			if !known(folder) {
				t.Errorf("unknown folder %s", folder)
			}
		}
	}
	for ethnicity, elsewhere := range regenElsewhere {
		for key := range elsewhere {
			if key != "" && regenHome[key] == "" && !known(key) {
				t.Errorf("ethnicity %d: unknown nation or folder %s", ethnicity, key)
			}
		}
	}
}

func TestRegenPick(t *testing.T) {
	pack := &regenPack{files: map[string][]string{"A": {"a1", "a2"}, "B": {"b1", "b2", "b3"}}}
	var got []string
	for _, uid := range []string{"10", "11", "12", "13", "14", "15"} {
		folder, name, ok := pack.pick(uid, []string{"A", "missing", "B"})
		if !ok {
			t.Fatal("no face")
		}
		got = append(got, folder+"/"+name)
	}
	if want := "A/a1 A/a2 B/b1 B/b2 B/b3 A/a1"; strings.Join(got, " ") != want {
		t.Errorf("got %v, want %s", got, want)
	}
	if _, _, ok := pack.pick("7", []string{"missing"}); ok {
		t.Error("a face from a folder that is not there")
	}
	if _, _, ok := pack.pick("-7", []string{"A"}); !ok {
		t.Error("no face for a UID that is not a number")
	}
}

func TestFacesHandlerUsesTheLooksInTheDataset(t *testing.T) {
	dir := t.TempDir()
	for _, folder := range []string{"France", "Maghreb", "WF/France"} {
		if err := os.MkdirAll(filepath.Join(dir, folder), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, folder, "1.png"), []byte(folder), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("REGEN_DIR", dir)
	t.Setenv("FACES_DIR", t.TempDir())
	t.Setenv("IMAGE_API_URL", "")
	original := regenFaces
	t.Cleanup(func() { regenFaces = original })
	initRegenCache()

	dataset := uuid.NewString()
	players := []Player{
		newPlayer(PlayerFields{UID: 1, Name: "One", Nationality: "France", NationalityFIFACode: "FRA"}),
		newPlayer(PlayerFields{UID: 2, Name: "Two", Nationality: "France", NationalityFIFACode: "FRA"}),
	}
	players[0].Appearance.setCell("Ethnicity", "North African/Middle Eastern")
	players[1].Appearance.setCell("Gender", "Female")
	SetPlayerData(dataset, players, "£")

	for query, want := range map[string]string{
		"uid=1&nationality=FRA":                            "France",
		"uid=1&nationality=FRA&dataset=" + dataset:         "Maghreb",
		"uid=2&nationality=FRA&dataset=" + dataset:         "WF/France",
		"uid=3&nationality=FRA&dataset=" + dataset:         "France",
		"uid=1&nationality=FRA&dataset=" + "not-a-dataset": "France",
		"uid=1&nationality=XXX":                            "",
	} {
		rec := httptest.NewRecorder()
		facesHandler(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/faces?"+query, http.NoBody))
		if got := rec.Body.String(); (rec.Code == http.StatusOK) != (want != "") || (want != "" && got != want) {
			t.Errorf("%s: status %d, %q; want %q", query, rec.Code, got, want)
		}
	}
}
