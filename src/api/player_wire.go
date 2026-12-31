package main

import (
	"fmt"
	"math"
	"slices"

	pb "api/proto"
)

// player_wire.go converts players to and from the persisted record (StoredPlayer, see
// proto/stored_dataset.proto). Like player_access.go it reads the stores directly: it is the
// only other file TestPlayerMapsOnlyThroughAccessors allows to.

// Bits of StoredPlayer.present.
const (
	wireHasRaw = 1 << iota
	wireHasAttrs
	wireHasStats
	wireHasPct
	wireHasHidden
	wireHasRoles
	wireHasParsedPositions
	wireHasShortPositions
	wireHasPositionGroups
	wireHasOutOfPossessionRoles
)

// wireNums are the Player numbers StoredPlayer.ints carries, in order, before the Appearance,
// the player's reputation, the club's, the Traits and WorldReputation. Only ever append, after those: Datasets stored with fewer still read, leaving the
// rest 0.
var wireNums = [...]playerNum{numPAC, numSHO, numPAS, numDRI, numDEF, numPHY, numGK, numDIV, numHAN, numREF,
	numKIC, numSPD, numPOS, numOverall, numTotalStats, numMBR, numCA, numSaveCA, numPA,
	numContractDays, numCondition, numSharpness, numTeamSlot}

// ---- encoding ----

// wireTable maps one registry's indices to wire indices: the registry entries a Dataset uses,
// numbered in registry order, so a player's members keep their order on the wire.
type wireTable struct {
	used  []uint64 // registry indices in use
	index []int32  // registry index → wire index
	names []string // wire index → name
}

func (t *wireTable) add(i int) {
	w := i >> 6
	if w >= len(t.used) {
		t.used = append(t.used, make([]uint64, w+1-len(t.used))...)
	}
	t.used[w] |= 1 << (i & 63)
}

func (t *wireTable) addAll(b *bitset) {
	for k := 0; k < b.words(); k++ {
		if v := b.word(k); v != 0 {
			if k >= len(t.used) {
				t.used = append(t.used, make([]uint64, k+1-len(t.used))...)
			}
			t.used[k] |= v
		}
	}
}

func (t *wireTable) number(r *keyRegistry) {
	t.index = make([]int32, len(t.used)*64)
	for i := range len(t.index) {
		if t.used[i>>6]&(1<<(i&63)) != 0 {
			t.index[i] = int32(len(t.names))
			t.names = append(t.names, r.name(i))
		}
	}
}

// wireEncoder writes the players of one Dataset as StoredPlayer records.
type wireEncoder struct {
	cols, groups, stats, roles wireTable
	formats                    map[*rawFormats]uint32
	formatList                 []*rawFormats
	rec                        pb.StoredPlayer
	// Reused entries for the record's repeated messages, so encoding allocates nothing per
	// player (garbage would raise the persist's peak heap by a GC cycle's worth).
	excSlab  []*pb.StoredRawEntry
	wideSlab []*pb.StoredWidePercentile
}

func (e *wireEncoder) excEntry(k int) *pb.StoredRawEntry {
	for len(e.excSlab) <= k {
		e.excSlab = append(e.excSlab, &pb.StoredRawEntry{})
	}
	return e.excSlab[k]
}

func (e *wireEncoder) wideEntry(k int) *pb.StoredWidePercentile {
	for len(e.wideSlab) <= k {
		e.wideSlab = append(e.wideSlab, &pb.StoredWidePercentile{})
	}
	return e.wideSlab[k]
}

