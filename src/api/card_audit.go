package main

import (
	"cmp"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"maps"
	"math"
	"os"
	"slices"
	"strings"
	"sync"
)

// `fmdash cards audit` asks what Overall a real FIFA card with a player's card stats would have,
// and lists the players whose Overall is furthest from it, or from that of players with the same
// Current Ability. It only measures: no rating uses it.

func cardStatsOf(p *Player, goalkeeper bool) [6]int {
	if goalkeeper {
		return [6]int{p.DIV(), p.HAN(), p.KIC(), p.REF(), p.SPD(), p.POS()}
	}
	return [6]int{p.PAC(), p.SHO(), p.PAS(), p.DRI(), p.DEF(), p.PHY()}
}

// cardAuditBands are Overall ranges: from the first number up to, but not including, the second.
var cardAuditBands = [][2]int{{20, 30}, {30, 40}, {40, 50}, {50, 60}, {60, 70}, {70, 80}, {80, 85}, {85, 90}, {90, 100}}

// cardAuditOutlier is the gap from which a card counts as wrong: well past the model's own error.
const cardAuditOutlier = 5.0

// cardAuditKeys are the FM attributes, in the order cardAuditAttributes holds them.
var cardAuditKeys = slices.DeleteFunc(slices.Sorted(maps.Keys(fmAttributeKeys)), func(key string) bool {
	return strings.HasSuffix(key, " Foot")
})

// cardAuditAttributes are a player's attributes, small enough to hold for every player of a save.
// 0 is an unknown one, which the JSON object leaves out.
type cardAuditAttributes [50]uint8

func cardAuditAttributesOf(p *Player) (attributes cardAuditAttributes) {
	for i, key := range cardAuditKeys {
		if value, ok := p.Attr(key); ok && value >= 1 && value <= 20 {
			attributes[i] = uint8(value)
		}
	}
	return attributes
}

func (a cardAuditAttributes) MarshalJSON() ([]byte, error) {
	known := make(map[string]uint8, len(cardAuditKeys))
	for i, key := range cardAuditKeys {
		if a[i] > 0 {
			known[key] = a[i]
		}
	}
	return json.Marshal(known)
}

type cardAuditPlayer struct {
	Name       string   `json:"name"`
	UID        int64    `json:"uid"`
	Age        string   `json:"age"`
	Club       string   `json:"club"`
	CA         int      `json:"ca"`
	Positions  []string `json:"positions"`
	Goalkeeper bool     `json:"goalkeeper"`

	Overall  int    `json:"overall"`
	BestRole string `json:"bestRole"`
	Stats    [6]int `json:"stats"`
	// FIFA is the overall that real cards with these stats have, as Position.
	FIFA     float64 `json:"fifa"`
	Position string  `json:"position"`
	// Gap is FIFA - Overall: positive when the stats are too high for the rating.
	Gap float64 `json:"gap"`
	// CAOverall is the Overall that players with this CA have, on average.
	CAOverall float64 `json:"caOverall"`

	Nationality    string              `json:"nationality"`
	NationalityISO string              `json:"nationalityIso"`
	Attributes     cardAuditAttributes `json:"attributes"`
}

// cardAuditBand holds the players whose Overall is in a range.
type cardAuditBand struct {
	From    int `json:"from"`
	To      int `json:"to"`
	Players int `json:"players"`
	// CADistance is how far Overall is from CAOverall, on average.
	CADistance float64 `json:"caDistance"`
	// The share of players, in percent, whose gap is at least cardAuditOutlier either way.
	TooHighPct float64           `json:"tooHighPct"`
	TooLowPct  float64           `json:"tooLowPct"`
	TooHigh    []cardAuditPlayer `json:"tooHigh"`
	TooLow     []cardAuditPlayer `json:"tooLow"`
	// The players whose Overall is furthest above and below CAOverall.
	AboveCA []cardAuditPlayer `json:"aboveCA"`
	BelowCA []cardAuditPlayer `json:"belowCA"`
}

type cardAuditReport struct {
	SaveName string  `json:"saveName,omitempty"`
	GameDate string  `json:"gameDate,omitempty"`
	RoleSet  RoleSet `json:"roleSet"`
	Players  int     `json:"players"`
	// AttributeShares is how much each FM attribute counts towards FIFA's overall, by position.
	AttributeShares map[string]map[string]float64 `json:"attributeShares"`
	Bands           []cardAuditBand               `json:"bands"`
	HighestCA       []cardAuditPlayer             `json:"highestCA"`
}

