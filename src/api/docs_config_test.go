package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func readDoc(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// docs/CONFIGURATION.md must list exactly the environment variables the server reads.
func TestConfigurationDocMatchesTheCode(t *testing.T) {
	read := map[string]bool{}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	call := regexp.MustCompile(`(?:os\.Getenv|os\.LookupEnv|getEnv\w+)\("([A-Z][A-Z0-9_]+)"`)
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range call.FindAllStringSubmatch(string(src), -1) {
			read[m[1]] = true
		}
	}
	// Reported by the benchmark, not settings of the server.
	delete(read, "PROCESSOR_IDENTIFIER")
	delete(read, "GOGC")

	// The first cell of every table row, except in the frontend's section.
	server, _, ok := strings.Cut(readDoc(t, "CONFIGURATION.md"), "\n## Frontend")
	if !ok {
		t.Fatal("CONFIGURATION.md has no Frontend section")
	}
	documented := map[string]bool{}
	name := regexp.MustCompile("`([A-Z][A-Z0-9_]+)`")
	for line := range strings.Lines(server) {
		if cells := strings.Split(line, "|"); len(cells) > 2 {
			for _, m := range name.FindAllStringSubmatch(cells[1], -1) {
				documented[m[1]] = true
			}
		}
	}

	for v := range read {
		if !documented[v] {
			t.Errorf("%s is read by the server but not in docs/CONFIGURATION.md", v)
		}
	}
	for v := range documented {
		if !read[v] {
			t.Errorf("%s is in docs/CONFIGURATION.md but the server never reads it", v)
		}
	}
}

// docs/API.md must name every public route, and no others.
func TestAPIDocMatchesTheRoutes(t *testing.T) {
	src, err := os.ReadFile("routes.go")
	if err != nil {
		t.Fatal(err)
	}
	public, _, ok := strings.Cut(string(src), "func registerDebugRoutes")
	if !ok {
		t.Fatal("routes.go has no registerDebugRoutes")
	}
	var routes []string
	for _, m := range regexp.MustCompile(`mux\.Handle\("(/api/[^"]+)"`).FindAllStringSubmatch(public, -1) {
		routes = append(routes, m[1])
	}
	if len(routes) == 0 {
		t.Fatal("no routes found in routes.go")
	}

	paths := map[string]bool{}
	// Not after a word character, where it is part of a file name such as src/api/.
	for _, m := range regexp.MustCompile(`(?:^|\W)(/api/[a-z0-9/-]+)`).FindAllStringSubmatch(readDoc(t, "API.md"), -1) {
		paths[m[1]] = true
	}
	for _, route := range routes {
		if !paths[route] {
			t.Errorf("%s is not in docs/API.md", route)
		}
		delete(paths, route)
	}
	for path := range paths {
		t.Errorf("docs/API.md names %s, which is not a route", path)
	}
}