// newWireEncoder builds the wire tables for players: every key any of them uses.
func newWireEncoder(players []Player) *wireEncoder {
	e := &wireEncoder{formats: map[*rawFormats]uint32{}}
	for i := range players {
		p := &players[i]
		e.cols.addAll(&p.NumericAttributes.bits)
		e.cols.addAll(&p.HiddenAttributes.bits)
		e.cols.addAll(&p.PerformanceStatsNumeric.bits)
		e.cols.addAll(&p.Attributes.derived)
		for _, x := range p.Attributes.exc {
			if c, ok := columnKeys.lookup(x.key); ok {
				e.cols.add(c)
			}
		}
		if p.Attributes.has {
			f := p.Attributes.formats
			if f == nil {
				f = defaultRawFormats
			}
			if _, ok := e.formats[f]; !ok {
				e.formats[f] = uint32(len(e.formatList))
				e.formatList = append(e.formatList, f)
			}
		}
		pc := &p.PerformancePercentiles
		e.groups.addAll(&pc.groups)
		for k := 0; k < len(pc.vals); k++ {
			if pc.vals[k] != pctAbsent {
				e.stats.add(k % int(pc.cols))
			}
		}
		for _, roles := range [][]roleEntry{p.RoleSpecificOveralls.e, p.OutOfPossessionRoles.e} {
			for _, r := range roles {
				e.roles.add(int(r.name))
			}
		}
	}
	e.cols.number(columnKeys)
	e.groups.number(pctGroupKeys)
	e.stats.number(pctStatKeys)
	e.roles.number(roleNameKeys)
	return e
}

// header fills h's key tables and format rules.
func (e *wireEncoder) header(h *pb.StoredDatasetHeader) {
	h.Columns, h.PctGroups, h.PctStats, h.Roles = e.cols.names, e.groups.names, e.stats.names, e.roles.names
	for _, f := range e.formatList {
		t := &pb.StoredFormatTable{Rules: make([]uint32, len(e.cols.names))}
		for i, w := range e.cols.index {
			if e.cols.used[i>>6]&(1<<(i&63)) != 0 {
				t.Rules[w] = f.ruleIfSet(i)
			}
		}
		h.RawFormats = append(h.RawFormats, t)
	}
}

// appendMask sets the wire bit of each member of b in mask (grown as needed).
func appendMask(mask []byte, b *bitset, t *wireTable) []byte {
	mask = mask[:0]
	b.each(func(i, _ int) bool {
		w := int(t.index[i])
		if n := w>>3 + 1; n > len(mask) {
			mask = append(mask, make([]byte, n-len(mask))...)
		}
		mask[w>>3] |= 1 << (w & 7)
		return true
	})
	return mask
}

func encodeIntStore(s *intStore, t *wireTable, mask, vals []byte, wide []int64) ([]byte, []byte, []int64) {
	mask = appendMask(mask, &s.bits, t)
	vals = append(vals[:0], s.vals...)
	wide = wide[:0]
	s.each(func(_, v int) bool {
		if v < 0 || v >= intWide {
			wide = append(wide, int64(v))
		}
		return true
	})
	return mask, vals, wide
}

