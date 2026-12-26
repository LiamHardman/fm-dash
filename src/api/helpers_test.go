package main

import (
	"api/proto"
	"container/list"
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
)

var (
	ErrWorkerRequestFailed         = errors.New("worker request failed")
	ErrPlayersRequestFailed        = errors.New("players request failed")
	ErrLeaguesRequestFailed        = errors.New("leagues request failed")
	ErrFilteredRequestFailed       = errors.New("filtered request failed")
	ErrNilProtobufRoleOverallScore = errors.New("nil protobuf RoleOverallScore")
	ErrStorageFailure              = errors.New("simulated storage failure")
	ErrRetrievalFailure            = errors.New("simulated retrieval failure")
	ErrDeletionFailure             = errors.New("simulated deletion failure")
	ErrListFailure                 = errors.New("simulated list failure")
)

// Helpers used only by tests.

// FastDeepCopyPlayers creates an optimized deep copy that's safe but much faster than deepCopyPlayers
// This avoids the COW race conditions while being significantly more efficient
func FastDeepCopyPlayers(players []Player) []Player {
	if len(players) == 0 {
		return nil
	}

	// Pre-allocate result slice
	result := make([]Player, len(players))

	// Use worker goroutines for parallel copying of large datasets
	if len(players) > 1000 {
		return fastDeepCopyParallel(players)
	}

	// For smaller datasets, use optimized sequential copy
	for i := range players {
		result[i] = fastDeepCopyPlayer(&players[i])
	}

	return result
}

// fastDeepCopyParallel uses goroutines to copy players in parallel for large datasets
func fastDeepCopyParallel(players []Player) []Player {
	result := make([]Player, len(players))

	// Calculate optimal chunk size based on CPU cores and data size
	numWorkers := Min(8, (len(players)/500)+1) // Adaptive worker count
	chunkSize := (len(players) + numWorkers - 1) / numWorkers

	var wg sync.WaitGroup
	wg.Add(numWorkers)

	for i := 0; i < numWorkers; i++ {
		start := i * chunkSize
		end := Min(start+chunkSize, len(players))

		go func(start, end int) {
			defer wg.Done()
			for j := start; j < end; j++ {
				result[j] = fastDeepCopyPlayer(&players[j])
			}
		}(start, end)
	}

	wg.Wait()
	return result
}

// waitForPendingPercentileCalc blocks until the in-progress background calculation
// for datasetID finishes, or until the timeout elapses. Returns true if the
// calculation completed (caller should reload player data), false on timeout.
func waitForPendingPercentileCalc(datasetID string) bool {
	val, ok := pendingPercentileCalcs.Load(datasetID)
	if !ok {
		return false
	}
	doneCh := val.(chan struct{})
	select {
	case <-doneCh:
		return true
	case <-time.After(60 * time.Second):
		return false
	}
}

// Attr implements attrSource.
func (m attrMap) Attr(key string) (int, bool) {
	v, ok := m[key]
	return v, ok
}

// AttrCount implements attrSource.
func (m attrMap) AttrCount() int { return len(m) }

// ptrTo returns a pointer to a copy of v (for building *Player literals with WithMaps).
func ptrTo[T any](v T) *T { return &v }

// deleteSaveContext drops a deleted Dataset's Save context; a missing one is not an error.
func deleteSaveContext(datasetID string) {
	if configStorage == nil {
		return
	}
	if err := configStorage.DeleteConfig(saveContextStorageKey(datasetID)); err != nil {
		LogDebug("save-context: delete for dataset %s: %v", sanitizeForLogging(datasetID), err)
	}
}

// retrieveProtobufBytes retrieves raw protobuf bytes by decoding from the special dataset
func (s *ProtobufStorage) retrieveProtobufBytes(ctx context.Context, datasetID string) ([]byte, error) {
	dataset, err := s.backend.Retrieve(datasetID)
	if err != nil {
		return nil, err
	}
	return protobufBytesFromDataset(ctx, datasetID, dataset)
}

