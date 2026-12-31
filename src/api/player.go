package main

import (
	"encoding/json"
	"runtime"
	"slices"
	"strings"
	"sync"
	"unique"
	"weak"
)

// Player is a football player as Datasets hold it, by the hundred thousand, so it is packed:
//
//   - text that repeats between players (clubs, nations, ages, dates, prices) is kept once in the
//     process and a player holds an 8-byte handle to it. Text that always comes together shares
//     one handle (sharedClub, sharedNation, ...). A handle's text is freed with its last player;
//   - the position lists and other nations are kept once per distinct combination;
//   - small numbers take one or two bytes. A number that does not fit is kept in wideNums, so
//     every int is still held exactly.
//
// Read and write the packed fields through the methods below, named after the fields of
// PlayerFields: p.Club(), p.SetClub(name). A setter changes only its own Player: what a copy of
// it shares is never written. The per-player data is behind the accessors in player_access.go.
type Player struct {
	UID                 int64
	Name                string // rarely repeats, so it is not shared
	TransferValueAmount int64
	WageAmount          int64

	positions     *sharedPositions
	otherNations  *sharedNations
	club          shared[sharedClub]
	nation        shared[sharedNation]
	character     shared[sharedCharacter]
	loan          shared[sharedLoan]
	age           shared[string]
	transferValue shared[string]
	wage          shared[string]
	bestRole      shared[string]
	inf           shared[string]
	contractEnd   shared[string]
	clubJoinDate  shared[string]
	wideNums      *[]wideNum // copied on change

	shortNums       [numCount - firstShortNum]int16
	byteNums        [firstShortNum]uint8
	AttributeMasked bool
	Appearance      Appearance // served by /api/player-images only, as labels
	Traits          Traits

	Attributes              rawStore
	NumericAttributes       intStore
	HiddenAttributes        intStore
	PerformanceStatsNumeric statStore
	PerformancePercentiles  pctStore
	RoleSpecificOveralls    roleStore
	OutOfPossessionRoles    roleStore
}

