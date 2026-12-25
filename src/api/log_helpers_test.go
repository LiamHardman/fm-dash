package main

import (
	"errors"
	"log/slog"
	"reflect"
	"testing"
	"time"
)

func TestSanitizeLogArgs(t *testing.T) {
	type pair struct{ A string }
	got := sanitizeLogArgs([]any{
		"path", "a\r\nlevel=ERROR forged", "error", errors.New("bad\nline"), "count", 3,
		"took", time.Second, "none", nil, slog.String("k", "x\ny"), pair{"p\nq"},
	})
	want := []any{
		"path", `a\r\nlevel=ERROR forged`, "error", `bad\nline`, "count", slog.IntValue(3),
		"took", slog.DurationValue(time.Second), "none", nil, slog.Any("k", `x\ny`), `{A:p\nq}`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("sanitizeLogArgs() = %#v, want %#v", got, want)
	}
}