// ParseFMSave decompresses an .fm save file and scans a window near the start of the
// decompressed archive for length-prefixed ASCII strings (u32 LE length + raw ASCII bytes, no
// terminator) -- the only confirmed decoding primitive for this undocumented, proprietary
// format (see .scratch/fm-save-parsing/map.md). There is no known record schema, so results are
// an ordered list of whatever plausible strings were found, not a fixed set of named fields.
func ParseFMSave(r io.Reader) (*FMSaveInfo, error) {
	inspection, err := inspectFMSaveReader(r)
	if err != nil {
		return nil, err
	}
	return &FMSaveInfo{Fields: inspection.Fields}, nil
}

// DeletePlayerData removes a dataset from storage and cleans up caches
func DeletePlayerData(datasetID string) {
	// Call the existing DeleteDataset function
	_ = DeleteDataset(datasetID)

	// Also clean up any format-aware cache entries
	cacheKey := "players:" + datasetID
	DeleteAllFormatVariants(cacheKey)
}

// DeleteDataset deletes player data using the storage interface
func DeleteDataset(datasetID string) error {
	err := storage.Delete(datasetID)
	if err != nil {
		return err
	}

	// Drop the cached Dataset too, or a deleted Dataset keeps being served until evicted.
	datasetCache.remove(datasetID)

	// Remove the duplicate mapping after successful deletion
	removeDuplicateMapping(datasetID)
	deleteSaveContext(datasetID)
	deleteCareerHistory(datasetID)

	return nil
}

// ListDatasets lists all available dataset IDs
func ListDatasets() ([]string, error) {
	return storage.List()
}

// GetDataset returns the published Dataset for datasetID, shared with every other reader and
// read-only (see Dataset). Its rating fields follow the current rating settings: a cached
// Dataset computed under older settings is rebuilt once (copy-on-write) and republished.
// Concurrent loads or rebuilds of the same Dataset run once.
func GetDataset(datasetID string) (*Dataset, bool) {
	ds, err := GetDatasetContext(context.Background(), datasetID)
	return ds, err == nil
}

// publishPlayers publishes players as the current version of a Dataset, without persisting it.
// players becomes part of the published Dataset: the caller must not write into a map or slice
// of it afterwards (assigning a player's fields on its own []Player is fine, because the
// published Dataset has its own header array).
func publishPlayers(datasetID string, players []Player, currencySymbol string) *Dataset {
	ctx, span := StartSpan(context.Background(), "store.publish_players")
	defer span.End()
	SetSpanAttributes(ctx,
		attribute.String("dataset.id", datasetID),
		attribute.Int("dataset.player_count", len(players)),
	)
	if err := EnsureConfigInitialized(10 * time.Second); err != nil {
		LogWarn("Configuration initialization timed out while publishing a dataset, proceeding with default weights - error: %v, dataset_id: %s", err, datasetID)
	}
	published := make([]Player, len(players))
	copy(published, players)
	return publishOwnedPlayers(datasetID, published, currencySymbol, RoleSetFM24)
}

// SetPlayerData publishes a new version of a Dataset and persists it (see publishPlayers).
func SetPlayerData(datasetID string, players []Player, currencySymbol string) {
	ds := publishPlayers(datasetID, players, currencySymbol)
	if err := StoreDataset(context.Background(), ds); err != nil {
		LogWarn("Error storing dataset %s: %v", sanitizeForLogging(datasetID), err)
	}
}

// deleteCareerHistory drops a deleted Dataset's Career history; a missing one is not an error.
func deleteCareerHistory(datasetID string) {
	cacheCareerHistory(datasetID, nil)
	if configStorage == nil {
		return
	}
	if err := configStorage.DeleteConfig(careerHistoryStorageKey(datasetID)); err != nil {
		LogDebug("career-history: delete for dataset %s: %v", sanitizeForLogging(datasetID), err)
	}
}

func (c *datasetLRU) remove(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.entries[id]; ok {
		c.removeLocked(el)
	}
}

// clear drops every cached Dataset.
func (c *datasetLRU) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.order.Init()
	c.entries = make(map[string]*list.Element)
	c.bytes = 0
}

// setMaxBytes changes the bound (tests and diagnostics) and evicts down to it.
func (c *datasetLRU) setMaxBytes(n int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.maxBytes = n
	for c.order.Len() > 0 && (c.maxBytes == 0 || (c.bytes > c.maxBytes && c.order.Len() > 1)) {
		c.removeLocked(c.order.Back())
	}
}

