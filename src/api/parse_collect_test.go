package main

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// TestParseCollectsRowsInOrderAcrossChunks parses more rows than several collection chunks hold,
// with many workers (so rows arrive out of order), and checks the result matches a one-worker
// parse: players, source rows, counts and diagnostics, in row order.
func TestParseCollectsRowsInOrderAcrossChunks(t *testing.T) {
	const rows = 3*parsedRowChunk + 517
	var b strings.Builder
	b.WriteString("UID;Name;Position;Age;Club;Acc;Pas;Gls\n")
	for i := 0; i < rows; i++ {
		age := fmt.Sprint(18 + i%20)
		if i%997 == 0 {
			age = "x" // a diagnosed row, still accepted
		}
		fmt.Fprintf(&b, "%d;Player %d;M (C);%s;Club %d;%d;%d;%d\n", 1000+i, i, age, i%40, 1+i%20, 1+(i*7)%20, i%9)
	}
	input := b.String()
	for _, stage := range []string{"parsed", "enhanced", "complete"} {
		t.Run(stage, func(t *testing.T) {
			one, err := ParsePlayers(context.Background(), strings.NewReader(input), ParseOptions{"csv", stage, 1, false, RoleSetFM24})
			if err != nil {
				t.Fatal(err)
			}
			many, err := ParsePlayers(context.Background(), strings.NewReader(input), ParseOptions{"csv", stage, 13, false, RoleSetFM24})
			if err != nil {
				t.Fatal(err)
			}
			if len(many.Players) != rows || len(many.SourceRows) != rows {
				t.Fatalf("%d players, %d source rows, want %d", len(many.Players), len(many.SourceRows), rows)
			}
			for i := range many.Players {
				if many.SourceRows[i] != i+2 || many.Players[i].Name != fmt.Sprintf("Player %d", i) {
					t.Fatalf("index %d: row %d, %q", i, many.SourceRows[i], many.Players[i].Name)
				}
			}
			one.Timings, many.Timings = ParseTimings{}, ParseTimings{}
			one.Options.Workers = many.Options.Workers
			a, _ := json.Marshal(one)
			c, _ := json.Marshal(many)
			if string(a) != string(c) {
				t.Fatal("13 workers parse differently from 1")
			}
			if many.Counts.Errors == 0 {
				t.Fatal("expected the invalid ages to be diagnosed")
			}
		})
	}
}

// TestParsedPlayersJSONCarriesRawText checks ParsedPlayers' JSON form (the CLI's workspace file)
// keeps each player's raw cell text, and that reading it back restores the text.
func TestParsedPlayersJSONCarriesRawText(t *testing.T) {
	input := "UID;Name;Position;Age;Acc;Av Rat;Notes\n1;First;M (C);24;12;7.10;keep me\n2;Second;D (C);30;8-12;6.20;\n"
	p, err := ParsePlayers(context.Background(), strings.NewReader(input), ParseOptions{"csv", "complete", 2, false, RoleSetFM24})
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(b, &fields); err != nil {
		t.Fatal(err)
	}
	var raw []map[string]string
	if err := json.Unmarshal(fields["rawAttributes"], &raw); err != nil || len(raw) != 2 || raw[0]["Notes"] != "keep me" || raw[1]["Acc"] != "8-12" {
		t.Fatalf("rawAttributes %s (%v)", fields["rawAttributes"], err)
	}
	var back ParsedPlayers
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	for i := range p.Players {
		if want, got := p.Players[i].RawAttrsCopy(), back.Players[i].RawAttrsCopy(); !reflect.DeepEqual(want, got) {
			t.Errorf("player %d raw text %v, want %v", i, got, want)
		}
	}
	again, _ := json.Marshal(back)
	if string(again) != string(b) {
		t.Error("a read-back ParsedPlayers marshals differently")
	}
}
