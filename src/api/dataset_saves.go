package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
)

// An upload answers the client first and saves its Dataset to storage in the background. This
// file tracks those saves, so that a client can learn how one ended (/api/dataset-status/) and
// so that the server waits for them before it exits (server_lifecycle.go).

const (
	saveStatusPending = "pending" // being saved
	saveStatusSaved   = "saved"   // in storage
	saveStatusFailed  = "failed"  // only in this server's memory: lost when it restarts
	saveStatusPartial = "partial" // a save import's squad, replaced by the full upload
)

// datasetSaveTracker knows every save that is pending or has failed. A saved Dataset has no
// entry: storage itself answers for it. Like the dataset cache, it is per process.
type datasetSaveTracker struct {
	mu      sync.Mutex
	status  map[string]string
	pending int
	idle    chan struct{} // closed when pending returns to zero; nil while there is no waiter
}

var datasetSaves = &datasetSaveTracker{status: map[string]string{}}

// begin records that a save of datasetID is under way. The returned function records how it
// ended, and must be called exactly once.
func (t *datasetSaveTracker) begin(datasetID string) (finish func(err error)) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pending++
	t.status[datasetID] = saveStatusPending
	return func(err error) {
		t.mu.Lock()
		defer t.mu.Unlock()
		if err != nil {
			t.status[datasetID] = saveStatusFailed
		} else {
			delete(t.status, datasetID)
		}
		if t.pending--; t.pending == 0 && t.idle != nil {
			close(t.idle)
			t.idle = nil
		}
	}
}

func (t *datasetSaveTracker) get(datasetID string) (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	status, ok := t.status[datasetID]
	return status, ok
}

// wait blocks until no save is pending, or ctx ends. It returns how many are still pending.
func (t *datasetSaveTracker) wait(ctx context.Context) int {
	t.mu.Lock()
	if t.pending == 0 {
		t.mu.Unlock()
		return 0
	}
	if t.idle == nil {
		t.idle = make(chan struct{})
	}
	idle := t.idle
	t.mu.Unlock()
	select {
	case <-idle:
		return 0
	case <-ctx.Done():
		t.mu.Lock()
		defer t.mu.Unlock()
		return t.pending
	}
}

// datasetStatusHandler serves GET /api/dataset-status/{datasetID}: whether the Dataset is
// safely in storage.
func datasetStatusHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		WriteErrorResponse(w, r, "method_not_allowed", "Only GET method is allowed", nil, http.StatusMethodNotAllowed)
		return
	}
	datasetID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/dataset-status/"), "/")
	if err := validateID(datasetID, 100); err != nil {
		WriteErrorResponse(w, r, "invalid_dataset_id", "A valid dataset ID is required", nil, http.StatusBadRequest)
		return
	}
	status, tracked := datasetSaves.get(datasetID)
	switch {
	case tracked:
	case isPartialDataset(datasetID):
		status = saveStatusPartial
	default:
		ok, err := storageExists(storage, datasetID)
		if err != nil {
			writeDatasetError(w, r, err, "dataset_not_found", "Dataset not found")
			return
		}
		if !ok {
			WriteErrorResponse(w, r, "dataset_not_found", "Dataset not found", nil, http.StatusNotFound)
			return
		}
		status = saveStatusSaved
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	setCORSHeaders(w, r)
	_ = json.NewEncoder(w).Encode(map[string]string{"datasetId": datasetID, "status": status})
}
