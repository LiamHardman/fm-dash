package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"sync"
	"unsafe"

	pb "api/proto"

	"github.com/klauspost/compress/gzip"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

// A Dataset is persisted as datasets/<id>.cpb.gz: gzip over length-delimited protobuf records
// (as protodelim frames them), one StoredDatasetHeader and then one StoredPlayer per player (see
// proto/stored_dataset.proto). Both directions stream: memory is one record and the
// compressor's window, never the whole Dataset as bytes.

const (
	storedDatasetVersion   = 1
	maxStoredRecordBytes   = 1 << 20  // a player record (they are about 1 KB)
	maxStoredHeaderBytes   = 16 << 20 // the header: key tables and format rules
	maxPreallocatedPlayers = 1 << 21  // trust a header's player count this far when preallocating
)

var errStoredDatasetTruncated = errors.New("stored dataset: fewer players than its header lists")

// Pooled gzip coders: BestSpeed, as decided in map ticket 06 (3x faster than the default level
// for about 10% more bytes).
var (
	gzipWriters = sync.Pool{New: func() any {
		w, err := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
		if err != nil {
			panic(err)
		}
		return w
	}}
	gzipReaders sync.Pool
)

// withGzipWriter compresses what write produces into w.
func withGzipWriter(w io.Writer, write func(io.Writer) error) error {
	gz := gzipWriters.Get().(*gzip.Writer)
	gz.Reset(w)
	defer gzipWriters.Put(gz)
	if err := write(gz); err != nil {
		return err
	}
	return gz.Close()
}

// openGzip returns a pooled reader of r's decompressed bytes; release returns it to the pool.
func openGzip(r io.Reader) (gz *gzip.Reader, release func(), err error) {
	if v := gzipReaders.Get(); v != nil {
		gz = v.(*gzip.Reader)
		err = gz.Reset(r)
	} else {
		gz, err = gzip.NewReader(r)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("gzip: %w", err)
	}
	return gz, func() { gzipReaders.Put(gz) }, nil
}

// countingWriter counts the bytes written through it.
type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// writeDatasetStream writes ds as a .cpb.gz object to w and returns the uncompressed size.
func writeDatasetStream(w io.Writer, ds *Dataset) (int64, error) {
	var raw int64
	err := withGzipWriter(w, func(gz io.Writer) error {
		counted := &countingWriter{w: gz}
		bw := bufio.NewWriterSize(counted, 64<<10)
		var msg, frame []byte
		put := func(m proto.Message, limit int) error {
			var err error
			if msg, err = (proto.MarshalOptions{}).MarshalAppend(msg[:0], m); err != nil {
				return err
			}
			if len(msg) > limit {
				return fmt.Errorf("stored dataset: a %d-byte record is over the %d-byte limit", len(msg), limit)
			}
			frame = protowire.AppendVarint(frame[:0], uint64(len(msg)))
			if _, err := bw.Write(frame); err != nil {
				return err
			}
			_, err = bw.Write(msg)
			return err
		}
		enc := newWireEncoder(ds.Players)
		h := &pb.StoredDatasetHeader{
			FormatVersion:  storedDatasetVersion,
			Currency:       ds.Currency,
			PlayerCount:    uint64(len(ds.Players)),
			RatingsVersion: ds.RatingsVersion,
			RoleSet:        string(ds.RoleSet),
		}
		enc.header(h)
		if err := put(h, maxStoredHeaderBytes); err != nil {
			return err
		}
		for i := range ds.Players {
			if err := put(enc.record(&ds.Players[i]), maxStoredRecordBytes); err != nil {
				return fmt.Errorf("player %d: %w", i, err)
			}
		}
		if err := bw.Flush(); err != nil {
			return err
		}
		raw = counted.n
		return nil
	})
	return raw, err
}

// recordReader reads length-delimited records into a reused buffer.
type recordReader struct {
	r   *bufio.Reader
	buf []byte
}