// record returns p as a StoredPlayer. The record is reused: it is valid until the next call.
func (e *wireEncoder) record(p *Player) *pb.StoredPlayer {
	r := &e.rec
	r.Uid, r.Name, r.Position, r.Age = p.UID, p.Name, p.Position(), p.Age()
	club, nation, character, loan := p.club.value(), p.nation.value(), p.character.value(), p.loan.value()
	r.Club, r.Division, r.BasedIn = club.name, club.division, club.basedIn
	r.TransferValue, r.Wage = p.TransferValue(), p.Wage()
	r.Personality, r.MediaHandling = character.personality, character.mediaHandling
	r.Nationality, r.NationalityIso, r.NationalityFifaCode = nation.name, nation.iso, nation.fifa
	r.AttributeMasked = p.AttributeMasked
	r.ParsedPositions, r.ShortPositions, r.PositionGroups = p.ParsedPositions(), p.ShortPositions(), p.PositionGroups()
	r.Ints = r.Ints[:0]
	for _, n := range wireNums {
		r.Ints = append(r.Ints, int64(p.num(n)))
	}
	r.Ints = append(r.Ints, int64(p.Appearance), int64(p.Reputation()), int64(club.reputation), int64(p.Traits), int64(p.WorldReputation()))
	r.BestRoleOverall, r.TransferValueAmount, r.WageAmount, r.Inf = p.BestRoleOverall(), p.TransferValueAmount, p.WageAmount, p.Inf()
	r.ContractEnd = p.ContractEnd()
	r.ClubJoinDate, r.SecondNationalities = p.ClubJoinDate(), p.SecondNationalities()
	r.ParentClub, r.ParentDivision, r.LoanEnd = loan.club, loan.division, loan.end

	var present uint32
	flag := func(bit uint32, on bool) {
		if on {
			present |= bit
		}
	}
	flag(wireHasRaw, p.Attributes.has)
	flag(wireHasAttrs, p.NumericAttributes.has)
	flag(wireHasStats, p.PerformanceStatsNumeric.has)
	flag(wireHasPct, p.PerformancePercentiles.has)
	flag(wireHasHidden, p.HiddenAttributes.has)
	flag(wireHasRoles, p.RoleSpecificOveralls.has)
	flag(wireHasParsedPositions, p.ParsedPositions() != nil)
	flag(wireHasShortPositions, p.ShortPositions() != nil)
	flag(wireHasPositionGroups, p.PositionGroups() != nil)
	flag(wireHasOutOfPossessionRoles, p.OutOfPossessionRoles.has)
	r.Present = present

	r.AttrMask, r.AttrVals, r.AttrWide = encodeIntStore(&p.NumericAttributes, &e.cols, r.AttrMask, r.AttrVals, r.AttrWide)
	r.HiddenMask, r.HiddenVals, r.HiddenWide = encodeIntStore(&p.HiddenAttributes, &e.cols, r.HiddenMask, r.HiddenVals, r.HiddenWide)

	st := &p.PerformanceStatsNumeric
	r.StatMask = appendMask(r.StatMask, &st.bits, &e.cols)
	r.StatVals = append(r.StatVals[:0], st.vals...)

	pc := &p.PerformancePercentiles
	r.PctGroupMask = appendMask(r.PctGroupMask, &pc.groups, &e.groups)
	width := len(e.stats.names)
	r.PctCells = r.PctCells[:0]
	r.PctWide = r.PctWide[:0]
	pc.groups.each(func(g, row int) bool {
		start := len(r.PctCells)
		for range width {
			r.PctCells = append(r.PctCells, 0x80) // pctAbsent
		}
		for st, c := range pc.vals[row*int(pc.cols) : (row+1)*int(pc.cols)] {
			if c == pctAbsent {
				continue
			}
			w := int(e.stats.index[st])
			r.PctCells[start+w] = byte(c)
			if c == pctIsWide {
				v, _ := pc.get(g, st)
				x := e.wideEntry(len(r.PctWide))
				x.Group, x.Stat, x.Value = uint32(e.groups.index[g]), uint32(w), v
				r.PctWide = append(r.PctWide, x)
			}
		}
		return true
	})

	r.RoleNames, r.RoleScores = e.appendRoles(&p.RoleSpecificOveralls, r.RoleNames[:0], r.RoleScores[:0])
	r.OopRoleNames, r.OopRoleScores = e.appendRoles(&p.OutOfPossessionRoles, r.OopRoleNames[:0], r.OopRoleScores[:0])

	raw := &p.Attributes
	r.RawDerived = appendMask(r.RawDerived, &raw.derived, &e.cols)
	r.RawExc = r.RawExc[:0]
	for k, x := range raw.exc {
		entry := e.excEntry(k)
		entry.Col, entry.Key, entry.Val = 0, "", x.val
		if c, ok := columnKeys.lookup(x.key); ok {
			entry.Col = uint32(e.cols.index[c]) + 1
		} else {
			entry.Key = x.key
		}
		r.RawExc = append(r.RawExc, entry)
	}
	r.RawFormats = 0
	if raw.has {
		f := raw.formats
		if f == nil {
			f = defaultRawFormats
		}
		r.RawFormats = e.formats[f]
	}
	return r
}

func (e *wireEncoder) appendRoles(s *roleStore, names []uint32, scores []int64) ([]uint32, []int64) {
	for i := range s.e {
		names = append(names, uint32(e.roles.index[s.e[i].name]))
		scores = append(scores, int64(s.at(i).Score))
	}
	return names, scores
}

// ---- decoding ----

// wireResolver maps one header table's wire indices to this process's registry, registering
// names on first use.
type wireResolver struct {
	reg   *keyRegistry
	names []string
	local []int32 // -1: not resolved yet
}