// PlayerFields is a player with every field spelled out: the shape of the player JSON, and how
// literals and parsers describe a player before newPlayer packs it. It takes about 1 KB, so it is
// never kept: Datasets hold Player.
type PlayerFields struct {
	UID                     int64     `json:"uid"`
	Name                    string    `json:"name"`
	Position                string    `json:"position"`
	Age                     string    `json:"age"`
	Club                    string    `json:"club"`
	Division                string    `json:"division"`
	BasedIn                 string    `json:"basedIn,omitempty"`
	TransferValue           string    `json:"transfer_value"`
	Wage                    string    `json:"wage"`
	Personality             string    `json:"personality,omitempty"`
	MediaHandling           string    `json:"media_handling,omitempty"`
	Nationality             string    `json:"nationality"`
	NationalityISO          string    `json:"nationalityIso"`
	NationalityFIFACode     string    `json:"nationality_fifa_code"`
	AttributeMasked         bool      `json:"attributeMasked,omitempty"`
	Attributes              rawStore  `json:"-"`
	NumericAttributes       intStore  `json:"numericAttributes"`
	PerformanceStatsNumeric statStore `json:"performanceStatsNumeric"`
	PerformancePercentiles  pctStore  `json:"performancePercentiles"`
	ParsedPositions         []string  `json:"parsedPositions"`
	ShortPositions          []string  `json:"shortPositions"`
	PositionGroups          []string  `json:"positionGroups"`
	PAC                     int       `json:"pac"`
	SHO                     int       `json:"sho"`
	PAS                     int       `json:"pas"`
	DRI                     int       `json:"dri"`
	DEF                     int       `json:"def"`
	PHY                     int       `json:"phy"`
	GK                      int       `json:"gk,omitempty"`
	DIV                     int       `json:"div,omitempty"`
	HAN                     int       `json:"han,omitempty"`
	REF                     int       `json:"ref,omitempty"`
	KIC                     int       `json:"kic,omitempty"`
	SPD                     int       `json:"spd,omitempty"`
	POS                     int       `json:"pos,omitempty"`
	Overall                 int       `json:"overall"`
	TotalStats              int       `json:"totalStats"`
	MBR                     int       `json:"mbr"`
	CA                      int       `json:"ca"` // fm21-cas Current Ability estimate (0–200 scale)
	BestRoleOverall         string    `json:"bestRoleOverall"`
	RoleSpecificOveralls    roleStore `json:"roleSpecificOveralls"`
	// OutOfPossessionRoles are the FM27 roles without the ball, best first; absent for other
	// RoleSets. They never count towards Overall or BestRoleOverall. Player lists leave them out.
	OutOfPossessionRoles roleStore `json:"outOfPossessionRoles,omitzero"`
	TransferValueAmount  int64     `json:"transferValueAmount"`
	WageAmount           int64     `json:"wageAmount"`

	// Save-only fields (FM27 save imports; FM27 CSV-mod exports also carry Inf). They never
	// enter NumericAttributes, so role ratings, Overall, MBR and the CA estimate can't see them.
	SaveCA           int      `json:"saveCa,omitempty"`          // true CA from the save (1-200); 0 = absent
	PA               int      `json:"pa,omitempty"`              // true PA from the save (1-200); 0 = absent
	HiddenAttributes intStore `json:"hiddenAttributes,omitzero"` // keyed by FM name, 1-20
	Inf              string   `json:"inf,omitempty"`             // FM info flags, e.g. "Inj, Loa"
	ContractEnd      string   `json:"contractEnd,omitempty"`     // ISO date the contract ends
	ContractDays     int      `json:"contractDays,omitempty"`    // days from the save's date to ContractEnd
	Condition        int      `json:"condition,omitempty"`       // physical condition, 1-100 %; 0 = absent
	Sharpness        int      `json:"sharpness,omitempty"`       // match sharpness, 1-100 %; 0 = absent
	TeamSlot         int      `json:"teamSlot,omitempty"`        // which of the club's teams: 1 = first team; 0 = absent
	// ClubJoinDate is the ISO date the player joined their current club; with DoB it gives
	// clubTrainedStatus. SecondNationalities are the player's other nations, as full names.
	ClubJoinDate        string   `json:"clubJoinDate,omitempty"`
	SecondNationalities []string `json:"secondNationalities,omitempty"`
	// Set only for a player on loan: Club is where they play, ParentClub holds their contract.
	ParentClub     string `json:"parentClub,omitempty"`
	ParentDivision string `json:"parentDivision,omitempty"` // tells parent clubs that share a name apart
	LoanEnd        string `json:"loanEnd,omitempty"`        // ISO date the loan ends
	// How well known the player and their club are, 1 to 10,000; 0 = absent. They stay on the
	// server, which sends Interest, a guess for one club that is never stored (clubView).
	Reputation     int `json:"-"`
	ClubReputation int `json:"-"`
	// DaysWithoutClub is 0 when it is not known, and for everyone with days left on a contract.
	DaysWithoutClub int `json:"-"`
	// WorldReputation is only known for the few who are better known now than in their own nation.
	WorldReputation int    `json:"-"`
	Interest        string `json:"interest,omitempty"`
	// Appearance is served by /api/player-images only, as labels.
	Appearance Appearance `json:"-"`
	// Traits are served with the player's details, as labels. Player lists leave them out.
	Traits Traits `json:"traits,omitzero"`
}

// ---- shared text ----

// shared is a handle to one value kept once in the process. The zero handle is the zero value.
type shared[T comparable] struct{ h unique.Handle[T] }

func share[T comparable](v T) shared[T] {
	var zero T
	if v == zero {
		return shared[T]{}
	}
	return shared[T]{unique.Make(v)} // copies the strings out of the buffer they were cut from
}

func (s shared[T]) value() T {
	if s == (shared[T]{}) {
		var zero T
		return zero
	}
	return s.h.Value()
}

type (
	sharedClub struct {
		name, division, basedIn string
		reputation              int
	}

	sharedNation    struct{ name, iso, fifa string }
	sharedCharacter struct{ personality, mediaHandling string }
	sharedLoan      struct{ club, division, end string }
)

// ---- shared lists ----

// sharedPositions is a player's position text and the lists parsed from it. Read only.
type sharedPositions struct {
	text                  string
	parsed, short, groups []string
}

// sharedNations is a player's other nations. Read only.
type sharedNations struct{ names []string }

// listPool keeps one T per key for as long as a player points to it.
type listPool[T any] struct {
	mu sync.RWMutex
	m  map[string]weak.Pointer[T]
}

