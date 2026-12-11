package main

import (
	"iter"
	"math"
	"strconv"
	"strings"
)

// Player's per-player data is reached only through the accessors in this file
// (TestPlayerMapsOnlyThroughAccessors enforces it). Since impl 06 of .scratch/import-memory-impl
// it is stored compactly, in the registry-indexed stores of player_store.go.
//
// Each kind of data has the same shape of accessors:
//
//	Get(key) (v, ok)   a lookup; ok is false when the key is absent
//	Value(key) v       the lookup's value, the zero value when absent
//	Set(key, v)        stores a value, creating the storage when there is none
//	Count()            the number of entries
//	range iterator     every entry, in no particular order (callers must not rely on one)
//	Has…()             whether the storage exists at all: an absent store encodes as JSON null,
//	                   an empty one as {}, so the difference is part of the wire format
//
// The accessors never share storage with another Player unless the storage was shared already
// (a header copy of a published Dataset's player): writers that must not touch shared storage
// re-initialise it first (Init…/Clear…), as the percentile overlays do.

// attrSource is what the rating calculations read numeric attributes from.
type attrSource interface {
	Attr(key string) (int, bool)
	AttrCount() int
}

// attrMap adapts a plain map (weights, test fixtures, request bodies) to attrSource.
type attrMap map[string]int

// Attr implements attrSource.
func (m attrMap) Attr(key string) (int, bool) {
	v, ok := m[key]
	return v, ok
}

// AttrCount implements attrSource.
func (m attrMap) AttrCount() int { return len(m) }

// ---- Numeric attributes (1–20 scale, keyed by export column name) ----

// Attr returns a numeric attribute.
func (p *Player) Attr(key string) (int, bool) {
	i, ok := columnKeys.lookup(key)
	if !ok {
		return 0, false
	}
	return p.NumericAttributes.get(i)
}

// AttrValue returns a numeric attribute, or 0 when absent.
func (p *Player) AttrValue(key string) int {
	v, _ := p.Attr(key)
	return v
}

// SetAttr stores a numeric attribute.
func (p *Player) SetAttr(key string, v int) {
	i := columnKeys.intern(key)
	if p.Attributes.derived.test(i) {
		if old, ok := p.NumericAttributes.get(i); !ok || old != v {
			p.pinRaw(i)
		}
	}
	p.NumericAttributes.set(i, v)
}

// AttrCount is the number of numeric attributes.
func (p *Player) AttrCount() int { return p.NumericAttributes.count() }

// Attrs ranges over the numeric attributes.
func (p *Player) Attrs() iter.Seq2[string, int] {
	return func(yield func(string, int) bool) {
		p.NumericAttributes.each(func(i, v int) bool { return yield(columnKeys.name(i), v) })
	}
}

// HasAttrs reports whether the player has numeric-attribute storage (possibly empty).
func (p *Player) HasAttrs() bool { return p.NumericAttributes.has }

// InitAttrs gives the player new, empty numeric-attribute storage sized for hint entries.
func (p *Player) InitAttrs(hint int) {
	p.pinAllRaw()
	p.NumericAttributes = intStore{has: true, vals: make([]uint8, 0, hint)}
}

// ClearAttrs drops the numeric-attribute storage.
func (p *Player) ClearAttrs() {
	p.pinAllRaw()
	p.NumericAttributes = intStore{}
}

// AttrsCopy returns a new map of the numeric attributes (nil when there is no storage).
func (p *Player) AttrsCopy() map[string]int { return p.NumericAttributes.toMap() }

// ---- Raw attribute strings (the export's cell text, keyed by column name) ----

// RawAttr returns an attribute's raw text.
func (p *Player) RawAttr(key string) (string, bool) {
	// listed is not consulted: a column registered after its text was stored has an entry
	// without the bit.
	if i, ok := columnKeys.lookup(key); ok && p.Attributes.derived.test(i) {
		return p.renderRaw(i), true
	}
	if k := p.Attributes.find(key); k >= 0 {
		return p.Attributes.exc[k].val, true
	}
	return "", false
}

// RawAttrValue returns an attribute's raw text, or "" when absent.
func (p *Player) RawAttrValue(key string) string {
	v, _ := p.RawAttr(key)
	return v
}

