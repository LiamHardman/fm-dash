package main

import (
	"net/http"
	"net/http/httptest"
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