func (pool *listPool[T]) get(key []byte, build func() *T) *T {
	pool.mu.RLock()
	p := pool.m[string(key)].Value() // nil when absent, or freed and not cleaned up yet
	pool.mu.RUnlock()
	if p != nil {
		return p
	}
	pool.mu.Lock()
	defer pool.mu.Unlock()
	if p := pool.m[string(key)].Value(); p != nil {
		return p
	}
	if pool.m == nil {
		pool.m = map[string]weak.Pointer[T]{}
	}
	p = build()
	ref := weak.Make(p)
	pool.m[string(key)] = ref
	runtime.AddCleanup(p, func(key string) {
		pool.mu.Lock()
		defer pool.mu.Unlock()
		if pool.m[key] == ref { // else the key has a new list
			delete(pool.m, key)
		}
	}, string(key))
	return p
}

var (
	positionPool listPool[sharedPositions]
	nationPool   listPool[sharedNations]
)

// appendListKey appends list to a pool key, telling apart nil, an empty list and any contents.
func appendListKey(b []byte, list []string) []byte {
	if list == nil {
		return append(b, 0)
	}
	b = append(b, 1)
	for _, s := range list {
		b = appendJSONString(b, s)
	}
	return b
}

func cloneStrings(list []string) []string {
	out := slices.Clone(list)
	for i := range out {
		out[i] = strings.Clone(out[i])
	}
	return slices.Clip(out)
}

func sharePositions(text string, parsed, short, groups []string) *sharedPositions {
	if text == "" && parsed == nil && short == nil && groups == nil {
		return nil
	}
	var buf [512]byte
	key := appendJSONString(buf[:0], text)
	key = appendListKey(appendListKey(appendListKey(key, parsed), short), groups)
	return positionPool.get(key, func() *sharedPositions {
		return &sharedPositions{strings.Clone(text), cloneStrings(parsed), cloneStrings(short), cloneStrings(groups)}
	})
}

func shareNations(names []string) *sharedNations {
	if names == nil {
		return nil
	}
	return nationPool.get(appendListKey(nil, names), func() *sharedNations {
		return &sharedNations{cloneStrings(names)}
	})
}

// ---- small numbers ----

// playerNum names one of the player's packed numbers.
type playerNum uint8

const (
	numPAC playerNum = iota
	numSHO
	numPAS
	numDRI
	numDEF
	numPHY
	numGK
	numDIV
	numHAN
	numREF
	numKIC
	numSPD
	numPOS
	numOverall
	numMBR
	numCA
	numSaveCA
	numPA
	numCondition
	numSharpness
	numTeamSlot
	// Two bytes each from here on.
	firstShortNum
	numTotalStats   = firstShortNum
	numContractDays = firstShortNum + 1 // below 0 for the days without a club (DaysWithoutClub)
	numReputation   = firstShortNum + 2
	numCount        = firstShortNum + 3
	// Always in wideNums, as only the rows of a response have it.
	numInterest = numCount
	// Always in wideNums, as few players have it.
	numWorldReputation = numCount + 1
)

// These mark a number that does not fit; it is in wideNums.
const (
	byteNumWide  = 255
	shortNumWide = -1 << 15
)

type wideNum struct {
	num playerNum
	v   int
}

func (p *Player) num(n playerNum) int {
	if n < firstShortNum {
		if v := p.byteNums[n]; v != byteNumWide {
			return int(v)
		}
	} else if v := p.shortNums[n-firstShortNum]; v != shortNumWide {
		return int(v)
	}
	return p.wideNum(n)
}

func (p *Player) wideNum(n playerNum) int {
	for _, w := range *p.wideNums {
		if w.num == n {
			return w.v
		}
	}
	panic("Player: wide number missing")
}

func (p *Player) setNum(n playerNum, v int) {
	fits := false
	if n < firstShortNum {
		if fits = v >= 0 && v < byteNumWide; fits {
			p.byteNums[n] = uint8(v)
		} else {
			p.byteNums[n] = byteNumWide
		}
	} else if fits = v > shortNumWide && v < 1<<15; fits {
		p.shortNums[n-firstShortNum] = int16(v)
	} else {
		p.shortNums[n-firstShortNum] = shortNumWide
	}
	p.setWideNum(n, v, !fits)
}

// rareNum reads a number that is always in wideNums; 0 when it is not there.
func (p *Player) rareNum(n playerNum) int {
	if p.wideNums != nil {
		for _, w := range *p.wideNums {
			if w.num == n {
				return w.v
			}
		}
	}
	return 0
}