func newWireResolver(reg *keyRegistry, names []string) wireResolver {
	local := make([]int32, len(names))
	for i := range local {
		local[i] = -1
	}
	return wireResolver{reg: reg, names: names, local: local}
}

func (r *wireResolver) index(w uint32) (int, error) {
	if int(w) >= len(r.names) {
		return 0, fmt.Errorf("stored dataset: key %d outside a table of %d", w, len(r.names))
	}
	if l := r.local[w]; l >= 0 {
		return int(l), nil
	}
	l := r.reg.intern(r.names[w])
	r.local[w] = int32(l)
	return l, nil
}

// wireDecoder rebuilds players from StoredPlayer records, against one header.
type wireDecoder struct {
	cols, groups, stats, roles wireResolver
	formats                    []*rawFormats
	pairs                      []wideInt
	fpairs                     []statPair
}

type statPair struct {
	idx int
	v   float64
}

func newWireDecoder(h *pb.StoredDatasetHeader) (*wireDecoder, error) {
	d := &wireDecoder{
		cols:   newWireResolver(columnKeys, h.GetColumns()),
		groups: newWireResolver(pctGroupKeys, h.GetPctGroups()),
		stats:  newWireResolver(pctStatKeys, h.GetPctStats()),
		roles:  newWireResolver(roleNameKeys, h.GetRoles()),
	}
	for _, t := range h.GetRawFormats() {
		f := newRawFormats()
		for w, rule := range t.GetRules() {
			if rule == 0 {
				continue
			}
			i, err := d.cols.index(uint32(w))
			if err != nil {
				return nil, err
			}
			f.rule(i).Store(rule)
		}
		d.formats = append(d.formats, f)
	}
	return d, nil
}

// maskMembers calls f with each wire index in mask, in order.
func maskMembers(mask []byte, f func(w uint32) error) error {
	for k, b := range mask {
		for ; b != 0; b &= b - 1 {
			bit := 0
			for b&(1<<bit) == 0 {
				bit++
			}
			if err := f(uint32(k*8 + bit)); err != nil {
				return err
			}
		}
	}
	return nil
}

var errStoredRecord = fmt.Errorf("stored dataset: malformed player record")

func (d *wireDecoder) intStore(has bool, mask, vals []byte, wide []int64) (intStore, error) {
	if !has {
		return intStore{}, nil
	}
	d.pairs = d.pairs[:0]
	k, nw := 0, 0
	err := maskMembers(mask, func(w uint32) error {
		i, err := d.cols.index(w)
		if err != nil {
			return err
		}
		if k >= len(vals) {
			return errStoredRecord
		}
		v := int(vals[k])
		k++
		if v == intWide {
			if nw >= len(wide) {
				return errStoredRecord
			}
			v = int(wide[nw])
			nw++
		}
		d.pairs = append(d.pairs, wideInt{i, v})
		return nil
	})
	if err != nil {
		return intStore{}, err
	}
	if k != len(vals) || nw != len(wide) {
		return intStore{}, errStoredRecord
	}
	if !slices.IsSortedFunc(d.pairs, func(a, b wideInt) int { return a.idx - b.idx }) {
		slices.SortFunc(d.pairs, func(a, b wideInt) int { return a.idx - b.idx })
	}
	s := intStore{has: true, vals: make([]uint8, len(d.pairs))}
	var w []wideInt
	for n, x := range d.pairs {
		s.bits.set(x.idx)
		if x.v >= 0 && x.v < intWide {
			s.vals[n] = uint8(x.v)
			continue
		}
		s.vals[n] = intWide
		w = append(w, x)
	}
	if w != nil {
		s.wide = &w
	}
	return s, nil
}

