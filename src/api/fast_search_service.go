package main

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// FastSearchService searches with a pre-built index of the Dataset searched last.
type FastSearchService struct {
	mu      sync.Mutex
	current *datasetSearchIndex
}

// datasetSearchIndex is the index of one publication of a Dataset. It is not changed once
// built, so a search keeps using it while another Dataset's index replaces it.
type datasetSearchIndex struct {
	datasetID string
	version   uint64 // Dataset.version
	index     *SearchIndex
}

// NewFastSearchService creates a new fast search service
func NewFastSearchService() *FastSearchService {
	return &FastSearchService{}
}

// Search performs optimized search using pre-built indexes
func (fss *FastSearchService) Search(ctx context.Context, datasetID, query string, maxResults int) ([]SearchResult, error) {
	index, err := fss.indexFor(ctx, datasetID)
	if err != nil {
		return nil, err
	}
	return index.FastSearch(query, maxResults), nil
}

// indexFor returns the index of the Dataset's current publication, building it if needed.
func (fss *FastSearchService) indexFor(ctx context.Context, datasetID string) (*SearchIndex, error) {
	ds, err := GetDatasetContext(ctx, datasetID)
	if err != nil {
		return nil, fmt.Errorf("load dataset %s: %w", datasetID, err)
	}

	fss.mu.Lock()
	defer fss.mu.Unlock()
	if c := fss.current; c != nil && c.datasetID == datasetID && c.version == ds.version {
		return c.index, nil
	}
	startTime := time.Now()
	index := NewSearchIndex()
	index.BuildIndex(ds.Players)
	fss.current = &datasetSearchIndex{datasetID: datasetID, version: ds.version, index: index}
	logInfo(ctx, "Search index built",
		"dataset_id", datasetID,
		"build_time_ms", time.Since(startTime).Milliseconds(),
		"players", len(ds.Players))
	return index, nil
}

// InvalidateIndex frees the index of a Dataset that has a newer publication.
func (fss *FastSearchService) InvalidateIndex(datasetID string) {
	fss.mu.Lock()
	defer fss.mu.Unlock()
	if fss.current != nil && fss.current.datasetID == datasetID {
		fss.current = nil
	}
}
