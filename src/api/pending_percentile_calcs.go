package main

import (
	"sync"
)

// pendingPercentileCalcs maps datasetID → done channel.
// The upload handler registers a channel before starting the background percentile
// calculation goroutine. The GET handler waits on the channel rather than re-running
// the calculation from scratch, which would otherwise happen concurrently and double
// the work for large datasets.
var pendingPercentileCalcs sync.Map

func registerPendingPercentileCalc(datasetID string) chan struct{} {
	doneCh := make(chan struct{})
	pendingPercentileCalcs.Store(datasetID, doneCh)
	return doneCh
}

// completePendingPercentileCalc must be called after SetPlayerData so that any
// waiter that unblocks immediately sees the updated stored data.
func completePendingPercentileCalc(datasetID string, doneCh chan struct{}) {
	close(doneCh)
	pendingPercentileCalcs.Delete(datasetID)
}
