package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// A save import's Career history: every player's past seasons (club, apps, goals, assists,
// rating), decoded by the browser parser (src/utils/fmSave/careerHistory.js) and sent after
// the dataset itself:
//
//  1. the full upload asks for it with careerHistory=pending and its response carries a
//     one-time careerHistoryToken;
//  2. the client PUTs the gzipped JSON to /api/career-history/{datasetID} with the token in
//     X-Career-History-Token.
//
// The client may first, or only, send the managed club's players, in a document marked with
// scope "team". The answer to one has another token, for the document with everyone.
//
// The document also carries the Progress of the managed club's players: their attributes each
// month since they joined (src/utils/fmSave/attributeHistory.js); and the rest of the statistics
// of each season (careerStats).
//
// It is kept, re-encoded, beside the Dataset in config storage (like the Save context) and
// served one player at a time by GET /api/career-history/{datasetID}/{playerUID}.

const (
	careerHistoryKeyPrefix   = "career-history/"
	careerHistoryVersion     = 2
	careerHistoryOldVersion  = 1 // friendlies counted in the club seasons, and no careerStats
	careerHistoryTokenTTL    = 30 * time.Minute
	maxCareerHistoryUpload   = 48 << 20  // gzipped; under nginx's 50m client_max_body_size
	maxCareerHistoryInflated = 512 << 20 // ~40 MB on a 22-season save
	maxCareerHistoryClubs    = 200_000
	maxCareerHistorySeasons  = 500 // per player
	careerHistoryCacheSize   = 2
	maxCareerStatFields      = 100
	maxProgressPlayers       = 5_000
	maxProgressAttributes    = 100
	maxProgressSnapshots     = 1_200 // per player: a hundred years
	maxProgressValue         = 125   // edited players go over 100
	careerHistoryTokenHeader = "X-Career-History-Token"
	careerHistoryScopeTeam   = "team" // only the managed club's players; "" is everyone
)

// careerHistoryFields is the order of each season's numbers; it must match
// CAREER_EXPORT_FIELDS in src/utils/fmSave/careerExport.js.
var careerHistoryFields = []string{
	"year", "kind", "club", "teamSlot", "starts", "subs", "goals", "assists", "minutes", "ratingSum", "rated",
}

const (
	cfYear = iota
	cfKind
	cfClub
	cfTeamSlot
	cfStarts
	cfSubs
	cfGoals
	cfAssists
	cfMinutes
	cfRatingSum
	cfRated
	careerFieldCount
)

const (
	careerKindClub          = 7
	careerKindInternational = 8 // a year's internationals, without a club
	careerCurrentSeasonYear = 0
)

type careerSeason [careerFieldCount]int32

// careerHistory is one Dataset's decoded Career history.
type careerHistory struct {
	Version  int
	Scope    string
	Clubs    []string
	Players  map[int64][]careerSeason
	Stats    *careerStats       // nil in documents of the old version
	Progress *attributeProgress // nil when the save had none
}

// attributeProgress is the monthly attributes of the managed club's players.
type attributeProgress struct {
	Attributes []string `json:"attributes"` // the order of each snapshot's values
	End        string   `json:"end"`        // YYYY-MM of everyone's newest snapshot
	// By player UID, oldest first, one snapshot a month. Values are 1-100, not 1-20.
	Players map[int64][][]int `json:"players"`
}

// careerStats is what the save has of each season beyond the careerSeason. It stays packed,
// because a long save has 25 million of these numbers.
type careerStats struct {
	Fields []string `json:"fields"`
	// By player UID: for each of their seasons with appearances, in the order of Players, a varint
	// per field.
	Players map[int64][]byte `json:"players"`
}

// leavesOut reports whether h says nothing about a player because only the managed club's
// careers were imported. The club's own players have Progress even without a career.
func (h *careerHistory) leavesOut(uid int64) bool {
	if h.Scope != careerHistoryScopeTeam {
		return false
	}
	_, hasCareer := h.Players[uid]
	return !hasCareer && (h.Progress == nil || len(h.Progress.Players[uid]) == 0)
}

var careerStatFieldPattern = regexp.MustCompile(`^[a-zA-Z]{1,40}$`)