// next reads one record into m. At a clean end of the stream it returns io.EOF.
func (rr *recordReader) next(m proto.Message, limit int) error {
	n, err := binary.ReadUvarint(rr.r)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return io.EOF
		}
		return fmt.Errorf("stored dataset: record length: %w", err)
	}
	if n > uint64(limit) {
		return fmt.Errorf("stored dataset: a %d-byte record is over the %d-byte limit", n, limit)
	}
	if uint64(cap(rr.buf)) < n {
		rr.buf = make([]byte, n)
	}
	rr.buf = rr.buf[:n]
	if _, err := io.ReadFull(rr.r, rr.buf); err != nil {
		return fmt.Errorf("stored dataset: record: %w", io.ErrUnexpectedEOF)
	}
	return proto.Unmarshal(rr.buf, m)
}

// storedPlayers is what a stored object decodes to.
type storedPlayers struct {
	players        []Player
	currency       string
	roleSet        RoleSet // "" when the object predates it
	ratingsVersion string  // "" when the object predates the stamp (every legacy object)
}

// readDatasetStream decodes a .cpb.gz object.
func readDatasetStream(r io.Reader) (storedPlayers, error) {
	gz, release, err := openGzip(r)
	if err != nil {
		return storedPlayers{}, err
	}
	defer release()
	rr := &recordReader{r: bufio.NewReaderSize(gz, 64<<10)}
	var h pb.StoredDatasetHeader
	if err := rr.next(&h, maxStoredHeaderBytes); err != nil {
		if errors.Is(err, io.EOF) {
			err = errStoredDatasetTruncated
		}
		return storedPlayers{}, fmt.Errorf("stored dataset header: %w", err)
	}
	if v := h.GetFormatVersion(); v != storedDatasetVersion {
		return storedPlayers{}, fmt.Errorf("stored dataset: format version %d is not %d", v, storedDatasetVersion)
	}
	dec, err := newWireDecoder(&h)
	if err != nil {
		return storedPlayers{}, err
	}
	count := h.GetPlayerCount()
	out := storedPlayers{
		players:        make([]Player, 0, min(count, maxPreallocatedPlayers)),
		currency:       h.GetCurrency(),
		roleSet:        RoleSet(h.GetRoleSet()),
		ratingsVersion: h.GetRatingsVersion(),
	}
	var rec pb.StoredPlayer
	for i := uint64(0); i < count; i++ {
		if err := rr.next(&rec, maxStoredRecordBytes); err != nil {
			if errors.Is(err, io.EOF) {
				err = errStoredDatasetTruncated
			}
			return storedPlayers{}, fmt.Errorf("player %d: %w", i, err)
		}
		out.players = append(out.players, Player{})
		if err := dec.player(&rec, &out.players[len(out.players)-1]); err != nil {
			return storedPlayers{}, fmt.Errorf("player %d: %w", i, err)
		}
	}
	// Reading to the end also checks the gzip trailer's CRC and length.
	if err := rr.next(&rec, maxStoredRecordBytes); !errors.Is(err, io.EOF) {
		if err == nil {
			err = errors.New("stored dataset: more players than its header lists")
		}
		return storedPlayers{}, err
	}
	return out, nil
}

// ---- legacy objects (written before impl 07; removed by impl 11 once none are left) ----

// readLegacyProtobuf decodes a legacy .pb.gz object (a gzipped pb.DatasetData) one player at a
// time: it scans the top-level fields and unmarshals each players entry into a reused message,
// so memory is one player, not the whole message tree. count, from countLegacyProtobufPlayers,
// sizes the players slice exactly (growing it by append would hold two arrays at the end).
func readLegacyProtobuf(r io.Reader, count int) (storedPlayers, error) {
	gz, release, err := openGzip(r)
	if err != nil {
		return storedPlayers{}, err
	}
	defer release()
	return scanLegacyProtobuf(bufio.NewReaderSize(gz, 64<<10), count)
}

// countLegacyProtobufPlayers counts a legacy .pb.gz object's players without decoding them.
func countLegacyProtobufPlayers(r io.Reader) (int, error) {
	gz, release, err := openGzip(r)
	if err != nil {
		return 0, err
	}
	defer release()
	br := bufio.NewReaderSize(gz, 64<<10)
	n := 0
	for {
		tag, err := binary.ReadUvarint(br)
		if errors.Is(err, io.EOF) {
			return n, nil
		}
		if err != nil {
			return 0, fmt.Errorf("legacy dataset: %w", err)
		}
		num, typ := protowire.DecodeTag(tag)
		if typ != protowire.BytesType {
			if err := skipLegacyField(br, typ); err != nil {
				return 0, err
			}
			continue
		}
		size, err := binary.ReadUvarint(br)
		if err != nil {
			return 0, io.ErrUnexpectedEOF
		}
		if _, err := br.Discard(int(size)); err != nil {
			return 0, io.ErrUnexpectedEOF
		}
		if num == 1 {
			n++
		}
	}
}

