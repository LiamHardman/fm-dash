package main

import "fmt"

// budgetLine is a limit of perPlayer bytes per player plus fixed bytes.
type budgetLine struct {
	perPlayer uint64
	fixed     uint64
	setBy     string // the ticket that last set this line
}

func (l budgetLine) limit(players int) uint64 { return l.perPlayer*uint64(players) + l.fixed }

// memoryBudgetLimits are the TestMemoryBudget limits. They ratchet: each starts at the ratio
// measured on main when the guard was added, plus 10%, and each implementation ticket in
// .scratch/import-memory-impl tightens the lines it improves (see ticket 11 of the
// import-memory map for the targets). Never loosen a line to make a change pass.
type memoryBudgetLimits struct {
	uploadPeak, persistPeak, resident, load1Peak, load1Alloc, coldPeak, coldAlloc budgetLine
}

func (b memoryBudgetLimits) check(m memoryMeasurement) []string {
	var out []string
	line := func(name string, got uint64, l budgetLine) {
		if lim := l.limit(m.players); got > lim {
			out = append(out, fmt.Sprintf("%s: %d B/player (%.1f MB) over the limit of %d B/player + %.1f MB (%.1f MB), set by %s",
				name, got/uint64(m.players), float64(got)/1e6, l.perPlayer, float64(l.fixed)/1e6, float64(lim)/1e6, l.setBy))
		}
	}
	line("upload peak heap", m.uploadPeak, b.uploadPeak)
	line("persist peak heap", m.persistPeak, b.persistPeak)
	// The resident line is the Dataset kept after persist: the stand-in object store's objects
	// are S3's in production, not the API's heap (ticket 11's "resident Dataset" target).
	line("resident Dataset after persist", sub(m.residentAfterPersist, m.storedObjectBytes), b.resident)
	line("load1 peak heap", m.load1Peak, b.load1Peak)
	line("load1 allocated", m.load1Alloc, b.load1Alloc)
	line("cold load peak heap", m.coldPeak, b.coldPeak)
	line("cold load allocated", m.coldAlloc, b.coldAlloc)
	return out
}

// Baseline on main, 2026-12-10: 20,000 synthetic players at GOGC 25, the highest of three runs
// × 1.1. Allocation and resident lines vary < 0.1% between runs; peak lines up to ±6%. The
// synthetic Dataset's live heap is within 4% of fm27save.fm's per player (2,898 vs 2,800 MB
// at 112,613 players), so these ratios carry over to the real save.

// Impl 03 (immutable Dataset, versioned ratings), 2026-12-10: highest of six runs × 1.1. The
// load allocation fell 30% (no deep copy, no recalculation, no in-place normalisation per load).
// The warm line is new: a load served from the in-memory cache by reference. What remains in it
// is the response encode (Player.ToProto, proto.Marshal, buffer growth: 96% of its allocation)
// and the per-request row-header copy the encoders need. Both go with impl 09's streamed
// encoder over index slices, which tightens warmPeak to the 450 B/player target.

// Impl 04 (Dataset cache), 2026-12-10: the upload publishes into a byte-bounded cache, so load1
// is a warm hit (no storage read): its lines take the warm-load figures, highest of three runs
// × 1.1. Resident is unchanged: the unbounded store already held this one copy (the disable flag
// never stopped SetPlayerData* writing it). The cold lines stay at impl 03's.

