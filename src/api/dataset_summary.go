package main

import (
	"encoding/json"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"
)

// datasetTraits is what only some imports have. Filters by anything else are ignored.
type datasetTraits struct {
	saveCA bool // the game's own Current Ability: a save import
	pa     bool
	inf    bool // information flags, which count for save imports only
	hidden bool
	// reputation: how well known players and clubs are, which their interest in joining is guessed from.
	reputation bool
	contracts  bool // the ends of contracts
}

func traitsOf(players []Player) datasetTraits {
	var t datasetTraits
	for i := range players {
		p := &players[i]
		t.saveCA = t.saveCA || p.SaveCA() > 0
		t.pa = t.pa || p.PA() > 0
		t.inf = t.inf || len(infCodes(p.Inf())) > 0
		t.hidden = t.hidden || p.HiddenCount() > 0
		t.reputation = t.reputation || (p.Reputation() > 0 && p.ClubReputation() > 0)
		t.contracts = t.contracts || p.ContractEnd() != ""
		if t.saveCA && t.pa && t.inf && t.hidden && t.reputation && t.contracts {
			break
		}
	}
	t.inf = t.inf && t.saveCA
	return t
}

// datasetSummary is GET /api/dataset-summary/{id}: what the pages show and offer of a Dataset
// without having its players.
type datasetSummary struct {
	PlayerCount    int    `json:"playerCount"`
	CurrencySymbol string `json:"currencySymbol"`

	Clubs          []string `json:"clubs"`
	Nationalities  []string `json:"nationalities"`
	Divisions      []string `json:"divisions"`
	Personalities  []string `json:"personalities"`
	MediaHandlings []string `json:"mediaHandlings"`

	MinTransferValue int64 `json:"minTransferValue"`
	MaxTransferValue int64 `json:"maxTransferValue"`
	MaxWage          int64 `json:"maxWage"`

	SaveCA bool `json:"saveCa"`
	PA     bool `json:"pa"`
	Inf    bool `json:"inf"`
	// Interest tells that players' interest in joining a club can be guessed.
	Interest bool `json:"interest"`
	// Contracts tells that the Dataset has the ends of contracts.
	Contracts bool `json:"contracts"`

	// The stats that some player has: ratings and attributes by their filter's key, the others by
	// FM's name.
	Ratings           []string `json:"ratings"`
	Attributes        []string `json:"attributes"`
	NumericAttributes []string `json:"numericAttributes"`
	HiddenAttributes  []string `json:"hiddenAttributes"`
	// Match stats with their usual lowest and highest values, for sliders.
	Stats map[string]statSpread `json:"stats"`
}

type statSpread struct {
	Low  float64 `json:"low"`  // the 1st percentile
	High float64 `json:"high"` // the 99th
}

const (
	statSampleSize  = 5000 // about how many players a stat's spread is judged by
	statSampleFirst = 50   // of a stat that few players have, at least this many
)