func auditCard(p *Player) (cardAuditPlayer, bool) {
	goalkeeper := slices.Contains(p.PositionGroups(), "Goalkeepers")
	stats := cardStatsOf(p, goalkeeper)
	rating, position, ok := fifaOverall(stats, p.ShortPositions(), goalkeeper)
	if !ok || p.Overall() == 0 {
		return cardAuditPlayer{}, false
	}
	return cardAuditPlayer{
		Name: p.Name, UID: p.UID, Age: p.Age(), Club: p.Club(), CA: p.CA(), Positions: p.ShortPositions(),
		Goalkeeper: goalkeeper, Overall: p.Overall(), BestRole: p.BestRoleOverall(), Stats: stats,
		FIFA: roundTenth(rating), Position: position, Gap: roundTenth(rating - float64(p.Overall())),
		Nationality: p.Nationality(), NationalityISO: p.NationalityISO(), Attributes: cardAuditAttributesOf(p),
	}, true
}

func roundTenth(v float64) float64 { return math.Round(v*10) / 10 }

// setCAOverall sets every player's CAOverall: a line fitted to the Overall of the players
// within 15 of their CA, the closest counting most.
func setCAOverall(players []cardAuditPlayer) {
	var count, sum [201]float64
	for _, p := range players {
		if p.CA > 0 && p.CA <= 200 {
			count[p.CA]++
			sum[p.CA] += float64(p.Overall)
		}
	}
	var fitted [201]float64
	for ca := 1; ca <= 200; ca++ {
		var w, x, y, xx, xy float64
		for near := max(1, ca-15); near <= min(200, ca+15); near++ {
			if count[near] == 0 {
				continue
			}
			weight := count[near] * (1 - math.Abs(float64(near-ca))/16)
			dx, mean := float64(near-ca), sum[near]/count[near]
			w, x, y, xx, xy = w+weight, x+weight*dx, y+weight*mean, xx+weight*dx*dx, xy+weight*dx*mean
		}
		if spread := w*xx - x*x; spread > 1e-9 {
			fitted[ca] = (y*xx - x*xy) / spread
		} else if w > 0 {
			fitted[ca] = y / w
		}
	}
	for i := range players {
		if ca := players[i].CA; ca > 0 && ca <= 200 {
			players[i].CAOverall = roundTenth(fitted[ca])
		}
	}
}

// worstFirst returns up to limit players (0 for all) with a positive value, the highest first. The
// UID settles ties, so that a report does not depend on the order of the workers.
func worstFirst(players []cardAuditPlayer, limit int, value func(*cardAuditPlayer) float64) []cardAuditPlayer {
	out := []cardAuditPlayer{}
	for i := range players {
		if value(&players[i]) > 0 {
			out = append(out, players[i])
		}
	}
	slices.SortFunc(out, func(a, b cardAuditPlayer) int {
		return cmp.Or(cmp.Compare(value(&b), value(&a)), cmp.Compare(a.UID, b.UID))
	})
	if limit > 0 && len(out) > limit {
		out = slices.Clone(out[:limit])
	}
	return out
}

// summarizeCardAudit sorts the players into bands, each with its limit worst of every kind.
func summarizeCardAudit(players []cardAuditPlayer, limit int) []cardAuditBand {
	gap := func(sign float64) func(*cardAuditPlayer) float64 {
		return func(p *cardAuditPlayer) float64 { return sign * p.Gap }
	}
	// Players without a CA have no CAOverall to compare with.
	fromCA := func(sign float64) func(*cardAuditPlayer) float64 {
		return func(p *cardAuditPlayer) float64 {
			if p.CAOverall == 0 {
				return 0
			}
			return sign * (float64(p.Overall) - p.CAOverall)
		}
	}
	bands := make([]cardAuditBand, 0, len(cardAuditBands))
	for _, limits := range cardAuditBands {
		var in []cardAuditPlayer
		var distance float64
		var high, low int
		for i := range players {
			p := &players[i]
			if p.Overall < limits[0] || p.Overall >= limits[1] {
				continue
			}
			in = append(in, *p)
			distance += math.Abs(fromCA(1)(p))
			if p.Gap >= cardAuditOutlier {
				high++
			}
			if p.Gap <= -cardAuditOutlier {
				low++
			}
		}
		band := cardAuditBand{
			From: limits[0], To: limits[1], Players: len(in),
			TooHigh: worstFirst(in, limit, gap(1)), TooLow: worstFirst(in, limit, gap(-1)),
			AboveCA: worstFirst(in, limit, fromCA(1)), BelowCA: worstFirst(in, limit, fromCA(-1)),
		}
		if count := float64(len(in)); count > 0 {
			band.CADistance = roundTenth(distance / count)
			band.TooHighPct = roundTenth(100 * float64(high) / count)
			band.TooLowPct = roundTenth(100 * float64(low) / count)
		}
		bands = append(bands, band)
	}
	return bands
}

