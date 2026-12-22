package main

import (
	"runtime"
	"sync"
	"sync/atomic"
)

// parallelFor calls f(i) for every i in [0, n) from up to GOMAXPROCS goroutines, which take grain
// indices at a time, and returns when all calls have. A panic in f is raised again in the caller,
// where a request's recovery can handle it.
func parallelFor(n, grain int, f func(i int)) {
	workers := min(runtime.GOMAXPROCS(0), (n+grain-1)/grain)
	if workers <= 1 {
		for i := range n {
			f(i)
		}
		return
	}
	var next atomic.Int64
	var panicked atomic.Pointer[any]
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			defer func() {
				if r := recover(); r != nil {
					panicked.CompareAndSwap(nil, &r)
					next.Store(int64(n)) // start nothing more
				}
			}()
			for {
				from := int(next.Add(int64(grain))) - grain
				if from >= n {
					return
				}
				for i := from; i < min(from+grain, n); i++ {
					f(i)
				}
			}
		})
	}
	wg.Wait()
	if r := panicked.Load(); r != nil {
		panic(*r)
	}
}