func scanLegacyProtobuf(br *bufio.Reader, count int) (storedPlayers, error) {
	out := storedPlayers{players: make([]Player, 0, min(count, maxPreallocatedPlayers))}
	formats := newRawFormats() // one Dataset: one set of raw-text format rules
	var scratch legacyPlayerScratch
	var buf []byte
	readBytes := func(limit uint64) ([]byte, error) {
		n, err := binary.ReadUvarint(br)
		if err != nil {
			return nil, io.ErrUnexpectedEOF
		}
		if n > limit {
			return nil, fmt.Errorf("legacy dataset: a %d-byte field is over the %d-byte limit", n, limit)
		}
		if uint64(cap(buf)) < n {
			buf = make([]byte, n)
		}
		buf = buf[:n]
		if _, err := io.ReadFull(br, buf); err != nil {
			return nil, io.ErrUnexpectedEOF
		}
		return buf, nil
	}
	for {
		tag, err := binary.ReadUvarint(br)
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return storedPlayers{}, fmt.Errorf("legacy dataset: %w", err)
		}
		num, typ := protowire.DecodeTag(tag)
		if typ != protowire.BytesType {
			if err := skipLegacyField(br, typ); err != nil {
				return storedPlayers{}, err
			}
			continue
		}
		switch num {
		case 1: // players
			b, err := readBytes(maxStoredHeaderBytes)
			if err != nil {
				return storedPlayers{}, err
			}
			out.players = append(out.players, Player{})
			if err := scratch.player(b, &out.players[len(out.players)-1], formats); err != nil {
				return storedPlayers{}, fmt.Errorf("legacy dataset player %d: %w", len(out.players)-1, err)
			}
		case 2: // currency_symbol
			b, err := readBytes(1 << 10)
			if err != nil {
				return storedPlayers{}, err
			}
			out.currency = string(b)
		default: // cache_data and unknown fields
			n, err := binary.ReadUvarint(br)
			if err != nil {
				return storedPlayers{}, io.ErrUnexpectedEOF
			}
			if _, err := br.Discard(int(n)); err != nil {
				return storedPlayers{}, io.ErrUnexpectedEOF
			}
		}
	}
}

// legacyPlayerScratch converts legacy pb.Player records without unmarshalling their map fields:
// a generic unmarshal builds every map and string of every player (about 70 KB of garbage per
// player, 8 GB for fm27save.fm), and the garbage alone kept a cold load over its heap bound. The
// map entries are read in place, as string views into the record, straight into the player's
// stores; compactStorage copies the text it keeps before the record's buffer is reused. The
// other fields go through proto.Unmarshal and fillPlayerFromProto, as before.
type legacyPlayerScratch struct {
	rest                                 []byte
	raw, essential, attrs, stats, hidden []legacyKV
	pctGroups                            []string
	pct                                  []legacyPct
	pp                                   pb.Player
}

type legacyKV struct {
	key, val string // val: string map values
	num      uint64 // varint or fixed64 map values
}

type legacyPct struct {
	group int // index into pctGroups
	legacyKV
}

// viewString is b as a string without copying: valid only while b is.
func viewString(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	return unsafe.String(unsafe.SliceData(b), len(b))
}

var errLegacyRecord = errors.New("malformed legacy player record")