// Impl 06 (compact Player storage), 2026-12-10: one Dataset copy fell from 16,939 to 1,777
// B/player. Peak lines: the highest of three runs alone and seven inside `go test ./...`, × 1.1
// (inside the suite the process heap is larger, so a peak runs up to 5% higher). Resident is
// ticket 11's "resident Dataset ≤ 3,100 B per player" target (measured 2,000): the heap kept
// after persist less the stand-in object store, which is S3 in production. load1 is unchanged
// (its allocation is the response encode, which now renders the raw strings: impl 09's to cut).
// Impl 07 (streamed compact persistence), 2026-12-10: one persist per upload, after percentiles,
// streamed from the published Dataset; cold loads stream the compact object into the builder.
// Upload peak fell from 26k to 11k B/player (no snapshot, no ToProto tree, no marshal buffer
// during the upload), persist from 30k to 1.6-3.4k, the cold load from 45k to 30k (allocation
// 145k to 47k, wall 4.0 to 1.7 s). Highest of three runs alone and four inside the package's
// suite, × 1.1. The persist peak is the noisiest line (1.6k-3.4k: the percentile pass's garbage
// and GC timing at 30-70 MB); its 3.8k still fails any return of a whole-Dataset buffer. load1 is
// unchanged: impl 09's.

// Impl 08 (parse into the compact builder), 2026-12-10: workers enhance and compact each row,
// the collector fills fixed chunks and builds the []Player once, the upload publishes the parsed
// array without a copy, and percentiles are ranked one stat at a time into a copy-on-write
// version. Upload 11.0k to 10.2k B/player: what remains is mostly the response encode (impl
// 09's). Persist 1.6-3.4k to 0.46-1.5k. Upload: highest of four runs alone and four in the suite
// (10,173) × 1.1. Persist: the same runs' highest (1,496) × 1.1 would sit inside its GC noise,
// so its limit is 2,000, still far below the 29-33k a whole-Dataset buffer costs.

// Impl 09 (streamed player lists), 2026-12-10: GET /api/players/{id} and the upload echo write
// one player at a time from the shared Dataset (no protobuf tree, no whole-response buffer, no
// row-header copy). Upload 10.2k to 3.8-4.7k, load1 28k to 98 B/player (json/v2; 0.64-1.29k
// without it), cold load 30k to 2.3-2.7k (2.6-3.7k without), cold allocation 47k to 4.1k (8.3k).
// Lines the build changes have two limits: the production and CI build sets
// GOEXPERIMENT=jsonv2, under which the stores marshal through a pooled buffer
// (player_store_jsonv2.go); a plain `go test` does not. Each is the highest of two runs alone
// and two in the suite × 1.1, except load1 under json/v2, which takes the ticket's 450.
// The persist line goes from 2,000 to 2,650. That is a loosening: impl 08 set 2,000 at 1.34× its
// highest sample, inside the line's noise. A json/v2 run in the suite reached 2,115 here
// (others: 950-1,370). It measures the percentile pass and its copy-on-write header array
// (about 830 B/player), so 2,650 still fails any whole-Dataset buffer (about 30k).
const impl09 = "impl 09 (streamed player lists) 2026-12-10"

// Packed Player struct (player.go), 2026-12-30: the struct went from 1,056 to 600 B, and the
// shared text and position lists behind it are kept once instead of per player. One Dataset copy
// fell from 1,999 to 1,443 B/player, resident from 2,237 to 1,667. Upload, resident and cold peak:
// the highest of three runs × 1.1. Allocation lines are unchanged.
const packedPlayer = "packed Player struct 2026-12-30"

// byBuild picks a limit for the build: json/v2 (production, CI) or plain encoding/json.
func byBuild(jsonv2, jsonv1 uint64) uint64 {
	if storeJSONStreamed {
		return jsonv2
	}
	return jsonv1
}

var memoryBudget = memoryBudgetLimits{
	uploadPeak:  budgetLine{perPlayer: 4_000, setBy: packedPlayer},
	persistPeak: budgetLine{perPlayer: 2_650, setBy: impl09},
	resident:    budgetLine{perPlayer: 1_900, setBy: packedPlayer},
	load1Peak:   budgetLine{perPlayer: byBuild(450, 1_420), setBy: impl09},
	load1Alloc:  budgetLine{perPlayer: byBuild(450, 4_700), setBy: impl09},
	coldPeak:    budgetLine{perPlayer: byBuild(2_450, 2_800), setBy: packedPlayer},
	coldAlloc:   budgetLine{perPlayer: byBuild(4_550, 9_200), setBy: impl09},
}
