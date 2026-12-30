package main

import (
	"bufio"
	"cmp"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// ParseOptions describes computation, independently of HTTP, storage and the GUI.
type ParseOptions struct {
	Format  string `json:"format"`
	Stage   string `json:"stage"`
	Workers int    `json:"workers"`
	Strict  bool   `json:"strict"`
	// RoleSet is the game whose roles players are rated on: RoleSetFM24 when left out.
	RoleSet RoleSet `json:"roleSet"`
}

type ParseDiagnostic struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Row      int    `json:"row,omitempty"`
	Column   string `json:"column,omitempty"`
	Message  string `json:"message"`
}

type ParseCounts struct {
	Seen     int `json:"seen"`
	Accepted int `json:"accepted"`
	Rejected int `json:"rejected"`
	Warnings int `json:"warnings"`
	Errors   int `json:"errors"`
}

type ParseTimings struct {
	DecodeMS  float64 `json:"decodeMs"`
	EnhanceMS float64 `json:"enhanceMs"`
	DatasetMS float64 `json:"datasetMs"`
	TotalMS   float64 `json:"totalMs"`
}

// ParsedPlayers is a parse's result. Its JSON form (the CLI's output and workspace files) also
// carries each player's raw cell text as rawAttributes, which Player's own JSON leaves out: it is
// built while marshalling and applied while unmarshalling, never held as a second copy.
type ParsedPlayers struct {
	Headers              []string
	Players              []Player
	SourceRows           []int
	Currency             string
	Options              ParseOptions
	Counts               ParseCounts
	Diagnostics          []ParseDiagnostic
	DiagnosticsTruncated bool
	Timings              ParseTimings
}

// parsedPlayersJSON is ParsedPlayers' JSON form, in its historical field order.
type parsedPlayersJSON struct {
	Headers              []string            `json:"headers"`
	Players              []Player            `json:"players"`
	SourceRows           []int               `json:"sourceRows"`
	RawAttributes        []map[string]string `json:"rawAttributes"`
	Currency             string              `json:"currencySymbol"`
	Options              ParseOptions        `json:"options"`
	Counts               ParseCounts         `json:"counts"`
	Diagnostics          []ParseDiagnostic   `json:"diagnostics"`
	DiagnosticsTruncated bool                `json:"diagnosticsTruncated"`
	Timings              ParseTimings        `json:"timings"`
}

func (p ParsedPlayers) MarshalJSON() ([]byte, error) {
	raw := make([]map[string]string, len(p.Players))
	for i := range p.Players {
		raw[i] = p.Players[i].RawAttrsCopy()
	}
	return json.Marshal(parsedPlayersJSON{p.Headers, p.Players, p.SourceRows, raw, p.Currency, p.Options, p.Counts, p.Diagnostics, p.DiagnosticsTruncated, p.Timings})
}

func (p *ParsedPlayers) UnmarshalJSON(b []byte) error {
	var j parsedPlayersJSON
	if err := json.Unmarshal(b, &j); err != nil {
		return err
	}
	*p = ParsedPlayers{j.Headers, j.Players, j.SourceRows, j.Currency, j.Options, j.Counts, j.Diagnostics, j.DiagnosticsTruncated, j.Timings}
	for i := range p.Players {
		if i < len(j.RawAttributes) {
			p.Players[i].ReplaceRawAttrs(j.RawAttributes[i])
		}
	}
	return nil
}

var errStrictParse = errors.New("strict parsing rejected input; inspect diagnostics")

func (p *ParsedPlayers) diagnose(code, severity string, row int, column, message string) {
	if len(message) > 1024 {
		runes := []rune(message)
		message = string(runes[:min(len(runes), 256)]) + "…"
	}
	if severity == "error" {
		p.Counts.Errors++
	} else {
		p.Counts.Warnings++
	}
	if len(p.Diagnostics) < 200 {
		p.Diagnostics = append(p.Diagnostics, ParseDiagnostic{code, severity, row, column, message})
	} else {
		p.DiagnosticsTruncated = true
	}
}

// contextReader cooperates with bounded local reads and decompression. A caller
// supplying a blocking network reader is responsible for setting its deadline.
type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}

