package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"go.opentelemetry.io/otel/attribute"
)

// S3Storage provides S3-based storage for datasets. It never falls back to memory: when S3 is
// unreachable its calls fail and readiness (GET /api/ready) reports it, because a memory
// fallback would hold whole Datasets outside the Dataset cache's bound and lose them on restart.
type S3Storage struct {
	client        *minio.Client
	initErr       error // why there is no client
	bucketName    string
	formatCache   map[string]string
	formatCacheMu sync.RWMutex
}

// s3StartupAttempts and s3StartupBackoff bound how long startup waits for the bucket before it
// carries on unready (a background loop keeps trying).
var (
	s3StartupAttempts = 3
	s3StartupBackoff  = time.Second
	s3RetryInterval   = 15 * time.Second
)

// CreateS3Storage creates an S3 storage instance. If the bucket cannot be reached at startup it
// retries a few times, then returns a store that fails readiness while a background loop keeps
// trying to reach (or create) the bucket.
func CreateS3Storage(endpoint, accessKey, secretKey, bucketName string, useSSL bool) *S3Storage {
	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: useSSL,
		Region: "us-east-1", // Set a default region

		Transport: &http.Transport{
			MaxIdleConns:          100,
			MaxIdleConnsPerHost:   20,
			IdleConnTimeout:       90 * time.Second,
			DisableKeepAlives:     false,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
		},
	})
	if err != nil {
		LogWarn("Failed to create S3 client: %v. Storage is unavailable.", err)
		return &S3Storage{initErr: err, bucketName: bucketName}
	}
	s := &S3Storage{client: client, bucketName: bucketName, formatCache: make(map[string]string)}
	for attempt := 1; ; attempt++ {
		err = s.ensureBucket(context.Background())
		if err == nil {
			LogDebug("Successfully connected to S3 at %s with bucket %s", endpoint, bucketName)
			return s
		}
		if attempt >= s3StartupAttempts {
			break
		}
		time.Sleep(s3StartupBackoff * time.Duration(attempt))
	}
	LogWarn("S3 bucket %s is unreachable at startup: %v. The API is not ready until it is reachable.", bucketName, err)
	go func() {
		for {
			time.Sleep(s3RetryInterval)
			if err := s.ensureBucket(context.Background()); err == nil {
				LogInfo("S3 bucket %s is reachable", bucketName)
				return
			}
		}
	}()
	return s
}

// ensureBucket checks the bucket exists, creating it if not.
func (s *S3Storage) ensureBucket(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	exists, err := s.client.BucketExists(ctx, s.bucketName)
	if err != nil {
		return err
	}
	if !exists {
		if err := s.client.MakeBucket(ctx, s.bucketName, minio.MakeBucketOptions{}); err != nil {
			return fmt.Errorf("create bucket %s: %w", s.bucketName, err)
		}
		LogInfo("Created S3 bucket: %s", s.bucketName)
	}
	return nil
}

// unavailable is the error of every call made without a client.
func (s *S3Storage) unavailable() error {
	return fmt.Errorf("S3 storage is unavailable: %w", s.initErr)
}

