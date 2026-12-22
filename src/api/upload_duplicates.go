package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sync"
)

// FileHashToDatasetMap stores the mapping of file content hashes to dataset IDs
var fileHashToDatasetMap = make(map[string]string)

var hashMapMutex sync.RWMutex

func calculateFileHash(content []byte) string {
	hash := sha256.Sum256(content)
	return hex.EncodeToString(hash[:])
}

func checkForDuplicateUpload(fileHash string) (string, bool) {
	hashMapMutex.RLock()
	defer hashMapMutex.RUnlock()
	datasetID, exists := fileHashToDatasetMap[fileHash]
	return datasetID, exists
}

func storeDuplicateMapping(fileHash, datasetID string) {
	hashMapMutex.Lock()
	defer hashMapMutex.Unlock()
	fileHashToDatasetMap[fileHash] = datasetID
}

// persistUploadedDataset persists a freshly uploaded Dataset, then records its file hash for
// duplicate detection: only a persisted Dataset may be found by a later upload of the same file.
func persistUploadedDataset(ctx context.Context, ds *Dataset, fileHash string) error {
	if err := StoreDataset(ctx, ds); err != nil {
		LogWarn("Dataset %s was not persisted; it lives only in memory: %v", sanitizeForLogging(ds.ID), err)
		return err
	}
	storeDuplicateMapping(fileHash, ds.ID)
	return nil
}

func removeDuplicateMapping(datasetID string) {
	hashMapMutex.Lock()
	defer hashMapMutex.Unlock()
	// Find and remove the mapping by dataset ID
	for hash, id := range fileHashToDatasetMap {
		if id == datasetID {
			delete(fileHashToDatasetMap, hash)
			break
		}
	}
}

func cleanupStaleDuplicateMappings() {
	// Step 1: snapshot the map under a read lock so we never hold any lock
	// while doing disk / memory I/O in GetPlayerData below.  Holding a write
	// lock across those calls blocked every concurrent upload for the entire
	// cleanup duration and could cause live-lock under load.
	hashMapMutex.RLock()
	snapshot := make(map[string]string, len(fileHashToDatasetMap))
	for hash, id := range fileHashToDatasetMap {
		snapshot[hash] = id
	}
	hashMapMutex.RUnlock()

	// Step 2: check dataset existence outside any lock, without loading any Dataset.
	var staleMappings []string
	for hash, datasetID := range snapshot {
		if !DatasetExists(datasetID) {
			staleMappings = append(staleMappings, hash)
		}
	}

	if len(staleMappings) == 0 {
		return
	}

	// Step 3: delete stale entries under a write lock.
	hashMapMutex.Lock()
	for _, hash := range staleMappings {
		delete(fileHashToDatasetMap, hash)
	}
	hashMapMutex.Unlock()

	logInfo(context.Background(), "Cleaned up %d stale duplicate mappings", len(staleMappings))
}