func (c *datasetLRU) stats() datasetCacheStats {
	c.mu.Lock()
	defer c.mu.Unlock()
	return datasetCacheStats{Datasets: c.order.Len(), Bytes: c.bytes, MaxBytes: c.maxBytes}
}

// RecalculatePlayerRatings recalculates all ratings for a player based on the current calculation method setting
func RecalculatePlayerRatings(player *Player) {
	// First, ensure numeric attributes are properly converted from string attributes
	// This is crucial for FIFA-style calculations
	EnhancePlayerWithCalculations(player, RoleSetFM24)
	recalculateRatingFields(player, RoleSetFM24)
}

// GetMemCacheDetailedStats returns detailed cache statistics
func GetMemCacheDetailedStats() map[string]interface{} {
	if memCache == nil {
		return map[string]interface{}{
			"initialized": false,
		}
	}

	memCache.mutex.RLock()
	defer memCache.mutex.RUnlock()

	return map[string]interface{}{
		"initialized":   true,
		"item_count":    len(memCache.items),
		"max_items":     memCache.maxItems,
		"current_size":  memCache.currentSize,
		"max_size":      memCache.maxSize,
		"size_mb":       float64(memCache.currentSize) / (1024 * 1024),
		"max_size_mb":   float64(memCache.maxSize) / (1024 * 1024),
		"usage_percent": float64(memCache.currentSize) / float64(memCache.maxSize) * 100,
	}
}

// StopMemCache stops the in-memory cache system
func StopMemCache() {
	if memCache != nil && memCache.cleanup != nil {
		memCache.cleanup.Stop()
		close(memCache.done)
	}
}

// RoleOverallScoreFromProto converts a protobuf RoleOverallScore to our struct
func RoleOverallScoreFromProto(ctx context.Context, protoRole *proto.RoleOverallScore) (*RoleOverallScore, error) {
	ctx, span := StartSpanWithAttributes(ctx, "protobuf.conversion.role_overall_score_from_proto", []attribute.KeyValue{
		attribute.String("conversion.type", "role_overall_score"),
		attribute.String("conversion.direction", "from_protobuf"),
	})
	defer span.End()

	if protoRole == nil {
		RecordError(ctx, ErrNilProtobufRoleOverallScore, "Cannot convert nil protobuf RoleOverallScore",
			WithErrorCategory("validation"),
			WithSeverity("medium"))
		return nil, ErrNilProtobufRoleOverallScore
	}

	SetSpanAttributes(ctx,
		attribute.String("proto_role.name", protoRole.RoleName),
		attribute.Int("proto_role.score", int(protoRole.Score)),
	)

	logDebug(ctx, "Converting protobuf RoleOverallScore to struct",
		"proto_role_name", protoRole.RoleName,
		"proto_role_score", protoRole.Score,
		"conversion_type", "role_overall_score",
		"conversion_direction", "from_protobuf")

	role := &RoleOverallScore{
		RoleName: protoRole.RoleName,
		Score:    int(protoRole.Score),
	}

	logDebug(ctx, "Successfully converted protobuf RoleOverallScore to struct",
		"proto_role_name", protoRole.RoleName,
		"proto_role_score", protoRole.Score,
		"role_name", role.RoleName,
		"role_score", role.Score)

	return role, nil
}

// PlayerFromProto converts a protobuf Player to the native struct
func PlayerFromProto(ctx context.Context, protoPlayer *proto.Player) (*Player, error) {
	return playerFromProto(ctx, protoPlayer, nil)
}

// FMSaveInfo is the basic information extracted from a Football Manager .fm save file.
type FMSaveInfo struct {
	Fields []FMSaveField `json:"fields"`
}

// attrMap adapts a plain map (weights, test fixtures, request bodies) to attrSource.
type attrMap map[string]int

// datasetCacheStats describes the cache for diagnostics.
type datasetCacheStats struct {
	Datasets int   `json:"datasets"`
	Bytes    int64 `json:"bytes"`
	MaxBytes int64 `json:"maxBytes"`
}

// RetrieveDataset loads a Dataset from storage (not from the cache) and returns its players,
// private to the caller, and its currency.
func RetrieveDataset(datasetID string) ([]Player, string, error) {
	ds, err := OpenDataset(context.Background(), datasetID)
	if err != nil {
		return nil, "", err
	}
	return ds.Players, ds.Currency, nil
}
