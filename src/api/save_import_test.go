package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const saveImportCSVHeader = "UID;Name;Club;Division;Based in;Position;Age\n"

func saveImportCSV(rows ...string) string {
	return saveImportCSVHeader + strings.Join(rows, "\n") + "\n"
}

// postSaveImportUpload posts csv to uploadHandler with the given extra form fields, and waits for
// the background work of the upload.
func postSaveImportUpload(t *testing.T, filename, csv string, fields map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for name, value := range fields {
		if err := writer.WriteField(name, value); err != nil {
			t.Fatal(err)
		}
	}
	part, err := writer.CreateFormFile("playerFile", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte(csv)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/upload", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	recorder := httptest.NewRecorder()
	uploadAndWait(t, recorder, req)
	return recorder
}

func decodeUploadBody(t *testing.T, recorder *httptest.ResponseRecorder) map[string]json.RawMessage {
	t.Helper()
	var body map[string]json.RawMessage
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("response is not JSON: %v: %s", err, recorder.Body.String())
	}
	return body
}

func TestSaveImportSquadThenFullReplacesUnderTheSameID(t *testing.T) {
	originalStorage := storage
	backend := newWaitableStorage()
	storage = backend
	t.Cleanup(func() { storage = originalStorage })

	squadCSV := saveImportCSV(
		"1;Squad player A;Managed FC;Premier Division;England;M (C);24",
		"2;Squad player B;Managed FC;Premier Division;England;D (C);27",
	)
	squad := postSaveImportUpload(t, "save-squad.csv", squadCSV, map[string]string{"importPhase": "squad", "echo": "none"})
	if squad.Code != http.StatusOK {
		t.Fatalf("squad upload returned %d: %s", squad.Code, squad.Body.String())
	}
	squadBody := decodeUploadBody(t, squad)
	if _, ok := squadBody["players"]; ok {
		t.Error("echo=none response carries player rows")
	}
	var response UploadResponse
	if err := json.Unmarshal(squad.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	datasetID := response.DatasetID
	t.Cleanup(func() {
		removeDuplicateMapping(datasetID)
		datasetCache.remove(datasetID)
	})
	if response.ReplaceToken == "" {
		t.Fatal("squad upload returned no replace token")
	}
	if players, _, err := GetPlayerData(datasetID); err != nil || len(players) != 2 {
		t.Fatalf("Partial dataset not published: err=%v players=%d", err, len(players))
	}
	select {
	case <-backend.stored:
		t.Fatal("a Partial dataset was persisted")
	case <-time.After(100 * time.Millisecond):
	}

	fullCSV := saveImportCSV(
		"1;Squad player A;Managed FC;Premier Division;England;M (C);24",
		"2;Squad player B;Managed FC;Premier Division;England;D (C);27",
		"3;Rival player;Rival FC;Premier Division;England;ST (C);22",
	)

	// A wrong token is refused and leaves the Partial dataset replaceable.
	wrong := postSaveImportUpload(t, "save.csv", fullCSV, map[string]string{
		"replaceDatasetId": datasetID, "replaceToken": "not-the-token", "echo": "none",
	})
	if wrong.Code != http.StatusConflict {
		t.Fatalf("wrong token returned %d, want 409", wrong.Code)
	}

	full := postSaveImportUpload(t, "save.csv", fullCSV, map[string]string{
		"replaceDatasetId": datasetID, "replaceToken": response.ReplaceToken, "echo": "none",
	})
	if full.Code != http.StatusOK {
		t.Fatalf("full upload returned %d: %s", full.Code, full.Body.String())
	}
	var fullResponse UploadResponse
	if err := json.Unmarshal(full.Body.Bytes(), &fullResponse); err != nil {
		t.Fatal(err)
	}
	if fullResponse.DatasetID != datasetID {
		t.Fatalf("full upload landed on %s, want the Partial dataset %s", fullResponse.DatasetID, datasetID)
	}
	if fullResponse.ReplaceToken != "" {
		t.Error("full upload returned a replace token")
	}
	select {
	case <-backend.stored:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the full dataset to persist")
	}
	waitForPendingPercentileCalc(datasetID)
	if players, _, err := GetPlayerData(datasetID); err != nil || len(players) != 3 {
		t.Fatalf("full dataset not published: err=%v players=%d", err, len(players))
	}

	// The token replaces its dataset once.
	again := postSaveImportUpload(t, "save.csv", fullCSV, map[string]string{
		"replaceDatasetId": datasetID, "replaceToken": response.ReplaceToken,
	})
	if again.Code != http.StatusConflict {
		t.Fatalf("second replace returned %d, want 409", again.Code)
	}
}

func TestSaveImportRejectsSquadThatReplaces(t *testing.T) {
	recorder := postSaveImportUpload(t, "save.csv", saveImportCSV("1;A;B;C;D;M (C);20"), map[string]string{
		"importPhase": "squad", "replaceDatasetId": "x", "replaceToken": "y",
	})
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("got %d, want 400", recorder.Code)
	}
}

func TestPartialDatasetExpires(t *testing.T) {
	token, err := registerPartialDataset("expiring")
	if err != nil {
		t.Fatal(err)
	}
	partialDatasetsMu.Lock()
	entry := partialDatasets["expiring"]
	entry.expires = time.Now().Add(-time.Second)
	partialDatasets["expiring"] = entry
	partialDatasetsMu.Unlock()
	if checkPartialDataset("expiring", token, false) {
		t.Fatal("an expired Partial dataset was accepted")
	}
}

func TestSaveImportTimingsHandler(t *testing.T) {
	post := func(body string) int {
		req := httptest.NewRequest(http.MethodPost, "/api/save-import/timings", strings.NewReader(body))
		recorder := httptest.NewRecorder()
		saveImportTimingsHandler(recorder, req)
		return recorder.Code
	}
	if code := post(`{"outcome":"complete","squadFirst":true,"stages":{"decoding":1234,"bogus":5},"milestones":{"myTeamVisible":9000}}`); code != http.StatusNoContent {
		t.Fatalf("valid report returned %d", code)
	}
	if code := post(`not json`); code != http.StatusBadRequest {
		t.Fatalf("invalid report returned %d", code)
	}

	got := validTimings(map[string]float64{"decoding": 10, "bogus": 1, "stats": -1, "gzip": maxSaveImportTimingMs + 1}, saveImportStages)
	if len(got) != 1 || got["decoding"] != 10 {
		t.Fatalf("validTimings kept %v", got)
	}
}
