package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestRewriteDatasetsCompact: a legacy .pb.gz and a legacy .json.gz Dataset are rewritten as
// .cpb.gz with the same players and their legacy files removed; a second run leaves the compact
// objects alone and clears a leftover legacy file; an unknown ID is reported absent.
func TestRewriteDatasetsCompact(t *testing.T) {
	ds, _ := uploadAndGet(t, syntheticCSVGz(t, 300, 41))
	dir := t.TempDir()
	local, err := CreateLocalFileStorage(dir)
	if err != nil {
		t.Fatal(err)
	}
	storage = CreateProtobufStorage(local) // uploadAndGet restores the original on cleanup

	write := func(name string, b []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("legacy-pb.pb.gz", legacyProtobufBytes(t, ds))
	write("legacy-json.json", []byte(`{"players":[{"uid":7,"name":"Seven","numericAttributes":{"Acc":12}}],"currency_symbol":"€"}`))
	want, err := OpenDataset(context.Background(), "legacy-pb")
	if err != nil {
		t.Fatal(err)
	}

	exists := func(name string) bool {
		_, err := os.Stat(filepath.Join(dir, name))
		return err == nil
	}
	ctx := context.Background()
	results := rewriteDatasetsCompact(ctx, []string{"legacy-pb", "legacy-json", "missing"})
	got := map[string]datasetRewrite{}
	for _, r := range results {
		got[r.ID] = r
	}
	if r := got["legacy-pb"]; r.Outcome != "rewritten" || r.Players != 300 || r.From != "protobuf (.pb.gz)" {
		t.Fatalf("legacy-pb: %+v", r)
	}
	if r := got["legacy-json"]; r.Outcome != "rewritten" || r.Players != 1 {
		t.Fatalf("legacy-json: %+v", r)
	}
	if r := got["missing"]; r.Outcome != "absent" {
		t.Fatalf("missing: %+v", r)
	}
	for _, name := range []string{"legacy-pb.pb.gz", "legacy-json.json"} {
		if exists(name) {
			t.Errorf("%s is still there", name)
		}
	}
	for _, name := range []string{"legacy-pb.cpb.gz", "legacy-json.cpb.gz"} {
		if !exists(name) {
			t.Errorf("%s was not written", name)
		}
	}
	back, err := OpenDataset(ctx, "legacy-pb")
	if err != nil {
		t.Fatal(err)
	}
	assertSamePlayers(t, want.Players, back.Players)
	if j, err := OpenDataset(ctx, "legacy-json"); err != nil || j.Currency != "€" || j.Players[0].UID != 7 {
		t.Fatalf("legacy-json read back: %v", err)
	}

	// Run again, with a legacy file left over beside a compact object.
	write("legacy-json.json.gz", []byte("stale"))
	compact, err := os.ReadFile(filepath.Join(dir, "legacy-pb.cpb.gz"))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rewriteDatasetsCompact(ctx, []string{"legacy-pb", "legacy-json"}) {
		if r.Outcome != "already-compact" {
			t.Fatalf("second run: %+v", r)
		}
	}
	if exists("legacy-json.json.gz") {
		t.Error("the leftover legacy file was not removed")
	}
	if again, _ := os.ReadFile(filepath.Join(dir, "legacy-pb.cpb.gz")); string(again) != string(compact) {
		t.Error("the second run rewrote an object that was already compact")
	}
}
