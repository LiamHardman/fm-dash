// Package errors provides centralized error definitions for the FM24 API
package errors

import (
	"errors"
	"fmt"
)

// Common error codes
const ()

// Static error definitions to avoid dynamic error creation (err113)
var (
	ErrFailedToParseAppearances = errors.New("failed to parse appearances")
	ErrInvalidAppearancesFormat = errors.New("invalid appearances format")
	ErrEmptyString              = errors.New("empty string")
	ErrInvalidCharacter         = errors.New("invalid character")
	ErrCannotProcessRow         = errors.New("cannot process row: headers are empty")
	ErrSkippedRowEmpty          = errors.New("skipped row: 'Name' field missing and row appears empty or is likely a non-player row (e.g., header repetition, spacer)")
	ErrSkippedRowNameMissing    = errors.New("skipped row: 'Name' field is missing or empty, but other data present")

	// Configuration errors
	ErrEmptyWeightsFile  = errors.New("loaded weights file is empty")
	ErrConfigInitTimeout = errors.New("configuration initialization timed out")

	ErrServiceNameEmpty        = errors.New("service name cannot be empty")
	ErrCollectorURLEmpty       = errors.New("collector URL cannot be empty")
	ErrInvalidTraceSampleRate  = errors.New("invalid trace sample rate")
	ErrInvalidBatchSize        = errors.New("invalid batch size")
	ErrInvalidMaxQueueSize     = errors.New("invalid max queue size")
	ErrInvalidAttributeWeights = errors.New("invalid attribute weights")

	// Security errors
	ErrFilenameEmpty               = errors.New("filename cannot be empty")
	ErrFilenameTooLong             = errors.New("filename too long (max 255 characters)")
	ErrFilenamePathTraversal       = errors.New("filename contains path traversal sequence")
	ErrFilenameDirectorySeparators = errors.New("filename contains directory separators")
	ErrFilenameNullBytes           = errors.New("filename contains null bytes")
	ErrFilenameInvalidChars        = errors.New("filename contains invalid characters")

	// ID validation errors
	ErrIDEmpty               = errors.New("ID cannot be empty")
	ErrIDTooLong             = errors.New("ID too long")
	ErrIDPathTraversal       = errors.New("ID contains path traversal sequence")
	ErrIDDirectorySeparators = errors.New("ID contains directory separators")
	ErrIDNullBytes           = errors.New("ID contains null bytes")
	ErrIDInvalidChars        = errors.New("ID contains invalid characters")

	// Panic and recovery errors
	ErrPathEscapesBase        = errors.New("path escapes base directory")
	ErrPanicRecoveredNonError = errors.New("panic recovered (non-error value)")

	ErrDatasetNotFound = errors.New("dataset not found")

	ErrS3ClientNotAvailable = errors.New("S3 client not available")

	ErrHandlerPanic = errors.New("handler panic")

	// File processing errors
	ErrInvalidUID      = errors.New("invalid UID")
	ErrInvalidFilePath = errors.New("invalid file path")
	ErrInvalidTeamID   = errors.New("invalid team ID")

	ErrInvalidDatasetID = errors.New("invalid dataset ID")
)

// WrapErrConfigInitTimeout wraps a config initialization timeout error with context
func WrapErrConfigInitTimeout(timeout interface{}) error {
	return fmt.Errorf("%w after %v", ErrConfigInitTimeout, timeout)
}

// WrapErrInvalidTraceSampleRate wraps an invalid trace sample rate error with context
func WrapErrInvalidTraceSampleRate(rate float64) error {
	return fmt.Errorf("%w, got %f", ErrInvalidTraceSampleRate, rate)
}

// WrapErrInvalidBatchSize wraps an invalid batch size error with context
func WrapErrInvalidBatchSize(size int) error {
	return fmt.Errorf("%w, got %d", ErrInvalidBatchSize, size)
}

