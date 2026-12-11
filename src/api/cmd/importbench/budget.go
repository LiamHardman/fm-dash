package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// memoryBudget is the -budget file: per-phase limits plus a whole-run limit. A phase listed
// here must have run, finished with no failure, and (for HTTP phases) answered 200.
//
//	{
//	  "phases": {
//	    "upload": {"max_peak_working_set_mib": 1000, "max_seconds": 15},
//	    ...
//	  },
//	  "max_os_peak_working_set_mib": 1536
//	}
type memoryBudget struct {
	Description            string                 `json:"description,omitempty"`
	Phases                 map[string]phaseBudget `json:"phases"`
	MaxOSPeakWorkingSetMiB uint64                 `json:"max_os_peak_working_set_mib"`
}

type phaseBudget struct {
	MaxPeakWorkingSetMiB uint64  `json:"max_peak_working_set_mib"`
	MaxSeconds           float64 `json:"max_seconds"`
}

func loadBudget(path string) (*memoryBudget, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var budget memoryBudget
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&budget); err != nil {
		return nil, fmt.Errorf("budget %s: %w", path, err)
	}
	if len(budget.Phases) == 0 && budget.MaxOSPeakWorkingSetMiB == 0 {
		return nil, fmt.Errorf("budget %s sets no limits", path)
	}
	return &budget, nil
}

// check returns one line per exceeded limit, in phase order.
func (b *memoryBudget) check(rep *report) []string {
	var out []string
	if rep.Failure != "" {
		out = append(out, "run failed: "+rep.Failure)
	}
	seen := map[string]bool{}
	for _, p := range rep.Phases {
		pb, ok := b.Phases[p.Name]
		if !ok {
			continue
		}
		seen[p.Name] = true
		if p.Status != 0 && p.Status != 200 {
			out = append(out, fmt.Sprintf("%s: HTTP %d", p.Name, p.Status))
		}
		if pb.MaxPeakWorkingSetMiB > 0 && p.PeakWSBytes > pb.MaxPeakWorkingSetMiB<<20 {
			out = append(out, fmt.Sprintf("%s: peak working set %s over %d MB", p.Name, mb(p.PeakWSBytes), pb.MaxPeakWorkingSetMiB))
		}
		if pb.MaxSeconds > 0 && p.Seconds > pb.MaxSeconds {
			out = append(out, fmt.Sprintf("%s: %.1f s over %.0f s", p.Name, p.Seconds, pb.MaxSeconds))
		}
	}
	for name := range b.Phases {
		if !seen[name] {
			out = append(out, fmt.Sprintf("%s: phase did not run (a budgeted phase must run; see -loads and -cold-load)", name))
		}
	}
	if b.MaxOSPeakWorkingSetMiB > 0 && rep.OSPeakWSBytes > b.MaxOSPeakWorkingSetMiB<<20 {
		out = append(out, fmt.Sprintf("whole run: OS peak working set %s over %d MB", mb(rep.OSPeakWSBytes), b.MaxOSPeakWorkingSetMiB))
	}
	return out
}