// scanExport is the sole CSV/HTML row decoder used by both transports and legacy
// parser entry points. emit receives immutable cells and one-based table rows.
func scanExport(ctx context.Context, input io.Reader, format string, emit func(int, []string, bool) error) error {
	r := bufio.NewReaderSize(contextReader{ctx, input}, 64*1024)
	if prefix, _ := r.Peek(3); string(prefix) == "\xef\xbb\xbf" {
		_, _ = r.Discard(3)
	}
	if format == "csv" {
		decoder := csv.NewReader(r)
		decoder.Comma = sniffCSVDelimiter(r)
		decoder.FieldsPerRecord = -1
		row := 0
		for {
			cells, err := decoder.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				return fmt.Errorf("CSV record %d: %w", row+1, err)
			}
			if len(cells) == 1 && strings.TrimSpace(cells[0]) == "" {
				continue
			}
			row++
			if err = emit(row, cells, row == 1); err != nil {
				return err
			}
		}
		if row == 0 {
			return errors.New("no table headers found")
		}
		return nil
	}
	if format != "html" {
		return fmt.Errorf("unsupported player export format %q", format)
	}
	z := html.NewTokenizer(r)
	tableDepth, row := 0, 0
	inRow, inCell, headerSeen := false, false, false
	var cells []string
	var cell strings.Builder
	flushCell := func() {
		if inCell {
			cells = append(cells, strings.TrimSpace(cell.String()))
			inCell = false
			cell.Reset()
		}
	}
	flushRow := func() error {
		flushCell()
		if !inRow {
			return nil
		}
		inRow = false
		if len(cells) == 0 {
			return nil
		}
		row++
		err := emit(row, cells, !headerSeen)
		headerSeen = true
		return err
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		kind := z.Next()
		switch kind {
		case html.ErrorToken:
			if z.Err() != io.EOF {
				return z.Err()
			}
			if err := flushRow(); err != nil {
				return err
			}
			if !headerSeen {
				return errors.New("no table headers found")
			}
			return nil
		case html.StartTagToken:
			// Export decoding only needs tag names. Token would also allocate
			// attribute slices for every cell's styling, which we never use.
			tag, _ := z.TagName()
			switch string(tag) {
			case "table":
				tableDepth++
			case "tr":
				if tableDepth == 1 {
					if err := flushRow(); err != nil {
						return err
					}
					cells = nil
					inRow = true
				}
			case "td", "th":
				if inRow && tableDepth == 1 {
					flushCell()
					inCell = true
				}
			case "br":
				if inCell {
					cell.WriteByte(' ')
				}
			}
		case html.TextToken:
			if inCell {
				cell.Write(z.Text())
			}
		case html.EndTagToken:
			tag, _ := z.TagName()
			switch string(tag) {
			case "td", "th":
				if tableDepth == 1 {
					flushCell()
				}
			case "tr":
				if tableDepth == 1 {
					if err := flushRow(); err != nil {
						return err
					}
				}
			case "table":
				if tableDepth == 1 {
					if err := flushRow(); err != nil {
						return err
					}
					if headerSeen {
						return nil
					}
				}
				if tableDepth > 0 {
					tableDepth--
				}
			}
		}
	}
}

// sniffCSVDelimiter picks the field separator from the header line without
// consuming input. FM's built-in "Export to CSV" view uses semicolons; the FM27
// CSV export mod uses commas. Delimiters inside quoted fields are ignored, and
// semicolons win ties because that is the long-standing default.
func sniffCSVDelimiter(r *bufio.Reader) rune {
	peeked, _ := r.Peek(r.Size())
	semicolons, commas, quoted := 0, 0, false
scan:
	for _, b := range peeked {
		switch {
		case b == '"':
			quoted = !quoted
		case quoted:
		case b == ';':
			semicolons++
		case b == ',':
			commas++
		case b == '\n' && semicolons+commas > 0:
			break scan
		}
	}
	if commas > semicolons {
		return ','
	}
	return ';'
}

