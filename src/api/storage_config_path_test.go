package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

// useLocalConfigStorage points configStorage at a directory two levels inside a temporary
// root, and returns the root and that directory.
func useLocalConfigStorage(t *testing.T) (root, dir string) {
	t.Helper()
	root = t.TempDir()
	dir = filepath.Join(root, "data", "datasets")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	previous := configStorage
	configStorage = &localConfigStorage{dir: dir}
	t.Cleanup(func() { configStorage = previous })
	return root, dir
}

func TestLocalConfigStorageRejectsNamesOutsideItsDirectory(t *testing.T) {
	root, dir := useLocalConfigStorage(t)
	victim := filepath.Join(root, "victim.json")
	if err := os.WriteFile(victim, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &localConfigStorage{dir: dir}
	for _, name := range []string{
		"", ".", "/victim.json", "../../victim.json", "wishlists/../../../victim.json",
		"scout-reports/a/1-/../../wishlists/b.json", "wishlists//a.json",
	} {
		if err := s.StoreConfig(name, []byte("x")); err == nil {
			t.Errorf("StoreConfig(%q) succeeded", name)
		}
		if _, err := s.RetrieveConfig(name); err == nil {
			t.Errorf("RetrieveConfig(%q) succeeded", name)
		}
		if err := s.DeleteConfig(name); err == nil {
			t.Errorf("DeleteConfig(%q) succeeded", name)
		}
		if err := s.CompareAndSwapConfig(name, []byte("x"), profileRevision(nil)); err == nil {
			t.Errorf("CompareAndSwapConfig(%q) succeeded", name)
		}
	}
	if got, err := os.ReadFile(victim); err != nil || string(got) != "original" {
		t.Errorf("file outside the directory changed: %q, %v", got, err)
	}
	// Positions such as "D/WB (R)" have always made a subdirectory.
	name := scoutReportStorageKey("dataset", 7, "D/WB (R)")
	if err := s.StoreConfig(name, []byte("{}")); err != nil {
		t.Errorf("StoreConfig(%q) error = %v", name, err)
	}
}

func TestScoutReportEndpointsRejectPathTraversal(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/scout-report/", scoutReportHandler)
	mux.HandleFunc("/api/scout-reports/", scoutReportsBookHandler)
	position := func(p string) string { return "?playerUid=1&position=" + url.QueryEscape(p) }

	for name, tc := range map[string]struct{ method, target string }{
		"delete by position":   {http.MethodDelete, "/api/scout-report/a" + position("/../../../../../victim")},
		"delete by dataset ID": {http.MethodDelete, "/api/scout-report/%2e%2e%2f%2e%2e%2f%2e%2e" + position("ST")},
		"read by position":     {http.MethodGet, "/api/scout-report/a" + position("/../../../../../victim")},
		"book by dataset ID":   {http.MethodGet, "/api/scout-reports/%2e%2e%2f%2e%2e%2f%2e%2e"},
	} {
		t.Run(name, func(t *testing.T) {
			root, _ := useLocalConfigStorage(t)
			files := []string{"victim.json", "1-ST.json", "_index.json"}
			for _, f := range files {
				if err := os.WriteFile(filepath.Join(root, f), []byte("[]"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest(tc.method, tc.target, http.NoBody))
			if w.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400 (%s)", w.Code, w.Body)
			}
			for _, f := range files {
				if _, err := os.Stat(filepath.Join(root, f)); err != nil {
					t.Errorf("%s outside the storage directory was removed: %v", f, err)
				}
			}
		})
	}
}