// setWideNum keeps n in wideNums, or removes it.
func (p *Player) setWideNum(n playerNum, v int, keep bool) {
	if !keep && p.wideNums == nil {
		return
	}
	var next []wideNum
	if p.wideNums != nil {
		next = slices.DeleteFunc(slices.Clone(*p.wideNums), func(w wideNum) bool { return w.num == n })
	}
	if keep {
		next = append(next, wideNum{n, v})
	}
	p.wideNums = nil
	if len(next) > 0 {
		p.wideNums = &next
	}
}

// ---- fields ----

func (p *Player) Club() string                { return p.club.value().name }
func (p *Player) Division() string            { return p.club.value().division }
func (p *Player) BasedIn() string             { return p.club.value().basedIn }
func (p *Player) ClubReputation() int         { return p.club.value().reputation }
func (p *Player) Nationality() string         { return p.nation.value().name }
func (p *Player) NationalityISO() string      { return p.nation.value().iso }
func (p *Player) NationalityFIFACode() string { return p.nation.value().fifa }
func (p *Player) Personality() string         { return p.character.value().personality }
func (p *Player) MediaHandling() string       { return p.character.value().mediaHandling }
func (p *Player) ParentClub() string          { return p.loan.value().club }
func (p *Player) ParentDivision() string      { return p.loan.value().division }
func (p *Player) LoanEnd() string             { return p.loan.value().end }
func (p *Player) Age() string                 { return p.age.value() }
func (p *Player) TransferValue() string       { return p.transferValue.value() }
func (p *Player) Wage() string                { return p.wage.value() }
func (p *Player) BestRoleOverall() string     { return p.bestRole.value() }
func (p *Player) Inf() string                 { return p.inf.value() }
func (p *Player) ContractEnd() string         { return p.contractEnd.value() }
func (p *Player) ClubJoinDate() string        { return p.clubJoinDate.value() }

// The position lists and other nations are shared: callers must not write to them.

func (p *Player) Position() string {
	if p.positions == nil {
		return ""
	}
	return p.positions.text
}

func (p *Player) ParsedPositions() []string {
	if p.positions == nil {
		return nil
	}
	return p.positions.parsed
}

func (p *Player) ShortPositions() []string {
	if p.positions == nil {
		return nil
	}
	return p.positions.short
}

func (p *Player) PositionGroups() []string {
	if p.positions == nil {
		return nil
	}
	return p.positions.groups
}

func (p *Player) SecondNationalities() []string {
	if p.otherNations == nil {
		return nil
	}
	return p.otherNations.names
}

func (p *Player) PAC() int          { return p.num(numPAC) }
func (p *Player) SHO() int          { return p.num(numSHO) }
func (p *Player) PAS() int          { return p.num(numPAS) }
func (p *Player) DRI() int          { return p.num(numDRI) }
func (p *Player) DEF() int          { return p.num(numDEF) }
func (p *Player) PHY() int          { return p.num(numPHY) }
func (p *Player) GK() int           { return p.num(numGK) }
func (p *Player) DIV() int          { return p.num(numDIV) }
func (p *Player) HAN() int          { return p.num(numHAN) }
func (p *Player) REF() int          { return p.num(numREF) }
func (p *Player) KIC() int          { return p.num(numKIC) }
func (p *Player) SPD() int          { return p.num(numSPD) }
func (p *Player) POS() int          { return p.num(numPOS) }
func (p *Player) Overall() int      { return p.num(numOverall) }
func (p *Player) MBR() int          { return p.num(numMBR) }
func (p *Player) CA() int           { return p.num(numCA) }
func (p *Player) SaveCA() int       { return p.num(numSaveCA) }
func (p *Player) PA() int           { return p.num(numPA) }
func (p *Player) Condition() int    { return p.num(numCondition) }
func (p *Player) Sharpness() int    { return p.num(numSharpness) }
func (p *Player) TeamSlot() int     { return p.num(numTeamSlot) }
func (p *Player) TotalStats() int   { return p.num(numTotalStats) }
func (p *Player) ContractDays() int { return max(0, p.num(numContractDays)) }

// DaysWithoutClub shares its place with ContractDays, as nobody has both.
func (p *Player) DaysWithoutClub() int { return max(0, -p.num(numContractDays)) }
func (p *Player) Reputation() int      { return p.num(numReputation) }
func (p *Player) WorldReputation() int { return p.rareNum(numWorldReputation) }

func (p *Player) SetDivision(v string) {
	g := p.club.value()
	g.division = v
	p.club = share(g)
}

func (p *Player) SetBasedIn(v string) {
	g := p.club.value()
	g.basedIn = v
	p.club = share(g)
}

