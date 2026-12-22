package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// brokenStorage is a storage backend that is down.
type brokenStorage struct{ StorageInterface }

var errStorageDown = errors.New("dial tcp: connection refused")

func (brokenStorage) Retrieve(string) (DatasetData, error) { return DatasetData{}, errStorageDown }

type brokenConfigStorage struct{ ConfigStorage }

func (brokenConfigStorage) RetrieveConfig(string) ([]byte, error) { return nil, errStorageDown }

// A storage outage answers 503, so a client can tell it from a Dataset that does not exist (404).
func TestStorageOutageIsNotReportedAsMissing(t *testing.T) {
	oldStorage, oldConfig := storage, configStorage
	t.Cleanup(func() { storage, configStorage = oldStorage, oldConfig })

	const id = "7c0f6f7e-0000-4000-8000-000000000001"
	endpoints := []struct {
		name, method, path, body string
		handler                  http.HandlerFunc
	}{
		{"players", http.MethodGet, "/api/players/" + id, "", playerDataHandler},
		{"leagues", http.MethodGet, "/api/leagues/" + id, "", leaguesHandler},
		{"divisions", http.MethodGet, "/api/divisions/" + id, "", divisionsHandler},
		{"teams", http.MethodGet, "/api/teams/" + id + "/D", "", teamsHandler},
		{"top teams", http.MethodGet, "/api/top-teams/" + id, "", topTeamsHandler},
		{"nations", http.MethodGet, "/api/nations-summary/" + id, "", nationsSummaryHandler},
		{"performance", http.MethodGet, "/api/performance/" + id, "", performanceDataHandler},
		{"wishlist", http.MethodGet, "/api/wishlists/" + id, "", wishlistHandler},
		{"managed team", http.MethodGet, "/api/managed-team/" + id, "", managedTeamHandler},
	}
	for _, e := range endpoints {
		get := func() int {
			rec := httptest.NewRecorder()
			e.handler(rec, httptest.NewRequest(e.method, e.path, strings.NewReader(e.body)))
			return rec.Code
		}
		t.Run(e.name, func(t *testing.T) {
			storage, configStorage = CreateInMemoryStorage(), &localConfigStorage{dir: t.TempDir()}
			if code := get(); code != http.StatusNotFound {
				t.Errorf("missing: got %d, want 404", code)
			}
			storage, configStorage = brokenStorage{}, brokenConfigStorage{}
			if code := get(); code != http.StatusServiceUnavailable {
				t.Errorf("outage: got %d, want 503", code)
			}
		})
	}
}
