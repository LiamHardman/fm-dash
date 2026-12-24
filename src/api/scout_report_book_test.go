package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Reports saved without comparable players hold null, but the frontend reads the length.
func TestScoutReportGetReturnsArrayWithoutComparables(t *testing.T) {
	withTempConfigStorage(t)

	saved := `{"playerUid":1,"position":"ST","report":{"subjectGrade":"B","comparablePlayers":null}}`
	if err := configStorage.StoreConfig(scoutReportStorageKey("ds", 1, "ST"), []byte(saved)); err != nil {
		t.Fatal(err)
	}

	w := httptest.NewRecorder()
	scoutReportHandler(w, httptest.NewRequest(http.MethodGet, "/api/scout-report/ds?playerUid=1&position=ST", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"comparablePlayers":[]`) {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
}
