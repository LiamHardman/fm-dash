package main

import (
	"context"
	"errors"
	"os"

	"github.com/minio/minio-go/v7"
)

// datasetExistenceChecker is implemented by backends that can tell whether a Dataset is
// stored without reading it.
type datasetExistenceChecker interface {
	Exists(datasetID string) (bool, error)
}

// storageExists reports whether s holds datasetID. Backends without Exists fall back to a
// full Retrieve.
func storageExists(s StorageInterface, datasetID string) (bool, error) {
	if s == nil {
		return false, nil
	}
	if c, ok := s.(datasetExistenceChecker); ok {
		return c.Exists(datasetID)
	}
	_, err := s.Retrieve(datasetID)
	return err == nil, nil
}

// DatasetExists reports whether a Dataset is cached or stored, without loading its players.
func DatasetExists(datasetID string) bool {
	if datasetCache.peek(datasetID) != nil {
		return true
	}
	ok, err := storageExists(storage, datasetID)
	if err != nil {
		LogWarn("Existence check for dataset %s failed: %v", sanitizeForLogging(datasetID), err)
		return false
	}
	return ok
}

// Exists implements datasetExistenceChecker.
func (s *InMemoryStorage) Exists(datasetID string) (bool, error) {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	_, ok := s.data[datasetID]
	return ok, nil
}

// Exists implements datasetExistenceChecker.
func (s *LocalFileStorage) Exists(datasetID string) (bool, error) {
	if err := validateID(datasetID, 100); err != nil {
		return false, err
	}
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	for _, ext := range datasetFileExtensions {
		name, err := validateAndJoinPath(s.datasetDir, datasetID+ext)
		if err != nil {
			return false, err
		}
		if _, err := os.Stat(name); err == nil {
			return true, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
	}
	return false, nil
}

// Exists implements datasetExistenceChecker.
func (s *HybridStorage) Exists(datasetID string) (bool, error) {
	if ok, err := storageExists(s.memory, datasetID); err == nil && ok {
		return true, nil
	}
	return storageExists(s.local, datasetID)
}

// Exists implements datasetExistenceChecker.
func (s *ProtobufStorage) Exists(datasetID string) (bool, error) {
	return storageExists(s.backend, datasetID)
}

// Exists implements datasetExistenceChecker: a stat of each object name the Dataset may have.
func (s *S3Storage) Exists(datasetID string) (bool, error) {
	if s.client == nil {
		return false, s.unavailable()
	}
	ctx := context.Background()
	for _, ext := range datasetFileExtensions {
		name := datasetObjectPrefix + datasetID + ext
		_, err := s.client.StatObject(ctx, s.bucketName, name, minio.StatObjectOptions{})
		if err == nil {
			return true, nil
		}
		if minio.ToErrorResponse(err).Code != "NoSuchKey" {
			return false, err
		}
	}
	return false, nil
}
