package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const leagueTablesJSON = `{"version":1,"leagues":[{"id":7500000,"name":"Bulgarian First League","country":"Bulgaria",
"phases":[[[
{"club":"Montana","all":[2,2,0,0,5,1,6],"home":[1,1,0,0,3,0,3],"away":[1,1,0,0,2,1,3]},
{"club":"Etar","reserves":true,"all":[2,0,0,2,1,5,-3],"home":[1,0,0,1,1,2,0],"away":[1,0,0,1,0,3,0]}
]]]}]}`

func getLeagueTablesJSON(t *testing.T, id string) (*httptest.ResponseRecorder, LeagueTablesDocument) {
	t.Helper()
	recorder := httptest.NewRecorder()
	leagueTablesHandler(recorder, httptest.NewRequest(http.MethodGet, "/api/league-tables/"+id, http.NoBody))
	var doc LeagueTablesDocument
	if recorder.Code == http.StatusOK {
		if err := json.Unmarshal(recorder.Body.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
	}
	return recorder, doc
}

func TestLeagueTablesAreKeptWithTheUpload(t *testing.T) {
	originalStorage, originalConfig := storage, configStorage
	backend := newWaitableStorage()
	storage, configStorage = backend, &localConfigStorage{dir: t.TempDir()}
	t.Cleanup(func() { storage, configStorage = originalStorage, originalConfig })

	upload := func(csv, tables string) string {
		recorder := postSaveImportUpload(t, "save.csv", csv, map[string]string{"echo": "none", "leagueTables": tables})
		if recorder.Code != http.StatusOK {
			t.Fatalf("upload returned %d: %s", recorder.Code, recorder.Body.String())
		}
		var response UploadResponse
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		id := response.DatasetID
		<-backend.stored
		waitForPendingPercentileCalc(id)
		t.Cleanup(func() { removeDuplicateMapping(id); datasetCache.remove(id) })
		return id
	}

	id := upload(saveImportCSV("1;League table player;Montana;First League;Bulgaria;M (C);24"), leagueTablesJSON)
	_, doc := getLeagueTablesJSON(t, id)
	if len(doc.Leagues) != 1 {
		t.Fatalf("got %d leagues, want 1", len(doc.Leagues))
	}
	rows := doc.Leagues[0].Phases[0][0]
	if rows[0].Club != "Montana" || rows[0].All[6] != 6 || !rows[1].Reserves || rows[1].All[6] != -3 {
		t.Errorf("rows changed on the way: %+v", rows)
	}

	// An invalid document never fails the import: the Dataset has no tables.
	id = upload(saveImportCSV("2;Other table player;Etar;First League;Bulgaria;M (C);25"), `{"version":1,`)
	recorder, doc := getLeagueTablesJSON(t, id)
	if recorder.Code != http.StatusOK || doc.Leagues == nil || len(doc.Leagues) != 0 {
		t.Errorf("got %d %s, want no leagues", recorder.Code, recorder.Body.String())
	}
}

func TestLeagueTablesRejectsABadID(t *testing.T) {
	if recorder, _ := getLeagueTablesJSON(t, "../secrets"); recorder.Code != http.StatusBadRequest {
		t.Errorf("got %d, want 400", recorder.Code)
	}
}

func TestParseLeagueTablesRejectsInvalidDocuments(t *testing.T) {
	if _, err := parseLeagueTables(leagueTablesJSON); err != nil {
		t.Fatalf("valid document rejected: %v", err)
	}
	for name, change := range map[string][2]string{
		"another version":  {`"version":1`, `"version":2`},
		"no name":          {"Bulgarian First League", " "},
		"no club":          {"Montana", ""},
		"a short record":   {"[2,2,0,0,5,1,6]", "[2,2,0,0,5,1]"},
		"a negative count": {"[2,2,0,0,5,1,6]", "[2,2,0,0,-5,1,6]"},
		"a wrong sum":      {"[2,2,0,0,5,1,6]", "[3,2,0,0,5,1,6]"},
		"no phases":        {`"phases":[`, `"phases":[],"other":[`},
	} {
		if _, err := parseLeagueTables(strings.Replace(leagueTablesJSON, change[0], change[1], 1)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