// SetRawAttr stores an attribute's raw text. It is kept verbatim until compactStorage finds that
// the player's numeric value renders back to it.
func (p *Player) SetRawAttr(key, v string) {
	r := &p.Attributes
	r.has = true
	i, registered := columnKeys.lookup(key)
	if registered {
		r.derived.clear(i)
		if !r.listed.test(i) {
			r.listed.set(i)
			r.exc = append(r.exc, rawEntry{key: columnKeys.name(i), val: v})
			return
		}
	}
	if k := r.find(key); k >= 0 {
		r.exc[k].val = v
		return
	}
	r.exc = append(r.exc, rawEntry{key: key, val: v})
}

// RawAttrCount is the number of raw attributes.
func (p *Player) RawAttrCount() int { return p.Attributes.derived.count() + len(p.Attributes.exc) }

// RawAttrs ranges over the raw attributes.
func (p *Player) RawAttrs() iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		for k := 0; k < len(p.Attributes.exc); k++ {
			if e := p.Attributes.exc[k]; !yield(e.key, e.val) {
				return
			}
		}
		p.Attributes.derived.each(func(i, _ int) bool { return yield(columnKeys.name(i), p.renderRaw(i)) })
	}
}

// derivedRawCount is the number of raw attributes rebuilt from the player's values on read.
func (p *Player) derivedRawCount() int { return p.Attributes.derived.count() }

// HasRawAttrs reports whether the player has raw-attribute storage (possibly empty).
func (p *Player) HasRawAttrs() bool { return p.Attributes.has }

// InitRawAttrs gives the player new, empty raw-attribute storage sized for hint entries.
func (p *Player) InitRawAttrs(hint int) {
	p.Attributes = rawStore{has: true, exc: make([]rawEntry, 0, hint), formats: p.Attributes.formats}
}

// ClearRawAttrs drops the raw-attribute storage.
func (p *Player) ClearRawAttrs() { p.Attributes = rawStore{formats: p.Attributes.formats} }

// useRawFormats makes the player's derived raw text render with f, the format rules of the
// player's parse or Dataset load. Set it before the player is compacted.
func (p *Player) useRawFormats(f *rawFormats) { p.Attributes.formats = f }

// ReplaceRawAttrs makes m the player's raw attributes (nil drops them).
func (p *Player) ReplaceRawAttrs(m map[string]string) {
	p.Attributes = rawStore{formats: p.Attributes.formats}
	if m == nil {
		return
	}
	p.InitRawAttrs(len(m))
	for k, v := range m {
		p.SetRawAttr(k, v)
	}
	p.compactRaw()
}

// RawAttrsCopy returns a new map of the raw attributes (nil when there is no storage).
func (p *Player) RawAttrsCopy() map[string]string {
	if !p.Attributes.has {
		return nil
	}
	m := make(map[string]string, p.RawAttrCount())
	for k, v := range p.RawAttrs() {
		m[k] = v
	}
	return m
}

// renderRaw rebuilds a derived column's text from the attribute or stat it was derived from.
func (p *Player) renderRaw(i int) string {
	if v, ok := p.NumericAttributes.get(i); ok {
		return strconv.Itoa(v)
	}
	if x, ok := p.PerformanceStatsNumeric.get(i); ok {
		return string(appendStatText(nil, x, p.Attributes.formats.rule(i).Load()))
	}
	panic("raw attribute derived from a value the player no longer has: " + columnKeys.name(i))
}

// rendersAs reports whether column i's attribute or stat renders back to text exactly.
func (p *Player) rendersAs(i int, text string) bool {
	if v, ok := p.NumericAttributes.get(i); ok {
		var buf [24]byte
		return string(strconv.AppendInt(buf[:0], int64(v), 10)) == text
	}
	if x, ok := p.PerformanceStatsNumeric.get(i); ok {
		return statRendersAs(p.Attributes.formats.rule(i), x, text)
	}
	return false
}

// pinRaw stores column i's current text verbatim, before the value it is derived from changes.
func (p *Player) pinRaw(i int) {
	r := &p.Attributes
	if !r.derived.test(i) {
		return
	}
	text := p.renderRaw(i)
	r.derived.clear(i)
	r.listed.set(i)
	r.exc = append(r.exc, rawEntry{key: columnKeys.name(i), val: text})
}

func (p *Player) pinAllRaw() {
	if p.Attributes.derived.count() == 0 {
		return
	}
	var cols []int
	p.Attributes.derived.each(func(i, _ int) bool {
		cols = append(cols, i)
		return true
	})
	for _, i := range cols {
		p.pinRaw(i)
	}
}

