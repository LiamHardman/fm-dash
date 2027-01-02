package main

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestManagedTeamKeepsBudgetsOfTheSameClub(t *testing.T) {
	previous := configStorage
	configStorage = &localConfigStorage{dir: t.TempDir()}
	t.Cleanup(func() { configStorage = previous })

	const path = "/api/managed-team/6f1d2a52-8f0e-4b0b-9d39-3c1a3a1a7c11"
	put := func(body string) {
		t.Helper()
		w := httptest.NewRecorder()
		managedTeamHandler(w, httptest.NewRequest(http.MethodPut, path, strings.NewReader(body)))
		if w.Code != http.StatusOK {
			t.Fatalf("PUT %s: %d %s", body, w.Code, w.Body)
		}
	}
	expect := func(want string) {
		t.Helper()
		w := httptest.NewRecorder()
		managedTeamHandler(w, httptest.NewRequest(http.MethodGet, path, nil))
		if got := w.Body.String(); got != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	}

	put(`{"club":"Montana","division":"A","transferBudget":0,"spareWages":900}`)
	expect(`{"club":"Montana","division":"A","transferBudget":0,"spareWages":900}`)
	put(`{"club":"Montana","division":"B"}`)
	expect(`{"club":"Montana","division":"B","transferBudget":0,"spareWages":900}`)
	put(`{"club":"Levski","division":"B"}`)
	expect(`{"club":"Levski","division":"B"}`)
}

// Every visitor shares the demo: one of them must not change its club for the others.
func TestManagedTeamOfTheDemoIsReadOnly(t *testing.T) {
	previous := configStorage
	configStorage = &localConfigStorage{dir: t.TempDir()}
	t.Cleanup(func() { configStorage = previous })
	const stored = `{"club":"Man City","division":"A"}`
	if err := configStorage.StoreConfig(managedTeamStorageKey(demoDatasetID), []byte(stored)); err != nil {
		t.Fatal(err)
	}

	do := func(method string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		body := strings.NewReader(`{"club":"Levski","division":"B"}`)
		managedTeamHandler(w, httptest.NewRequest(method, "/api/managed-team/"+demoDatasetID, body))
		return w
	}
	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		if w := do(method); w.Code != http.StatusForbidden {
			t.Errorf("%s: got %d, want 403", method, w.Code)
		}
	}
	if w := do(http.MethodGet); w.Code != http.StatusOK || w.Body.String() != stored {
		t.Errorf("GET: %d %s", w.Code, w.Body)
	}
}

func TestDemoNeverExpires(t *testing.T) {
	if !slices.Contains(retentionExemptDatasets, demoDatasetID) {
		t.Error("cleanup would delete the demo")
	}
}