func (s *careerStats) validate(players map[int64][]careerSeason) error {
	if len(s.Fields) == 0 || len(s.Fields) > maxCareerStatFields {
		return fmt.Errorf("career history stats have %d fields", len(s.Fields))
	}
	for _, name := range s.Fields {
		if !careerStatFieldPattern.MatchString(name) {
			return errors.New("career history stats have an invalid field name")
		}
	}
	for uid, packed := range s.Players {
		want := 0
		for _, season := range players[uid] {
			if season.played() {
				want += len(s.Fields)
			}
		}
		for ; want > 0; want-- {
			value, size := binary.Varint(packed)
			if size <= 0 || value < math.MinInt32 || value > math.MaxInt32 {
				return fmt.Errorf("career history stats of player %d are truncated or out of range", uid)
			}
			packed = packed[size:]
		}
		if len(packed) > 0 {
			return fmt.Errorf("career history stats of player %d are longer than their seasons", uid)
		}
	}
	return nil
}

func (s careerSeason) played() bool { return s[cfStarts]+s[cfSubs] > 0 }

// next takes one season's stats off the front of packed.
func (s *careerStats) next(packed []byte) (stats map[string]int, rest []byte) {
	stats = make(map[string]int, len(s.Fields))
	for _, name := range s.Fields {
		value, size := binary.Varint(packed)
		if size <= 0 {
			return nil, nil
		}
		stats[name] = int(value)
		packed = packed[size:]
	}
	return stats, packed
}

var (
	progressAttributePattern = regexp.MustCompile(`^[a-z_]{1,40}$`)
	progressMonthPattern     = regexp.MustCompile(`^(19|20|21|22)\d\d-(0[1-9]|1[0-2])$`)
)

func (p *attributeProgress) validate() error {
	if len(p.Attributes) == 0 || len(p.Attributes) > maxProgressAttributes {
		return fmt.Errorf("career history progress has %d attributes", len(p.Attributes))
	}
	for _, name := range p.Attributes {
		if !progressAttributePattern.MatchString(name) {
			return errors.New("career history progress has an invalid attribute name")
		}
	}
	if !progressMonthPattern.MatchString(p.End) {
		return errors.New("career history progress has an invalid month")
	}
	if len(p.Players) > maxProgressPlayers {
		return fmt.Errorf("career history progress has %d players", len(p.Players))
	}
	for uid, snapshots := range p.Players {
		if len(snapshots) > maxProgressSnapshots {
			return fmt.Errorf("career history progress of player %d has %d snapshots", uid, len(snapshots))
		}
		for _, values := range snapshots {
			if len(values) != len(p.Attributes) {
				return fmt.Errorf("career history progress of player %d has %d values, not %d", uid, len(values), len(p.Attributes))
			}
			for _, value := range values {
				if value < 1 || value > maxProgressValue {
					return fmt.Errorf("career history progress of player %d has a value out of range", uid)
				}
			}
		}
	}
	return nil
}

func careerHistoryStorageKey(datasetID string) string {
	return fmt.Sprintf("%s%s.json.gz", careerHistoryKeyPrefix, datasetID)
}

// --- upload tokens ---

type careerHistoryToken struct {
	token   string
	expires time.Time
}

var (
	careerHistoryTokensMu sync.Mutex
	careerHistoryTokens   = map[string]careerHistoryToken{}
)

// registerCareerHistoryUpload returns the token a Dataset's Career history PUT must present.
// Like the Partial dataset registry it is per process: session affinity sends the PUT to the
// replica that took the upload.
func registerCareerHistoryUpload(datasetID string) (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	token := hex.EncodeToString(buf)
	now := time.Now()
	careerHistoryTokensMu.Lock()
	defer careerHistoryTokensMu.Unlock()
	for id, entry := range careerHistoryTokens {
		if now.After(entry.expires) {
			delete(careerHistoryTokens, id)
		}
	}
	careerHistoryTokens[datasetID] = careerHistoryToken{token: token, expires: now.Add(careerHistoryTokenTTL)}
	return token, nil
}

// consumeCareerHistoryToken reports whether token is datasetID's live upload token, and
// ends it, so one token stores one Career history.
func consumeCareerHistoryToken(datasetID, token string) bool {
	if datasetID == "" || token == "" {
		return false
	}
	careerHistoryTokensMu.Lock()
	defer careerHistoryTokensMu.Unlock()
	entry, ok := careerHistoryTokens[datasetID]
	if !ok || time.Now().After(entry.expires) {
		delete(careerHistoryTokens, datasetID)
		return false
	}
	if subtle.ConstantTimeCompare([]byte(entry.token), []byte(token)) != 1 {
		return false
	}
	delete(careerHistoryTokens, datasetID)
	return true
}