// compactRaw drops the verbatim text the player's values render back to, and copies the rest out
// of whatever buffer it was cut from (a CSV record would otherwise stay alive with it).
func (p *Player) compactRaw() {
	r := &p.Attributes
	kept := 0
	for k := range r.exc {
		e := r.exc[k]
		if i, ok := columnKeys.lookup(e.key); ok && p.rendersAs(i, e.val) {
			r.listed.clear(i)
			r.derived.set(i)
			continue
		}
		kept++
	}
	exc := make([]rawEntry, 0, kept)
	for _, e := range r.exc {
		if i, ok := columnKeys.lookup(e.key); ok {
			if r.derived.test(i) {
				continue
			}
			r.listed.set(i) // the column may have been registered after its text was stored
			e.key = columnKeys.name(i)
		} else {
			e.key = strings.Clone(e.key)
		}
		e.val = strings.Clone(e.val)
		exc = append(exc, e)
	}
	r.exc = exc
}

// ---- Hidden attributes (from a save: 1–20, keyed by FM name) ----

// Hidden returns a hidden attribute.
func (p *Player) Hidden(key string) (int, bool) {
	i, ok := columnKeys.lookup(key)
	if !ok {
		return 0, false
	}
	return p.HiddenAttributes.get(i)
}

// HiddenValue returns a hidden attribute, or 0 when absent.
func (p *Player) HiddenValue(key string) int {
	v, _ := p.Hidden(key)
	return v
}

// HasHidden reports whether the player has hidden-attribute storage.
func (p *Player) HasHidden() bool { return p.HiddenAttributes.has }

// InitHidden gives the player new, empty hidden-attribute storage sized for hint entries.
func (p *Player) InitHidden(hint int) {
	p.HiddenAttributes = intStore{has: true, vals: make([]uint8, 0, hint)}
}

// SetHidden stores a hidden attribute.
func (p *Player) SetHidden(key string, v int) { p.HiddenAttributes.set(columnKeys.intern(key), v) }

// HiddenCount is the number of hidden attributes.
func (p *Player) HiddenCount() int { return p.HiddenAttributes.count() }

// HiddenAttrs ranges over the hidden attributes.
func (p *Player) HiddenAttrs() iter.Seq2[string, int] {
	return func(yield func(string, int) bool) {
		p.HiddenAttributes.each(func(i, v int) bool { return yield(columnKeys.name(i), v) })
	}
}

// ClearHidden drops the hidden-attribute storage.
func (p *Player) ClearHidden() { p.HiddenAttributes = intStore{} }

// HiddenCopy returns a new map of the hidden attributes (nil when there are none stored).
func (p *Player) HiddenCopy() map[string]int { return p.HiddenAttributes.toMap() }

// ---- Performance stats (numeric match statistics, keyed by export column name) ----

// Stat returns a performance stat.
func (p *Player) Stat(key string) (float64, bool) {
	i, ok := columnKeys.lookup(key)
	if !ok {
		return 0, false
	}
	return p.PerformanceStatsNumeric.get(i)
}

// StatValue returns a performance stat, or 0 when absent.
func (p *Player) StatValue(key string) float64 {
	v, _ := p.Stat(key)
	return v
}

// SetStat stores a performance stat.
func (p *Player) SetStat(key string, v float64) {
	i := columnKeys.intern(key)
	if p.Attributes.derived.test(i) && !p.NumericAttributes.bits.test(i) {
		if old, ok := p.PerformanceStatsNumeric.get(i); !ok || math.Float64bits(old) != math.Float64bits(v) {
			p.pinRaw(i)
		}
	}
	p.PerformanceStatsNumeric.set(i, v)
}

// StatCount is the number of performance stats.
func (p *Player) StatCount() int { return p.PerformanceStatsNumeric.count() }

// Stats ranges over the performance stats.
func (p *Player) Stats() iter.Seq2[string, float64] {
	return func(yield func(string, float64) bool) {
		p.PerformanceStatsNumeric.each(func(i int, v float64) bool { return yield(columnKeys.name(i), v) })
	}
}

// HasStats reports whether the player has performance-stat storage (possibly empty).
func (p *Player) HasStats() bool { return p.PerformanceStatsNumeric.has }

