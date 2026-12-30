package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"testing"
	"time"
	"unsafe"

	pb "api/proto"

	"google.golang.org/protobuf/proto"
)

// TestImportMemoryBreakdown reports the resident cost of one fully processed Dataset,
// per Player field group, measured as the live-heap drop when that group is released for
// every player. It runs only when IMPORT_BENCH_CSV points at a gzipped CSV export (build one
// with scripts/import-memory-bench/gen-csv.mjs):
//
//	IMPORT_BENCH_CSV=/path/save.csv.gz go test -run TestImportMemoryBreakdown -v -timeout 20m .
func TestImportMemoryBreakdown(t *testing.T) {
	path := os.Getenv("IMPORT_BENCH_CSV")
	if path == "" {
		t.Skip("IMPORT_BENCH_CSV not set")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	name, content, err := decodeCompressedUpload("save.csv.gz", raw)
	if err != nil {
		t.Fatal(err)
	}
	_ = name
	if err := EnsureConfigInitialized(10 * time.Second); err != nil {
		t.Logf("config: %v (continuing with defaults)", err)
	}
	parsed, err := ParsePlayers(context.Background(), bytes.NewReader(content), ParseOptions{
		Format: "csv", Stage: "enhanced", Workers: runtime.NumCPU(),
	})
	if err != nil {
		t.Fatal(err)
	}
	// Same processing the upload applies before the Dataset is stored with percentiles.
	players := parsed.Players
	parsed = nil
	for i := range players {
		EnhancePlayerWithCalculations(&players[i], RoleSetFM24)
	}
	NormalizeMBRScoresRelativeToMax(players)
	CalculatePlayerPerformancePercentiles(players)

	n := len(players)
	reportResponseSizes(t, players)
	live := func() uint64 {
		runtime.GC()
		runtime.GC()
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		return ms.HeapAlloc
	}

	// Entry counts, for context.
	var cAttr, cNum, cStats, cPctOuter, cPctInner, cHidden, cRoles, cPos int
	for i := range players {
		p := &players[i]
		cAttr += p.RawAttrCount()
		cNum += p.AttrCount()
		cStats += p.StatCount()
		cPctOuter += p.PercentileGroupCount()
		for g := range p.PercentileGroupNames() {
			cPctInner += p.PercentileGroupLen(g)
		}
		cHidden += p.HiddenCount()
		cRoles += p.RoleOverallCount()
		cPos += len(p.ParsedPositions()) + len(p.ShortPositions()) + len(p.PositionGroups())
	}

	type group struct {
		name    string
		entries string
		release func(p *Player)
	}
	groups := []group{
		{"Attributes (raw strings; first, as clearing a value pins its derived text)", fmt.Sprintf("%.1f entries", avg(cAttr, n)), func(p *Player) { p.ClearRawAttrs() }},
		{"PerformancePercentiles (int8 matrix)", fmt.Sprintf("%.1f groups x %.1f stats", avg(cPctOuter, n), avgf(cPctInner, cPctOuter)), func(p *Player) { p.ClearPercentiles() }},
		{"PerformanceStatsNumeric", fmt.Sprintf("%.1f entries", avg(cStats, n)), func(p *Player) { p.ClearStats() }},
		{"NumericAttributes", fmt.Sprintf("%.1f entries", avg(cNum, n)), func(p *Player) { p.ClearAttrs() }},
		{"HiddenAttributes", fmt.Sprintf("%.1f entries", avg(cHidden, n)), func(p *Player) { p.ClearHidden() }},
		{"RoleSpecificOveralls", fmt.Sprintf("%.1f roles", avg(cRoles, n)), func(p *Player) { p.SetRoleOveralls(nil) }},
		{"Position slices (Parsed/Short/Groups)", fmt.Sprintf("%.1f strings", avg(cPos, n)), func(p *Player) {
			p.SetParsedPositions(nil)
			p.SetShortPositions(nil)
			p.SetPositionGroups(nil)
		}},
		{"String fields", "", func(p *Player) {
			p.Name = ""
			p.SetPosition("")
			p.SetAge("")
			p.SetClub("")
			p.SetDivision("")
			p.SetBasedIn("")
			p.SetTransferValue("")
			p.SetWage("")
			p.SetPersonality("")
			p.SetMediaHandling("")
			p.SetNationality("")
			p.SetNationalityISO("")
			p.SetNationalityFIFACode("")
			p.SetBestRoleOverall("")
			p.SetInf("")
		}},
	}

	total := live()
	before := total
	t.Logf("Dataset: %d players, live heap %.0f MB (%.0f B/player); Player struct %d B", n, mb64(total), float64(total)/float64(n), unsafe.Sizeof(Player{}))
	t.Logf("| Field group | Typical size | Resident | Per player | Share |")
	t.Logf("|---|---|---|---|---|")
	for _, g := range groups {
		for i := range players {
			g.release(&players[i])
		}
		after := live()
		drop := int64(before) - int64(after)
		t.Logf("| %s | %s | %.0f MB | %.0f B | %.0f%% |", g.name, g.entries, float64(drop)/(1<<20), float64(drop)/float64(n), 100*float64(drop)/float64(total))
		before = after
	}
	structBytes := uint64(n) * uint64(unsafe.Sizeof(Player{}))
	t.Logf("| []Player backing array (fixed fields) | %d B each | %.0f MB | %d B | %.0f%% |", unsafe.Sizeof(Player{}), mb64(structBytes), unsafe.Sizeof(Player{}), 100*float64(structBytes)/float64(total))
	runtime.KeepAlive(players)
	players = nil
	rest := live()
	t.Logf("Heap left after releasing the Dataset (config, caches, runtime): %.0f MB", mb64(rest))
}

func avg(c, n int) float64 {
	if n == 0 {
		return 0
	}
	return float64(c) / float64(n)
}

func avgf(c, n int) float64 { return avg(c, n) }

func mb64(b uint64) float64 { return float64(b) / (1 << 20) }

// reportResponseSizes logs the size of the first Dataset load's body (every player, no
// percentiles, as playerDataHandler sends it without ?include=percentiles) in both formats,
// raw and gzipped. Measured offline because, at production settings, the live request
// times out before it answers.
func reportResponseSizes(t *testing.T, players []Player) {
	view := make([]Player, len(players))
	copy(view, players) //nolint:govet // struct copies share maps; only the field below changes
	for i := range view {
		view[i].ClearPercentiles()
	}
	js, err := json.Marshal(PlayerDataWithCurrency{Players: view, CurrencySymbol: "£"})
	if err != nil {
		t.Fatal(err)
	}
	resp := &pb.PlayerDataResponse{Players: make([]*pb.Player, len(view)), CurrencySymbol: "£"}
	for i := range view {
		if resp.Players[i], err = view[i].ToProto(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	pbBytes, err := proto.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("First Dataset load body: JSON %.0f MB raw / %.0f MB gzip; protobuf %.0f MB raw / %.0f MB gzip",
		mb64(uint64(len(js))), mb64(gzLen(js)), mb64(uint64(len(pbBytes))), mb64(gzLen(pbBytes)))
}

func gzLen(b []byte) uint64 {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, _ = zw.Write(b)
	_ = zw.Close()
	return uint64(buf.Len())
}
