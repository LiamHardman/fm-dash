package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestAppearanceColumns(t *testing.T) {
	headers := []string{"Gender", "Ethnicity", "Skin Tone", "Hair Colour", "Hair Length"}
	p := saveOnlyRow(t, headers, []string{"Female", "Mixed Race", "0", "Jet Black", "Long"})
	want := AppearanceLabels{Gender: "Female", Ethnicity: "Mixed Race", SkinTone: "Fair", HairColour: "Jet Black", HairLength: "Long"}
	if got := p.Appearance.labels(); got != want {
		t.Errorf("labels = %+v, want %+v", got, want)
	}
	without := saveOnlyRow(t, nil, nil)
	if p.Overall() != without.Overall() || p.RawAttrCount() != without.RawAttrCount() {
		t.Error("appearance columns reached the ratings or the raw attributes")
	}
	for _, cells := range [][]string{{"", "", "", "", ""}, {"x", "Martian", "21", "Plaid", "-1"}} {
		if got := saveOnlyRow(t, headers, cells).Appearance; got != 0 {
			t.Errorf("%v gave appearance %d, want none", cells, got)
		}
	}
	if without.Appearance != 0 || without.Appearance.labels() != (AppearanceLabels{}) {
		t.Error("an import without the columns got an appearance")
	}
}

func TestPlayerImagePrompt(t *testing.T) {
	p := new(newPlayer(PlayerFields{Name: "Secret Name", Age: "23", Nationality: "Brazil"}))
	for header, cell := range map[string]string{"Gender": "Male", "Ethnicity": "Mixed Race", "Skin Tone": "13", "Hair Colour": "Black", "Hair Length": "Short"} {
		p.Appearance.setCell(header, cell)
	}
	pose, _ := playerImagePose("arms-folded")
	prompt := playerImagePrompt(p, pose, nil)
	if want := "a 23-year-old man from Brazil, mixed-race, with medium brown skin and short black hair."; !strings.Contains(prompt, want) {
		t.Errorf("prompt lacks %q:\n%s", want, prompt)
	}
	p.Appearance.setCell("Hair Length", "Bald")
	bald := playerImagePrompt(p, pose, nil)
	if !strings.Contains(bald, "completely bald") || strings.Contains(bald, "black hair") {
		t.Errorf("a bald player's prompt: %s", bald)
	}
	unknown := playerImagePrompt(new(newPlayer(PlayerFields{Name: "Secret Name", Nationality: "Brazil"})), pose, nil)
	if !strings.Contains(unknown, "Person: a footballer from Brazil.") {
		t.Errorf("a prompt without appearance: %s", unknown)
	}
	for _, text := range []string{prompt, bald, unknown, playerImagePrompt(p, pose, &PlayerImage{Age: 19})} {
		if strings.Contains(text, "Secret") {
			t.Error("the player's name reached the prompt")
		}
	}
}

func TestPlayerImagePromptKit(t *testing.T) {
	pose, _ := playerImagePose("arms-folded")
	for _, c := range []struct{ club, position, want string }{
		{"Aston Villa", "ST", "the home kit of the football club Aston Villa"},
		{"Aston Villa", "GK", "the home goalkeeper kit of the football club Aston Villa"},
		{"", "ST", "a plain, unbranded navy football shirt"},
		{"Free Agent", "GK", "a plain, unbranded long-sleeved green goalkeeper shirt"},
	} {
		p := new(newPlayer(PlayerFields{Club: c.club, ParentClub: "Lender FC", ShortPositions: []string{c.position}}))
		for mode, prompt := range map[string]string{
			"new":  playerImagePrompt(p, pose, nil),
			"edit": playerImagePrompt(p, pose, &PlayerImage{}),
			"face": playerFacePrompt(p, pose),
		} {
			if !strings.Contains(prompt, c.want) || strings.Contains(prompt, "Lender") {
				t.Errorf("%s at %q, %s: want %q in\n%s", c.position, c.club, mode, c.want, prompt)
			}
		}
	}
}

