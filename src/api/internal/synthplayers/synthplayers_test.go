package synthplayers

import (
	"bytes"
	"strings"
	"testing"
)

func TestGenerateIsDeterministicAndWellFormed(t *testing.T) {
	var a, b, c bytes.Buffer
	if err := Generate(&a, 500, 7); err != nil {
		t.Fatal(err)
	}
	if err := Generate(&b, 500, 7); err != nil {
		t.Fatal(err)
	}
	if err := Generate(&c, 500, 8); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Fatal("same seed produced different output")
	}
	if bytes.Equal(a.Bytes(), c.Bytes()) {
		t.Fatal("different seeds produced the same output")
	}
	lines := strings.Split(strings.TrimSuffix(a.String(), "\n"), "\n")
	if len(lines) != 501 {
		t.Fatalf("got %d lines, want header + 500", len(lines))
	}
	if lines[0] != strings.Join(Headers, ";") {
		t.Fatal("header line does not match Headers")
	}
	ids := map[string]bool{}
	for i, l := range lines[1:] {
		cells := strings.Split(l, ";")
		if len(cells) != len(Headers) {
			t.Fatalf("row %d has %d cells, want %d", i+1, len(cells), len(Headers))
		}
		if ids[cells[11]] {
			t.Fatalf("row %d repeats Unique ID %s", i+1, cells[11])
		}
		ids[cells[11]] = true
	}
}
