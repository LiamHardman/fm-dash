package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sync/atomic"
	"testing"
)

func TestParallelForCallsEachIndexOnce(t *testing.T) {
	for _, n := range []int{0, 1, 7, 1000} {
		for _, grain := range []int{1, 3, 5000} {
			calls := make([]atomic.Int32, n)
			parallelFor(n, grain, func(i int) { calls[i].Add(1) })
			for i := range calls {
				if got := calls[i].Load(); got != 1 {
					t.Fatalf("n=%d grain=%d: index %d called %d times", n, grain, i, got)
				}
			}
		}
	}
}

func TestParallelForRaisesPanicsInTheCaller(t *testing.T) {
	defer func() {
		if r := recover(); r != "boom" {
			t.Fatalf("recovered %v, want boom", r)
		}
	}()
	parallelFor(100, 1, func(i int) {
		if i == 50 {
			panic("boom")
		}
	})
	t.Fatal("no panic")
}

// The chunks of a list are encoded concurrently: they must still arrive in order, complete.
func TestPlayerListKeepsOrderAcrossChunks(t *testing.T) {
	players := make([]Player, 5*listChunkRows*maxListEncoders+3)
	for i := range players {
		players[i] = Player{UID: int64(i + 1), Name: fmt.Sprintf("Player %d", i)}
	}
	rows := []int32{}
	for i := len(players) - 1; i >= 0; i -= 2 {
		rows = append(rows, int32(i))
	}
	for name, list := range map[string]playerList{
		"all": {players: players}, "rows": {players: players, rows: rows},
		"none": {players: players, rows: []int32{}}, "one chunk": {players: players[:3]},
	} {
		var out bytes.Buffer
		o := &jsonObjectWriter{w: &out}
		o.players(context.Background(), "players", list)
		if err := o.close(); err != nil {
			t.Fatal(name, err)
		}
		var got struct{ Players []struct{ UID int64 } }
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatal(name, err)
		}
		if len(got.Players) != list.len() {
			t.Fatalf("%s: %d players, want %d", name, len(got.Players), list.len())
		}
		for k, p := range got.Players {
			i := k
			if list.rows != nil {
				i = int(list.rows[k])
			}
			if p.UID != players[i].UID {
				t.Fatalf("%s: row %d is player %d, want %d", name, k, p.UID, players[i].UID)
			}
		}
	}
}

type failingWriter struct{ left int }

var errWriterFull = errors.New("writer full")

func (w *failingWriter) Write(p []byte) (int, error) {
	if w.left -= len(p); w.left < 0 {
		return 0, errWriterFull
	}
	return len(p), nil
}

func TestPlayerListStopsOnFailure(t *testing.T) {
	players := make([]Player, 2000)
	o := &jsonObjectWriter{w: &failingWriter{left: 100_000}}
	o.players(context.Background(), "players", playerList{players: players})
	if !errors.Is(o.err, errWriterFull) {
		t.Errorf("write failure: got %v", o.err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	var calls atomic.Int32
	o = &jsonObjectWriter{w: &bytes.Buffer{}}
	o.players(ctx, "players", playerList{players: players, overlay: func(*Player) {
		if calls.Add(1) == 500 {
			cancel()
		}
	}})
	if !errors.Is(o.err, context.Canceled) {
		t.Errorf("cancelled: got %v", o.err)
	}

	o = &jsonObjectWriter{w: &bytes.Buffer{}}
	o.players(context.Background(), "players", playerList{players: players, overlay: func(*Player) { panic("bad row") }})
	if o.err == nil {
		t.Error("a panic in an encoder was not reported")
	}
}

// Equal ratings must not come out in map order: a limit would keep different teams each time.
func TestTopTeamsOrderIsStable(t *testing.T) {
	var players []Player
	for club := range 60 {
		for i := range 5 {
			players = append(players, newPlayer(PlayerFields{Name: fmt.Sprintf("P%d-%d", club, i), Club: fmt.Sprintf("Club %02d", club)}))
		}
	}
	want := processTopTeamsData(players, 10)
	if want[0].Name != "Club 00" || want[9].Name != "Club 09" {
		t.Fatalf("ties are not ordered by name: %v … %v", want[0].Name, want[9].Name)
	}
	for range 5 {
		if got := processTopTeamsData(players, 10); !reflect.DeepEqual(got, want) {
			t.Fatal("the order changed between calls")
		}
	}
}
