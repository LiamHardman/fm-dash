package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// playerAccessFile is the only file allowed to touch Player's map fields directly, besides
// playerWireFile, which converts the stores to and from the persisted record, and
// playerHelpersFile, the accessors only tests need.
const (
	playerAccessFile  = "player_access.go"
	playerHelpersFile = "player_access_helpers_test.go"
	playerWireFile    = "player_wire.go"
	playerFile        = "player.go"        // packs and reads the plain fields
	datasetSizeFile   = "dataset_cache.go" // counts what they share
)

// playerMapFields are the Player fields whose storage the accessors hide: the compact stores (impl
// 06 of .scratch/import-memory-impl) and the packed plain fields of player.go.
var playerMapFields = []string{"Attributes", "NumericAttributes", "PerformanceStatsNumeric", "PerformancePercentiles", "HiddenAttributes", "RoleSpecificOveralls", "OutOfPossessionRoles",
	"positions", "otherNations", "club", "nation", "character", "loan", "age", "transferValue", "wage", "bestRole", "inf",
	"contractEnd", "clubJoinDate", "wideNums", "byteNums", "shortNums"}

// TestPlayerMapsOnlyThroughAccessors type-checks the package, tests included, and fails on any
// use of a Player map field (a selector or a struct-literal key) outside the files above.
func TestPlayerMapsOnlyThroughAccessors(t *testing.T) {
	if testing.Short() {
		t.Skip("type-checks the package; skipped in -short mode")
	}
	violations, err := playerMapFieldUses()
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) > 0 {
		t.Errorf("%d direct uses of Player map fields outside %s; use the accessors:\n%s",
			len(violations), playerAccessFile, strings.Join(violations, "\n"))
	}
}

// playerMapFieldUses returns "file:line: field" for each use of a Player map field outside the
// accessor file.
func playerMapFieldUses() ([]string, error) {
	exports, err := exportData()
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	names, err := filepath.Glob("*.go")
	if err != nil {
		return nil, err
	}
	var files []*ast.File
	for _, name := range names {
		f, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		if f.Name.Name == "main" { // the package's own files and its internal tests
			files = append(files, f)
		}
	}
	imp := importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
		file, ok := exports[path]
		if !ok {
			return nil, fmt.Errorf("no export data for %s", path)
		}
		return os.Open(file)
	})
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{}}
	conf := types.Config{Importer: imp, Error: func(error) {}}
	pkg, _ := conf.Check("api", fset, files, info)
	if pkg == nil {
		return nil, fmt.Errorf("type-check failed")
	}
	playerObj := pkg.Scope().Lookup("Player")
	if playerObj == nil {
		return nil, fmt.Errorf("no Player type")
	}
	st := playerObj.Type().Underlying().(*types.Struct)
	guarded := map[types.Object]string{}
	for i := range st.NumFields() {
		for _, name := range playerMapFields {
			if st.Field(i).Name() == name {
				guarded[st.Field(i)] = name
			}
		}
	}
	if len(guarded) != len(playerMapFields) {
		return nil, fmt.Errorf("found %d of the %d Player map fields", len(guarded), len(playerMapFields))
	}

	seen := map[string]bool{}
	var out []string
	report := func(pos token.Pos, name string) {
		p := fset.Position(pos)
		switch filepath.Base(p.Filename) {
		case playerAccessFile, playerWireFile, playerHelpersFile, playerFile, datasetSizeFile:
			return
		}
		v := fmt.Sprintf("%s:%d: %s", filepath.Base(p.Filename), p.Line, name)
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	for sel, s := range info.Selections {
		if name, ok := guarded[s.Obj()]; ok {
			report(sel.Sel.Pos(), name)
		}
	}
	for id, obj := range info.Uses { // struct-literal keys
		if name, ok := guarded[obj]; ok {
			report(id.Pos(), name)
		}
	}
	sort.Strings(out)
	return out, nil
}

// exportData maps every import path the package (and its tests) needs to its compiled export
// data, building what is missing.
func exportData() (map[string]string, error) {
	cmd := exec.Command("go", "list", "-export", "-deps", "-test", "-json=ImportPath,Export", ".")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %v: %s", err, stderr.String())
	}
	out := map[string]string{}
	dec := json.NewDecoder(bytes.NewReader(stdout))
	for dec.More() {
		var p struct{ ImportPath, Export string }
		if err := dec.Decode(&p); err != nil {
			return nil, err
		}
		if p.Export != "" && !strings.Contains(p.ImportPath, " [") {
			out[p.ImportPath] = p.Export
		}
	}
	return out, nil
}
