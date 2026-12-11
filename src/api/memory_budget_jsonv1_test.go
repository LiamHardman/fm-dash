//go:build !goexperiment.jsonv2

package main

// storeJSONStreamed: without GOEXPERIMENT=jsonv2 each store allocates its JSON (MarshalJSON).
const storeJSONStreamed = false