func TestPlayerImagePoses(t *testing.T) {
	seen := map[string]bool{}
	for _, pose := range playerImagePoses {
		if seen[pose.ID] || pose.Label == "" || pose.prompt == "" {
			t.Errorf("pose %q is a duplicate or incomplete", pose.ID)
		}
		seen[pose.ID] = true
		for _, position := range pose.Positions {
			if _, ok := ShortPositionOrderMap[position]; !ok {
				t.Errorf("pose %q is for the unknown position %q", pose.ID, position)
			}
		}
	}
	offered := func(positions ...string) map[string]bool {
		ids := map[string]bool{}
		for _, pose := range playerImagePoses {
			if pose.offeredTo(new(newPlayer(PlayerFields{ShortPositions: positions}))) {
				ids[pose.ID] = true
			}
		}
		return ids
	}
	shared := len(offered())
	for _, position := range ShortPositionDisplayOrder {
		if got := len(offered(position)); got < shared+3 {
			t.Errorf("%s has only %d poses of its own", position, got-shared)
		}
	}
	both := offered("DR", "ST")
	if !both["throw-in"] || !both["point-to-sky"] || both["keeper-ready"] || both["scanning"] {
		t.Errorf("a right back and striker was offered %v", both)
	}
}

// testPicture is a w x h PNG with an opaque block at r on a clear background.
func testPicture(t *testing.T, w, h int, r image.Rectangle) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetNRGBA(x, y, color.NRGBA{200, 30, 30, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestFitPlayerImage(t *testing.T) {
	// A small, off-centre drawing that floats above the bottom edge.
	fitted, err := fitPlayerImage(testPicture(t, 200, 200, image.Rect(10, 20, 60, 120)))
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(fitted))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, playerImageWidth, playerImageHeight) {
		t.Fatalf("size %v", img.Bounds())
	}
	alpha := func(x, y int) uint32 { _, _, _, a := img.At(x, y).RGBA(); return a }
	if alpha(340, 5) == 0 || alpha(340, playerImageHeight-1) == 0 {
		t.Error("the drawing does not span the card window's height")
	}
	if alpha(5, 700) != 0 || alpha(playerImageWidth-5, 700) != 0 {
		t.Error("the drawing was stretched or is not centred")
	}
	if _, err := fitPlayerImage(testPicture(t, 100, 100, image.Rect(0, 0, 100, 100))); err == nil {
		t.Error("an image without transparency was accepted")
	}
	if _, err := fitPlayerImage(testPicture(t, 100, 100, image.Rectangle{})); err == nil {
		t.Error("an empty image was accepted")
	}
}