// InitStats gives the player new, empty performance-stat storage sized for hint entries.
func (p *Player) InitStats(hint int) {
	p.pinAllRaw()
	p.PerformanceStatsNumeric = statStore{has: true, vals: make([]float64, 0, hint)}
}

// ClearStats drops the performance-stat storage.
func (p *Player) ClearStats() {
	p.pinAllRaw()
	p.PerformanceStatsNumeric = statStore{}
}

// StatsCopy returns a new map of the performance stats (nil when there is no storage).
func (p *Player) StatsCopy() map[string]float64 { return p.PerformanceStatsNumeric.toMap() }

// ---- Performance percentiles (per comparison group, per stat) ----

// Percentile returns a stat's percentile within a comparison group.
func (p *Player) Percentile(group, stat string) (float64, bool) {
	g, ok := pctGroupKeys.lookup(group)
	if !ok {
		return 0, false
	}
	st, ok := pctStatKeys.lookup(stat)
	if !ok {
		return 0, false
	}
	return p.PerformancePercentiles.get(g, st)
}

// PercentileValue returns a stat's percentile within a group, or 0 when absent.
func (p *Player) PercentileValue(group, stat string) float64 {
	v, _ := p.Percentile(group, stat)
	return v
}

// SetPercentile stores a stat's percentile within a group, creating the storage as needed.
func (p *Player) SetPercentile(group, stat string, v float64) {
	p.PerformancePercentiles.set(pctGroupKeys.intern(group), pctStatKeys.intern(stat), v)
}

// HasPercentiles reports whether the player has percentile storage (possibly empty).
func (p *Player) HasPercentiles() bool { return p.PerformancePercentiles.has }

// InitPercentiles gives the player new, empty percentile storage. Storage shared with another
// player (a published Dataset) is left untouched.
func (p *Player) InitPercentiles() { p.PerformancePercentiles = pctStore{has: true} }

// ClearPercentiles drops the player's percentile storage (it then encodes as null). Storage
// shared with another player is left untouched.
func (p *Player) ClearPercentiles() { p.PerformancePercentiles = pctStore{} }

// HasPercentileGroup reports whether the player has a group (possibly empty).
func (p *Player) HasPercentileGroup(group string) bool {
	g, ok := pctGroupKeys.lookup(group)
	return ok && p.PerformancePercentiles.groups.test(g)
}

// EnsurePercentileGroup creates the percentile storage and the group when missing.
func (p *Player) EnsurePercentileGroup(group string) {
	p.PerformancePercentiles.ensureGroup(pctGroupKeys.intern(group))
}

// DeletePercentileGroup removes a group.
func (p *Player) DeletePercentileGroup(group string) {
	if g, ok := pctGroupKeys.lookup(group); ok {
		p.PerformancePercentiles.deleteGroup(g)
	}
}

// DropEmptyPercentileGroups removes the groups that have no stats, and trims the storage: the
// percentile passes call it last.
func (p *Player) DropEmptyPercentileGroups() {
	s := &p.PerformancePercentiles
	var empty []int
	s.groups.each(func(g, _ int) bool {
		if s.groupLen(g) == 0 {
			empty = append(empty, g)
		}
		return true
	})
	for _, g := range empty {
		s.deleteGroup(g)
	}
	s.compact()
}

// PercentileGroupCount is the number of groups.
func (p *Player) PercentileGroupCount() int { return p.PerformancePercentiles.groups.count() }

// PercentileGroupNames ranges over the group names.
func (p *Player) PercentileGroupNames() iter.Seq[string] {
	return func(yield func(string) bool) {
		p.PerformancePercentiles.groups.each(func(g, _ int) bool { return yield(pctGroupKeys.name(g)) })
	}
}

// PercentileGroup ranges over one group's stats.
func (p *Player) PercentileGroup(group string) iter.Seq2[string, float64] {
	return func(yield func(string, float64) bool) {
		g, ok := pctGroupKeys.lookup(group)
		if !ok {
			return
		}
		p.PerformancePercentiles.eachInGroup(g, func(st int, v float64) bool {
			return yield(pctStatKeys.name(st), v)
		})
	}
}

// PercentileGroupLen is the number of stats in a group.
func (p *Player) PercentileGroupLen(group string) int {
	g, ok := pctGroupKeys.lookup(group)
	if !ok {
		return 0
	}
	return p.PerformancePercentiles.groupLen(g)
}

