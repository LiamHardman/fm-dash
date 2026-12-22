package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"math/big"
	"math/bits"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"
	"unsafe"
)

// The compact per-player storage behind the accessors in player_access.go (impl 06 of
// .scratch/import-memory-impl; design in .scratch/import-memory/issues/08-player-representation.md).
//
// Names (attribute columns, percentile groups and stats, role names) live once in process-wide,
// append-only registries; a player holds small indices into them: presence bitsets plus packed
// values in index order. Each store type marshals to exactly the JSON the old maps produced
// (keys sorted, encoding/json's number formats), so the wire format is unchanged.
//
// Sharing: a header copy of a Player shares the packed slices. The bitsets are inline arrays, and
// the slices are trimmed to cap == len once a player is built (compactStorage), so an insert on a
// copy reallocates instead of shifting the original's values. As with the old maps, an in-place
// update of an existing value is seen by every copy: published players are never written.

// ---- registries ----

// maxRegistryKeys bounds a registry: indices are stored as uint16.
const maxRegistryKeys = math.MaxUint16

type keyEntry struct {
	name     string
	jsonName []byte // name as a JSON string, not HTML-escaped (the encoder's compact pass escapes)
}

type keySnapshot struct {
	index  map[string]int
	keys   []*keyEntry
	sorted []int // indices in byte order of the names, as encoding/json sorts map keys
}

// keyRegistry is a copy-on-write name ↔ index table: lookups are lock-free.
type keyRegistry struct {
	mu   sync.Mutex
	snap atomic.Pointer[keySnapshot]
}

func newKeyRegistry() *keyRegistry {
	r := &keyRegistry{}
	r.snap.Store(&keySnapshot{index: map[string]int{}})
	return r
}

func (r *keyRegistry) load() *keySnapshot { return r.snap.Load() }

func (r *keyRegistry) lookup(name string) (int, bool) {
	i, ok := r.load().index[name]
	return i, ok
}

func (r *keyRegistry) name(i int) string { return r.load().keys[i].name }

func (r *keyRegistry) len() int { return len(r.load().keys) }

