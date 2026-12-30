//go:build goexperiment.jsonv2

package main

import (
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"sync"
)

// With GOEXPERIMENT=jsonv2 (the production build), encoding/json runs on json/v2, which prefers
// MarshalJSONTo to MarshalJSON. The stores then write their JSON through a pooled buffer
// instead of allocating one per call: a player list streams its 112k players with almost no
// garbage. Both methods hand the encoder the same bytes, so the output is the same either way.

var storeJSONScratch = sync.Pool{New: func() any { b := make([]byte, 0, 4096); return &b }}

func writeStoreJSON(enc *jsontext.Encoder, appendJSON func([]byte) ([]byte, error)) error {
	bp := storeJSONScratch.Get().(*[]byte)
	b, err := appendJSON((*bp)[:0])
	if err == nil {
		err = enc.WriteValue(b) // copies b
	}
	if cap(b) <= 64<<10 {
		*bp = b[:0]
		storeJSONScratch.Put(bp)
	}
	return err
}

func (s intStore) MarshalJSONTo(enc *jsontext.Encoder) error {
	return writeStoreJSON(enc, s.appendJSON)
}
func (s statStore) MarshalJSONTo(enc *jsontext.Encoder) error {
	return writeStoreJSON(enc, s.appendJSON)
}
func (s pctStore) MarshalJSONTo(enc *jsontext.Encoder) error {
	return writeStoreJSON(enc, s.appendJSON)
}
func (s roleStore) MarshalJSONTo(enc *jsontext.Encoder) error {
	return writeStoreJSON(enc, s.appendJSON)
}

var playerFieldsScratch = sync.Pool{New: func() any { return new(PlayerFields) }}

func (p Player) MarshalJSONTo(enc *jsontext.Encoder) error {
	f := playerFieldsScratch.Get().(*PlayerFields)
	defer playerFieldsScratch.Put(f)
	p.fields(f)
	err := jsonv2.MarshalEncode(enc, f) // with enc's options: encoding/json's rules
	*f = PlayerFields{}                 // keep no player's data alive
	return err
}