func (p *Player) SetBestRoleOverall(v string) { p.bestRole = share(v) }
func (p *Player) SetWage(v string)            { p.wage = share(v) }

// SetPositionLists stores copies of the lists parsed from Position.
func (p *Player) SetPositionLists(parsed, short, groups []string) {
	p.positions = sharePositions(p.Position(), parsed, short, groups)
}

func (p *Player) SetPAC(v int)        { p.setNum(numPAC, v) }
func (p *Player) SetSHO(v int)        { p.setNum(numSHO, v) }
func (p *Player) SetPAS(v int)        { p.setNum(numPAS, v) }
func (p *Player) SetDRI(v int)        { p.setNum(numDRI, v) }
func (p *Player) SetDEF(v int)        { p.setNum(numDEF, v) }
func (p *Player) SetPHY(v int)        { p.setNum(numPHY, v) }
func (p *Player) SetGK(v int)         { p.setNum(numGK, v) }
func (p *Player) SetDIV(v int)        { p.setNum(numDIV, v) }
func (p *Player) SetHAN(v int)        { p.setNum(numHAN, v) }
func (p *Player) SetREF(v int)        { p.setNum(numREF, v) }
func (p *Player) SetKIC(v int)        { p.setNum(numKIC, v) }
func (p *Player) SetSPD(v int)        { p.setNum(numSPD, v) }
func (p *Player) SetPOS(v int)        { p.setNum(numPOS, v) }
func (p *Player) SetOverall(v int)    { p.setNum(numOverall, v) }
func (p *Player) SetMBR(v int)        { p.setNum(numMBR, v) }
func (p *Player) SetCA(v int)         { p.setNum(numCA, v) }
func (p *Player) SetTotalStats(v int) { p.setNum(numTotalStats, v) }

// Interest is a club's guess, in rows that clubView.show wrote it in; other players have none.
func (p *Player) Interest() interestLevel { return interestLevel(p.rareNum(numInterest)) }

func (p *Player) SetInterest(v interestLevel) {
	p.setWideNum(numInterest, int(v), v != interestUnknown)
}

// ---- whole players ----

// MarshalJSON writes p as its PlayerFields.
func (p Player) MarshalJSON() ([]byte, error) {
	var f PlayerFields
	p.fields(&f)
	return json.Marshal(&f)
}

// UnmarshalJSON reads what MarshalJSON wrote.
func (p *Player) UnmarshalJSON(b []byte) error {
	var f PlayerFields
	if err := json.Unmarshal(b, &f); err != nil {
		return err
	}
	*p = newPlayer(f)
	return nil
}

// newPlayer packs f.
func newPlayer(f PlayerFields) Player {
	var p Player
	p.setFields(&f)
	p.Attributes = f.Attributes
	p.NumericAttributes = f.NumericAttributes
	p.HiddenAttributes = f.HiddenAttributes
	p.PerformanceStatsNumeric = f.PerformanceStatsNumeric
	p.PerformancePercentiles = f.PerformancePercentiles
	p.RoleSpecificOveralls = f.RoleSpecificOveralls
	p.OutOfPossessionRoles = f.OutOfPossessionRoles
	return p
}

