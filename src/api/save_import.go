package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// A browser .fm save import runs in two phases so the user reaches My Team quickly:
//
//  1. squad: the managed club's players are uploaded as a Partial dataset (importPhase=squad).
//     It is published in memory only (never persisted, never a duplicate-detection target), and
//     the response carries a one-time replace token.
//  2. full: the whole player table is uploaded with replaceDatasetId and replaceToken, and
//     replaces the Partial dataset under the same id, then is persisted as usual.
//
// Like the dataset cache and the pending percentile calculations, the registry is per process:
// the multi-replica deployment's ClientIP session affinity sends both phases to one replica.

// partialDatasetTTL bounds how long a Partial dataset waits for its full upload: a whole-save
// parse takes about a minute, so this is generous.
const partialDatasetTTL = 30 * time.Minute

type partialDataset struct {
	token   string
	expires time.Time
}

var (
	partialDatasetsMu sync.Mutex
	partialDatasets   = map[string]partialDataset{}
)

// registerPartialDataset marks datasetID as a Partial dataset and returns the token its full
// upload must present.
func registerPartialDataset(datasetID string) (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	token := hex.EncodeToString(buf)
	now := time.Now()
	partialDatasetsMu.Lock()
	defer partialDatasetsMu.Unlock()
	for id, entry := range partialDatasets {
		if now.After(entry.expires) {
			delete(partialDatasets, id)
		}
	}
	partialDatasets[datasetID] = partialDataset{token: token, expires: now.Add(partialDatasetTTL)}
	return token, nil
}

// checkPartialDataset reports whether datasetID is a live Partial dataset whose token matches.
// consume also ends it, so a token replaces its dataset once.
func checkPartialDataset(datasetID, token string, consume bool) bool {
	if datasetID == "" || token == "" {
		return false
	}
	partialDatasetsMu.Lock()
	defer partialDatasetsMu.Unlock()
	entry, ok := partialDatasets[datasetID]
	if !ok || time.Now().After(entry.expires) {
		delete(partialDatasets, datasetID)
		return false
	}
	if subtle.ConstantTimeCompare([]byte(entry.token), []byte(token)) != 1 {
		return false
	}
	if consume {
		delete(partialDatasets, datasetID)
	}
	return true
}

// isPartialDataset reports whether datasetID is still a live Partial dataset: only the managed
// club's squad has been uploaded, and the full upload has not replaced it yet.
func isPartialDataset(datasetID string) bool {
	partialDatasetsMu.Lock()
	defer partialDatasetsMu.Unlock()
	entry, ok := partialDatasets[datasetID]
	return ok && time.Now().Before(entry.expires)
}

// saveImportStages and saveImportMilestones are the timing names the client may report:
// a stage is a duration, a milestone the time since the import started.
var (
	saveImportStages = map[string]bool{
		"opening": true, "decompressing": true, "injuries": true, "names": true, "scanning": true,
		"clubs": true, "squad": true, "ranking": true, "decoding": true, "tables": true, "stats": true, "career": true, "exporting": true,
		"gzip": true, "careerGzip": true,
	}
	saveImportMilestones = map[string]bool{
		"squadParsed": true, "squadUploaded": true, "myTeamVisible": true,
		"fullParsed": true, "fullUploaded": true,
	}
)

// maxSaveImportTimingMs rejects nonsense values: no stage of a real import takes an hour.
const maxSaveImportTimingMs = 60 * 60 * 1000

type saveImportTimingsReport struct {
	Stages     map[string]float64 `json:"stages"`
	Milestones map[string]float64 `json:"milestones"`
	Outcome    string             `json:"outcome"` // complete | error | cancelled
	SquadFirst bool               `json:"squadFirst"`
	Players    int                `json:"players"`
	SaveBytes  int64              `json:"saveBytes"`
}

// validTimings keeps the known names with sane values.
func validTimings(in map[string]float64, known map[string]bool) map[string]float64 {
	out := make(map[string]float64, len(in))
	for name, ms := range in {
		if known[name] && ms >= 0 && ms <= maxSaveImportTimingMs {
			out[name] = ms
		}
	}
	return out
}

// saveImportTimingsHandler records the client's timings for one save import (POST
// /api/save-import/timings) as histograms and one log line.
func saveImportTimingsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		WriteErrorResponse(w, r, "method_not_allowed", "Only POST method is allowed", nil, http.StatusMethodNotAllowed)
		return
	}
	var report saveImportTimingsReport
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8*1024)).Decode(&report); err != nil {
		WriteErrorResponse(w, r, "invalid_body", "Invalid timings report", nil, http.StatusBadRequest)
		return
	}
	if report.Outcome != "complete" && report.Outcome != "error" && report.Outcome != "cancelled" {
		report.Outcome = "unknown"
	}
	stages := validTimings(report.Stages, saveImportStages)
	milestones := validTimings(report.Milestones, saveImportMilestones)

	ctx := r.Context()
	common := []attribute.KeyValue{
		attribute.String("outcome", report.Outcome),
		attribute.Bool("squad_first", report.SquadFirst),
	}
	record := func(h metric.Float64Histogram, key string, values map[string]float64) {
		if !otelEnabled || h == nil {
			return
		}
		for name, ms := range values {
			attrs := append([]attribute.KeyValue{attribute.String(key, name)}, common...)
			h.Record(ctx, ms/1000, metric.WithAttributes(attrs...))
		}
	}
	record(saveImportStageDuration, "stage", stages)
	record(saveImportMilestoneTiming, "milestone", milestones)

	logInfo(ctx, "Save import timings",
		"outcome", report.Outcome,
		"squad_first", report.SquadFirst,
		"players", report.Players,
		"save_bytes", report.SaveBytes,
		"stages_ms", stages,
		"milestones_ms", milestones)
	w.WriteHeader(http.StatusNoContent)
}