func TestPlayerImagesHandler(t *testing.T) {
	var paths []string
	fail := false
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		paths = append(paths, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		if fail {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":{"message":"broken"}}`))
			return
		}
		for _, want := range []string{playerImageModel, playerImageQuality, playerImageRequestSize, "transparent"} {
			if !bytes.Contains(body, []byte(want)) {
				t.Errorf("%s request lacks %q", r.URL.Path, want)
			}
		}
		picture := base64.StdEncoding.EncodeToString(testPicture(t, 96, 96, image.Rect(10, 10, 80, 96)))
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data":  []map[string]string{{"b64_json": picture}},
			"usage": map[string]int{"input_tokens": 9, "output_tokens": 400, "total_tokens": 409},
		})
	}))
	defer provider.Close()
	t.Setenv("OPENAI_BASE_URL", provider.URL)
	t.Setenv("OPENAI_API_KEY", "")

	originalConfig := configStorage
	configStorage = &localConfigStorage{dir: t.TempDir()}
	t.Cleanup(func() { configStorage = originalConfig })
	datasetID := uuid.NewString()
	SetPlayerData(datasetID, []Player{newPlayer(PlayerFields{UID: 7, Name: "Seven", Age: "20", Nationality: "Spain", ShortPositions: []string{"ST"}})}, "£")

	call := func(method, path, body, key string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/player-images/"+datasetID+"/"+path, strings.NewReader(body))
		if key != "" {
			req.Header.Set("X-OpenAI-Api-Key", key)
		}
		rec := httptest.NewRecorder()
		playerImagesHandler(rec, req)
		return rec
	}
	stored := func() *PlayerImage {
		t.Helper()
		rec := call(http.MethodGet, "7", "", "")
		var got PlayerImageResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("GET: %d %v", rec.Code, err)
		}
		for _, pose := range got.Poses {
			if slices.Contains(pose.Positions, "GK") {
				t.Error("an outfield player was offered a goalkeeper's pose")
			}
		}
		return got.Image
	}
	expect := func(name string, rec *httptest.ResponseRecorder, status, calls int) {
		t.Helper()
		if rec.Code != status || len(paths) != calls {
			t.Fatalf("%s: status %d (want %d), %d provider calls (want %d): %s", name, rec.Code, status, len(paths), calls, rec.Body)
		}
	}
	const pose = `{"pose":"arms-folded"}`

	if stored() != nil {
		t.Fatal("an image exists before one was generated")
	}
	expect("reading generates nothing", call(http.MethodGet, "7/image", "", "k"), http.StatusNotFound, 0)
	expect("no key", call(http.MethodPost, "7", pose, ""), http.StatusBadRequest, 0)
	expect("free text as a pose", call(http.MethodPost, "7", `{"pose":"riding a horse"}`, "k"), http.StatusBadRequest, 0)
	expect("goalkeeper pose", call(http.MethodPost, "7", `{"pose":"keeper-ready"}`, "k"), http.StatusBadRequest, 0)
	expect("another position's pose", call(http.MethodPost, "7", `{"pose":"throw-in"}`, "k"), http.StatusBadRequest, 0)
	expect("editing nothing", call(http.MethodPost, "7", `{"pose":"arms-folded","mode":"edit"}`, "k"), http.StatusBadRequest, 0)
	expect("unknown player", call(http.MethodPost, "8", pose, "k"), http.StatusNotFound, 0)

	listed := func(path string) []PlayerImageRef {
		t.Helper()
		rec := httptest.NewRecorder()
		playerImagesHandler(rec, httptest.NewRequest(http.MethodGet, "/api/player-images/"+path, nil))
		var got PlayerImageListResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || got.Images == nil {
			t.Fatalf("list: %d %v %s", rec.Code, err, rec.Body)
		}
		return got.Images
	}
	if got := listed(datasetID); len(got) != 0 {
		t.Errorf("listed %v before one was generated", got)
	}

	expect("first image", call(http.MethodPost, "7", pose, "k"), http.StatusCreated, 1)
	first := stored()
	if first == nil || first.DatasetID != datasetID || first.PlayerUID != 7 || first.Pose != "arms-folded" || first.OutputTokens != 400 {
		t.Fatalf("metadata %+v", first)
	}
	picture := call(http.MethodGet, "7/image", "", "")
	if picture.Code != http.StatusOK || picture.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("picture: %d %s", picture.Code, picture.Header().Get("Content-Type"))
	}

	if got := listed(datasetID); len(got) != 1 || got[0].PlayerUID != 7 || got[0].DatasetID != datasetID || !got[0].GeneratedAt.Equal(first.GeneratedAt) {
		t.Errorf("listed %+v", got)
	}
	// The same player UID in another Dataset is another player's.
	if got := listed(uuid.NewString()); len(got) != 0 {
		t.Errorf("another dataset listed %+v", got)
	}

	expect("unconfirmed replacement", call(http.MethodPost, "7", `{"pose":"side-on"}`, "k"), http.StatusConflict, 1)
	fail = true
	expect("failed replacement, not retried", call(http.MethodPost, "7", `{"pose":"side-on","replace":true}`, "k"), http.StatusBadGateway, 2)
	if got := stored(); got == nil || got.Pose != "arms-folded" {
		t.Fatalf("a failure lost the current image: %+v", got)
	}
	fail = false
	expect("confirmed edit", call(http.MethodPost, "7", `{"pose":"side-on","mode":"edit","replace":true}`, "k"), http.StatusCreated, 3)
	if got := stored(); got.Pose != "side-on" || got.Mode != "edit" {
		t.Fatalf("after the edit: %+v", got)
	}
	if paths[0] != "/images/generations" || paths[2] != "/images/edits" {
		t.Errorf("provider paths %v", paths)
	}

	playerImagesInProgress.Store(playerImageKey(datasetID, 7, "png"), true)
	defer playerImagesInProgress.Delete(playerImageKey(datasetID, 7, "png"))
	expect("second click", call(http.MethodPost, "7", `{"pose":"side-on","replace":true}`, "k"), http.StatusConflict, 3)
}

func TestPlayerImagePromptAgesACarriedFace(t *testing.T) {
	pose, _ := playerImagePose("arms-folded")
	p := new(newPlayer(PlayerFields{Age: "23"}))
	older := playerImagePrompt(p, pose, &PlayerImage{Age: 19})
	if !strings.Contains(older, "4 years older. They are 19 in the input image and 23 now.") || strings.Contains(older, "age and build") {
		t.Errorf("an older player's edit: %s", older)
	}
	for _, drawnAt := range []int{0, 23} {
		if got := playerImagePrompt(p, pose, &PlayerImage{Age: drawnAt}); !strings.Contains(got, "skin tone, age and build") {
			t.Errorf("drawn at %d: %s", drawnAt, got)
		}
	}
}

