package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"
)

const aggregateCacheTTL = 5 * time.Minute

// errAggregateDataset marks an aggregate that failed because its Dataset could not be loaded.
var errAggregateDataset = errors.New("load dataset for aggregate")

// aggregateCall is one running computation of a per-Dataset aggregate.
type aggregateCall struct {
	done  chan struct{}
	value any
	err   error
}

var (
	aggregateCallsMu sync.Mutex
	aggregateCalls   = map[string]*aggregateCall{}
)

// sharedAggregate returns the aggregate cached under cacheKey, computing it from the Dataset's
// players when it is missing. Concurrent callers share one computation. It is detached from the
// request: if the request times out or the client leaves, the result is still cached, so a
// retry is served instead of starting over. Returns errAggregateDataset when the
// Dataset cannot be loaded and ctx's error when the caller stops waiting.
func sharedAggregate[T any](ctx context.Context, cacheKey, datasetID string, compute func(context.Context, []Player) T) (T, error) {
	var zero T

	aggregateCallsMu.Lock()
	call, running := aggregateCalls[cacheKey]
	if !running {
		call = &aggregateCall{done: make(chan struct{})}
		aggregateCalls[cacheKey] = call
		go runAggregate(context.WithoutCancel(ctx), call, cacheKey, func(ctx context.Context) (any, error) {
			// Another call may have finished between the caller's cache miss and this one.
			if cached, found := getFromMemCache(cacheKey); found {
				if value, ok := cached.(T); ok {
					return value, nil
				}
			}
			players, _, err := GetPlayerDataContext(ctx, datasetID)
			if err != nil {
				return nil, fmt.Errorf("%w: %w", errAggregateDataset, err)
			}
			value := compute(ctx, players)
			setInMemCache(cacheKey, value, aggregateCacheTTL)
			return value, nil
		})
	}
	aggregateCallsMu.Unlock()

	select {
	case <-call.done:
	case <-ctx.Done():
		return zero, ctx.Err()
	}
	if call.err != nil {
		return zero, call.err
	}
	value, ok := call.value.(T)
	if !ok {
		return zero, fmt.Errorf("aggregate %s: unexpected type %T", cacheKey, call.value)
	}
	return value, nil
}

func runAggregate(ctx context.Context, call *aggregateCall, cacheKey string, fn func(context.Context) (any, error)) {
	defer func() {
		if r := recover(); r != nil {
			call.err = fmt.Errorf("aggregate %s: %v", cacheKey, r)
		}
		aggregateCallsMu.Lock()
		delete(aggregateCalls, cacheKey)
		aggregateCallsMu.Unlock()
		close(call.done)
	}()
	call.value, call.err = fn(ctx)
}

// writeAggregateError answers a failed sharedAggregate call. A request that ran out of time or
// was cancelled gets no answer here: the timeout middleware has already written one.
func writeAggregateError(ctx context.Context, w http.ResponseWriter, r *http.Request, datasetID string, err error) {
	switch {
	case errors.Is(err, errAggregateDataset):
		logWarn(ctx, "Player data not found", "dataset_id", datasetID, "error", err)
		writeDatasetError(w, r, err, "dataset_not_found", "Player data not found for the given ID.")
	case ctx.Err() != nil:
	default:
		logError(ctx, "Error computing dataset aggregate", "dataset_id", datasetID, "error", err)
		WriteErrorResponse(w, r, "computation_failed", "Error processing player data", nil, http.StatusInternalServerError)
	}
}