// ready implements readinessChecker: the bucket answers within 3 s.
func (s *S3Storage) ready(ctx context.Context) error {
	if s.client == nil {
		return s.unavailable()
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	exists, err := s.client.BucketExists(ctx, s.bucketName)
	if err != nil {
		return fmt.Errorf("S3 bucket %s is unreachable: %w", s.bucketName, err)
	}
	if !exists {
		return fmt.Errorf("S3 bucket %s does not exist", s.bucketName)
	}
	return nil
}

// Store is the public synchronous interface
func (s *S3Storage) Store(datasetID string, data DatasetData) error {
	return s.storeSync(datasetID, data)
}

// storeSync performs synchronous storage operation
func (s *S3Storage) storeSync(datasetID string, data DatasetData) error {
	ctx := context.Background()
	ctx, span := StartSpan(ctx, "storage.s3.store")
	defer span.End()

	SetSpanAttributes(ctx,
		attribute.String("dataset.id", datasetID),
		attribute.Int("dataset.player_count", len(data.Players)),
		attribute.String("storage.type", "s3"),
	)

	if s.client == nil {
		return s.unavailable()
	}

	start := time.Now()

	var fileData []byte
	var objectName string
	var contentType string

	if len(data.RawBytes) > 0 {
		fileData = data.RawBytes
		objectName = fmt.Sprintf("%s%s%s", datasetObjectPrefix, datasetID, datasetExtProtobuf)
		contentType = "application/octet-stream"
	} else {
		var err error
		fileData, err = json.Marshal(data)
		if err != nil {
			RecordError(ctx, err, "Failed to marshal dataset data")
			LogWarn("JSON marshal error for dataset %s: %v", sanitizeForLogging(datasetID), err)
			return fmt.Errorf("failed to marshal data: %w", err)
		}
		objectName = fmt.Sprintf("%s%s%s", datasetObjectPrefix, datasetID, datasetExtJSON)
		contentType = "application/json"
	}

	reader := bytes.NewReader(fileData)

	SetSpanAttributes(ctx,
		attribute.String("s3.bucket", s.bucketName),
		attribute.String("s3.object", objectName),
		attribute.Int("data.size_bytes", len(fileData)),
	)

	_, err := s.client.PutObject(ctx, s.bucketName, objectName, reader, int64(len(fileData)), minio.PutObjectOptions{
		ContentType: contentType,
	})
	if err != nil {
		RecordError(ctx, err, "Failed to store to S3")
		return fmt.Errorf("failed to store %s: %w", objectName, err)
	}

	RecordDBOperation(ctx, "store", "s3_datasets", time.Since(start), 1)
	s.setCachedFormat(datasetID, objectName)
	LogDebug("Stored dataset %s to S3", sanitizeForLogging(datasetID))
	return nil
}

// Retrieve is the public synchronous interface
func (s *S3Storage) Retrieve(datasetID string) (DatasetData, error) {
	return s.retrieveSync(datasetID)
}

func (s *S3Storage) cachedFormat(datasetID string) (string, bool) {
	s.formatCacheMu.RLock()
	defer s.formatCacheMu.RUnlock()
	format, ok := s.formatCache[datasetID]
	return format, ok
}

func (s *S3Storage) setCachedFormat(datasetID, objectName string) {
	_, ok := datasetIDFromStorageName(objectName)
	if !ok {
		return
	}
	s.formatCacheMu.Lock()
	defer s.formatCacheMu.Unlock()
	if s.formatCache == nil {
		s.formatCache = make(map[string]string)
	}
	s.formatCache[datasetID] = objectName
}

func (s *S3Storage) clearCachedFormat(datasetID string) {
	s.formatCacheMu.Lock()
	defer s.formatCacheMu.Unlock()
	delete(s.formatCache, datasetID)
}

// getDatasetObject opens the first of datasetID's objects with one of exts that exists.
func (s *S3Storage) getDatasetObject(ctx context.Context, datasetID string, exts []string) (*minio.Object, string, error) {
	objectNames := make([]string, 0, len(exts)+1)
	for _, ext := range exts {
		objectNames = append(objectNames, datasetObjectPrefix+datasetID+ext)
	}

	if cachedObjectName, ok := s.cachedFormat(datasetID); ok && slices.Contains(objectNames, cachedObjectName) {
		objectNames = append([]string{cachedObjectName}, objectNames...)
	}

	var lastErr error
	probeCount := 0
	tried := make(map[string]struct{}, len(objectNames))
	for _, objectName := range objectNames {
		if _, exists := tried[objectName]; exists {
			continue
		}
		tried[objectName] = struct{}{}
		probeCount++

		SetSpanAttributes(ctx,
			attribute.String("s3.bucket", s.bucketName),
			attribute.String("s3.object", objectName),
		)

		object, err := s.client.GetObject(ctx, s.bucketName, objectName, minio.GetObjectOptions{})
		if err != nil {
			lastErr = err
			continue
		}
		if _, statErr := object.Stat(); statErr != nil {
			lastErr = statErr
			if closeErr := object.Close(); closeErr != nil {
				LogWarn("Failed to close missing S3 object: %v", closeErr)
			}
			continue
		}

		s.setCachedFormat(datasetID, objectName)
		SetSpanAttributes(ctx,
			attribute.Int("s3.object_probe_count", probeCount),
			attribute.String("storage.object_format", datasetFormatFromStorageName(objectName)),
		)
		return object, objectName, nil
	}

	s.clearCachedFormat(datasetID)
	SetSpanAttributes(ctx, attribute.Int("s3.object_probe_count", probeCount))
	if lastErr == nil {
		lastErr = fmt.Errorf("dataset %s not found in S3", datasetID)
	}
	return nil, "", lastErr
}

// retrieveSync reads a generic object: a small blob (cache entries), or a legacy Dataset. Datasets
// are read with openDatasetObject, which streams.
func (s *S3Storage) retrieveSync(datasetID string) (DatasetData, error) {
	ctx := context.Background()
	ctx, span := StartSpan(ctx, "storage.s3.retrieve")
	defer span.End()

	SetSpanAttributes(ctx,
		attribute.String("dataset.id", datasetID),
		attribute.String("storage.type", "s3"),
	)

	if s.client == nil {
		return DatasetData{}, s.unavailable()
	}

	start := time.Now()
	object, objectName, err := s.getDatasetObject(ctx, datasetID, legacyDatasetExtensions)
	if err != nil {
		RecordError(ctx, err, "Failed to retrieve from S3")
		return DatasetData{}, err
	}
	defer func() {
		if closeErr := object.Close(); closeErr != nil {
			LogWarn("Failed to close S3 object: %v", closeErr)
		}
	}()
	objectFormat := datasetFormatFromStorageName(objectName)
	SetSpanAttributes(ctx, attribute.String("storage.object_format", objectFormat))

	dataset, err := readGenericObject(object, objectName)
	if err != nil {
		RecordError(ctx, err, "Failed to read S3 object")
		return DatasetData{}, fmt.Errorf("failed to read %s: %w", objectName, err)
	}

	SetSpanAttributes(ctx, attribute.Int("dataset.player_count", len(dataset.Players)))
	RecordDBOperation(ctx, "retrieve", "s3_datasets", time.Since(start), 1)
	LogDebug("Retrieved %s from S3 using %s format", sanitizeForLogging(datasetID), objectFormat)
	return dataset, nil
}

// Delete is the public synchronous interface
func (s *S3Storage) Delete(datasetID string) error {
	return s.deleteSync(datasetID)
}

// deleteSync performs synchronous deletion operation
func (s *S3Storage) deleteSync(datasetID string) error {
	if s.client == nil {
		return s.unavailable()
	}

	ctx := context.Background()

	// Every format the Dataset may be stored in. Removing a missing object is not an error.
	var errs []error
	for _, ext := range datasetFileExtensions {
		name := datasetObjectPrefix + datasetID + ext
		if err := s.client.RemoveObject(ctx, s.bucketName, name, minio.RemoveObjectOptions{}); err != nil {
			errs = append(errs, fmt.Errorf("delete %s: %w", name, err))
		}
	}
	s.clearCachedFormat(datasetID)
	if err := errors.Join(errs...); err != nil {
		return err
	}
	LogDebug("Deleted dataset %s from S3", sanitizeForLogging(datasetID))
	return nil
}

// List returns all dataset IDs stored in S3
func (s *S3Storage) List() ([]string, error) {
	if s.client == nil {
		return nil, s.unavailable()
	}

	ctx := context.Background()
	objectCh := s.client.ListObjects(ctx, s.bucketName, minio.ListObjectsOptions{
		Prefix:    "datasets/",
		Recursive: true,
	})

	var ids []string
	seen := make(map[string]struct{})
	for object := range objectCh {
		if object.Err != nil {
			return nil, fmt.Errorf("list S3 objects: %w", object.Err)
		}

		id, ok := datasetIDFromStorageName(object.Key)
		if ok {
			ids = appendDatasetIDOnce(ids, seen, id)
		}
	}

	LogDebug("Listed %d datasets from S3", len(ids))
	return ids, nil
}

// CleanupOldDatasets removes datasets older than the specified duration from S3
func (s *S3Storage) CleanupOldDatasets(maxAge time.Duration, excludeDatasets []string) error {
	if s.client == nil {
		return s.unavailable()
	}

	ctx := context.Background()
	objectCh := s.client.ListObjects(ctx, s.bucketName, minio.ListObjectsOptions{
		Prefix:    "datasets/",
		Recursive: true,
	})

	cutoffTime := time.Now().Add(-maxAge)
	excludeSet := make(map[string]bool)
	for _, dataset := range excludeDatasets {
		excludeSet[dataset] = true
	}

	var deletedCount int
	for object := range objectCh {
		if object.Err != nil {
			LogWarn("Warning: Error listing S3 objects during cleanup: %v", object.Err)
			continue
		}

		datasetID, ok := datasetIDFromStorageName(object.Key)
		if !ok {
			continue
		}

		// Skip excluded datasets (like demo)
		if excludeSet[datasetID] {
			LogDebug("Skipping cleanup for excluded dataset: %s", sanitizeForLogging(datasetID))
			continue
		}

		// Check if object is older than cutoff time
		if object.LastModified.Before(cutoffTime) {
			LogDebug("Deleting old dataset: %s (last modified: %s)", sanitizeForLogging(datasetID), object.LastModified.Format(time.RFC3339))

			err := s.client.RemoveObject(ctx, s.bucketName, object.Key, minio.RemoveObjectOptions{})
			if err != nil {
				LogWarn("Warning: Failed to delete old dataset %s from S3: %v", sanitizeForLogging(datasetID), err)
				continue
			}

			deletedCount++
		}
	}

	LogDebug("Cleanup completed: deleted %d old datasets from S3", deletedCount)
	return nil
}
