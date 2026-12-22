package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// Everything computed from a Dataset and kept in memCache is stored under a key from
// derivedCacheKey. The key carries the Dataset's generation, which each publication moves on,
// so an entry built from an earlier publication can never be served for a later one: not even
// one whose computation was still running when the new version was published.

var (
	datasetGenerationsMu sync.Mutex
	datasetGenerations   = map[string]uint64{}
)

func datasetGeneration(datasetID string) uint64 {
	datasetGenerationsMu.Lock()
	defer datasetGenerationsMu.Unlock()
	return datasetGenerations[datasetID]
}

func derivedCachePrefix(datasetID string) string { return "derived|" + datasetID + "|" }

// derivedCacheKey is the memCache key of the value called kind, computed with params from the
// current publication of a Dataset under the current rating settings. Take the key before
// loading the Dataset: the reverse order could file old data under a new generation.
func derivedCacheKey(datasetID, kind string, params ...any) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s%d|%s|%s", derivedCachePrefix(datasetID), datasetGeneration(datasetID), currentRatingsVersion(), kind)
	for _, p := range params {
		fmt.Fprintf(&b, "|%q", fmt.Sprint(p))
	}
	return b.String()
}

// invalidateDatasetCache makes every derived value of a Dataset unreachable, and frees them.
func invalidateDatasetCache(datasetID string) {
	datasetGenerationsMu.Lock()
	datasetGenerations[datasetID]++
	datasetGenerationsMu.Unlock()
	deletePrefixFromMemCache(derivedCachePrefix(datasetID))
	LogDebug("Invalidated all cache entries for dataset: %s", sanitizeForLogging(datasetID))
}

// derivedNotModified sets the revalidation headers of a response derived from a Dataset and
// answers 304 when the client already has this version of it. Browsers keep the response but
// ask before each reuse, so a re-imported Dataset shows at once. Call it before computing.
func derivedNotModified(w http.ResponseWriter, r *http.Request, datasetID string) bool {
	h := sha256.New()
	for _, s := range []string{
		listProcessNonce, datasetID, strconv.FormatUint(datasetGeneration(datasetID), 10), currentRatingsVersion(),
		r.URL.Path, r.URL.Query().Encode(), r.Header.Get("Accept"),
	} {
		h.Write([]byte(s))
		h.Write([]byte{0})
	}
	etag := `W/"` + hex.EncodeToString(h.Sum(nil)[:16]) + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Add("Vary", "Accept")
	if !notModified(r, etag) {
		return false
	}
	setCORSHeaders(w, r)
	w.WriteHeader(http.StatusNotModified)
	return true
}