// ParsePlayers performs a complete, deterministic parse without persisting a
// Dataset. Result slices are aligned by source row, even with multiple workers.
func ParsePlayers(ctx context.Context, input io.Reader, options ParseOptions) (*ParsedPlayers, error) {
	started := time.Now()
	if options.Stage == "" {
		options.Stage = "complete"
	}
	if options.RoleSet == "" {
		options.RoleSet = RoleSetFM24
	}
	if options.Workers < 1 || options.Workers > 256 {
		return nil, errors.New("workers must be between 1 and 256")
	}
	if options.Stage != "parsed" && options.Stage != "enhanced" && options.Stage != "complete" {
		return nil, errors.New("stage must be parsed, enhanced or complete")
	}
	result := &ParsedPlayers{Options: options, Players: []Player{}, SourceRows: []int{}, Diagnostics: []ParseDiagnostic{}, Currency: "$"}
	type job struct {
		row   int
		cells []string
	}
	enhance := options.Stage != "parsed"
	jobs, outputs := make(chan job, options.Workers*2), make(chan parsedRow, options.Workers*2)
	var wg sync.WaitGroup
	var rows parsedRows
	collected := make(chan struct{})
	go func() {
		defer close(collected)
		for v := range outputs {
			rows.add(v)
		}
	}()
	// One parse is one Dataset: its players share one set of raw-text format rules.
	formats := newRawFormats()
	var enhanceNanos atomic.Int64
	for i := 0; i < options.Workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				if ctx.Err() != nil {
					continue
				}
				v := parsedRow{row: j.row, cells: len(j.cells)}
				v.player, v.err = parseCellsToPlayer(j.cells, result.Headers)
				v.player.useRawFormats(formats)
				// Enhancing here compacts the player while its row is in hand, so no player
				// keeps its parse scratch (about 2.6 KB of raw text entries) until collection ends.
				if enhance && v.err == nil {
					t := time.Now()
					v.enhanceErr = enhancePlayerWithCalculations(&v.player, options.RoleSet)
					enhanceNanos.Add(int64(time.Since(t)))
				}
				outputs <- v
			}
		}()
	}
	err := scanExport(ctx, input, options.Format, func(row int, cells []string, header bool) error {
		if header {
			result.Headers = normalizeCSVHeaders(cells)
			return nil
		}
		result.Counts.Seen++
		select {
		case jobs <- job{row, cells}:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	close(jobs)
	wg.Wait()
	close(outputs)
	<-collected
	result.Timings.DecodeMS = float64(time.Since(started).Nanoseconds()) / 1e6
	if enhance {
		// Enhancement now runs inside the decode workers: report its share of their time.
		result.Timings.EnhanceMS = float64(enhanceNanos.Load()) / 1e6 / float64(options.Workers)
	}
	if err != nil {
		return result, err
	}
	if err = ctx.Err(); err != nil {
		return result, err
	}
	seenHeaders := make(map[string]bool)
	for _, h := range result.Headers {
		if h == "Nat" && seenHeaders[h] {
			result.diagnose("ambiguous_nat_header", "warning", 1, h, "Nat occurs twice; values distinguish nationality from Natural Fitness")
			continue
		}
		if h == "" || seenHeaders[h] {
			result.diagnose("duplicate_or_empty_header", "error", 1, h, "header must be nonempty and unique after normalization")
		}
		seenHeaders[h] = true
	}
	for _, required := range []string{"Name", "Position", "Age"} {
		if !seenHeaders[required] {
			result.diagnose("missing_header", "error", 1, required, "required player column is missing")
		}
	}
	// Players are built once, in row order, straight from the collection chunks; each chunk is
	// released as soon as its last row has been taken.
	accepted := rows.len()
	for v := range rows.inRowOrder() {
		if v.err != nil {
			accepted--
		}
	}
	result.Players = make([]Player, 0, accepted)
	result.SourceRows = make([]int, 0, accepted)
	type failure struct {
		row int
		err error
	}
	var failed []failure
	ids, currencies := make(map[int64]bool), make(map[string]bool)
	for v := range rows.drainInRowOrder() {
		if v.err != nil {
			result.Counts.Rejected++
			result.diagnose("rejected_row", "error", v.row, "", v.err.Error())
			continue
		}
		if v.cells != len(result.Headers) {
			result.diagnose("column_count", "error", v.row, "", "cell count differs from header count")
		}
		if !utf8.ValidString(v.player.Name) {
			result.diagnose("invalid_utf8", "error", v.row, "Name", "name is not valid UTF-8")
		}
		if age, e := strconv.Atoi(v.player.Age()); e != nil || age < 1 || age > 120 {
			result.diagnose("invalid_age", "error", v.row, "Age", "age must be an integer between 1 and 120")
		}
		if v.player.Position() == "" {
			result.diagnose("missing_position", "error", v.row, "Position", "position is empty")
		}
		if v.player.UID <= 0 || ids[v.player.UID] {
			result.diagnose("invalid_player_reference", "warning", v.row, "UID", "missing, invalid or duplicate UID; use source row identity")
		}
		ids[v.player.UID] = true
		for _, value := range []string{v.player.TransferValue(), v.player.Wage()} {
			_, _, symbol := ParseMonetaryValueGo(value)
			if symbol != "" {
				if len(currencies) == 0 {
					result.Currency = symbol
				}
				currencies[symbol] = true
			}
		}
		if v.enhanceErr != nil {
			failed = append(failed, failure{v.row, v.enhanceErr})
			continue
		}
		result.Players = append(result.Players, v.player)
		result.SourceRows = append(result.SourceRows, v.row)
	}
	result.Counts.Accepted = len(result.Players) + len(failed)
	if len(currencies) == 0 {
		result.diagnose("currency_fallback", "warning", 0, "", "no currency detected; defaulting to $")
	}
	if len(currencies) > 1 {
		result.diagnose("mixed_currencies", "warning", 0, "", "multiple currencies found; no conversion performed")
	}
	for _, f := range failed {
		result.Counts.Accepted--
		result.Counts.Rejected++
		result.diagnose("calculation_failed", "error", f.row, "", f.err.Error())
	}
	if err = ctx.Err(); err != nil {
		return result, err
	}
	if options.Stage == "complete" {
		datasetStart := time.Now()
		NormalizeMBRScoresRelativeToMax(result.Players)
		if err := CalculatePlayerPerformancePercentilesContext(ctx, result.Players); err != nil {
			return result, err
		}
		result.Timings.DatasetMS = float64(time.Since(datasetStart).Nanoseconds()) / 1e6
	}
	result.Timings.TotalMS = float64(time.Since(started).Nanoseconds()) / 1e6
	if err = ctx.Err(); err != nil {
		return result, err
	}
	if options.Strict && (result.Counts.Errors > 0 || result.Counts.Rejected > 0) {
		return result, errStrictParse
	}
	return result, nil
}

// parsedRow is one decoded row on its way from a parse worker to the collector.
type parsedRow struct {
	row        int
	cells      int
	player     Player
	err        error // the row was rejected
	enhanceErr error // the row parsed, but its calculations failed
}

// parsedRowChunk is the collector's chunk size: rows are appended into fixed chunks, so
// collection never doubles a slice of rows and copies it.
const parsedRowChunk = 4096

// parsedRows collects decoded rows in arrival order and hands them back in row order.
type parsedRows struct {
	chunks [][]parsedRow
	n      int
	order  []int32 // arrival positions, sorted by row (built on first use)
}

func (r *parsedRows) add(v parsedRow) {
	if r.n%parsedRowChunk == 0 {
		r.chunks = append(r.chunks, make([]parsedRow, 0, parsedRowChunk))
	}
	c := &r.chunks[len(r.chunks)-1]
	*c = append(*c, v)
	r.n++
}

func (r *parsedRows) len() int { return r.n }

func (r *parsedRows) at(i int32) *parsedRow {
	return &r.chunks[i/parsedRowChunk][i%parsedRowChunk]
}

func (r *parsedRows) sortOrder() {
	if r.order != nil || r.n == 0 {
		return
	}
	r.order = make([]int32, r.n)
	for i := range r.order {
		r.order[i] = int32(i)
	}
	slices.SortFunc(r.order, func(a, b int32) int { return cmp.Compare(r.at(a).row, r.at(b).row) })
}

// inRowOrder ranges over the rows in row order, leaving them in place.
func (r *parsedRows) inRowOrder() iter.Seq[*parsedRow] {
	return func(yield func(*parsedRow) bool) {
		r.sortOrder()
		for _, i := range r.order {
			if !yield(r.at(i)) {
				return
			}
		}
	}
}

// drainInRowOrder ranges over the rows in row order, releasing each chunk once all of its rows
// have been yielded. Rows arrive nearly in order, so chunks are released close to in turn.
func (r *parsedRows) drainInRowOrder() iter.Seq[*parsedRow] {
	return func(yield func(*parsedRow) bool) {
		r.sortOrder()
		left := make([]int, len(r.chunks))
		for c := range r.chunks {
			left[c] = len(r.chunks[c])
		}
		for _, i := range r.order {
			v := r.at(i)
			ok := yield(v)
			*v = parsedRow{}
			c := i / parsedRowChunk
			if left[c]--; left[c] == 0 {
				r.chunks[c] = nil
			}
			if !ok {
				break
			}
		}
		r.chunks, r.order, r.n = nil, nil, 0
	}
}
