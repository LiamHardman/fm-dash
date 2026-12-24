package main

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

// fastDeepCopyPlayer creates an optimized deep copy of a single player
func fastDeepCopyPlayer(original *Player) Player {
	player := Player{
		// Copy all primitive fields efficiently
		UID:                 original.UID,
		Name:                original.Name,
		Position:            original.Position,
		Age:                 original.Age,
		Club:                original.Club,
		Division:            original.Division,
		TransferValue:       original.TransferValue,
		TransferValueAmount: original.TransferValueAmount,
		Wage:                original.Wage,
		WageAmount:          original.WageAmount,
		Personality:         original.Personality,
		MediaHandling:       original.MediaHandling,
		Nationality:         original.Nationality,
		NationalityISO:      original.NationalityISO,
		NationalityFIFACode: original.NationalityFIFACode,
		AttributeMasked:     original.AttributeMasked,
		PAC:                 original.PAC,
		SHO:                 original.SHO,
		PAS:                 original.PAS,
		DRI:                 original.DRI,
		DEF:                 original.DEF,
		PHY:                 original.PHY,
		GK:                  original.GK,
		DIV:                 original.DIV,
		HAN:                 original.HAN,
		REF:                 original.REF,
		KIC:                 original.KIC,
		SPD:                 original.SPD,
		POS:                 original.POS,
		Overall:             original.Overall,
		TotalStats:          original.TotalStats,
		MBR:                 original.MBR,
		CA:                  original.CA,
		BestRoleOverall:     original.BestRoleOverall,
		BasedIn:             original.BasedIn,
		SaveCA:              original.SaveCA,
		PA:                  original.PA,
		Inf:                 original.Inf,
		ContractEnd:         original.ContractEnd,
		ContractDays:        original.ContractDays,
		Condition:           original.Condition,
		Sharpness:           original.Sharpness,
		TeamSlot:            original.TeamSlot,
		ClubJoinDate:        original.ClubJoinDate,
		ParentClub:          original.ParentClub,
		ParentDivision:      original.ParentDivision,
		LoanEnd:             original.LoanEnd,
		Appearance:          original.Appearance,
	}
	if original.SecondNationalities != nil {
		player.SecondNationalities = append([]string(nil), original.SecondNationalities...)
	}

	// The per-player data, copied so nothing is shared with the original.
	player.copyDataFrom(original)

	// Efficiently copy slices
	if original.ParsedPositions != nil {
		player.ParsedPositions = make([]string, len(original.ParsedPositions))
		copy(player.ParsedPositions, original.ParsedPositions)
	}

	if original.ShortPositions != nil {
		player.ShortPositions = make([]string, len(original.ShortPositions))
		copy(player.ShortPositions, original.ShortPositions)
	}

	if original.PositionGroups != nil {
		player.PositionGroups = make([]string, len(original.PositionGroups))
		copy(player.PositionGroups, original.PositionGroups)
	}

	return player
}
