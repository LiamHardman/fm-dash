package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// A player's month is rated like an import of the same attributes would be.
func TestCareerHistoryMonth(t *testing.T) {
	withTempConfigStorage(t)
	names := slices.Sorted(maps.Keys(progressAttributeCodes))
	if len(names) != 47 {
		t.Fatalf("%d attribute codes, want 47", len(names))
	}
	// Stored values of two months, a year of 12 apart: 10 and then 15 for everything.
	attributes, _ := json.Marshal(names)
	month := func(value int) string {
		return "[" + strings.TrimSuffix(strings.Repeat(fmt.Sprintf("%d,", value), len(names)), ",") + "]"
	}
	months := slices.Repeat([]string{month(75)}, 13)
	months[0] = month(50)
	doc := careerTestProgressDoc(fmt.Sprintf(`{"attributes":%s,"end":"2048-06","players":{"77":[%s]}}`,
		attributes, strings.Join(months, ",")))
	h, err := parseCareerHistory([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if err := storeCareerHistory(careerTestDataset, h); err != nil {
		t.Fatal(err)
	}

	for _, position := range []string{"M (C)", "GK"} {
		imported := func(value string) Player {
			raw := map[string]string{}
			for _, code := range progressAttributeCodes {
				raw[code] = value
			}
			raw["Left Foot"], raw["Right Foot"] = "20", "6"
			player := newPlayer(PlayerFields{UID: 77, Name: "Career player", Position: position}).WithMaps(PlayerMaps{Raw: raw})
			player.SetSaveCA(150)
			player.SetPA(170)
			EnhancePlayerWithCalculations(&player, RoleSetFM27)
			return player
		}
		players := []Player{imported("15")}
		published := publishDataset(careerTestDataset, players, "£", RoleSetFM27, currentRatingsVersion())
		datasetCache.put(published)
		t.Cleanup(func() { datasetCache.remove(careerTestDataset) })

		get := func(path string) *httptest.ResponseRecorder {
			rec := httptest.NewRecorder()
			careerHistoryHandler(rec, httptest.NewRequest(http.MethodGet, "/api/career-history/"+careerTestDataset+"/"+path, nil))
			return rec
		}
		// 5 less on all attributes is 99 less ability (casForPosition), and today's is the save's own.
		abilities := map[string]int{"2047-06": 51, "2048-06": 150}
		for at, value := range map[string]string{"2047-06": "10", "2048-06": "15"} {
			rec := get("77/" + at)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s = %d: %s", at, rec.Code, rec.Body.String())
			}
			var got PlayerMonthResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			want := imported(value)
			if got.SaveCAEstimate != abilities[at] {
				t.Errorf("%s in %s: ability = %d, want %d", position, at, got.SaveCAEstimate, abilities[at])
			}
			if got.Overall != want.Overall() || got.Overall == 0 || got.BestRoleOverall != want.BestRoleOverall() ||
				got.TotalStats != want.TotalStats() || got.PAC != want.PAC() || got.PHY != want.PHY() || got.DIV != want.DIV() {
				t.Errorf("%s in %s = %+v, want the ratings of %+v", position, at, got, want)
			}
			if !reflect.DeepEqual(got.RoleSpecificOveralls, want.RoleOverallsCopy()) ||
				!reflect.DeepEqual(got.OutOfPossessionRoles, want.OutOfPossessionRolesCopy()) {
				t.Errorf("%s in %s: roles differ from those of an import", position, at)
			}
			if !maps.Equal(got.NumericAttributes, want.AttrsCopy()) {
				t.Errorf("%s in %s: attributes = %v", position, at, got.NumericAttributes)
			}
		}
		if players[0].AttrValue("Pas") != 15 {
			t.Error("rating a month changed the published player")
		}
		for path, want := range map[string]int{
			"77/2047-05": http.StatusNotFound, "77/2048-07": http.StatusNotFound, "78/2047-06": http.StatusNotFound,
			"77/2047-13": http.StatusBadRequest, "x/2047-06": http.StatusBadRequest, "77/2047-06/x": http.StatusBadRequest,
		} {
			if rec := get(path); rec.Code != want {
				t.Errorf("GET %s = %d, want %d", path, rec.Code, want)
			}
		}
	}
}