// careerHistoryTokenFor registers datasetID for a Career history upload and returns the
// token, or "" (logged) when one can't be made: the import goes on without the history.
func careerHistoryTokenFor(ctx context.Context, datasetID string) string {
	token, err := registerCareerHistoryUpload(datasetID)
	if err != nil {
		logWarn(ctx, "Could not issue a career history token", "dataset_id", datasetID, "error", err.Error())
		return ""
	}
	return token
}

// --- decoding and validation ---

// parseCareerHistory decodes and checks an uncompressed Career history document. It is read
// as a stream, one player at a time (a long save's document is ~40 MB): version, fields and
// clubs must come before players, as the browser and encodeCareerHistory write them.
func parseCareerHistory(data []byte) (*careerHistory, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := expectDelim(decoder, '{'); err != nil {
		return nil, err
	}
	var (
		version   int
		scope     string
		fields    []string
		clubs     []string
		haveClubs bool
		players   map[int64][]careerSeason
		progress  *attributeProgress
		stats     *careerStats
	)
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return nil, fmt.Errorf("career history is not valid JSON: %w", err)
		}
		key, _ := keyToken.(string)
		switch key {
		case "version":
			if err := decoder.Decode(&version); err != nil {
				return nil, fmt.Errorf("career history version: %w", err)
			}
			if version != careerHistoryVersion && version != careerHistoryOldVersion {
				return nil, fmt.Errorf("career history version %d is not supported", version)
			}
		case "scope":
			if err := decoder.Decode(&scope); err != nil {
				return nil, fmt.Errorf("career history scope: %w", err)
			}
			if scope != "" && scope != careerHistoryScopeTeam {
				return nil, errors.New("career history scope is not a known one")
			}
		case "fields":
			if err := decoder.Decode(&fields); err != nil {
				return nil, fmt.Errorf("career history fields: %w", err)
			}
			if !slices.Equal(fields, careerHistoryFields) {
				return nil, errors.New("career history fields are not the expected ones")
			}
		case "clubs":
			if err := decoder.Decode(&clubs); err != nil {
				return nil, fmt.Errorf("career history clubs: %w", err)
			}
			if len(clubs) > maxCareerHistoryClubs {
				return nil, fmt.Errorf("career history names %d clubs", len(clubs))
			}
			for i, name := range clubs {
				clubs[i] = cleanSaveText(name)
			}
			haveClubs = true
		case "progress":
			if err := decoder.Decode(&progress); err != nil {
				return nil, fmt.Errorf("career history progress: %w", err)
			}
			if progress != nil {
				if err := progress.validate(); err != nil {
					return nil, err
				}
			}
		case "stats":
			if err := decoder.Decode(&stats); err != nil {
				return nil, fmt.Errorf("career history stats: %w", err)
			}
		case "players":
			if version == 0 || fields == nil || !haveClubs {
				return nil, errors.New("career history players come before its version, fields and clubs")
			}
			if players, err = decodeCareerPlayers(decoder, len(clubs)); err != nil {
				return nil, err
			}
		default:
			var skip json.RawMessage
			if err := decoder.Decode(&skip); err != nil {
				return nil, fmt.Errorf("career history is not valid JSON: %w", err)
			}
		}
	}
	if err := expectDelim(decoder, '}'); err != nil {
		return nil, err
	}
	if players == nil {
		return nil, errors.New("career history has no players")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, errors.New("career history has data after its document")
	}
	if stats != nil {
		if err := stats.validate(players); err != nil {
			return nil, err
		}
	}
	return &careerHistory{Version: version, Scope: scope, Clubs: clubs, Players: players, Stats: stats, Progress: progress}, nil
}

func expectDelim(decoder *json.Decoder, want json.Delim) error {
	token, err := decoder.Token()
	if err != nil {
		return fmt.Errorf("career history is not valid JSON: %w", err)
	}
	if delim, ok := token.(json.Delim); !ok || delim != want {
		return fmt.Errorf("career history is not a JSON object (wanted %q)", want)
	}
	return nil
}

