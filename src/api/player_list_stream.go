package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
)

// The player list, sent by GET /api/players/{id} and as the upload response's player echo, is
// written one player at a time straight from the shared Dataset (map 09 of
// .scratch/import-memory): no whole-response buffer, no per-response copy of the players. Each
// player is today's Player JSON plus a sparse rawAttributes (appendListRawAttributes); the
// envelope carries attributeFormats, so a reader can rebuild every raw attribute text exactly.

// jsonObjectWriter writes one JSON object to w, a field at a time. The first error sticks.
type jsonObjectWriter struct {
	w      io.Writer
	fields int
	err    error
}

func (o *jsonObjectWriter) write(b []byte) {
	if o.err == nil {
		_, o.err = o.w.Write(b)
	}
}

func (o *jsonObjectWriter) key(name string) {
	if o.fields == 0 {
		o.write([]byte{'{'})
	} else {
		o.write([]byte{','})
	}
	o.fields++
	o.write(appendJSONString(nil, name))
	o.write([]byte{':'})
}

// field writes name and v, marshalled as encoding/json does.
func (o *jsonObjectWriter) field(name string, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		if o.err == nil {
			o.err = err
		}
		return
	}
	o.key(name)
	o.write(b)
}

func (o *jsonObjectWriter) close() error {
	if o.fields == 0 {
		o.write([]byte{'{'})
	}
	o.write([]byte{'}'})
	return o.err
}

// playerList is the rows of a Dataset a response sends, and what it writes over each row.
type playerList struct {
	players []Player // the shared Dataset's players: read, never written
	rows    []int32  // indices into players, in response order; nil means all of them
	// overlay, when set, adjusts the response's copy of a row (a struct copy: it may assign
	// fields, or give the copy new storage, but never write into storage it shares).
	overlay func(row *Player)
}

func (l playerList) len() int {
	if l.rows == nil {
		return len(l.players)
	}
	return len(l.rows)
}

// formats is the format rules the list's attributeFormats describe: those of its players.
func (l playerList) formats() *rawFormats {
	if len(l.players) == 0 {
		return defaultRawFormats
	}
	return l.players[0].listRawFormats()
}

// players writes the list as name's value, an array, checking ctx before each player.
func (o *jsonObjectWriter) players(ctx context.Context, name string, l playerList) {
	o.key(name)
	o.write([]byte{'['})
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	env := l.formats()
	var row [1]Player // the response's copy of the current row
	var raw []byte
	for k := 0; k < l.len() && o.err == nil; k++ {
		if err := ctx.Err(); err != nil {
			o.err = err
			return
		}
		i := k
		if l.rows != nil {
			i = int(l.rows[k])
		}
		row[0] = l.players[i]
		if l.overlay != nil {
			l.overlay(&row[0])
		}
		buf.Reset()
		if err := enc.Encode(&row[0]); err != nil {
			o.err = err
			return
		}
		b := bytes.TrimSuffix(buf.Bytes(), []byte{'\n'}) // ends with the object's '}'
		if k > 0 {
			o.write([]byte{','})
		}
		raw = l.players[i].appendListRawAttributes(raw[:0], env)
		if len(raw) == 0 {
			o.write(b)
			continue
		}
		o.write(b[:len(b)-1])
		o.write([]byte(`,"rawAttributes":`))
		o.write(raw)
		o.write([]byte{'}'})
	}
	o.write([]byte{']'})
	row[0] = Player{}
}

// ---- Revalidation ----

// listProcessNonce salts list ETags with this process's start: Dataset versions count from one
// in every process, so an ETag must never match a response from an earlier process.
var listProcessNonce = func() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}()

// datasetVersions numbers published Datasets within this process.
var datasetVersions atomic.Uint64

// listETag identifies one player-list response: the published Dataset (its version within this
// process), the ratings it carries and the request's query. It is weak: the gzipped and plain
// bodies are the same JSON value.
func listETag(ds *Dataset, query url.Values) string {
	h := sha256.New()
	for _, s := range []string{listProcessNonce, ds.ID, strconv.FormatUint(ds.version, 10), ds.RatingsVersion, query.Encode()} {
		h.Write([]byte(s))
		h.Write([]byte{0})
	}
	return `W/"` + hex.EncodeToString(h.Sum(nil)[:16]) + `"`
}

// notModified reports whether r's If-None-Match matches etag (weak comparison).
func notModified(r *http.Request, etag string) bool {
	inm := r.Header.Get("If-None-Match")
	if inm == "" {
		return false
	}
	want := strings.TrimPrefix(etag, "W/")
	for _, tag := range strings.Split(inm, ",") {
		tag = strings.TrimSpace(tag)
		if tag == "*" || strings.TrimPrefix(tag, "W/") == want {
			return true
		}
	}
	return false
}
