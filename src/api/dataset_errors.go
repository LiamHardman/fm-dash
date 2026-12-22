package main

import (
	"context"
	"errors"
	"net/http"

	apperrors "api/errors"

	"github.com/minio/minio-go/v7"
)

// datasetMissing reports whether err means the Dataset does not exist (or its id can name none),
// as opposed to storage failing.
func datasetMissing(err error) bool {
	return errors.Is(err, apperrors.ErrDatasetNotFound) ||
		errors.Is(err, apperrors.ErrInvalidDatasetID) ||
		minio.ToErrorResponse(err).Code == "NoSuchKey"
}

// writeDatasetError answers a request whose Dataset could not be loaded: 404 with code and
// message when it does not exist, 503 when storage is unavailable, so a client can tell "gone"
// from "try again".
func writeDatasetError(w http.ResponseWriter, r *http.Request, err error, code, message string) {
	if datasetMissing(err) {
		WriteErrorResponse(w, r, code, message, nil, http.StatusNotFound)
		return
	}
	if !errors.Is(err, context.Canceled) {
		logError(r.Context(), "Dataset storage unavailable", "error", err)
	}
	w.Header().Set("Retry-After", "5")
	WriteErrorResponse(w, r, "storage_unavailable", storageUnavailableMessage, nil, http.StatusServiceUnavailable)
}

const storageUnavailableMessage = "Storage is temporarily unavailable. Please try again shortly."

// datasetLLMError is writeDatasetError for the LLM features, which report an llmError.
func datasetLLMError(err error) *llmError {
	if datasetMissing(err) {
		return &llmError{http.StatusNotFound, "dataset not found"}
	}
	return &llmError{http.StatusServiceUnavailable, storageUnavailableMessage}
}
