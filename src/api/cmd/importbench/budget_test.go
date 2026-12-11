package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBudgetCheck(t *testing.T) {
	b, err := loadBudget("budget-2gib.json")
	if err != nil {
		t.Fatal(err)
	}
	ok := &report{
		Phases: []*phaseStats{
			{Name: "idle", PeakWSBytes: 50 << 20},
			{Name: "upload", PeakWSBytes: 900 << 20, Seconds: 9, Status: 200},
			{Name: "persist", PeakWSBytes: 700 << 20, Seconds: 5},
			{Name: "load1", PeakWSBytes: 600 << 20, Seconds: 1, Status: 200},
			{Name: "cold-load", PeakWSBytes: 800 << 20, Seconds: 3, Status: 200},
		},
		OSPeakWSBytes: 1200 << 20,
	}
	if v := b.check(ok); len(v) != 0 {
		t.Fatalf("within-budget report flagged: %v", v)
	}

	// Today's baseline (01): every phase over, load1 a 408, cold-load not run.
	today := &report{
		Phases: []*phaseStats{
			{Name: "upload", PeakWSBytes: 6352 << 20, Seconds: 13.7, Status: 200},
			{Name: "persist", PeakWSBytes: 6695 << 20, Seconds: 41.5},
			{Name: "load1", PeakWSBytes: 8221 << 20, Seconds: 30, Status: 408},
		},
		OSPeakWSBytes: 9632 << 20,
	}
	v := strings.Join(b.check(today), "\n")
	for _, want := range []string{"upload: peak working set", "persist: 41.5 s", "load1: HTTP 408", "cold-load: phase did not run", "whole run"} {
		if !strings.Contains(v, want) {
			t.Errorf("violations missing %q:\n%s", want, v)
		}
	}

	failed := &report{Failure: "phase upload: EOF", Phases: ok.Phases}
	if v := b.check(failed); len(v) == 0 || !strings.HasPrefix(v[0], "run failed") {
		t.Errorf("failed run not flagged: %v", v)
	}
}

func TestLoadBudgetRejectsUnknownFields(t *testing.T) {
	p := filepath.Join(t.TempDir(), "b.json")
	if err := os.WriteFile(p, []byte(`{"phases":{"upload":{"max_peak_ws":1}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadBudget(p); err == nil {
		t.Fatal("typo in a budget field was accepted")
	}
}