// setFields packs all of f but its per-player data into p.
func (p *Player) setFields(f *PlayerFields) {
	p.UID, p.Name, p.AttributeMasked, p.Appearance, p.Traits = f.UID, f.Name, f.AttributeMasked, f.Appearance, f.Traits
	p.TransferValueAmount, p.WageAmount = f.TransferValueAmount, f.WageAmount
	p.club = share(sharedClub{f.Club, f.Division, f.BasedIn, f.ClubReputation})
	p.nation = share(sharedNation{f.Nationality, f.NationalityISO, f.NationalityFIFACode})
	p.character = share(sharedCharacter{f.Personality, f.MediaHandling})
	p.loan = share(sharedLoan{f.ParentClub, f.ParentDivision, f.LoanEnd})
	p.age = share(f.Age)
	p.transferValue = share(f.TransferValue)
	p.wage = share(f.Wage)
	p.bestRole = share(f.BestRoleOverall)
	p.inf = share(f.Inf)
	p.contractEnd = share(f.ContractEnd)
	p.clubJoinDate = share(f.ClubJoinDate)
	p.positions = sharePositions(f.Position, f.ParsedPositions, f.ShortPositions, f.PositionGroups)
	p.otherNations = shareNations(f.SecondNationalities)
	p.setNum(numPAC, f.PAC)
	p.setNum(numSHO, f.SHO)
	p.setNum(numPAS, f.PAS)
	p.setNum(numDRI, f.DRI)
	p.setNum(numDEF, f.DEF)
	p.setNum(numPHY, f.PHY)
	p.setNum(numGK, f.GK)
	p.setNum(numDIV, f.DIV)
	p.setNum(numHAN, f.HAN)
	p.setNum(numREF, f.REF)
	p.setNum(numKIC, f.KIC)
	p.setNum(numSPD, f.SPD)
	p.setNum(numPOS, f.POS)
	p.setNum(numOverall, f.Overall)
	p.setNum(numMBR, f.MBR)
	p.setNum(numCA, f.CA)
	p.setNum(numSaveCA, f.SaveCA)
	p.setNum(numPA, f.PA)
	p.setNum(numCondition, f.Condition)
	p.setNum(numSharpness, f.Sharpness)
	p.setNum(numTeamSlot, f.TeamSlot)
	p.setNum(numTotalStats, f.TotalStats)
	contractDays := f.ContractDays
	if contractDays == 0 {
		contractDays = -f.DaysWithoutClub
	}
	p.setNum(numContractDays, contractDays)
	p.setNum(numReputation, f.Reputation)
	p.setWideNum(numWorldReputation, f.WorldReputation, f.WorldReputation != 0)
	p.SetInterest(interestLevelOf(f.Interest))
}

// fields spells p out into f, sharing its per-player data.
func (p *Player) fields(f *PlayerFields) {
	club, nation, character, loan := p.club.value(), p.nation.value(), p.character.value(), p.loan.value()
	*f = PlayerFields{
		UID: p.UID, Name: p.Name, AttributeMasked: p.AttributeMasked, Appearance: p.Appearance, Traits: p.Traits,
		TransferValueAmount: p.TransferValueAmount, WageAmount: p.WageAmount,
		Club: club.name, Division: club.division, BasedIn: club.basedIn, ClubReputation: club.reputation,
		Nationality: nation.name, NationalityISO: nation.iso, NationalityFIFACode: nation.fifa,
		Personality: character.personality, MediaHandling: character.mediaHandling,
		ParentClub: loan.club, ParentDivision: loan.division, LoanEnd: loan.end,
		Age:                     p.Age(),
		TransferValue:           p.TransferValue(),
		Wage:                    p.Wage(),
		BestRoleOverall:         p.BestRoleOverall(),
		Inf:                     p.Inf(),
		ContractEnd:             p.ContractEnd(),
		ClubJoinDate:            p.ClubJoinDate(),
		Position:                p.Position(),
		ParsedPositions:         p.ParsedPositions(),
		ShortPositions:          p.ShortPositions(),
		PositionGroups:          p.PositionGroups(),
		SecondNationalities:     p.SecondNationalities(),
		PAC:                     p.PAC(),
		SHO:                     p.SHO(),
		PAS:                     p.PAS(),
		DRI:                     p.DRI(),
		DEF:                     p.DEF(),
		PHY:                     p.PHY(),
		GK:                      p.GK(),
		DIV:                     p.DIV(),
		HAN:                     p.HAN(),
		REF:                     p.REF(),
		KIC:                     p.KIC(),
		SPD:                     p.SPD(),
		POS:                     p.POS(),
		Overall:                 p.Overall(),
		MBR:                     p.MBR(),
		CA:                      p.CA(),
		SaveCA:                  p.SaveCA(),
		PA:                      p.PA(),
		Condition:               p.Condition(),
		Sharpness:               p.Sharpness(),
		TeamSlot:                p.TeamSlot(),
		TotalStats:              p.TotalStats(),
		ContractDays:            p.ContractDays(),
		Reputation:              p.Reputation(),
		DaysWithoutClub:         p.DaysWithoutClub(),
		WorldReputation:         p.WorldReputation(),
		Interest:                p.Interest().String(),
		Attributes:              p.Attributes,
		NumericAttributes:       p.NumericAttributes,
		HiddenAttributes:        p.HiddenAttributes,
		PerformanceStatsNumeric: p.PerformanceStatsNumeric,
		PerformancePercentiles:  p.PerformancePercentiles,
		RoleSpecificOveralls:    p.RoleSpecificOveralls,
		OutOfPossessionRoles:    p.OutOfPossessionRoles,
	}
}