func decodeCareerPlayers(decoder *json.Decoder, clubCount int) (map[int64][]careerSeason, error) {
	if err := expectDelim(decoder, '{'); err != nil {
		return nil, err
	}
	players := map[int64][]careerSeason{}
	var rows [][]float64
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return nil, fmt.Errorf("career history is not valid JSON: %w", err)
		}
		key, _ := keyToken.(string)
		uid, err := strconv.ParseInt(key, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("career history player key %q is not a UID", key)
		}
		if _, dup := players[uid]; dup {
			return nil, fmt.Errorf("career history lists player %d twice", uid)
		}
		rows = rows[:0]
		if err := decoder.Decode(&rows); err != nil {
			return nil, fmt.Errorf("career history player %d: %w", uid, err)
		}
		if len(rows) > maxCareerHistorySeasons {
			return nil, fmt.Errorf("career history player %d has %d seasons", uid, len(rows))
		}
		seasons := make([]careerSeason, len(rows))
		for i, row := range rows {
			season, err := careerSeasonFrom(row, clubCount)
			if err != nil {
				return nil, fmt.Errorf("career history player %d season %d: %w", uid, i, err)
			}
			seasons[i] = season
		}
		players[uid] = seasons
	}
	if err := expectDelim(decoder, '}'); err != nil {
		return nil, err
	}
	return players, nil
}

func careerSeasonFrom(row []float64, clubCount int) (careerSeason, error) {
	var season careerSeason
	if len(row) != careerFieldCount {
		return season, fmt.Errorf("has %d numbers, not %d", len(row), careerFieldCount)
	}
	for i, value := range row {
		if value != math.Trunc(value) || value < -1 || value > math.MaxInt32 {
			return season, fmt.Errorf("%s is not a whole number in range", careerHistoryFields[i])
		}
		if value < 0 && i != cfClub {
			return season, fmt.Errorf("%s is negative", careerHistoryFields[i])
		}
		season[i] = int32(value)
	}
	if year := season[cfYear]; year != careerCurrentSeasonYear && (year < 1900 || year > 2200) {
		return season, fmt.Errorf("year %d is out of range", year)
	}
	if kind := season[cfKind]; kind != careerKindClub && kind != careerKindInternational {
		return season, fmt.Errorf("kind %d is unknown", kind)
	}
	if season[cfClub] >= int32(clubCount) {
		return season, fmt.Errorf("club %d is not in the club table", season[cfClub])
	}
	return season, nil
}

// encodeCareerHistory writes h in the wire shape, gzipped: the stored form.
func encodeCareerHistory(h *careerHistory) ([]byte, error) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	write := func(s string) { _, _ = gz.Write([]byte(s)) }
	head, err := json.Marshal(struct {
		Version  int                `json:"version"`
		Scope    string             `json:"scope,omitempty"`
		Fields   []string           `json:"fields"`
		Clubs    []string           `json:"clubs"`
		Progress *attributeProgress `json:"progress,omitempty"`
		Stats    *careerStats       `json:"stats,omitempty"`
	}{h.Version, h.Scope, careerHistoryFields, h.Clubs, h.Progress, h.Stats})
	if err != nil {
		return nil, err
	}
	// The players are streamed as the object's last member, in place of its closing brace.
	write(strings.TrimSuffix(string(head), "}"))
	write(`,"players":{`)
	uids := make([]int64, 0, len(h.Players))
	for uid := range h.Players {
		uids = append(uids, uid)
	}
	slices.Sort(uids)
	for i, uid := range uids {
		if i > 0 {
			write(",")
		}
		write(`"` + strconv.FormatInt(uid, 10) + `":[`)
		for j, season := range h.Players[uid] {
			if j > 0 {
				write(",")
			}
			var row strings.Builder
			row.WriteByte('[')
			for k, value := range season {
				if k > 0 {
					row.WriteByte(',')
				}
				row.WriteString(strconv.FormatInt(int64(value), 10))
			}
			row.WriteByte(']')
			write(row.String())
		}
		write("]")
	}
	write("}}")
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func inflateCareerHistory(compressed []byte) ([]byte, error) {
	reader, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, fmt.Errorf("career history is not gzip: %w", err)
	}
	defer func() { _ = reader.Close() }()
	inflated, err := io.ReadAll(io.LimitReader(reader, maxCareerHistoryInflated+1))
	if err != nil {
		return nil, fmt.Errorf("career history could not be inflated: %w", err)
	}
	if len(inflated) > maxCareerHistoryInflated {
		return nil, errors.New("career history inflates past the size limit")
	}
	return inflated, nil
}