func summarizeDataset(ds *Dataset) *datasetSummary {
	players := ds.Players
	traits := traitsOf(players)
	s := &datasetSummary{
		PlayerCount: len(players), CurrencySymbol: ds.Currency,
		SaveCA: traits.saveCA, PA: traits.pa, Inf: traits.inf, Interest: traits.reputation,
		Stats: map[string]statSpread{},
	}
	names := func() map[string]bool { return map[string]bool{} }
	clubs, nationalities, divisions, personalities, media := names(), names(), names(), names(), names()
	numeric, hidden, attributes, ratings := names(), names(), names(), names()
	mediaTexts := names()
	samples := map[string][]float64{}
	stride := max(1, (len(players)+statSampleSize-1)/statSampleSize)

	for i := range players {
		p := &players[i]
		s.MaxWage = max(s.MaxWage, p.WageAmount)
		s.Contracts = s.Contracts || p.ContractEnd() != "" || p.ContractDays() != 0
		clubs[p.Club()], nationalities[p.Nationality()], divisions[p.Division()] = true, true, true
		personalities[p.Personality()], mediaTexts[p.MediaHandling()] = true, true
		if i == 0 {
			s.MinTransferValue, s.MaxTransferValue = p.TransferValueAmount, p.TransferValueAmount
		}
		s.MinTransferValue = min(s.MinTransferValue, p.TransferValueAmount)
		s.MaxTransferValue = max(s.MaxTransferValue, p.TransferValueAmount)
		for key := range p.Attrs() {
			numeric[key] = true
		}
		for key := range p.HiddenAttrs() {
			hidden[key] = true
		}
		for key, v := range p.Stats() {
			if sample := samples[key]; len(sample) < statSampleFirst || i%stride == 0 {
				samples[key] = append(sample, v)
			}
		}
	}
	for text := range mediaTexts {
		for style := range strings.SplitSeq(text, ",") {
			media[strings.TrimSpace(style)] = true
		}
	}

	hasSome := func(has func(*Player) bool) bool {
		for i := range players {
			if has(&players[i]) {
				return true
			}
		}
		return false
	}
	for key := range playerFilterStats {
		if hasSome(func(p *Player) bool { return playerFilterStats[key](p) != 0 }) {
			ratings[key] = true
		}
	}
	if traits.pa {
		ratings["minPA"] = true
	}
	for key, name := range playerFilterAttributes {
		if hasSome(func(p *Player) bool { _, ok := attributeOf(p, name); return ok }) {
			attributes[key] = true
		}
	}

	s.Clubs, s.Nationalities, s.Divisions = sortedNames(clubs), sortedNames(nationalities), sortedNames(divisions)
	s.Personalities, s.MediaHandlings = sortedNames(personalities), sortedNames(media)
	s.Ratings, s.Attributes = sortedNames(ratings), sortedNames(attributes)
	s.NumericAttributes, s.HiddenAttributes = sortedNames(numeric), sortedNames(hidden)
	for key, sample := range samples {
		slices.Sort(sample)
		at := func(share float64) float64 { return sample[int(math.Floor(float64(len(sample)-1)*share+0.5))] }
		s.Stats[key] = statSpread{Low: at(0.01), High: at(0.99)}
	}
	return s
}

// sortedNames is the set in order, without the empty name.
func sortedNames(set map[string]bool) []string {
	names := make([]string, 0, len(set))
	for name := range set {
		if name != "" {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// datasetSummaryHandler serves GET /api/dataset-summary/{datasetId}.
func datasetSummaryHandler(w http.ResponseWriter, r *http.Request) {
	datasetID, ok := datasetIDOfPath(w, r, "/api/dataset-summary/", http.MethodGet)
	if !ok || derivedNotModified(w, r, datasetID) {
		return
	}
	key := derivedCacheKey(datasetID, "summary")
	if cached, found := getFromMemCache(key); found {
		if body, ok := cached.([]byte); ok {
			writeJSONBody(w, r, body)
			return
		}
	}
	ds, err := GetDatasetContext(r.Context(), datasetID)
	if err != nil {
		writeDatasetError(w, r, err, "dataset_not_found", "Player data not found for the given ID.")
		return
	}
	body, err := json.Marshal(summarizeDataset(ds))
	if err != nil {
		logError(r.Context(), "Failed to encode the dataset summary", "dataset_id", datasetID, "error", err)
		WriteErrorResponse(w, r, "response_encoding_failed", "Error encoding response", nil, http.StatusInternalServerError)
		return
	}
	setInMemCache(key, body, 5*time.Minute)
	writeJSONBody(w, r, body)
}

// datasetIDOfPath reads the Dataset's id after prefix, or answers the request with the error.
func datasetIDOfPath(w http.ResponseWriter, r *http.Request, prefix, method string) (string, bool) {
	if r.Method != method {
		WriteErrorResponse(w, r, "method_not_allowed", "Only "+method+" method is allowed", nil, http.StatusMethodNotAllowed)
		return "", false
	}
	datasetID := strings.TrimPrefix(r.URL.Path, prefix)
	if datasetID == "" || strings.Contains(datasetID, "/") {
		WriteErrorResponse(w, r, "invalid_url", "Expected "+prefix+"{datasetId}", nil, http.StatusBadRequest)
		return "", false
	}
	return datasetID, true
}

func writeJSONBody(w http.ResponseWriter, r *http.Request, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	setCORSHeaders(w, r)
	if _, err := w.Write(body); err != nil {
		logWarn(r.Context(), "Response ended early", "error", err)
	}
}