// legacyMapEntry reads a map entry: its key and its value as bytes (string or message values) or
// as a number (varint and fixed64 values).
func legacyMapEntry(e []byte) (legacyKV, []byte, error) {
	var kv legacyKV
	var val []byte
	for len(e) > 0 {
		num, typ, n := protowire.ConsumeTag(e)
		if n < 0 {
			return kv, nil, errLegacyRecord
		}
		e = e[n:]
		switch typ {
		case protowire.BytesType:
			v, m := protowire.ConsumeBytes(e)
			if m < 0 {
				return kv, nil, errLegacyRecord
			}
			switch num {
			case 1:
				kv.key = viewString(v)
			case 2:
				val = v
			}
			e = e[m:]
		case protowire.VarintType:
			v, m := protowire.ConsumeVarint(e)
			if m < 0 {
				return kv, nil, errLegacyRecord
			}
			if num == 2 {
				kv.num = v
			}
			e = e[m:]
		case protowire.Fixed64Type:
			v, m := protowire.ConsumeFixed64(e)
			if m < 0 {
				return kv, nil, errLegacyRecord
			}
			if num == 2 {
				kv.num = v
			}
			e = e[m:]
		default:
			m := protowire.ConsumeFieldValue(num, typ, e)
			if m < 0 {
				return kv, nil, errLegacyRecord
			}
			e = e[m:]
		}
	}
	kv.val = viewString(val)
	return kv, val, nil
}

// player converts one legacy pb.Player record b into *dst, as fillPlayerFromProto would from
// the unmarshalled message.
func (s *legacyPlayerScratch) player(b []byte, dst *Player, formats *rawFormats) error {
	s.rest = s.rest[:0]
	s.raw, s.essential, s.attrs, s.stats, s.hidden = s.raw[:0], s.essential[:0], s.attrs[:0], s.stats[:0], s.hidden[:0]
	s.pctGroups, s.pct = s.pctGroups[:0], s.pct[:0]
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return errLegacyRecord
		}
		m := protowire.ConsumeFieldValue(num, typ, b[n:])
		if m < 0 {
			return errLegacyRecord
		}
		field := b[:n+m]
		b = b[n+m:]
		var into *[]legacyKV
		switch num {
		case 32:
			into = &s.essential
		case 40:
			into = &s.raw
		case 41:
			into = &s.attrs
		case 42:
			into = &s.stats
		case 47:
			into = &s.hidden
		case 43:
		default:
			s.rest = append(s.rest, field...)
			continue
		}
		if typ != protowire.BytesType {
			return errLegacyRecord
		}
		entry, _ := protowire.ConsumeBytes(field[n:])
		kv, val, err := legacyMapEntry(entry)
		if err != nil {
			return err
		}
		if into != nil {
			*into = append(*into, kv)
			continue
		}
		// performance_percentiles: group → PerformancePercentileMap{1: map<string, double>}.
		g := len(s.pctGroups)
		s.pctGroups = append(s.pctGroups, kv.key)
		for len(val) > 0 {
			fnum, ftyp, fn := protowire.ConsumeTag(val)
			if fn < 0 {
				return errLegacyRecord
			}
			fm := protowire.ConsumeFieldValue(fnum, ftyp, val[fn:])
			if fm < 0 {
				return errLegacyRecord
			}
			if fnum == 1 && ftyp == protowire.BytesType {
				inner, _ := protowire.ConsumeBytes(val[fn:])
				pkv, _, err := legacyMapEntry(inner)
				if err != nil {
					return err
				}
				s.pct = append(s.pct, legacyPct{group: g, legacyKV: pkv})
			}
			val = val[fn+fm:]
		}
	}
	if err := proto.Unmarshal(s.rest, &s.pp); err != nil {
		return err
	}
	fillPlayerFromProto(dst, &s.pp, formats)

	// As setPlayerDataFromProto: an empty map becomes absent storage; raw text falls back to
	// essential_attributes.
	raw := s.raw
	if len(raw) == 0 {
		raw = s.essential
	}
	if len(raw) > 0 {
		dst.InitRawAttrs(len(raw))
		for _, kv := range raw {
			dst.SetRawAttr(kv.key, kv.val)
		}
	}
	if len(s.attrs) > 0 {
		dst.InitAttrs(len(s.attrs))
		for _, kv := range s.attrs {
			dst.SetAttr(kv.key, int(int32(kv.num)))
		}
	}
	if len(s.stats) > 0 {
		dst.InitStats(len(s.stats))
		for _, kv := range s.stats {
			dst.SetStat(kv.key, math.Float64frombits(kv.num))
		}
	}
	if len(s.pctGroups) > 0 {
		dst.InitPercentiles()
		for _, g := range s.pctGroups {
			dst.EnsurePercentileGroup(g)
		}
		for _, p := range s.pct {
			dst.SetPercentile(s.pctGroups[p.group], p.key, math.Float64frombits(p.num))
		}
	}
	if len(s.hidden) > 0 {
		dst.InitHidden(len(s.hidden))
		for _, kv := range s.hidden {
			dst.SetHidden(kv.key, int(int32(kv.num)))
		}
	}
	// Copies the raw text it keeps out of the record: nothing may still view it after this.
	dst.compactStorage()
	return nil
}