// PercentileGroupCopy returns a new map of one group (nil when the group is absent).
func (p *Player) PercentileGroupCopy(group string) map[string]float64 {
	g, ok := pctGroupKeys.lookup(group)
	if !ok {
		return nil
	}
	return p.PerformancePercentiles.groupMap(g)
}

// PercentilesCopy returns a new map of every group (nil when there is no storage).
func (p *Player) PercentilesCopy() map[string]map[string]float64 {
	return p.PerformancePercentiles.toMap()
}

// ---- Role overalls (one score per role the player is rated for, best first) ----

// RoleOveralls ranges over the role overalls in order.
func (p *Player) RoleOveralls() iter.Seq2[int, RoleOverallScore] {
	return func(yield func(int, RoleOverallScore) bool) {
		for i := range p.RoleSpecificOveralls.e {
			if !yield(i, p.RoleSpecificOveralls.at(i)) {
				return
			}
		}
	}
}

// RoleOverallCount is the number of role overalls.
func (p *Player) RoleOverallCount() int { return len(p.RoleSpecificOveralls.e) }

// RoleOverallAt returns the i-th role overall.
func (p *Player) RoleOverallAt(i int) RoleOverallScore { return p.RoleSpecificOveralls.at(i) }

// HasRoleOveralls reports whether the player has role-overall storage (possibly empty): an
// absent list encodes as JSON null, an empty one as [].
func (p *Player) HasRoleOveralls() bool { return p.RoleSpecificOveralls.has }

// SetRoleOveralls makes roles the player's role overalls (nil drops them). The slice is copied.
func (p *Player) SetRoleOveralls(roles []RoleOverallScore) {
	p.RoleSpecificOveralls = roleStoreFrom(roles)
}

// WithRoles returns p with roles as its role overalls (see SetRoleOveralls): a builder for
// literals, like WithMaps.
func (p Player) WithRoles(roles []RoleOverallScore) Player {
	p.SetRoleOveralls(roles)
	return p
}

// RoleOverallsCopy returns a new slice of the role overalls (nil when there is no storage).
func (p *Player) RoleOverallsCopy() []RoleOverallScore { return p.RoleSpecificOveralls.toSlice() }

// ---- Whole-player helpers ----

// PlayerMaps carries a player's per-player data in plain maps: for building players (tests,
// fixtures, conversions) and for taking it out whole. A nil map means "no storage".
type PlayerMaps struct {
	Raw         map[string]string
	Attrs       map[string]int
	Stats       map[string]float64
	Percentiles map[string]map[string]float64
	Hidden      map[string]int
}

// SetMaps replaces the player's per-player data with m. The maps are copied into the player's
// storage.
func (p *Player) SetMaps(m PlayerMaps) {
	p.NumericAttributes = intStoreFrom(m.Attrs)
	p.HiddenAttributes = intStoreFrom(m.Hidden)
	p.PerformanceStatsNumeric = statStoreFrom(m.Stats)
	p.PerformancePercentiles = pctStoreFrom(m.Percentiles)
	p.ReplaceRawAttrs(m.Raw)
}

// WithMaps returns p with its per-player data replaced by m (see SetMaps): a builder for
// literals, as in Player{Name: "A"}.WithMaps(PlayerMaps{Attrs: ...}).
func (p Player) WithMaps(m PlayerMaps) Player {
	p.SetMaps(m)
	return p
}

// MapsCopy returns new maps of all the player's per-player data.
func (p *Player) MapsCopy() PlayerMaps {
	return PlayerMaps{
		Raw:         p.RawAttrsCopy(),
		Attrs:       p.AttrsCopy(),
		Stats:       p.StatsCopy(),
		Percentiles: p.PercentilesCopy(),
		Hidden:      p.HiddenCopy(),
	}
}

