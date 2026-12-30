package main

import (
	"encoding/base64"
	"encoding/json"
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestPlayerImageFromFace(t *testing.T) {
	face := testPicture(t, 40, 40, image.Rect(5, 5, 30, 40))
	var prompts []string
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/images/edits" {
			t.Errorf("called %s", r.URL.Path)
		}
		file, header, err := r.FormFile("image")
		if err != nil {
			t.Errorf("no input image: %v", err)
			return
		}
		if sent, _ := io.ReadAll(file); string(sent) != string(face) || header.Header.Get("Content-Type") != "image/png" {
			t.Error("the input image is not the player's face")
		}
		prompts = append(prompts, r.FormValue("prompt"))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{
			"b64_json": base64.StdEncoding.EncodeToString(testPicture(t, 96, 96, image.Rect(10, 10, 80, 96))),
		}}})
	}))
	defer provider.Close()
	cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/face/7.png" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(face)
	}))
	defer cdn.Close()
	t.Setenv("OPENAI_BASE_URL", provider.URL)
	facesDir := t.TempDir()
	t.Setenv("FACES_DIR", facesDir)
	if err := os.WriteFile(filepath.Join(facesDir, "7.png"), face, 0o600); err != nil {
		t.Fatal(err)
	}

	originalConfig := configStorage
	configStorage = &localConfigStorage{dir: t.TempDir()}
	t.Cleanup(func() { configStorage = originalConfig })
	datasetID := uuid.NewString()
	players := []Player{newPlayer(PlayerFields{UID: 7, Name: "Seven", Age: "20", Nationality: "Spain"}), {UID: 8, Name: "Eight"}}
	for i := range players {
		players[i].Appearance.setCell("Ethnicity", "Mixed Race")
	}
	SetPlayerData(datasetID, players, "£")
	post := func(uid string) *httptest.ResponseRecorder {
		body := strings.NewReader(`{"pose":"arms-folded","mode":"face","replace":true}`)
		req := httptest.NewRequest(http.MethodPost, "/api/player-images/"+datasetID+"/"+uid, body)
		req.Header.Set("X-OpenAI-Api-Key", "k")
		rec := httptest.NewRecorder()
		playerImagesHandler(rec, req)
		return rec
	}

	for i, imageAPI := range []string{"", cdn.URL} {
		t.Setenv("IMAGE_API_URL", imageAPI)
		if rec := post("7"); rec.Code != http.StatusCreated || len(prompts) != i+1 {
			t.Fatalf("image API %q: status %d, %d calls: %s", imageAPI, rec.Code, len(prompts), rec.Body)
		}
		for _, detail := range []string{"Seven", "Spain", "20", "year-old", "mixed-race"} {
			if strings.Contains(prompts[i], detail) {
				t.Errorf("the prompt has %q: %s", detail, prompts[i])
			}
		}
		// A player without a face costs nothing.
		if rec := post("8"); rec.Code != http.StatusBadRequest || len(prompts) != i+1 {
			t.Errorf("no face, image API %q: status %d, %d calls", imageAPI, rec.Code, len(prompts))
		}
	}
	if img, err := loadPlayerImage(datasetID, 7); err != nil || img == nil || img.Mode != playerImageModeFace {
		t.Errorf("stored %+v, %v", img, err)
	}
}
