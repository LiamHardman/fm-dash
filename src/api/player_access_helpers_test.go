package main

import "encoding/json"

// Test helpers that reach into Player's stores, as player_access.go does.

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

// derivedRawCount is the number of raw attributes rebuilt from the player's values on read.
func (p *Player) derivedRawCount() int { return p.Attributes.derived.count() }

// fastDeepCopyPlayer copies a player and its per-player data. The text and lists that player.go
// shares between players stay shared: they are read only.
func fastDeepCopyPlayer(original *Player) Player {
	player := *original
	player.copyDataFrom(original)
	return player
}

// UnmarshalJSON reads the player JSON back; only tests do.
func (p *Player) UnmarshalJSON(b []byte) error {
	var f PlayerFields
	if err := json.Unmarshal(b, &f); err != nil {
		return err
	}
	*p = newPlayer(f)
	return nil
}

// The setters only tests use; player.go has the rest.

func (p *Player) SetClub(v string) {
	g := p.club.value()
	g.name = v
	p.club = share(g)
}

func (p *Player) SetNationality(v string) {
	g := p.nation.value()
	g.name = v
	p.nation = share(g)
}

func (p *Player) SetNationalityISO(v string) {
	g := p.nation.value()
	g.iso = v
	p.nation = share(g)
}

func (p *Player) SetNationalityFIFACode(v string) {
	g := p.nation.value()
	g.fifa = v
	p.nation = share(g)
}

func (p *Player) SetPersonality(v string) {
	g := p.character.value()
	g.personality = v
	p.character = share(g)
}

func (p *Player) SetMediaHandling(v string) {
	g := p.character.value()
	g.mediaHandling = v
	p.character = share(g)
}

func (p *Player) SetParentClub(v string) {
	g := p.loan.value()
	g.club = v
	p.loan = share(g)
}

func (p *Player) SetParentDivision(v string) {
	g := p.loan.value()
	g.division = v
	p.loan = share(g)
}

func (p *Player) SetLoanEnd(v string) {
	g := p.loan.value()
	g.end = v
	p.loan = share(g)
}

func (p *Player) SetAge(v string) { p.age = share(v) }

func (p *Player) SetTransferValue(v string) { p.transferValue = share(v) }

func (p *Player) SetWage(v string) { p.wage = share(v) }

func (p *Player) SetInf(v string) { p.inf = share(v) }

func (p *Player) SetContractEnd(v string) { p.contractEnd = share(v) }

func (p *Player) SetClubJoinDate(v string) { p.clubJoinDate = share(v) }

func (p *Player) SetPosition(text string) {
	p.positions = sharePositions(text, p.ParsedPositions(), p.ShortPositions(), p.PositionGroups())
}

func (p *Player) SetSecondNationalities(v []string) { p.otherNations = shareNations(v) }

func (p *Player) SetSaveCA(v int) { p.setNum(numSaveCA, v) }

func (p *Player) SetPA(v int) { p.setNum(numPA, v) }

func (p *Player) SetCondition(v int) { p.setNum(numCondition, v) }

func (p *Player) SetSharpness(v int) { p.setNum(numSharpness, v) }

func (p *Player) SetTeamSlot(v int) { p.setNum(numTeamSlot, v) }

func (p *Player) SetContractDays(v int) { p.setNum(numContractDays, v) }

func (p *Player) SetParsedPositions(v []string) {
	p.SetPositionLists(v, p.ShortPositions(), p.PositionGroups())
}

func (p *Player) SetShortPositions(v []string) {
	p.SetPositionLists(p.ParsedPositions(), v, p.PositionGroups())
}

func (p *Player) SetPositionGroups(v []string) {
	p.SetPositionLists(p.ParsedPositions(), p.ShortPositions(), v)
}

// sharesPositions reports whether p and other point to the same position lists.
func (p *Player) sharesPositions(other *Player) bool { return p.positions == other.positions }

func (p *Player) hasWideNums() bool { return p.wideNums != nil }