func (d *wireDecoder) statStore(has bool, mask []byte, vals []float64) (statStore, error) {
	if !has {
		return statStore{}, nil
	}
	d.fpairs = d.fpairs[:0]
	k := 0
	err := maskMembers(mask, func(w uint32) error {
		i, err := d.cols.index(w)
		if err != nil {
			return err
		}
		if k >= len(vals) {
			return errStoredRecord
		}
		d.fpairs = append(d.fpairs, statPair{i, vals[k]})
		k++
		return nil
	})
	if err != nil {
		return statStore{}, err
	}
	if k != len(vals) {
		return statStore{}, errStoredRecord
	}
	if !slices.IsSortedFunc(d.fpairs, func(a, b statPair) int { return a.idx - b.idx }) {
		slices.SortFunc(d.fpairs, func(a, b statPair) int { return a.idx - b.idx })
	}
	s := statStore{has: true, vals: make([]float64, len(d.fpairs))}
	for n, x := range d.fpairs {
		s.bits.set(x.idx)
		s.vals[n] = x.v
	}
	return s, nil
}

func (d *wireDecoder) pctStore(has bool, r *pb.StoredPlayer) (pctStore, error) {
	var s pctStore
	if !has {
		return s, nil
	}
	s.has = true
	width := len(d.stats.names)
	cells, wide := r.GetPctCells(), r.GetPctWide()
	row, nw := 0, 0
	err := maskMembers(r.GetPctGroupMask(), func(wg uint32) error {
		g, err := d.groups.index(wg)
		if err != nil {
			return err
		}
		if (row+1)*width > len(cells) {
			return errStoredRecord
		}
		s.ensureGroup(g)
		for ws, c := range cells[row*width : (row+1)*width] {
			cell := int8(c)
			if cell == pctAbsent {
				continue
			}
			st, err := d.stats.index(uint32(ws))
			if err != nil {
				return err
			}
			v := float64(cell)
			if cell == pctIsWide {
				if nw >= len(wide) || wide[nw].GetGroup() != wg || wide[nw].GetStat() != uint32(ws) {
					return errStoredRecord
				}
				v = wide[nw].GetValue()
				nw++
			}
			s.set(g, st, v)
		}
		row++
		return nil
	})
	if err != nil {
		return pctStore{}, err
	}
	if row*width != len(cells) || nw != len(wide) {
		return pctStore{}, errStoredRecord
	}
	s.compact()
	return s, nil
}

func (d *wireDecoder) roleStore(has bool, names []uint32, scores []int64) (roleStore, error) {
	if !has {
		return roleStore{}, nil
	}
	if len(names) != len(scores) {
		return roleStore{}, errStoredRecord
	}
	s := roleStore{has: true, e: make([]roleEntry, len(names))}
	var wide []int
	for i, w := range names {
		n, err := d.roles.index(w)
		if err != nil {
			return roleStore{}, err
		}
		s.e[i] = roleEntry{name: uint16(n), score: int32(scores[i])}
		if scores[i] != int64(int32(scores[i])) && wide == nil {
			wide = make([]int, len(names))
		}
	}
	if wide != nil {
		for i, v := range scores {
			wide[i] = int(v)
		}
		s.wide = &wide
	}
	return s, nil
}

func (d *wireDecoder) rawStore(has bool, r *pb.StoredPlayer) (rawStore, error) {
	if !has {
		return rawStore{}, nil
	}
	s := rawStore{has: true}
	if t := r.GetRawFormats(); int(t) < len(d.formats) {
		s.formats = d.formats[t]
	} else if len(r.GetRawDerived()) > 0 {
		return rawStore{}, errStoredRecord
	}
	err := maskMembers(r.GetRawDerived(), func(w uint32) error {
		i, err := d.cols.index(w)
		if err != nil {
			return err
		}
		s.derived.set(i)
		return nil
	})
	if err != nil {
		return rawStore{}, err
	}
	if exc := r.GetRawExc(); len(exc) > 0 {
		s.exc = make([]rawEntry, len(exc))
		for k, x := range exc {
			key := x.GetKey()
			if c := x.GetCol(); c > 0 {
				if int(c) > len(d.cols.names) {
					return rawStore{}, errStoredRecord
				}
				key = d.cols.names[c-1]
			}
			// Raw text never registers a column; it uses the registry's copy of a known name.
			if i, ok := columnKeys.lookup(key); ok {
				key = columnKeys.name(i)
				s.listed.set(i)
			}
			s.exc[k] = rawEntry{key: key, val: x.GetVal()}
		}
	}
	return s, nil
}

