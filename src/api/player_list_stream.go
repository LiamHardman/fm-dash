package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"sync"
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
	// fields, or give the copy new storage, but never write into storage it shares). It is called
	// from several goroutines at once.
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

// listChunkRows is how many players one encoding job covers: about 45 KB of JSON.
const listChunkRows = 16

const listChunkBytes = 64 << 10 // the first size of a chunk's buffer

// maxListEncoders bounds the goroutines, and so the buffers, one response uses.
const maxListEncoders = 4

// players writes the list as name's value, an array. Chunks of players are encoded concurrently
// and written in order, so that encoding does not wait for compression and the network, nor they
// for it; at most a few chunks are held at once. ctx is checked before each player.
func (o *jsonObjectWriter) players(ctx context.Context, name string, l playerList) {
	o.key(name)
	o.write([]byte{'['})
	env := l.formats()
	workers := min(runtime.GOMAXPROCS(0), maxListEncoders)
	if l.len() <= listChunkRows || workers == 1 {
		enc := newRowEncoder(l, env)
		buf := make([]byte, 0, listChunkBytes)
		for from := 0; from < l.len() && o.err == nil; from += listChunkRows {
			buf, o.err = enc.chunk(ctx, buf[:0], from)
			o.write(buf)
		}
		o.write([]byte{']'})
		return
	}

	type chunk struct {
		from int
		buf  []byte
		err  error
		done chan struct{}
	}
	ctx, stop := context.WithCancel(ctx)
	jobs := make(chan *chunk)
	order := make(chan *chunk, workers)    // chunks in response order
	free := make(chan []byte, 2*workers+2) // buffers to reuse
	var running sync.WaitGroup
	// Nothing may read the players or call the overlay after this returns.
	defer running.Wait()
	defer stop()
	for range workers {
		running.Go(func() {
			enc := newRowEncoder(l, env)
			for c := range jobs {
				select {
				case c.buf = <-free:
				default:
					c.buf = make([]byte, 0, listChunkBytes)
				}
				c.buf, c.err = enc.chunk(ctx, c.buf[:0], c.from)
				close(c.done)
			}
		})
	}
	running.Go(func() {
		defer close(order)
		defer close(jobs)
		for from := 0; from < l.len(); from += listChunkRows {
			c := &chunk{from: from, done: make(chan struct{})}
			select {
			case jobs <- c:
			case <-ctx.Done():
				return
			}
			select {
			case order <- c:
			case <-ctx.Done():
				return
			}
		}
	})
	sent := 0
	for c := range order {
		<-c.done
		if o.err == nil {
			o.err = c.err
		}
		o.write(c.buf)
		if o.err != nil {
			return
		}
		sent = min(c.from+listChunkRows, l.len())
		select {
		case free <- c.buf:
		default:
		}
	}
	if sent < l.len() {
		o.err = context.Cause(ctx) // cancelled between chunks
		return
	}
	o.write([]byte{']'})
}

// rowEncoder encodes chunks of one list. Its state is reused from row to row, so a list costs
// little garbage however long it is.
type rowEncoder struct {
	list playerList
	env  *rawFormats
	buf  bytes.Buffer
	json *json.Encoder
	row  Player // the response's copy of the current row
	out  PlayerFields
	raw  []byte
}

func newRowEncoder(l playerList, env *rawFormats) *rowEncoder {
	e := &rowEncoder{list: l, env: env}
	e.json = json.NewEncoder(&e.buf)
	return e
}

// chunk appends the rows of the chunk starting at from to b, each after the list's first with a
// comma before it. A panic becomes an error: outside the request's goroutine it would end the
// process.
func (e *rowEncoder) chunk(ctx context.Context, b []byte, from int) (out []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			out, err = nil, fmt.Errorf("encoding players from row %d: %v", from, r)
		}
	}()
	l := e.list
	for k := from; k < min(from+listChunkRows, l.len()); k++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		i := k
		if l.rows != nil {
			i = int(l.rows[k])
		}
		e.row = l.players[i]
		e.row.SetOutOfPossessionRoles(nil) // served with the player's details
		e.row.Traits = 0                   // likewise
		if l.overlay != nil {
			l.overlay(&e.row)
		}
		e.buf.Reset()
		e.row.fields(&e.out)
		if err := e.json.Encode(&e.out); err != nil {
			return nil, err
		}
		if k > 0 {
			b = append(b, ',')
		}
		row := bytes.TrimSuffix(e.buf.Bytes(), []byte{'\n'}) // ends with the object's '}'
		e.raw = l.players[i].appendListRawAttributes(e.raw[:0], e.env)
		if len(e.raw) == 0 {
			b = append(b, row...)
			continue
		}
		b = append(b, row[:len(row)-1]...)
		b = append(b, `,"rawAttributes":`...)
		b = append(b, e.raw...)
		b = append(b, '}')
	}
	return b, nil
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