// --- storage and cache ---

type careerHistoryCacheEntry struct {
	datasetID string
	history   *careerHistory
}

var (
	careerHistoryCacheMu sync.Mutex
	careerHistoryCache   []careerHistoryCacheEntry // most recent last
)

func cacheCareerHistory(datasetID string, h *careerHistory) {
	careerHistoryCacheMu.Lock()
	defer careerHistoryCacheMu.Unlock()
	careerHistoryCache = slices.DeleteFunc(careerHistoryCache, func(e careerHistoryCacheEntry) bool {
		return e.datasetID == datasetID
	})
	if h == nil {
		return
	}
	careerHistoryCache = append(careerHistoryCache, careerHistoryCacheEntry{datasetID, h})
	if len(careerHistoryCache) > careerHistoryCacheSize {
		careerHistoryCache = careerHistoryCache[len(careerHistoryCache)-careerHistoryCacheSize:]
	}
}

func cachedCareerHistory(datasetID string) *careerHistory {
	careerHistoryCacheMu.Lock()
	defer careerHistoryCacheMu.Unlock()
	for i, entry := range careerHistoryCache {
		if entry.datasetID == datasetID {
			careerHistoryCache = append(slices.Delete(careerHistoryCache, i, i+1), entry)
			return entry.history
		}
	}
	return nil
}

func storeCareerHistory(datasetID string, h *careerHistory) error {
	if configStorage == nil {
		return errors.New("config storage is not initialised")
	}
	encoded, err := encodeCareerHistory(h)
	if err != nil {
		return err
	}
	if err := configStorage.StoreConfig(careerHistoryStorageKey(datasetID), encoded); err != nil {
		return err
	}
	cacheCareerHistory(datasetID, h)
	invalidateDatasetCache(datasetID) // career_trends.go keeps what it works out from h there
	return nil
}

// loadCareerHistory returns datasetID's Career history, or os.ErrNotExist when it has none.
func loadCareerHistory(datasetID string) (*careerHistory, error) {
	if h := cachedCareerHistory(datasetID); h != nil {
		return h, nil
	}
	if configStorage == nil {
		return nil, os.ErrNotExist
	}
	compressed, err := configStorage.RetrieveConfig(careerHistoryStorageKey(datasetID))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, os.ErrNotExist
		}
		return nil, err
	}
	inflated, err := inflateCareerHistory(compressed)
	if err != nil {
		return nil, err
	}
	h, err := parseCareerHistory(inflated)
	if err != nil {
		return nil, err
	}
	cacheCareerHistory(datasetID, h)
	return h, nil
}

// hasFullCareerHistory reports whether everyone's careers are stored for datasetID. It reads only
// the start of the document, where encodeCareerHistory puts the scope: the rest can be 85 MB.
func hasFullCareerHistory(datasetID string) bool {
	if configStorage == nil {
		return false
	}
	compressed, err := configStorage.RetrieveConfig(careerHistoryStorageKey(datasetID))
	if err != nil {
		return false
	}
	reader, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return false
	}
	defer func() { _ = reader.Close() }()
	decoder := json.NewDecoder(io.LimitReader(reader, 4096))
	if expectDelim(decoder, '{') != nil {
		return false
	}
	for {
		key, err := decoder.Token()
		if err != nil {
			return false
		}
		switch key {
		case "version":
			if _, err := decoder.Token(); err != nil {
				return false
			}
		case "scope":
			scope, err := decoder.Token()
			return err == nil && scope != careerHistoryScopeTeam
		default:
			return true // past where a scope would be
		}
	}
}

// --- HTTP ---

