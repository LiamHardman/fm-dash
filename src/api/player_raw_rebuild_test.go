package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"os"
	"runtime"
	"testing"
	"time"

	"api/internal/synthplayers"
)

// TestRawAttributesRebuildExactly checks the compact raw-string storage (impl 06): for every
// player, the raw attributes read back after the full pipeline (enhancement, which drops the text
// the values render back to; percentiles; a protobuf round trip) equal the cell text the parser
// stored. The "parsed" stage runs no enhancement, so its players still hold every string verbatim.
//
// IMPORT_BENCH_CSV (a .csv or .csv.gz export, e.g. of fm27save.fm) adds a real save.
func TestRawAttributesRebuildExactly(t *testing.T) {
	_ = EnsureConfigInitialized(10 * time.Second)
	var synth bytes.Buffer
	if err := synthplayers.Generate(&synth, 1500, 31); err != nil {
		t.Fatal(err)
	}
	fixtures := map[string][]byte{"synthetic": synth.Bytes(), "masked": gunzipBytes(t, maskedFixtureCSVGz(t))}
	if path := os.Getenv("IMPORT_BENCH_CSV"); path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		_, content, err := decodeCompressedUpload(path, raw)
		if err != nil {
			t.Fatal(err)
		}
		fixtures["IMPORT_BENCH_CSV"] = content
	}
	for name, csv := range fixtures {
		t.Run(name, func(t *testing.T) {
			parse := func(stage string) []Player {
				p, err := ParsePlayers(context.Background(), bytes.NewReader(csv), ParseOptions{"csv", stage, runtime.NumCPU(), false, RoleSetFM24})
				if err != nil {
					t.Fatal(err)
				}
				return p.Players
			}
			want, got := parse("parsed"), parse("enhanced")
			if len(want) != len(got) || len(got) == 0 {
				t.Fatalf("%d parsed players, %d enhanced", len(want), len(got))
			}
			CalculatePlayerPerformancePercentiles(got)

			derived, total := 0, 0
			for i := range got {
				w := want[i].RawAttrsCopy()
				total += len(w)
				derived += got[i].derivedRawCount()
				check := func(stage string, p *Player) {
					g := p.RawAttrsCopy()
					if len(g) != len(w) {
						t.Fatalf("%s, player %d (%s): %d raw attributes, want %d", stage, i, p.Name, len(g), len(w))
					}
					for k, v := range w {
						if g[k] != v {
							t.Fatalf("%s, player %d (%s): raw %q = %q, want %q", stage, i, p.Name, k, g[k], v)
						}
					}
				}
				check("enhanced", &got[i])
				pb, err := got[i].ToProto(context.Background())
				if err != nil {
					t.Fatal(err)
				}
				back, err := PlayerFromProto(context.Background(), pb)
				if err != nil {
					t.Fatal(err)
				}
				check("protobuf round trip", back)
			}
			if derived == 0 {
				t.Fatal("no raw string was derived: the compaction did not run")
			}
			t.Logf("%d players, %d raw strings, %d (%.1f%%) rebuilt from the numeric values", len(got), total, derived, 100*float64(derived)/float64(total))
		})
	}
}

func gunzipBytes(t *testing.T, gz []byte) []byte {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