func TestPlayerImagesCarryOver(t *testing.T) {
	originalConfig := configStorage
	configStorage = &localConfigStorage{dir: t.TempDir()}
	t.Cleanup(func() { configStorage = originalConfig })
	ctx := t.Context()

	importSave := func(name, date string, previous ...string) string {
		t.Helper()
		id := uuid.NewString()
		options := &uploadOptions{saveContext: &SaveContext{SaveName: name, GameDate: date}, previousDatasets: previous}
		keepSaveContext(ctx, id, options)
		linkPlayerImages(ctx, id, options)
		return id
	}
	player := func(name, age, ethnicity string) *Player {
		p := new(newPlayer(PlayerFields{UID: 2000000001, Name: name, Age: age}))
		p.Appearance.setCell("Ethnicity", ethnicity)
		return p
	}
	draw := func(datasetID string) {
		t.Helper()
		p := player("Regen", "19", "Mixed Race")
		err := storePlayerImage(&PlayerImage{DatasetID: datasetID, PlayerUID: p.UID, PlayerName: p.Name, Age: 19, Appearance: p.Appearance.labels()}, []byte("png"))
		if err != nil {
			t.Fatal(err)
		}
	}
	from := func(datasetID string, p *Player) string {
		t.Helper()
		img, err := findPlayerImage(datasetID, p)
		if err != nil {
			t.Fatal(err)
		}
		if img == nil {
			return ""
		}
		return img.DatasetID
	}
	regen := player("Regen", "23", "Mixed Race")

	first := importSave("Career", "2028-01-01")
	draw(first)
	other := importSave("Other career", "2029-01-01", first)
	second := importSave("Career (v02)", "2030-01-01", other, first)
	if from(second, regen) != first {
		t.Error("the image did not carry over to a newer version")
	}
	if from(other, regen) != "" {
		t.Error("another save got the image")
	}
	if from(importSave("Career", "2030-01-01"), regen) != "" {
		t.Error("a browser that does not know the earlier dataset got its image")
	}
	if from(importSave("Career", "2027-01-01", first), regen) != "" {
		t.Error("the image went back to an older version")
	}
	for _, p := range []*Player{player("Someone Else", "23", "Mixed Race"), player("Regen", "23", "Asian"), player("Regen", "18", "Mixed Race")} {
		if from(second, p) != "" {
			t.Errorf("%s, %s, got another person's image", p.Name, p.Age())
		}
	}

	// The list for all players gives each the image that asking for them alone does.
	listed := func(datasetID string, p *Player) string {
		t.Helper()
		SetPlayerData(datasetID, []Player{*p}, "£")
		images, err := listPlayerImages(datasetID)
		if err != nil {
			t.Fatal(err)
		}
		if len(images) == 0 {
			return ""
		}
		return images[0].DatasetID
	}
	if got := listed(second, regen); got != first {
		t.Errorf("listed the carried image from %q", got)
	}
	if listed(second, player("Someone Else", "23", "Mixed Race")) != "" || listed(other, regen) != "" {
		t.Error("the list gave a player another person's image")
	}

	// Long after, when the browser has forgotten every import but the last.
	latest := second
	for range 2 * maxPreviousDatasets {
		latest = importSave("Career", "2031-01-01", latest)
	}
	if from(latest, regen) != first {
		t.Error("the image was lost after many imports")
	}
	if sources, _ := playerImageSources(latest); len(sources) != 2 {
		t.Errorf("%d sources, want the previous dataset and the one with images", len(sources))
	}
	draw(latest)
	if from(latest, regen) != latest || from(second, regen) != first {
		t.Error("a new image should replace the carried one in its own dataset only")
	}
	if listed(latest, regen) != latest {
		t.Error("the list prefers a carried image to the dataset's own")
	}
}

func TestParsePreviousDatasets(t *testing.T) {
	id := uuid.NewString()
	if got := parsePreviousDatasets("../x, " + id + ",,nope"); len(got) != 1 || got[0] != id {
		t.Errorf("got %v", got)
	}
	if got := parsePreviousDatasets(strings.Repeat(id+",", 50)); len(got) != maxPreviousDatasets {
		t.Errorf("kept %d", len(got))
	}
}
