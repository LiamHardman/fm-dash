package main

import (
	"errors"
	"fmt"
)

// Static errors for err113 compliance
var (
	// Protobuf conversion errors
	ErrNilRoleOverallScore = errors.New("nil RoleOverallScore")

	ErrNilPlayer              = errors.New("nil Player")
	ErrNilProtobufPlayer      = errors.New("nil protobuf Player")
	ErrNilDatasetData         = errors.New("nil DatasetData")
	ErrNilProtobufDatasetData = errors.New("nil protobuf DatasetData")

	// Storage errors
	ErrUploadInterrupted = errors.New("the upload stopped before its dataset was saved")
	ErrDatasetsUnsaved   = errors.New("datasets were not saved before the shutdown timeout")
	ErrNotProtobufFormat = errors.New("dataset is not in protobuf format")

	ErrProtobufStorageWrapper = errors.New("failed to create protobuf storage wrapper")
	ErrInvalidProtobufEnv     = errors.New("invalid protobuf environment value")
	ErrConfigValidationFailed = errors.New("configuration validation failed")

	// Serialization errors
	ErrUnsupportedDataType = errors.New("unsupported data type for protobuf serialization")
	ErrInvalidQualityValue = errors.New("invalid quality value")
	ErrSerializationFailed = errors.New("both protobuf and JSON serialization failed")

	// Configuration errors
	ErrInvalidOTELEndpoint = errors.New("invalid OTEL_EXPORTER_OTLP_ENDPOINT")
	ErrInvalidS3Endpoint   = errors.New("invalid S3_ENDPOINT")
	ErrInvalidServiceName  = errors.New("invalid SERVICE_NAME: contains unsafe characters")
)

// WrapErrorf wraps an error with formatted context
func WrapErrorf(err error, format string, args ...interface{}) error {
	message := fmt.Sprintf(format, args...)
	return fmt.Errorf("%s: %w", message, err)
}
