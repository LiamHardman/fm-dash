package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
)

// Global storage instance
var storage StorageInterface

// InitStore initializes the global storage instance and shared config storage.
func InitStore() {
	ctx := context.Background()
	storage = InitializeStorage(ctx)
	InitConfigStorage()
	LoadOverridesFromStorage()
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

// CleanupOldDatasets removes datasets older than the specified duration, excluding specified datasets
func CleanupOldDatasets(maxAge time.Duration, excludeDatasets []string) error {
	return storage.CleanupOldDatasets(maxAge, excludeDatasets)
}

// StartCleanupScheduler starts a background goroutine that periodically cleans up old datasets
func StartCleanupScheduler() {
	go func() {
		ticker := time.NewTicker(24 * time.Hour) // Run cleanup once per day
		defer ticker.Stop()

		// Run initial cleanup after 1 minute (to allow server to fully start)
		time.Sleep(1 * time.Minute)
		runCleanup()

		// Then run cleanup every 24 hours
		for range ticker.C {
			runCleanup()
		}
	}()
	LogDebug("Started automatic dataset cleanup scheduler (runs daily)")
}

// getRetentionPeriod returns the configured retention period for datasets
func getRetentionPeriod() time.Duration {
	// Default to 30 days if not configured
	defaultRetention := 30 * 24 * time.Hour

	// Get retention period from environment variable (in days)
	retentionDays := os.Getenv("DATASET_RETENTION_DAYS")
	if retentionDays == "" {
		return defaultRetention
	}

	// Parse the retention period
	days, err := strconv.Atoi(retentionDays)
	if err != nil || days <= 0 {
		LogWarn("Invalid DATASET_RETENTION_DAYS value: %s. Using default of 30 days.", retentionDays)
		return defaultRetention
	}

	return time.Duration(days) * 24 * time.Hour
}

func runCleanup() {
	LogDebug("Starting automatic cleanup of old datasets...")

	// Datasets that never expire (dataset_rewrite.go)
	excludeDatasets := retentionExemptDatasets

	// Get configured retention period
	maxAge := getRetentionPeriod()
	LogDebug("Using retention period of %.0f days", maxAge.Hours()/24)

	err := CleanupOldDatasets(maxAge, excludeDatasets)
	if err != nil {
		LogWarn("Error during automatic cleanup: %v", err)
	} else {
		LogDebug("Automatic cleanup completed successfully")
	}

	// Clean up stale duplicate mappings
	cleanupStaleDuplicateMappings()
}

// Legacy functions for backward compatibility

// GetDataset returns the published Dataset for datasetID, shared with every other reader and
// read-only (see Dataset). Its rating fields follow the current rating settings: a cached
// Dataset computed under older settings is rebuilt once (copy-on-write) and republished.
// Concurrent loads or rebuilds of the same Dataset run once.
func GetDataset(datasetID string) (*Dataset, bool) {
	return GetDatasetContext(context.Background(), datasetID)
}

// GetDatasetContext is GetDataset, except that it stops waiting for a load or rebuild when
// reqCtx ends (the shared work carries on for other readers and the cache).
func GetDatasetContext(reqCtx context.Context, datasetID string) (*Dataset, bool) {
	ctx, span := StartSpan(reqCtx, "store.get_dataset")
	defer span.End()
	SetSpanAttributes(ctx, attribute.String("dataset.id", datasetID))

	version := currentRatingsVersion()
	if cached := datasetCache.get(datasetID); cached != nil {
		if cached.RatingsVersion == version {
			AddSpanEvent(ctx, "store.memory_cache_hit")
			return cached, true
		}
		AddSpanEvent(ctx, "store.ratings_rebuild")
		ds, err := datasetFlights.doContext(ctx, "rebuild:"+datasetID+":"+version, func() (*Dataset, error) {
			rebuilt := rebuildRatingsLayer(cached, version)
			datasetCache.replace(cached, rebuilt)
			return rebuilt, nil
		})
		if err == nil {
			return ds, true
		}
	}

	// A miss: concurrent misses share one storage load, which publishes into the cache.
	AddSpanEvent(ctx, "store.fallback_to_persistent")
	loadCtx := context.WithoutCancel(ctx) // the load is shared: one reader leaving must not stop it
	ds, err := datasetFlights.doContext(ctx, "load:"+datasetID, func() (*Dataset, error) {
		datasetRetrieves.Add(1)
		ds, err := OpenDataset(loadCtx, datasetID)
		if err != nil {
			return nil, err
		}
		return datasetCache.putIfAbsent(ds), nil
	})
	if err != nil {
		SetSpanAttributes(ctx, attribute.String("result", "not_found"))
		return nil, false
	}
	SetSpanAttributes(ctx, attribute.Int("dataset.player_count", len(ds.Players)))
	return ds, true
}

// GetPlayerData returns the shared, read-only players of a Dataset and its currency. The slice
// and everything a player holds belong to the published Dataset: never write, sort or append
// to them (see Dataset).
func GetPlayerData(datasetID string) ([]Player, string, bool) {
	return GetPlayerDataContext(context.Background(), datasetID)
}

// GetPlayerDataContext is GetPlayerData for a request: it gives up when ctx ends.
func GetPlayerDataContext(ctx context.Context, datasetID string) ([]Player, string, bool) {
	ds, ok := GetDatasetContext(ctx, datasetID)
	if !ok {
		return nil, "", false
	}
	return ds.Players, ds.Currency, true
}

// GetPlayerDataForUpgradeFinder is GetPlayerData; kept for the Upgrade Finder's callers.
func GetPlayerDataForUpgradeFinder(datasetID string) ([]Player, string, bool) {
	return GetPlayerData(datasetID)
}

// GetPlayerDataForIndexing is GetPlayerData; kept for the search indexers.
func GetPlayerDataForIndexing(datasetID string) ([]Player, string, bool) {
	return GetPlayerData(datasetID)
}

// enhanceForPublication fills the derived numeric maps of players that lack them. Players
// that already have them are left untouched, so their maps, which an earlier publication may
// share, are never written.
func enhanceForPublication(players []Player) {
	forEachPlayerParallel(players, func(p *Player) {
		if p.AttrCount() == 0 || !p.HasStats() {
			EnhancePlayerWithCalculations(p)
		}
	})
}

// cacheDataset publishes players (private to the caller, ratings computed under version) as
// the current Dataset for datasetID.
func cacheDataset(datasetID string, players []Player, currencySymbol, version string) *Dataset {
	ds := publishDataset(datasetID, players, currencySymbol, version)
	datasetCache.put(ds)
	return ds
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
	return publishOwnedPlayers(datasetID, published, currencySymbol)
}

// publishOwnedPlayers is publishPlayers for a []Player the caller hands over: the array itself
// becomes the published Dataset's, with no copy, and the caller must not write to it afterwards.
func publishOwnedPlayers(datasetID string, published []Player, currencySymbol string) *Dataset {
	version := currentRatingsVersion()
	enhanceForPublication(published)
	ds := cacheDataset(datasetID, published, currencySymbol, version)
	// Derived caches and indexes were built from the previous version.
	invalidateDatasetCache(datasetID)
	GetHybridSearchService().InvalidateIndex(datasetID)
	InvalidateRoleIndex()
	return ds
}

// SetPlayerData publishes a new version of a Dataset and persists it (see publishPlayers).
func SetPlayerData(datasetID string, players []Player, currencySymbol string) {
	ds := publishPlayers(datasetID, players, currencySymbol)
	if err := StoreDataset(context.Background(), ds); err != nil {
		LogWarn("Error storing dataset %s: %v", sanitizeForLogging(datasetID), err)
	}
}

// invalidateDatasetCache clears cache entries related to a specific dataset
func invalidateDatasetCache(datasetID string) {
	// Invalidate memory cache entries for this dataset
	patterns := []string{
		fmt.Sprintf("leagues_%s", datasetID),
		fmt.Sprintf("teams_%s_*", datasetID), // Note: This is a pattern, we'll need to iterate through keys
		fmt.Sprintf("players_%s", datasetID),
	}

	for _, pattern := range patterns {
		if strings.Contains(pattern, "*") {
			// For wildcard patterns, we need to iterate through cache and match
			invalidatePatternCache(pattern)
		} else {
			deleteFromMemCache(pattern)
			LogDebug("Invalidated cache key: %s", pattern)
		}
	}

	LogDebug("Invalidated all cache entries for dataset: %s", sanitizeForLogging(datasetID))
}

// invalidatePatternCache removes cache entries matching a pattern
func invalidatePatternCache(pattern string) {
	// Convert pattern to prefix (remove the * wildcard)
	prefix := strings.TrimSuffix(pattern, "*")

	// Get current cache stats to iterate
	if memCache == nil {
		return
	}

	memCache.mutex.RLock()
	keysToDelete := make([]string, 0)
	for key := range memCache.items {
		if strings.HasPrefix(key, prefix) {
			keysToDelete = append(keysToDelete, key)
		}
	}
	memCache.mutex.RUnlock()

	// Delete matching keys
	for _, key := range keysToDelete {
		deleteFromMemCache(key)
		LogDebug("Invalidated cache key (pattern): %s", sanitizeForLogging(key))
	}
}