// player fills p from r. p must be a zero Player.
func (d *wireDecoder) player(r *pb.StoredPlayer, p *Player) error {
	p.UID, p.Name, p.AttributeMasked = r.GetUid(), r.GetName(), r.GetAttributeMasked()
	p.TransferValueAmount, p.WageAmount = r.GetTransferValueAmount(), r.GetWageAmount()
	clubReputation := 0
	if ints := r.GetInts(); len(ints) > len(wireNums)+2 {
		clubReputation = int(ints[len(wireNums)+2])
	}
	p.club = share(sharedClub{r.GetClub(), r.GetDivision(), r.GetBasedIn(), clubReputation})
	p.nation = share(sharedNation{r.GetNationality(), r.GetNationalityIso(), r.GetNationalityFifaCode()})
	p.character = share(sharedCharacter{r.GetPersonality(), r.GetMediaHandling()})
	p.loan = share(sharedLoan{r.GetParentClub(), r.GetParentDivision(), r.GetLoanEnd()})
	p.age, p.transferValue, p.wage = share(r.GetAge()), share(r.GetTransferValue()), share(r.GetWage())
	p.bestRole, p.inf = share(r.GetBestRoleOverall()), share(r.GetInf())
	p.contractEnd, p.clubJoinDate = share(r.GetContractEnd()), share(r.GetClubJoinDate())
	present := r.GetPresent()
	list := func(bit uint32, s []string) []string {
		if present&bit == 0 {
			return nil
		}
		if s == nil {
			return []string{}
		}
		return s
	}
	p.positions = sharePositions(r.GetPosition(), list(wireHasParsedPositions, r.GetParsedPositions()),
		list(wireHasShortPositions, r.GetShortPositions()), list(wireHasPositionGroups, r.GetPositionGroups()))
	if nations := r.GetSecondNationalities(); len(nations) > 0 {
		p.otherNations = shareNations(nations)
	}
	for i, x := range r.GetInts() {
		switch {
		case x < math.MinInt || x > math.MaxInt:
			return errStoredRecord
		case i < len(wireNums):
			p.setNum(wireNums[i], int(x))
		case i == len(wireNums):
			p.Appearance = Appearance(x)
		case i == len(wireNums)+1:
			p.setNum(numReputation, int(x))
		case i == len(wireNums)+3:
			p.Traits = Traits(x)
		case i == len(wireNums)+4 && x != 0:
			p.setWideNum(numWorldReputation, int(x), true)
		}
	}

	var err error
	if p.NumericAttributes, err = d.intStore(present&wireHasAttrs != 0, r.GetAttrMask(), r.GetAttrVals(), r.GetAttrWide()); err != nil {
		return err
	}
	if p.HiddenAttributes, err = d.intStore(present&wireHasHidden != 0, r.GetHiddenMask(), r.GetHiddenVals(), r.GetHiddenWide()); err != nil {
		return err
	}
	if p.PerformanceStatsNumeric, err = d.statStore(present&wireHasStats != 0, r.GetStatMask(), r.GetStatVals()); err != nil {
		return err
	}
	if p.PerformancePercentiles, err = d.pctStore(present&wireHasPct != 0, r); err != nil {
		return err
	}
	if p.RoleSpecificOveralls, err = d.roleStore(present&wireHasRoles != 0, r.GetRoleNames(), r.GetRoleScores()); err != nil {
		return err
	}
	if p.OutOfPossessionRoles, err = d.roleStore(present&wireHasOutOfPossessionRoles != 0, r.GetOopRoleNames(), r.GetOopRoleScores()); err != nil {
		return err
	}
	if p.Attributes, err = d.rawStore(present&wireHasRaw != 0, r); err != nil {
		return err
	}
	// Every derived column must have the value it renders from, or reading it would panic.
	bad := false
	p.Attributes.derived.each(func(i, _ int) bool {
		_, a := p.NumericAttributes.get(i)
		_, s := p.PerformanceStatsNumeric.get(i)
		bad = !a && !s
		return !bad
	})
	if bad {
		return errStoredRecord
	}
	return nil
}
