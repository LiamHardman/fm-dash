package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
)

func datasetStatus(t *testing.T, id string) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	datasetStatusHandler(rec, httptest.NewRequest(http.MethodGet, "/api/dataset-status/"+id, nil))
	var body struct {
		Status string `json:"status"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec.Code, body.Status
}

// uploadAndWait serves an upload and waits for the work that goes on after the answer (completeUpload).
// Left running, it would use the globals (caches, storage) that the next test replaces.
func uploadAndWait(t *testing.T, w http.ResponseWriter, r *http.Request) {
	t.Helper()
	uploadHandler(w, r)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if pending := datasetSaves.wait(ctx); pending > 0 {
		t.Fatalf("%d uploads are still being saved", pending)
	}
}

func uploadForStatus(t *testing.T, seed uint64) string {
	t.Helper()
	body, contentType := multipartUpload(t, "save.csv.gz", syntheticCSVGz(t, 60, seed))
	req := httptest.NewRequest(http.MethodPost, "/api/upload", body)
	req.Header.Set("Content-Type", contentType)
	rec := httptest.NewRecorder()
	uploadHandler(rec, req)
	var uploaded struct {
		DatasetID string `json:"datasetId"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &uploaded); err != nil || uploaded.DatasetID == "" {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body)
	}
	return uploaded.DatasetID
}

func waitForStatus(t *testing.T, id, want string) {
	t.Helper()
	var status string
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if _, status = datasetStatus(t, id); status == want {
			return
		}
	}
	t.Fatalf("status %q, want %q", status, want)
}

func TestDatasetStatusOfAFailedSave(t *testing.T) {
	backoff, original := datasetPersistBackoff, storage
	datasetPersistBackoff = []time.Duration{time.Millisecond, time.Millisecond}
	storage = &failingObjects{InMemoryStorage: CreateInMemoryStorage(), fail: 1 << 30}
	t.Cleanup(func() { datasetPersistBackoff, storage = backoff, original })
	waitForStatus(t, uploadForStatus(t, 501), saveStatusFailed)
}

func TestDatasetStatusOfASuccessfulSave(t *testing.T) {
	original := storage
	storage = &failingObjects{InMemoryStorage: CreateInMemoryStorage()}
	t.Cleanup(func() { storage = original })
	id := uploadForStatus(t, 502)
	waitForStatus(t, id, saveStatusSaved)
}

func TestDatasetStatusOfOtherDatasets(t *testing.T) {
	id := uuid.NewString()
	if code, _ := datasetStatus(t, id); code != http.StatusNotFound {
		t.Errorf("unknown dataset: %d, want 404", code)
	}
	if _, err := registerPartialDataset(id); err != nil {
		t.Fatal(err)
	}
	if _, status := datasetStatus(t, id); status != saveStatusPartial {
		t.Errorf("status %q, want partial", status)
	}
	if code, _ := datasetStatus(t, "..%2Fetc"); code != http.StatusBadRequest {
		t.Errorf("invalid id: %d, want 400", code)
	}
	original := storage
	t.Cleanup(func() { storage = original })
	storage = &S3Storage{}
	if code, _ := datasetStatus(t, uuid.NewString()); code != http.StatusServiceUnavailable {
		t.Errorf("storage outage: %d, want 503", code)
	}
}