// copyDataFrom gives p its own copy of all of src's per-player data, role overalls included.
func (p *Player) copyDataFrom(src *Player) {
	clone := func(b bitset) bitset {
		if b.hi != nil {
			hi := append([]uint64(nil), *b.hi...)
			b.hi = &hi
		}
		return b
	}
	a := src.NumericAttributes
	a.bits, a.vals = clone(a.bits), exact(append([]uint8(nil), a.vals...))
	h := src.HiddenAttributes
	h.bits, h.vals = clone(h.bits), exact(append([]uint8(nil), h.vals...))
	st := src.PerformanceStatsNumeric
	st.bits, st.vals = clone(st.bits), exact(append([]float64(nil), st.vals...))
	pc := src.PerformancePercentiles
	pc.groups, pc.vals = clone(pc.groups), exact(append([]int8(nil), pc.vals...))
	r := src.Attributes
	r.derived, r.listed, r.exc = clone(r.derived), clone(r.listed), exact(append([]rawEntry(nil), r.exc...))
	ro := src.RoleSpecificOveralls
	ro.e = exact(append([]roleEntry(nil), ro.e...))
	// The wide lists are copied on every change, so sharing them is safe.
	p.NumericAttributes, p.HiddenAttributes, p.PerformanceStatsNumeric = a, h, st
	p.PerformancePercentiles, p.Attributes, p.RoleSpecificOveralls = pc, r, ro
}

// compactStorage finishes building a player: raw text its values render back to is dropped, and
// every packed slice is trimmed to its length (see player_store.go on sharing).
func (p *Player) compactStorage() {
	p.compactRaw()
	p.NumericAttributes.compact()
	p.HiddenAttributes.compact()
	p.PerformanceStatsNumeric.compact()
	p.PerformancePercentiles.compact()
}

// dataSizeBytes bounds the heap the per-player data takes (see computeDatasetSize).
func (p *Player) dataSizeBytes() int64 {
	return p.NumericAttributes.heapBytes() + p.HiddenAttributes.heapBytes() +
		p.PerformanceStatsNumeric.heapBytes() + p.PerformancePercentiles.heapBytes() +
		p.Attributes.heapBytes() + p.RoleSpecificOveralls.heapBytes()
}

// ptrTo returns a pointer to a copy of v (for building *Player literals with WithMaps).
func ptrTo[T any](v T) *T { return &v }

// ---- The player list's raw text (GET /api/players/{id} and the upload response) ----

// listRawFormats is the format rules the player's derived stat text renders with.
func (p *Player) listRawFormats() *rawFormats {
	if p.Attributes.formats == nil {
		return defaultRawFormats
	}
	return p.Attributes.formats
}

// appendListRawAttributes appends the player's sparse rawAttributes as a JSON object: what a list
// reader needs, besides numericAttributes, performanceStatsNumeric and the list's
// attributeFormats (env's rules), to rebuild the player's raw attribute text exactly. The reader
// renders each stat with its format (String(v) when it has none), then each numeric attribute
// as String(v), then applies this object: a string replaces the rebuilt text, null removes the
// key. So the object holds every text the rebuild would not reproduce (the verbatim exceptions,
// and derived stats JavaScript would render differently) and a null for every value without
// raw text. It appends nothing when the rebuild is already exact.
func (p *Player) appendListRawAttributes(b []byte, env *rawFormats) []byte {
	start := len(b)
	field := func(key string) {
		if len(b) == start {
			b = append(b, '{')
		} else {
			b = append(b, ',')
		}
		b = appendJSONString(b, key)
		b = append(b, ':')
	}
	r := &p.Attributes
	for _, e := range r.exc {
		field(e.key)
		b = appendJSONString(b, e.val)
	}
	sameRules := p.listRawFormats() == env
	r.derived.each(func(i, _ int) bool {
		if _, ok := p.NumericAttributes.get(i); ok {
			return true // String(v) is the text
		}
		if x, _ := p.PerformanceStatsNumeric.get(i); !sameRules || !jsRendersStat(x, env.ruleIfSet(i)) {
			field(columnKeys.name(i))
			b = appendJSONString(b, p.renderRaw(i))
		}
		return true
	})
	hasRaw := func(i int) bool {
		return r.derived.test(i) || r.listed.test(i) || r.find(columnKeys.name(i)) >= 0
	}
	p.NumericAttributes.each(func(i, _ int) bool {
		if !hasRaw(i) {
			field(columnKeys.name(i))
			b = append(b, "null"...)
		}
		return true
	})
	p.PerformanceStatsNumeric.each(func(i int, _ float64) bool {
		if _, isAttr := p.NumericAttributes.get(i); !isAttr && !hasRaw(i) {
			field(columnKeys.name(i))
			b = append(b, "null"...)
		}
		return true
	})
	if len(b) > start {
		b = append(b, '}')
	}
	return b
}