// intern returns name's index, registering it first if needed.
func (r *keyRegistry) intern(name string) int {
	if i, ok := r.lookup(name); ok {
		return i
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	old := r.load()
	if i, ok := old.index[name]; ok {
		return i
	}
	if len(old.keys) >= maxRegistryKeys {
		panic(fmt.Sprintf("player key registry full (%d names)", len(old.keys)))
	}
	name = strings.Clone(name)
	i := len(old.keys)
	next := &keySnapshot{
		index:  maps.Clone(old.index),
		keys:   append(old.keys[:i:i], &keyEntry{name: name, jsonName: jsonNameBytes(name)}),
		sorted: slices.Clone(old.sorted),
	}
	next.index[name] = i
	at, _ := slices.BinarySearchFunc(next.sorted, name, func(k int, n string) int {
		return strings.Compare(next.keys[k].name, n)
	})
	next.sorted = slices.Insert(next.sorted, at, i)
	r.snap.Store(next)
	return i
}

func jsonNameBytes(name string) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(name); err != nil {
		panic(err)
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}

var (
	// columnKeys names numeric attributes, hidden attributes, performance stats and the raw
	// attribute strings: all of them are export column names.
	columnKeys   = newKeyRegistry()
	pctGroupKeys = newKeyRegistry()
	pctStatKeys  = newKeyRegistry()
	roleNameKeys = newKeyRegistry()
)

// knownColumns are registered up front, so raw strings for them use the indexed path from the
// first row on. Raw strings never register a column themselves: their keys come from upload
// headers, and those must not grow a process-wide table.
var knownColumns = []string{
	"Acc", "Pac", "Str", "Sta", "Nat", "Bal", "Jum", "Agi",
	"Agg", "Ant", "Bra", "Cmp", "Cnt", "Dec", "Det", "Fla", "Ldr", "OtB", "Pos", "Tea", "Vis", "Wor",
	"Cor", "Cro", "Dri", "Fin", "Fir", "Fre", "Hea", "Lon", "L Th", "Mar", "Pas", "Pen", "Tck", "Tec",
	"Aer", "Cmd", "Com", "Ecc", "Han", "Kic", "1v1", "Ref", "TRO", "Thr", "Pun",
	"Left Foot", "Right Foot", "DoB", "Av Rat", "Average Rating Club",
}

func init() {
	for _, names := range [][]string{knownColumns, PerformanceStatKeys, HiddenAttributeHeaders} {
		for _, n := range names {
			columnKeys.intern(n)
		}
	}
	for _, n := range PerformanceStatKeys {
		pctStatKeys.intern(n)
	}
	pctBaseCols = pctRowWidth(pctStatKeys.len())
}

// pctBaseCols is a new percentile row's width: the registered stats rounded up. A row widens
// only when the player has a stat at a higher index, so stat names registered later (other
// uploads' columns) never widen every player's rows.
var pctBaseCols int

func pctRowWidth(n int) int { return (n + 7) &^ 7 }

// ---- bitsets ----

// bitset is a presence set over registry indices. The first 128 live inline (a Player copy gets
// its own); higher words are copied on every change, which only tests and unusual exports reach.
type bitset struct {
	lo [2]uint64
	hi *[]uint64
}

func (b *bitset) word(w int) uint64 {
	if w < len(b.lo) {
		return b.lo[w]
	}
	if b.hi == nil || w-len(b.lo) >= len(*b.hi) {
		return 0
	}
	return (*b.hi)[w-len(b.lo)]
}

func (b *bitset) words() int {
	if b.hi == nil {
		return len(b.lo)
	}
	return len(b.lo) + len(*b.hi)
}

func (b *bitset) test(i int) bool { return b.word(i>>6)&(1<<(i&63)) != 0 }

func (b *bitset) setWord(w int, v uint64) {
	if w < len(b.lo) {
		b.lo[w] = v
		return
	}
	var hi []uint64
	if b.hi != nil {
		hi = *b.hi
	}
	n := max(len(hi), w-len(b.lo)+1)
	next := make([]uint64, n)
	copy(next, hi)
	next[w-len(b.lo)] = v
	b.hi = &next
}

func (b *bitset) set(i int)   { b.setWord(i>>6, b.word(i>>6)|1<<(i&63)) }
func (b *bitset) clear(i int) { b.setWord(i>>6, b.word(i>>6)&^(1<<(i&63))) }

// rank is the number of members below i: the packed position of i.
func (b *bitset) rank(i int) int {
	n, w := 0, i>>6
	for k := 0; k < w && k < b.words(); k++ {
		n += bits.OnesCount64(b.word(k))
	}
	return n + bits.OnesCount64(b.word(w)&(1<<(i&63)-1))
}

func (b *bitset) count() int {
	n := 0
	for k := 0; k < b.words(); k++ {
		n += bits.OnesCount64(b.word(k))
	}
	return n
}

// each calls f with every member in ascending order and its packed position, until f is false.
func (b *bitset) each(f func(i, pos int) bool) {
	pos := 0
	for k := 0; k < b.words(); k++ {
		for w := b.word(k); w != 0; w &= w - 1 {
			if !f(k<<6|bits.TrailingZeros64(w), pos) {
				return
			}
			pos++
		}
	}
}

func (b *bitset) heapBytes() int64 {
	if b.hi == nil {
		return 0
	}
	return allocBytes(8*cap(*b.hi)) + allocBytes(24)
}

// exact returns s with cap == len, reallocating when s has spare capacity.
func exact[T any](s []T) []T {
	if cap(s) == len(s) {
		return s
	}
	out := make([]T, len(s))
	copy(out, s)
	return out
}

// ---- integer stores: numeric and hidden attributes ----

// intWide marks a value that does not fit a byte; it lives in wide.
const intWide = math.MaxUint8

type wideInt struct {
	idx int
	v   int
}

type intStore struct {
	bits bitset
	vals []uint8
	wide *[]wideInt // copied on change
	has  bool       // storage exists: JSON {} rather than null
}

func (s *intStore) get(i int) (int, bool) {
	if !s.bits.test(i) {
		return 0, false
	}
	v := s.vals[s.bits.rank(i)]
	if v != intWide {
		return int(v), true
	}
	for _, w := range *s.wide {
		if w.idx == i {
			return w.v, true
		}
	}
	panic("intStore: wide value missing")
}

func (s *intStore) set(i, v int) {
	s.has = true
	pos := s.bits.rank(i)
	if s.bits.test(i) {
		if s.vals[pos] == intWide {
			s.dropWide(i)
		}
	} else {
		s.bits.set(i)
		s.vals = slices.Insert(s.vals, pos, 0)
	}
	if v >= 0 && v < intWide {
		s.vals[pos] = uint8(v)
		return
	}
	s.vals[pos] = intWide
	var next []wideInt
	if s.wide != nil {
		next = slices.Clone(*s.wide)
	}
	next = append(next, wideInt{i, v})
	s.wide = &next
}

func (s *intStore) dropWide(i int) {
	next := slices.DeleteFunc(slices.Clone(*s.wide), func(w wideInt) bool { return w.idx == i })
	s.wide = &next
}

func (s *intStore) count() int { return len(s.vals) }

// each calls f with every entry in index order.
func (s *intStore) each(f func(i, v int) bool) {
	s.bits.each(func(i, pos int) bool {
		if v := s.vals[pos]; v != intWide {
			return f(i, int(v))
		}
		v, _ := s.get(i)
		return f(i, v)
	})
}

func (s *intStore) compact() { s.vals = exact(s.vals) }

func (s *intStore) heapBytes() int64 {
	b := s.bits.heapBytes() + allocBytes(cap(s.vals))
	if s.wide != nil {
		b += allocBytes(24) + allocBytes(16*cap(*s.wide))
	}
	return b
}

func (s intStore) IsZero() bool { return s.count() == 0 }

func (s intStore) MarshalJSON() ([]byte, error) {
	if !s.has {
		return []byte("null"), nil
	}
	return s.appendJSON(make([]byte, 0, 2+12*s.count()))
}

// appendJSON appends the store's JSON to b, which must be empty.
func (s intStore) appendJSON(b []byte) ([]byte, error) {
	if !s.has {
		return append(b, "null"...), nil
	}
	snap := columnKeys.load()
	b = append(b, '{')
	for _, i := range snap.sorted {
		v, ok := s.get(i)
		if !ok {
			continue
		}
		if len(b) > 1 {
			b = append(b, ',')
		}
		b = append(append(b, snap.keys[i].jsonName...), ':')
		b = strconv.AppendInt(b, int64(v), 10)
	}
	return append(b, '}'), nil
}

func (s *intStore) UnmarshalJSON(data []byte) error {
	var m map[string]int
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	*s = intStoreFrom(m)
	return nil
}

func intStoreFrom(m map[string]int) intStore {
	var s intStore
	if m == nil {
		return s
	}
	s.has = true
	idx := make([]int, 0, len(m))
	for k := range m {
		idx = append(idx, columnKeys.intern(k))
	}
	slices.Sort(idx)
	s.vals = make([]uint8, 0, len(idx))
	for _, i := range idx {
		s.set(i, m[columnKeys.name(i)])
	}
	return s
}

func (s *intStore) toMap() map[string]int {
	if !s.has {
		return nil
	}
	m := make(map[string]int, s.count())
	s.each(func(i, v int) bool {
		m[columnKeys.name(i)] = v
		return true
	})
	return m
}

// ---- performance stats ----

type statStore struct {
	bits bitset
	vals []float64
	has  bool
}

func (s *statStore) get(i int) (float64, bool) {
	if !s.bits.test(i) {
		return 0, false
	}
	return s.vals[s.bits.rank(i)], true
}

func (s *statStore) set(i int, v float64) {
	s.has = true
	pos := s.bits.rank(i)
	if !s.bits.test(i) {
		s.bits.set(i)
		s.vals = slices.Insert(s.vals, pos, 0)
	}
	s.vals[pos] = v
}

func (s *statStore) count() int { return len(s.vals) }

func (s *statStore) each(f func(i int, v float64) bool) {
	s.bits.each(func(i, pos int) bool { return f(i, s.vals[pos]) })
}

func (s *statStore) compact() { s.vals = exact(s.vals) }

func (s *statStore) heapBytes() int64 { return s.bits.heapBytes() + allocBytes(8*cap(s.vals)) }

func (s statStore) MarshalJSON() ([]byte, error) {
	if !s.has {
		return []byte("null"), nil
	}
	return s.appendJSON(make([]byte, 0, 2+20*s.count()))
}

// appendJSON appends the store's JSON to b, which must be empty.
func (s statStore) appendJSON(b []byte) ([]byte, error) {
	if !s.has {
		return append(b, "null"...), nil
	}
	snap := columnKeys.load()
	b = append(b, '{')
	for _, i := range snap.sorted {
		v, ok := s.get(i)
		if !ok {
			continue
		}
		if len(b) > 1 {
			b = append(b, ',')
		}
		b = append(append(b, snap.keys[i].jsonName...), ':')
		var err error
		if b, err = appendJSONFloat(b, v); err != nil {
			return nil, err
		}
	}
	return append(b, '}'), nil
}

func (s *statStore) UnmarshalJSON(data []byte) error {
	var m map[string]float64
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	*s = statStoreFrom(m)
	return nil
}

func statStoreFrom(m map[string]float64) statStore {
	var s statStore
	if m == nil {
		return s
	}
	s.has = true
	idx := make([]int, 0, len(m))
	for k := range m {
		idx = append(idx, columnKeys.intern(k))
	}
	slices.Sort(idx)
	s.vals = make([]float64, 0, len(idx))
	for _, i := range idx {
		s.set(i, m[columnKeys.name(i)])
	}
	return s
}

func (s *statStore) toMap() map[string]float64 {
	if !s.has {
		return nil
	}
	m := make(map[string]float64, s.count())
	s.each(func(i int, v float64) bool {
		m[columnKeys.name(i)] = v
		return true
	})
	return m
}

// appendJSONFloat writes f exactly as encoding/json writes a float64.
func appendJSONFloat(b []byte, f float64) ([]byte, error) {
	if math.IsInf(f, 0) || math.IsNaN(f) {
		return nil, &json.UnsupportedValueError{Str: strconv.FormatFloat(f, 'g', -1, 64)}
	}
	format := byte('f')
	if abs := math.Abs(f); abs != 0 && (abs < 1e-6 || abs >= 1e21) {
		format = 'e'
	}
	b = strconv.AppendFloat(b, f, format, -1, 64)
	if format == 'e' {
		// clean up e-09 to e-9
		if n := len(b); n >= 4 && b[n-4] == 'e' && b[n-3] == '-' && b[n-2] == '0' {
			b[n-2] = b[n-1]
			b = b[:n-1]
		}
	}
	return b, nil
}

// ---- percentiles ----

// A percentile is stored as an int8 when it is a whole number in range (calculatePercentileValue
// rounds, so every computed one is); anything else lives in wide.
const (
	pctAbsent int8 = math.MinInt8
	pctIsWide int8 = math.MinInt8 + 1
)

type widePct struct {
	group, stat int
	v           float64
}

type pctStore struct {
	groups bitset // pctGroupKeys
	vals   []int8 // one row of cols cells per group present, in group order
	wide   *[]widePct
	cols   uint16 // row width: pctStatKeys indices below it fit a row
	has    bool
}

func pctInline(v float64) (int8, bool) {
	if v < float64(pctIsWide+1) || v > math.MaxInt8 || v != math.Trunc(v) || (v == 0 && math.Signbit(v)) {
		return 0, false
	}
	return int8(v), true
}

func (s *pctStore) row(g int) (int, bool) {
	if !s.groups.test(g) {
		return 0, false
	}
	return s.groups.rank(g) * int(s.cols), true
}

func (s *pctStore) get(g, st int) (float64, bool) {
	r, ok := s.row(g)
	if !ok || st >= int(s.cols) {
		return 0, false
	}
	switch c := s.vals[r+st]; c {
	case pctAbsent:
		return 0, false
	case pctIsWide:
		for _, w := range *s.wide {
			if w.group == g && w.stat == st {
				return w.v, true
			}
		}
		panic("pctStore: wide value missing")
	default:
		return float64(c), true
	}
}

func (s *pctStore) ensureGroup(g int) {
	s.has = true
	if s.groups.test(g) {
		return
	}
	if s.cols == 0 {
		s.cols = uint16(pctBaseCols)
	}
	at := s.groups.rank(g) * int(s.cols)
	s.groups.set(g)
	s.vals = slices.Insert(s.vals, at, slices.Repeat([]int8{pctAbsent}, int(s.cols))...)
}

func (s *pctStore) widen(n int) {
	if n <= int(s.cols) {
		return
	}
	n = pctRowWidth(max(n, pctBaseCols))
	rows := s.groups.count()
	next := slices.Repeat([]int8{pctAbsent}, rows*n)
	for r := 0; r < rows; r++ {
		copy(next[r*n:], s.vals[r*int(s.cols):(r+1)*int(s.cols)])
	}
	s.vals, s.cols = next, uint16(n)
}

func (s *pctStore) set(g, st int, v float64) {
	s.ensureGroup(g)
	s.widen(st + 1)
	r, _ := s.row(g)
	if s.vals[r+st] == pctIsWide {
		s.dropWide(func(w widePct) bool { return w.group == g && w.stat == st })
	}
	if c, ok := pctInline(v); ok {
		s.vals[r+st] = c
		return
	}
	s.vals[r+st] = pctIsWide
	var next []widePct
	if s.wide != nil {
		next = slices.Clone(*s.wide)
	}
	next = append(next, widePct{g, st, v})
	s.wide = &next
}

// setSized stores v, a percentile (-1 to 100), in a group and stat that already have a cell
// (ensureGroup, widen). It writes that one byte only, so different cells of one player may be
// written at the same time.
func (s *pctStore) setSized(g, st int, v float64) {
	r, ok := s.row(g)
	c, inline := pctInline(v)
	if !ok || !inline {
		panic(fmt.Sprintf("pctStore: no sized cell for %v in group %d", v, g))
	}
	s.vals[r+st] = c
}

func (s *pctStore) dropWide(match func(widePct) bool) {
	if s.wide == nil {
		return
	}
	next := slices.DeleteFunc(slices.Clone(*s.wide), match)
	s.wide = &next
}

func (s *pctStore) deleteGroup(g int) {
	r, ok := s.row(g)
	if !ok {
		return
	}
	s.vals = slices.Delete(slices.Clone(s.vals), r, r+int(s.cols))
	s.groups.clear(g)
	s.dropWide(func(w widePct) bool { return w.group == g })
}

func (s *pctStore) groupLen(g int) int {
	r, ok := s.row(g)
	if !ok {
		return 0
	}
	n := 0
	for _, c := range s.vals[r : r+int(s.cols)] {
		if c != pctAbsent {
			n++
		}
	}
	return n
}

// eachInGroup calls f with every stat of group g in index order.
func (s *pctStore) eachInGroup(g int, f func(st int, v float64) bool) {
	r, ok := s.row(g)
	if !ok {
		return
	}
	for st, c := range s.vals[r : r+int(s.cols)] {
		if c == pctAbsent {
			continue
		}
		v, _ := s.get(g, st)
		if !f(st, v) {
			return
		}
	}
}

func (s *pctStore) compact() { s.vals = exact(s.vals) }

func (s *pctStore) heapBytes() int64 {
	b := s.groups.heapBytes() + allocBytes(cap(s.vals))
	if s.wide != nil {
		b += allocBytes(24) + allocBytes(32*cap(*s.wide))
	}
	return b
}

func (s pctStore) MarshalJSON() ([]byte, error) {
	if !s.has {
		return []byte("null"), nil
	}
	return s.appendJSON(make([]byte, 0, 2+s.groups.count()*(24+12*int(s.cols))))
}

// appendJSON appends the store's JSON to b, which must be empty.
func (s pctStore) appendJSON(b []byte) ([]byte, error) {
	if !s.has {
		return append(b, "null"...), nil
	}
	groups, stats := pctGroupKeys.load(), pctStatKeys.load()
	b = append(b, '{')
	for _, g := range groups.sorted {
		if !s.groups.test(g) {
			continue
		}
		if len(b) > 1 {
			b = append(b, ',')
		}
		b = append(append(b, groups.keys[g].jsonName...), ':', '{')
		first := true
		for _, st := range stats.sorted {
			v, ok := s.get(g, st)
			if !ok {
				continue
			}
			if !first {
				b = append(b, ',')
			}
			first = false
			b = append(append(b, stats.keys[st].jsonName...), ':')
			var err error
			if b, err = appendJSONFloat(b, v); err != nil {
				return nil, err
			}
		}
		b = append(b, '}')
	}
	return append(b, '}'), nil
}

func (s *pctStore) UnmarshalJSON(data []byte) error {
	var m map[string]map[string]float64
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	*s = pctStoreFrom(m)
	return nil
}

func pctStoreFrom(m map[string]map[string]float64) pctStore {
	var s pctStore
	if m == nil {
		return s
	}
	s.has = true
	groups := make([]int, 0, len(m))
	width := 0
	for g, stats := range m {
		groups = append(groups, pctGroupKeys.intern(g))
		for st := range stats {
			width = max(width, pctStatKeys.intern(st)+1)
		}
	}
	if len(groups) == 0 {
		return s
	}
	slices.Sort(groups)
	s.cols = uint16(pctRowWidth(max(width, pctBaseCols)))
	s.vals = make([]int8, 0, len(groups)*int(s.cols))
	for _, g := range groups {
		s.ensureGroup(g)
		for st, v := range m[pctGroupKeys.name(g)] {
			s.set(g, pctStatKeys.intern(st), v)
		}
	}
	return s
}

func (s *pctStore) groupMap(g int) map[string]float64 {
	if !s.groups.test(g) {
		return nil
	}
	m := make(map[string]float64, s.groupLen(g))
	s.eachInGroup(g, func(st int, v float64) bool {
		m[pctStatKeys.name(st)] = v
		return true
	})
	return m
}

func (s *pctStore) toMap() map[string]map[string]float64 {
	if !s.has {
		return nil
	}
	m := make(map[string]map[string]float64, s.groups.count())
	s.groups.each(func(g, _ int) bool {
		m[pctGroupKeys.name(g)] = s.groupMap(g)
		return true
	})
	return m
}

// ---- role overalls ----

type roleEntry struct {
	name  uint16
	score int32
}

type roleStore struct {
	e    []roleEntry
	wide *[]int // every score, when one does not fit int32
	has  bool
}

func roleStoreFrom(roles []RoleOverallScore) roleStore {
	if roles == nil {
		return roleStore{}
	}
	s := roleStore{has: true, e: make([]roleEntry, len(roles))}
	var wide []int
	for i, r := range roles {
		s.e[i] = roleEntry{name: uint16(roleNameKeys.intern(r.RoleName)), score: int32(r.Score)}
		if int(int32(r.Score)) != r.Score && wide == nil {
			wide = make([]int, len(roles))
		}
	}
	if wide != nil {
		for i, r := range roles {
			wide[i] = r.Score
		}
		s.wide = &wide
	}
	return s
}

func (s *roleStore) at(i int) RoleOverallScore {
	score := int(s.e[i].score)
	if s.wide != nil {
		score = (*s.wide)[i]
	}
	return RoleOverallScore{RoleName: roleNameKeys.name(int(s.e[i].name)), Score: score}
}

func (s *roleStore) heapBytes() int64 {
	b := allocBytes(int(unsafe.Sizeof(roleEntry{})) * cap(s.e))
	if s.wide != nil {
		b += allocBytes(24) + allocBytes(8*cap(*s.wide))
	}
	return b
}

func (s roleStore) MarshalJSON() ([]byte, error) {
	if !s.has {
		return []byte("null"), nil
	}
	return s.appendJSON(make([]byte, 0, 2+48*len(s.e)))
}

// appendJSON appends the store's JSON to b, which must be empty.
func (s roleStore) appendJSON(b []byte) ([]byte, error) {
	if !s.has {
		return append(b, "null"...), nil
	}
	names := roleNameKeys.load()
	b = append(b, '[')
	for i := range s.e {
		if i > 0 {
			b = append(b, ',')
		}
		r := s.at(i)
		b = append(b, `{"roleName":`...)
		b = append(b, names.keys[s.e[i].name].jsonName...)
		b = append(b, `,"score":`...)
		b = strconv.AppendInt(b, int64(r.Score), 10)
		b = append(b, '}')
	}
	return append(b, ']'), nil
}

func (s *roleStore) UnmarshalJSON(data []byte) error {
	var roles []RoleOverallScore
	if err := json.Unmarshal(data, &roles); err != nil {
		return err
	}
	*s = roleStoreFrom(roles)
	return nil
}

func (s *roleStore) toSlice() []RoleOverallScore {
	if !s.has {
		return nil
	}
	out := make([]RoleOverallScore, len(s.e))
	for i := range s.e {
		out[i] = s.at(i)
	}
	return out
}

// ---- raw attribute strings ----

// rawStore keeps the export's cell text. Text that the player's own numeric attribute or stat
// renders back to byte for byte is not stored: its column is marked derived and the text is
// rebuilt on read (Player.RawAttr). Everything else (feet, DoB, "-", "22 (1)", masked ranges,
// unknown columns, odd decimals) is kept verbatim in exc.
type rawStore struct {
	derived bitset // columnKeys: text rebuilt from the attribute or stat
	listed  bitset // columnKeys: the column has an entry in exc (a speed-up for SetRawAttr; entries
	// stored before their column was registered lack the bit until compactRaw)
	exc     []rawEntry
	formats *rawFormats // the format rules derived text renders with; nil means defaultRawFormats
	has     bool
}

// rawFormats holds, per column, how a stat renders back to its raw text (statFormat bits) for
// the players of one parse or one Dataset load. Keeping them per Dataset means one export's
// formats (say a column with one decimal place where others have two) never decide what is
// derivable in another's.
type rawFormats struct {
	mu    sync.Mutex
	rules atomic.Pointer[[]*atomic.Uint32] // indexed by column; grown copy-on-write
}

func newRawFormats() *rawFormats { return &rawFormats{} }

// defaultRawFormats serves players built one at a time (tests, single conversions).
var defaultRawFormats = newRawFormats()

// ruleIfSet is column i's rule, 0 when it has none, without growing the table.
func (f *rawFormats) ruleIfSet(i int) uint32 {
	if f == nil {
		f = defaultRawFormats
	}
	if rs := f.rules.Load(); rs != nil && i < len(*rs) {
		return (*rs)[i].Load()
	}
	return 0
}

func (f *rawFormats) rule(i int) *atomic.Uint32 {
	if f == nil {
		f = defaultRawFormats
	}
	if rs := f.rules.Load(); rs != nil && i < len(*rs) {
		return (*rs)[i]
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var cur []*atomic.Uint32
	if rs := f.rules.Load(); rs != nil {
		cur = *rs
	}
	if i < len(cur) {
		return cur[i]
	}
	next := make([]*atomic.Uint32, max(i+1, columnKeys.len()))
	copy(next, cur)
	for k := len(cur); k < len(next); k++ {
		next[k] = new(atomic.Uint32)
	}
	f.rules.Store(&next)
	return next[i]
}

type rawEntry struct {
	key, val string
}

func (s *rawStore) find(key string) int {
	for k := range s.exc {
		if s.exc[k].key == key {
			return k
		}
	}
	return -1
}

func (s *rawStore) heapBytes() int64 {
	b := s.derived.heapBytes() + s.listed.heapBytes() + allocBytes(32*cap(s.exc))
	for _, e := range s.exc {
		if _, ok := columnKeys.lookup(e.key); !ok {
			b += allocBytes(len(e.key))
		}
		b += allocBytes(len(e.val))
	}
	return b
}

// statFormat bits, per column of a rawFormats: how a stat renders back to its raw text. Each part
// is fixed by the first value that needs it and never changes afterwards, so text marked derived
// always renders the same.
const (
	fmtDecSet   = 1 << 0
	fmtDecShift = 1 // 6 bits: decimal places
	fmtPct      = 1 << 7
	fmtCommaSet = 1 << 8
	fmtComma    = 1 << 9
)

// statTextShape reads the format of a number as exported: decimal places, a % suffix, commas.
func statTextShape(t string) (dec int, pct, commas, ok bool) {
	if strings.HasSuffix(t, "%") {
		pct, t = true, t[:len(t)-1]
	}
	t = strings.TrimPrefix(t, "-")
	digits, dot := 0, -1
	for i := 0; i < len(t); i++ {
		switch c := t[i]; {
		case c >= '0' && c <= '9':
			digits++
		case c == ',':
			commas = true
		case c == '.' && dot < 0:
			dot = i
		default:
			return 0, false, false, false
		}
	}
	if digits == 0 {
		return 0, false, false, false
	}
	if dot >= 0 {
		dec = len(t) - dot - 1
	}
	return dec, pct, commas, dec < 64
}

// appendStatText renders x with format r.
func appendStatText(b []byte, x float64, r uint32) []byte {
	start := len(b)
	b = strconv.AppendFloat(b, x, 'f', int(r>>fmtDecShift&63), 64)
	if r&fmtComma != 0 {
		digits := start
		if b[digits] == '-' {
			digits++
		}
		end := digits
		for end < len(b) && b[end] != '.' {
			end++
		}
		if n := end - digits; n > 3 {
			body := slices.Clone(b[digits:])
			b = b[:digits]
			for k := 0; k < n; k++ {
				if k > 0 && (n-k)%3 == 0 {
					b = append(b, ',')
				}
				b = append(b, body[k])
			}
			b = append(b, body[n:]...)
		}
	}
	if r&fmtPct != 0 {
		b = append(b, '%')
	}
	return b
}

// statRendersAs reports whether x renders to text under the column's format, settling the
// format's open parts from text.
func statRendersAs(rule *atomic.Uint32, x float64, text string) bool {
	dec, pct, commas, ok := statTextShape(text)
	if !ok || math.IsNaN(x) || math.IsInf(x, 0) {
		return false
	}
	r := rule.Load()
	for r&fmtDecSet == 0 {
		want := uint32(fmtDecSet | dec<<fmtDecShift)
		if pct {
			want |= fmtPct
		}
		rule.CompareAndSwap(r, r|want)
		r = rule.Load()
	}
	if int(r>>fmtDecShift&63) != dec || (r&fmtPct != 0) != pct {
		return false
	}
	var buf [48]byte
	plain := strconv.AppendFloat(buf[:0], math.Abs(x), 'f', dec, 64)
	if whole := bytes.IndexByte(plain, '.'); whole > 3 || (whole < 0 && len(plain) > 3) {
		for r&fmtCommaSet == 0 { // commas matter only from four whole digits on
			want := uint32(fmtCommaSet)
			if commas {
				want |= fmtComma
			}
			rule.CompareAndSwap(r, r|want)
			r = rule.Load()
		}
	}
	return string(appendStatText(buf[:0], x, r)) == text
}

// listAttributeFormat is one column's entry in a player list's attributeFormats: how a stat
// renders to its raw text. A reader renders x as x.toFixed(decimals), with thousands commas in
// the whole part when commas is set, then "%" when percent is set.
type listAttributeFormat struct {
	Decimals int  `json:"decimals"`
	Percent  bool `json:"percent,omitempty"`
	Commas   bool `json:"commas,omitempty"`
}

// listFormats is the attributeFormats table of a player list whose players render with f.
func (f *rawFormats) listFormats() map[string]listAttributeFormat {
	if f == nil {
		f = defaultRawFormats
	}
	out := map[string]listAttributeFormat{}
	rs := f.rules.Load()
	if rs == nil {
		return out
	}
	for i, rule := range *rs {
		r := rule.Load()
		if r&fmtDecSet == 0 || i >= columnKeys.len() {
			continue
		}
		out[columnKeys.name(i)] = listAttributeFormat{Decimals: int(r >> fmtDecShift & 63), Percent: r&fmtPct != 0, Commas: r&fmtComma != 0}
	}
	return out
}

// jsRendersStat reports whether a JavaScript reader rendering x with rule (see
// listAttributeFormat) gets exactly appendStatText's text. Number.prototype.toFixed rounds the
// exact binary value like strconv does, except on exact ties (toFixed rounds them away from zero,
// strconv to even); it also writes -0 as "0" and switches to exponent form from 1e21.
func jsRendersStat(x float64, rule uint32) bool {
	if rule&fmtDecSet == 0 || math.IsNaN(x) || math.IsInf(x, 0) || math.Abs(x) >= 1e21 || (x == 0 && math.Signbit(x)) {
		return false
	}
	dec := int(rule >> fmtDecShift & 63)
	s := math.Abs(x) * math.Pow10(dec)
	if s >= 1<<50 {
		return false // too coarse to tell a tie cheaply; send the text
	}
	if frac := s - math.Floor(s); math.Abs(frac-0.5) > 1e-6 {
		return true
	}
	// Near a tie: decide exactly. 2·|x|·10^dec is an odd integer only on a tie.
	prec := uint(64 + 4*dec)
	v := new(big.Float).SetPrec(prec).SetFloat64(math.Abs(x))
	v.Mul(v, new(big.Float).SetPrec(prec).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(dec)), nil)))
	v.Mul(v, big.NewFloat(2))
	if !v.IsInt() {
		return true
	}
	n, _ := v.Int(nil)
	return n.Bit(0) == 0
}

// appendJSONString appends s as a JSON string. Invalid UTF-8 becomes U+FFFD, as encoding/json
// writes it.
func appendJSONString(b []byte, s string) []byte {
	const hex = "0123456789abcdef"
	b = append(b, '"')
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			switch {
			case c == '"' || c == '\\':
				b = append(b, '\\', c)
			case c < 0x20:
				switch c {
				case '\n':
					b = append(b, '\\', 'n')
				case '\r':
					b = append(b, '\\', 'r')
				case '\t':
					b = append(b, '\\', 't')
				default:
					b = append(b, '\\', 'u', '0', '0', hex[c>>4], hex[c&15])
				}
			default:
				b = append(b, c)
			}
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			b = append(b, `�`...)
		} else {
			b = append(b, s[i:i+size]...)
		}
		i += size
	}
	return append(b, '"')
}