// cardAuditShares multiplies the weight of each card stat in FIFA's overall by the weights of the
// attributes behind that stat.
func cardAuditShares() map[string]map[string]float64 {
	attributeWeights := GetAttributeWeightsSnapshot()
	shares := func(model fifaOverallModel, stats [6]string) map[string]float64 {
		out := map[string]float64{}
		for i, stat := range stats {
			total := 0
			for _, weight := range attributeWeights[stat] {
				total += weight
			}
			for attribute, weight := range attributeWeights[stat] {
				if share := model.weights[i] * float64(weight) / float64(total); share > 0 {
					out[attribute] += share
				}
			}
		}
		return out
	}
	byPosition := map[string]map[string]float64{
		"GK": shares(fifaGoalkeeper, [6]string{"DIV", "HAN", "KIC", "REF", "SPD", "POS"}),
	}
	for position, model := range fifaOutfieldModels {
		byPosition[position] = shares(model, [6]string{"PAC", "SHO", "PAS_no_set_pieces", "DRI", "DEF", "PHY"})
	}
	return byPosition
}

// cliCardAudit reads the export row by row and keeps only the audit of each player: the largest
// saves do not fit in memory as a Dataset on a small machine.
func cliCardAudit(ctx context.Context, args []string, o cliOptions, stdin io.Reader) (any, error) {
	if len(args) != 1 {
		return nil, cliFail(2, "cards audit requires one CSV/HTML export")
	}
	path := args[0]
	format, err := cliInputFormat(path, o.inputFormat)
	if err != nil {
		return nil, err
	}
	if format == "fm" {
		return nil, cliFail(2, "cards audit does not decode native .fm saves; run `node scripts/card-audit.mjs %s`", path)
	}
	saveCtx, err := cliReadSaveContext(ctx, o, stdin)
	if err != nil {
		return nil, err
	}
	input := stdin
	if path != "-" {
		file, err := os.Open(path)
		if err != nil {
			return nil, cliFail(3, "input: %v", err)
		}
		defer func() { _ = file.Close() }()
		input = file
	}
	if strings.HasSuffix(strings.ToLower(path), ".gz") {
		unzipped, err := gzip.NewReader(input)
		if err != nil {
			return nil, cliFail(3, "input: %v", err)
		}
		input = unzipped
	}

	report := cardAuditReport{RoleSet: roleSetOfSave(saveCtx), AttributeShares: cardAuditShares()}
	if saveCtx != nil {
		report.SaveName, report.GameDate = saveCtx.SaveName, saveCtx.GameDate
	}
	var headers []string // set by the first row, before any job is sent
	jobs := make(chan []string, o.workers*2)
	audited := make([][]cardAuditPlayer, o.workers)
	var workers sync.WaitGroup
	for i := range o.workers {
		workers.Go(func() {
			for cells := range jobs {
				player, err := parseCellsToPlayer(cells, headers)
				if err != nil || enhancePlayerWithCalculations(&player, report.RoleSet) != nil {
					continue
				}
				if audit, ok := auditCard(&player); ok {
					audited[i] = append(audited[i], audit)
				}
			}
		})
	}
	err = scanExport(ctx, input, format, func(_ int, cells []string, header bool) error {
		if header {
			headers = normalizeCSVHeaders(cells)
			return nil
		}
		select {
		case jobs <- cells:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	close(jobs)
	workers.Wait()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, cliFail(3, "parse: %v", err)
	}
	players := slices.Concat(audited...)
	report.Players = len(players)
	setCAOverall(players)
	report.Bands = summarizeCardAudit(players, o.limit)
	report.HighestCA = worstFirst(players, o.limit, func(p *cardAuditPlayer) float64 { return float64(p.CA) })
	return report, nil
}