func skipLegacyField(br *bufio.Reader, typ protowire.Type) error {
	var err error
	switch typ {
	case protowire.VarintType:
		_, err = binary.ReadUvarint(br)
	case protowire.Fixed32Type:
		_, err = br.Discard(4)
	case protowire.Fixed64Type:
		_, err = br.Discard(8)
	default:
		return fmt.Errorf("legacy dataset: unsupported wire type %d", typ)
	}
	if err != nil {
		return io.ErrUnexpectedEOF
	}
	return nil
}

// legacyProtobufMarker is the currency of the oldest objects: protobuf bytes, base64-encoded
// into one fake player of a JSON object.
const legacyProtobufMarker = "__PROTOBUF_MARKER__"

// readLegacyJSON decodes a legacy .json object (a JSON DatasetData), one player at a time.
func readLegacyJSON(r io.Reader) (storedPlayers, error) {
	var out storedPlayers
	dec := json.NewDecoder(bufio.NewReaderSize(r, 64<<10))
	expect := func(want json.Delim) error {
		tok, err := dec.Token()
		if err != nil {
			return fmt.Errorf("legacy dataset JSON: %w", err)
		}
		if d, ok := tok.(json.Delim); !ok || d != want {
			return fmt.Errorf("legacy dataset JSON: expected %q, got %v", want, tok)
		}
		return nil
	}
	if err := expect('{'); err != nil {
		return storedPlayers{}, err
	}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return storedPlayers{}, fmt.Errorf("legacy dataset JSON: %w", err)
		}
		switch tok {
		case "players":
			if tok, err := dec.Token(); err != nil {
				return storedPlayers{}, fmt.Errorf("legacy dataset JSON: %w", err)
			} else if tok == nil {
				continue
			} else if d, ok := tok.(json.Delim); !ok || d != '[' {
				return storedPlayers{}, fmt.Errorf("legacy dataset JSON: players is %v", tok)
			}
			for dec.More() {
				out.players = append(out.players, Player{})
				p := &out.players[len(out.players)-1]
				if err := dec.Decode(p); err != nil {
					return storedPlayers{}, fmt.Errorf("legacy dataset JSON player %d: %w", len(out.players)-1, err)
				}
				p.compactStorage()
			}
			if err := expect(']'); err != nil {
				return storedPlayers{}, err
			}
		case "currency_symbol":
			if err := dec.Decode(&out.currency); err != nil {
				return storedPlayers{}, fmt.Errorf("legacy dataset JSON: %w", err)
			}
		default:
			var skip json.RawMessage
			if err := dec.Decode(&skip); err != nil {
				return storedPlayers{}, fmt.Errorf("legacy dataset JSON: %w", err)
			}
		}
	}
	if err := expect('}'); err != nil {
		return storedPlayers{}, err
	}
	if out.currency == legacyProtobufMarker && len(out.players) == 1 && out.players[0].UID == -1 && out.players[0].Name == "__PROTOBUF_DATA__" {
		data, err := base64.StdEncoding.DecodeString(out.players[0].Position())
		if err != nil {
			return storedPlayers{}, fmt.Errorf("legacy base64 protobuf dataset: %w", err)
		}
		count, err := countLegacyProtobufPlayers(bytes.NewReader(data))
		if err != nil {
			return storedPlayers{}, err
		}
		return readLegacyProtobuf(bytes.NewReader(data), count)
	}
	return out, nil
}

// readLegacyJSONGzip decodes a legacy .json.gz object.
func readLegacyJSONGzip(r io.Reader) (storedPlayers, error) {
	gz, release, err := openGzip(r)
	if err != nil {
		return storedPlayers{}, err
	}
	defer release()
	return readLegacyJSON(gz)
}