// CareerSeasonResponse is one season of GET /api/career-history/{datasetID}/{playerUID}.
type CareerSeasonResponse struct {
	Year          int      `json:"year"` // the season's first year; 0 for the current season
	Current       bool     `json:"current,omitempty"`
	International bool     `json:"international,omitempty"` // the year's internationals, not a club
	Club          string   `json:"club,omitempty"`
	TeamSlot      int      `json:"teamSlot,omitempty"` // 1 = first team; 0 = unknown
	Apps          int      `json:"apps"`               // starts
	Subs          int      `json:"subs"`
	Goals         int      `json:"goals"`
	Assists       int      `json:"assists"`
	Minutes       int      `json:"minutes"`
	RatingSum     int      `json:"ratingSum"` // tenths of a point over Rated matches
	Rated         int      `json:"rated"`
	AverageRating *float64 `json:"averageRating,omitempty"`
	// The totals of DETAIL_STATS (src/utils/fmSave/seasonStats.js), for a season with appearances.
	Stats map[string]int `json:"stats,omitempty"`
	// From an import of before friendlies and internationals were told apart from club matches.
	WithFriendlies bool `json:"withFriendlies,omitempty"`
}

// CareerHistoryResponse is GET /api/career-history/{datasetID}/{playerUID}.
type CareerHistoryResponse struct {
	PlayerUID int64                  `json:"playerUid"`
	Seasons   []CareerSeasonResponse `json:"seasons"`
	Progress  *ProgressResponse      `json:"progress,omitempty"`
	// The import has only the careers of the managed club's players, and this is not one.
	TeamOnly bool `json:"teamOnly,omitempty"`
}

// CareerHistoryStoredResponse is PUT /api/career-history/{datasetID}.
type CareerHistoryStoredResponse struct {
	Players int `json:"players"`
	// For everyone's careers, after those of the managed club's players.
	CareerHistoryToken string `json:"careerHistoryToken,omitempty"`
}

// ProgressResponse is one player's attributes each month, for those of the managed club.
type ProgressResponse struct {
	Attributes []string `json:"attributes"`
	End        string   `json:"end"`       // YYYY-MM of the last snapshot
	Snapshots  [][]int  `json:"snapshots"` // oldest first, one a month, values 1-100
}

func progressResponse(h *careerHistory, uid int64) *ProgressResponse {
	if h.Progress == nil || len(h.Progress.Players[uid]) == 0 {
		return nil
	}
	return &ProgressResponse{
		Attributes: h.Progress.Attributes,
		End:        h.Progress.End,
		Snapshots:  h.Progress.Players[uid],
	}
}

func careerSeasonResponses(h *careerHistory, uid int64) []CareerSeasonResponse {
	seasons := h.Players[uid]
	var packed []byte
	if h.Stats != nil {
		packed = h.Stats.Players[uid]
	}
	out := make([]CareerSeasonResponse, 0, len(seasons))
	for _, s := range seasons {
		row := CareerSeasonResponse{
			Year:           int(s[cfYear]),
			Current:        s[cfYear] == careerCurrentSeasonYear,
			International:  s[cfKind] == careerKindInternational,
			TeamSlot:       int(s[cfTeamSlot]),
			Apps:           int(s[cfStarts]),
			Subs:           int(s[cfSubs]),
			Goals:          int(s[cfGoals]),
			Assists:        int(s[cfAssists]),
			Minutes:        int(s[cfMinutes]),
			RatingSum:      int(s[cfRatingSum]),
			Rated:          int(s[cfRated]),
			WithFriendlies: h.Version == careerHistoryOldVersion,
		}
		if club := s[cfClub]; club >= 0 && int(club) < len(h.Clubs) {
			row.Club = h.Clubs[club]
		}
		if s[cfRated] > 0 {
			rating := math.Round(float64(s[cfRatingSum])/10/float64(s[cfRated])*100) / 100
			row.AverageRating = &rating
		}
		if s.played() && len(packed) > 0 {
			row.Stats, packed = h.Stats.next(packed)
		}
		out = append(out, row)
	}
	return out
}