// WrapErrInvalidMaxQueueSize wraps an invalid max queue size error with context
func WrapErrInvalidMaxQueueSize(size int) error {
	return fmt.Errorf("%w, got %d", ErrInvalidMaxQueueSize, size)
}

// WrapErrInvalidAttributeWeights wraps an invalid attribute weights error with context about
// which category and what was wrong with it.
func WrapErrInvalidAttributeWeights(category, reason string) error {
	return fmt.Errorf("%w for category %q: %s", ErrInvalidAttributeWeights, category, reason)
}

// WrapErrInvalidUID wraps an invalid UID error with context
func WrapErrInvalidUID(uid string, err error) error {
	return fmt.Errorf("%w: %s, error: %v", ErrInvalidUID, uid, err)
}

// WrapErrInvalidFilePath wraps an invalid file path error with context
func WrapErrInvalidFilePath(uid string, err error) error {
	return fmt.Errorf("%w for UID %s: %v", ErrInvalidFilePath, uid, err)
}

// WrapErrInvalidTeamID wraps an invalid team ID error with context
func WrapErrInvalidTeamID(teamID string, err error) error {
	return fmt.Errorf("%w: %s, error: %v", ErrInvalidTeamID, teamID, err)
}

// WrapErrInvalidFilePathForTeamID wraps an invalid file path for team ID error with context
func WrapErrInvalidFilePathForTeamID(teamID string, err error) error {
	return fmt.Errorf("%w for team ID %s: %v", ErrInvalidFilePath, teamID, err)
}

// WrapErrHandlerPanic wraps a handler panic error with context
func WrapErrHandlerPanic(panicValue interface{}) error {
	return fmt.Errorf("%w: %v", ErrHandlerPanic, panicValue)
}

// WrapErrInvalidFilename wraps an invalid filename error with context.
func WrapErrInvalidFilename(err error) error {
	return fmt.Errorf("%w: %v", ErrFilenameInvalidChars, err)
}

// WrapErrFailedToGetAbsPath wraps a failed absolute path error with context.
func WrapErrFailedToGetAbsPath(err error) error {
	return fmt.Errorf("%w: %v", ErrPathEscapesBase, err)
}

// WrapErrDatasetNotFound wraps a dataset not found error with context.
func WrapErrDatasetNotFound(datasetID string) error {
	return fmt.Errorf("%w: %s", ErrDatasetNotFound, datasetID)
}

// WrapErrInvalidDatasetID wraps an invalid dataset ID error with context
func WrapErrInvalidDatasetID(datasetID string, err error) error {
	return fmt.Errorf("%w: %s, error: %v", ErrInvalidDatasetID, datasetID, err)
}

// WrapErrInvalidFilePathForDataset wraps an invalid file path for dataset error with context
func WrapErrInvalidFilePathForDataset(datasetID string, err error) error {
	return fmt.Errorf("%w for dataset %s: %v", ErrInvalidFilePath, datasetID, err)
}

// WrapErrAttributeAndRoleError wraps attribute and role errors with context
func WrapErrAttributeAndRoleError(attrErr, roleErr error) error {
	return fmt.Errorf("attribute error: %w, role error: %w", attrErr, roleErr)
}

// WrapErrSkippedRowNameMissing wraps a skipped row name missing error with context.
func WrapErrSkippedRowNameMissing(cells string) error {
	return fmt.Errorf("%w. First few cells: %s", ErrSkippedRowNameMissing, cells)
}

// WrapErrIDTooLong wraps an ID too long error with context.
func WrapErrIDTooLong(maxLength int) error {
	return fmt.Errorf("%w (max %d characters)", ErrIDTooLong, maxLength)
}

// WrapErrPanicRecoveredNonError wraps a panic recovered non-error value with context
func WrapErrPanicRecoveredNonError(value interface{}) error {
	return fmt.Errorf("%w: %v", ErrPanicRecoveredNonError, value)
}
