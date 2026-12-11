package main

import (
	"encoding/json"
	"fmt"
	"math"
	"sync/atomic"
	"testing"
)

// jsonOf marshals v the way the player endpoints do (encoding/json, HTML escaping on).
func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestPlayerStoresEncodeLikeMaps checks the compact stores against the maps they replaced, on
// the paths the fixtures rarely reach: bitset words past 128 keys, values too wide for the packed
// form, HTML-escaped names, nil versus empty, and a JSON round trip.
func TestPlayerStoresEncodeLikeMaps(t *testing.T) {
	attrs := map[string]int{"Pac": 12, "Fin": 0, "Wide-": -5, "Wide+": 300, "Big": math.MaxInt32 + 7}
	stats := map[string]float64{"xG/90": 0.35, "Mins": 1980, "Tiny": 1e-9, "Huge": 3e21, "Neg": -0.5}
	for i := 0; i < 200; i++ { // pushes the registry past the inline bitset words
		attrs[fmt.Sprintf("zz attr %03d", i)] = i % 21
		stats[fmt.Sprintf("zz stat %03d", i)] = float64(i) / 7
	}
	attrs["<html & co>"] = 7
	percentiles := map[string]map[string]float64{
		"Global":   {"Gls/90": 99, "Asts/90": -1, "Half": 75.5, "NegZero": math.Copysign(0, -1), "Edge": -127, "Low": -126, "Top": 127, "Over": 128},
		"Empty":    {},
		"zz far":   {"zz pct 150": 3},
		"Strikers": {"Gls/90": 50},
	}
	for i := 0; i < 150; i++ {
		percentiles["zz far"][fmt.Sprintf("zz pct %03d", i)] = float64(i % 101)
	}
	hidden := map[string]int{"Consistency": 15, "Ambition": 300}
	roles := []RoleOverallScore{{"Poacher", 71}, {"Target <Man>", math.MinInt32 - 1}, {"Poacher", 70}}

	p := Player{Name: "A"}.WithMaps(PlayerMaps{Attrs: attrs, Stats: stats, Percentiles: percentiles, Hidden: hidden}).WithRoles(roles)
	fields := playerJSONFields(t, &p)
	for name, want := range map[string]any{
		"numericAttributes":       attrs,
		"performanceStatsNumeric": stats,
		"performancePercentiles":  percentiles,
		"hiddenAttributes":        hidden,
		"roleSpecificOveralls":    roles,
	} {
		if got, want := string(fields[name]), jsonOf(t, want); got != want {
			t.Errorf("%s: encodes as\n%s\nwant\n%s", name, got, want)
		}
	}
	if got := p.PercentileValue("Global", "NegZero"); !math.Signbit(got) || got != 0 {
		t.Errorf("negative zero percentile read back as %v", got)
	}

	// Nil and empty storage stay apart, in both directions; hidden attributes are omitted when
	// empty, as omitempty did for the map.
	empty := Player{}.WithMaps(PlayerMaps{Attrs: map[string]int{}, Stats: map[string]float64{}, Percentiles: map[string]map[string]float64{}, Hidden: map[string]int{}}).WithRoles([]RoleOverallScore{})
	for _, c := range []struct {
		p    Player
		want string
	}{
		{Player{}, "null"},
		{empty, "{}"},
	} {
		for pass, p := range []*Player{&c.p, roundTrip(t, &c.p)} {
			f := playerJSONFields(t, p)
			for _, name := range []string{"numericAttributes", "performanceStatsNumeric", "performancePercentiles"} {
				if string(f[name]) != c.want {
					t.Errorf("pass %d: %s encodes as %s, want %s", pass, name, f[name], c.want)
				}
			}
			wantRoles := map[string]string{"null": "null", "{}": "[]"}[c.want]
			if string(f["roleSpecificOveralls"]) != wantRoles {
				t.Errorf("pass %d: roles encode as %s, want %s", pass, f["roleSpecificOveralls"], wantRoles)
			}
			if _, ok := f["hiddenAttributes"]; ok {
				t.Errorf("pass %d: empty hidden attributes were not omitted", pass)
			}
		}
	}

	// A full Player round trip through JSON keeps every value.
	back := roundTrip(t, &p)
	if jsonOf(t, back) != jsonOf(t, &p) {
		t.Errorf("Player JSON round trip changed the encoding")
	}
	if v, _ := back.Attr("Big"); v != math.MaxInt32+7 {
		t.Errorf("wide attribute read back as %d", v)
	}
	if r := back.RoleOverallAt(1); r.Score != math.MinInt32-1 || r.RoleName != "Target <Man>" {
		t.Errorf("wide role score read back as %+v", r)
	}
}