// careerHistoryHandler serves /api/career-history/{datasetID} (PUT),
// /api/career-history/{datasetID}/{playerUID} (GET),
// /api/career-history/{datasetID}/overall-trends (GET, career_trends.go) and
// /api/career-history/{datasetID}/{playerUID}/{YYYY-MM} (GET, career_ratings.go).
func careerHistoryHandler(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/career-history/"), "/"), "/")
	datasetID := parts[0]
	if _, err := uuid.Parse(datasetID); err != nil {
		WriteErrorResponse(w, r, "invalid_dataset_id", "Invalid dataset ID format", nil, http.StatusBadRequest)
		return
	}
	switch {
	case r.Method == http.MethodPut && len(parts) == 1:
		careerHistoryPutHandler(w, r, datasetID)
	case r.Method == http.MethodGet && len(parts) == 2 && parts[1] == overallTrendsPath:
		overallTrendsHandler(w, r, datasetID)
	case r.Method == http.MethodGet && len(parts) == 2:
		careerHistoryGetHandler(w, r, datasetID, parts[1])
	case r.Method == http.MethodGet && len(parts) == 3:
		careerHistoryMonthHandler(w, r, datasetID, parts[1], parts[2])
	case len(parts) > 3:
		WriteErrorResponse(w, r, "invalid_url", "Expected /api/career-history/{datasetID}/{playerUID}[/{YYYY-MM}]", nil, http.StatusBadRequest)
	default:
		WriteErrorResponse(w, r, "method_not_allowed", "Method not allowed", nil, http.StatusMethodNotAllowed)
	}
}

func careerHistoryPutHandler(w http.ResponseWriter, r *http.Request, datasetID string) {
	if !consumeCareerHistoryToken(datasetID, r.Header.Get(careerHistoryTokenHeader)) {
		WriteErrorResponse(w, r, "career_history_token_invalid", "This dataset is not expecting a career history upload", nil, http.StatusForbidden)
		return
	}
	compressed, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxCareerHistoryUpload))
	if err != nil {
		WriteErrorResponse(w, r, "career_history_too_large", "The career history upload is too large", nil, http.StatusRequestEntityTooLarge)
		return
	}
	inflated, err := inflateCareerHistory(compressed)
	if err != nil {
		WriteErrorResponse(w, r, "career_history_invalid", err.Error(), nil, http.StatusBadRequest)
		return
	}
	h, err := parseCareerHistory(inflated)
	if err != nil {
		WriteErrorResponse(w, r, "career_history_invalid", err.Error(), nil, http.StatusBadRequest)
		return
	}
	// Importing a save again for the team alone must not take everyone else's careers away.
	teamOnly := h.Scope == careerHistoryScopeTeam
	if teamOnly && hasFullCareerHistory(datasetID) {
		LogInfo("career-history: dataset %s keeps everyone's careers", sanitizeForLogging(datasetID))
	} else if err := storeCareerHistory(datasetID, h); err != nil {
		LogWarn("career-history: store for dataset %s: %v", sanitizeForLogging(datasetID), err)
		WriteErrorResponse(w, r, "career_history_store_failed", "Could not store the career history", nil, http.StatusInternalServerError)
		return
	}
	response := CareerHistoryStoredResponse{Players: len(h.Players)}
	if teamOnly {
		response.CareerHistoryToken = careerHistoryTokenFor(r.Context(), datasetID)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(response)
}

// writeCareerHistoryError answers a failed loadCareerHistory call.
func writeCareerHistoryError(w http.ResponseWriter, r *http.Request, datasetID string, err error) {
	if errors.Is(err, os.ErrNotExist) {
		WriteErrorResponse(w, r, "career_history_not_found", "This dataset has no career history", nil, http.StatusNotFound)
		return
	}
	LogWarn("career-history: load for dataset %s: %v", sanitizeForLogging(datasetID), err)
	WriteErrorResponse(w, r, "career_history_unavailable", "The career history could not be read", nil, http.StatusInternalServerError)
}

func careerHistoryGetHandler(w http.ResponseWriter, r *http.Request, datasetID, uidText string) {
	uid, err := strconv.ParseInt(uidText, 10, 64)
	if err != nil {
		WriteErrorResponse(w, r, "invalid_player_uid", "Invalid player UID", nil, http.StatusBadRequest)
		return
	}
	h, err := loadCareerHistory(datasetID)
	if err != nil {
		writeCareerHistoryError(w, r, datasetID, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	teamOnly := h.leavesOut(uid)
	if teamOnly {
		w.Header().Set("Cache-Control", "no-store") // everyone's careers may be on their way
	} else {
		w.Header().Set("Cache-Control", "private, max-age=300")
	}
	_ = json.NewEncoder(w).Encode(CareerHistoryResponse{
		PlayerUID: uid,
		Seasons:   careerSeasonResponses(h, uid),
		Progress:  progressResponse(h, uid),
		TeamOnly:  teamOnly,
	})
}