func playerJSONFields(t *testing.T, p *Player) map[string]json.RawMessage {
	t.Helper()
	var f map[string]json.RawMessage
	if err := json.Unmarshal([]byte(jsonOf(t, p)), &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func roundTrip(t *testing.T, p *Player) *Player {
	t.Helper()
	var back Player
	if err := json.Unmarshal([]byte(jsonOf(t, p)), &back); err != nil {
		t.Fatal(err)
	}
	return &back
}

// TestRawTextIsPinnedWhenItsValueChanges: derived raw text never silently follows a later change
// to the value it was rendered from.
func TestRawTextIsPinnedWhenItsValueChanges(t *testing.T) {
	var p Player
	p.InitRawAttrs(4)
	p.useRawFormats(newRawFormats()) // rules of its own, as one parse's players have
	p.SetRawAttr("Pac", "12")
	p.SetRawAttr("zz pin mins", "1,980")
	p.SetRawAttr("zz pin pct", "56%")
	p.SetRawAttr("Unknown column", "x")
	p.SetAttr("Pac", 12)
	p.SetStat("zz pin mins", 1980)
	p.SetStat("zz pin pct", 56)
	p.compactStorage()
	if p.derivedRawCount() != 3 {
		t.Fatalf("%d raw strings derived, want 3", p.derivedRawCount())
	}
	p.SetAttr("Pac", 15)
	p.SetStat("zz pin mins", 2000)
	p.ClearStats()
	want := map[string]string{"Pac": "12", "zz pin mins": "1,980", "zz pin pct": "56%", "Unknown column": "x"}
	for k, v := range want {
		if got := p.RawAttrValue(k); got != v {
			t.Errorf("raw %q = %q after its value changed, want %q", k, got, v)
		}
	}
	if p.RawAttrCount() != len(want) {
		t.Errorf("%d raw attributes, want %d", p.RawAttrCount(), len(want))
	}
}

// TestStatTextFormats: the per-column format rule rebuilds what it can and keeps the rest.
func TestStatTextFormats(t *testing.T) {
	formats := newRawFormats()
	col := func(name string) *atomic.Uint32 { return formats.rule(columnKeys.intern(name)) }
	for _, c := range []struct {
		col, text string
		x         float64
		derived   bool
	}{
		{"zz fmt dec", "4.40", 4.4, true},
		{"zz fmt dec", "4.4", 4.4, false}, // the column's first value fixed two places
		{"zz fmt dec", "12.00", 12, true},
		{"zz fmt pct", "56%", 56, true},
		{"zz fmt comma", "980", 980, true}, // commas do not matter yet
		{"zz fmt comma", "1,980", 1980, true},
		{"zz fmt comma", "2000", 2000, false}, // the column uses commas
		{"zz fmt comma", "-12,345", -12345, true},
		{"zz fmt apps", "22 (1)", 23, false},
		{"zz fmt dash", "-", 0, false},
	} {
		if got := statRendersAs(col(c.col), c.x, c.text); got != c.derived {
			t.Errorf("%s %q from %v: derived %v, want %v", c.col, c.text, c.x, got, c.derived)
		}
	}
}
