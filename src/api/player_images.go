package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"golang.org/x/image/draw"
)

// Dynamic images: AI portraits of a player for their card. One is made only when a user asks
// (POST), never on a read, and an existing one is replaced only when the request says so. The
// model draws the player alone on a transparent background; the card draws everything else.
//
// The prompt never carries the player's name. By default the picture is of an invented person who
// fits what the save says (player_appearance.go), not of the real footballer. Only when the user
// asks for it (mode "face") is it drawn from the player's face picture (player_image_face.go).
//
// Each image is two config-storage entries: <uid>.png and <uid>.json, its PlayerImage.

const (
	playerImageKeyPrefix = "player-images/"
	playerImageModel     = "gpt-image-2.6-flare"
	playerImageQuality   = "low"
	// The card's cutout window is 680x725 (src/cards/forged-crest.mjs). The model draws at the
	// nearest size it accepts (multiples of 16) with the same shape.
	playerImageRequestSize = "960x1024"
	playerImageWidth       = 680
	playerImageHeight      = 725
	// Inside the route's 120 s (main.go), so that a slow call still gets a proper error.
	playerImageTimeout = 110 * time.Second

	playerImageModeNew  = "new"
	playerImageModeEdit = "edit"
	playerImageModeFace = "face"
)

// PlayerImagePose is one of the fixed poses. Users pick one rather than write a prompt.
type PlayerImagePose struct {
	ID        string   `json:"id"`
	Label     string   `json:"label"`
	Positions []string `json:"positions,omitempty"` // offered to players of these only; empty for everyone
	prompt    string
}

var (
	keeperPositions     = []string{"GK"}
	centreBackPositions = []string{"SW", "DC"}
	wideBackPositions   = []string{"DR", "DL", "WBR", "WBL"}
	flankPositions      = []string{"DR", "DL", "WBR", "WBL", "MR", "ML", "AMR", "AML"}
	wingerPositions     = []string{"MR", "ML", "AMR", "AML"}
	midfieldPositions   = []string{"DM", "MC", "AMC"}
	aerialPositions     = []string{"SW", "DC", "ST"}
	ballWinnerPositions = []string{"SW", "DC", "DM"}
	attackPositions     = []string{"MR", "ML", "AMR", "AML", "AMC", "ST"}
)

// playerImagePoses are drawn from the waist up, and fitPlayerImage shrinks a wide drawing to fit
// the card: a pose needs its arms close to the body and nothing that depends on the legs.
var playerImagePoses = []PlayerImagePose{
	{ID: "arms-folded", Label: "Arms folded", prompt: "arms folded across the chest, facing the camera, calm and confident"},
	{ID: "hands-on-hips", Label: "Hands on hips", prompt: "both hands on the hips, chest open, facing the camera with a determined look"},
	{ID: "ball-under-arm", Label: "Ball under arm", prompt: "a plain white football held against the side with one arm, the other arm relaxed, facing the camera"},
	{ID: "celebration", Label: "Celebration", prompt: "celebrating a goal: both fists clenched at chest height, elbows close to the body, shouting with joy"},
	{ID: "side-on", Label: "Side on", prompt: "body turned three-quarters to the side, head turned to look over the shoulder into the camera, intense expression"},

	{ID: "keeper-ready", Label: "Gloves ready", Positions: keeperPositions, prompt: "wearing goalkeeper gloves, both gloved hands raised in front of the chest ready to catch, focused on the camera"},
	{ID: "keeper-claim", Label: "Ball claimed", Positions: keeperPositions, prompt: "wearing goalkeeper gloves, hugging a plain white football to the chest with both gloved hands, composed, looking into the camera"},
	{ID: "keeper-gloves", Label: "Tightening gloves", Positions: keeperPositions, prompt: "wearing goalkeeper gloves, one gloved hand tightening the wrist strap of the other at chest height, chin slightly down, eyes on the camera"},
	{ID: "keeper-organise", Label: "Organising the defence", Positions: keeperPositions, prompt: "wearing goalkeeper gloves, shouting instructions, one gloved hand cupped beside the mouth, the other pointing forward with the elbow bent close to the body"},

	{ID: "header", Label: "Winning a header", Positions: aerialPositions, prompt: "meeting a plain white football with the forehead, neck tensed, eyes on the ball, both arms bent close to the body for balance"},
	{ID: "marshalling", Label: "Marshalling the line", Positions: centreBackPositions, prompt: "commanding the defence: shouting to a teammate off to one side, one hand pointing with the elbow bent close to the body"},
	{ID: "tackle-roar", Label: "Tackle won", Positions: ballWinnerPositions, prompt: "roaring after winning a tackle, one fist clenched in front of the chest, the other arm low, jaw set and muscles tensed"},

	{ID: "throw-in", Label: "Throw-in", Positions: wideBackPositions, prompt: "taking a throw-in: a plain white football held in both hands just behind the head, elbows bent, eyes fixed on a target ahead"},
	{ID: "sprint", Label: "Sprinting", Positions: flankPositions, prompt: "sprinting towards the camera, upper body leaning forward, bent arms pumping close to the body, focused expression"},
	{ID: "call-for-ball", Label: "Calling for the ball", Positions: flankPositions, prompt: "calling for a pass, one open hand raised to shoulder height with the elbow bent, looking to one side, alert"},
	{ID: "feint", Label: "Dropping a shoulder", Positions: wingerPositions, prompt: "in the middle of a dribbling feint, one shoulder dropped, upper body leaning to one side, bent arms close to the body, a playful look at the camera"},

	{ID: "scanning", Label: "Scanning the pitch", Positions: midfieldPositions, prompt: "checking the space around them, chest to the camera, head turned to look past one shoulder, arms slightly bent, calm and concentrated"},
	{ID: "directing-play", Label: "Directing play", Positions: midfieldPositions, prompt: "directing play, one hand pointing where the pass should go with the elbow bent close to the body, the other palm down asking for calm"},
	{ID: "chest-control", Label: "Chest control", Positions: midfieldPositions, prompt: "controlling a plain white football on the chest, leaning back slightly, bent arms a little away from the body, eyes down on the ball"},

	{ID: "hand-to-ear", Label: "Hand to ear", Positions: attackPositions, prompt: "celebrating a goal with one hand cupped behind the ear towards the crowd, the other arm relaxed, a cheeky smile"},
	{ID: "finger-to-lips", Label: "Silencing the crowd", Positions: attackPositions, prompt: "celebrating a goal with one index finger held to the lips, the other arm relaxed, a cool stare into the camera"},
	{ID: "point-to-sky", Label: "Pointing to the sky", Positions: []string{"ST"}, prompt: "celebrating a goal with both index fingers pointing up beside the head, elbows bent close to the body, looking up with a smile"},
}

// offeredTo is whether a player can have the pose. One with several positions gets the poses of
// them all.
func (pose *PlayerImagePose) offeredTo(p *Player) bool {
	return len(pose.Positions) == 0 || containsAnyPosition(p.ShortPositions(), pose.Positions)
}

func playerImagePose(id string) (PlayerImagePose, bool) {
	i := slices.IndexFunc(playerImagePoses, func(p PlayerImagePose) bool { return p.ID == id })
	if i < 0 {
		return PlayerImagePose{}, false
	}
	return playerImagePoses[i], true
}

// PlayerImage is the stored metadata of one image.
type PlayerImage struct {
	DatasetID   string           `json:"datasetId"`
	PlayerUID   int64            `json:"playerUid,string"`
	PlayerName  string           `json:"playerName"`
	Age         int              `json:"age,omitempty"` // the age they were drawn at
	Pose        string           `json:"pose"`
	Mode        string           `json:"mode"` // "new", "edit" when made from the image before it, or "face" when made from the player's face picture
	Model       string           `json:"model"`
	Quality     string           `json:"quality"`
	Width       int              `json:"width"`
	Height      int              `json:"height"`
	Nationality string           `json:"nationality"`
	Appearance  AppearanceLabels `json:"appearance"`
	Prompt      string           `json:"prompt"`
	InputTokens int64            `json:"inputTokens"`
	// OutputTokens and InputTokens are what the provider billed.
	OutputTokens int64     `json:"outputTokens"`
	GeneratedAt  time.Time `json:"generatedAt"`
}

// PlayerImageResponse is GET and POST /api/player-images/{datasetID}/{playerUID}.
type PlayerImageResponse struct {
	Image       *PlayerImage      `json:"image"`       // null when the player has none
	CarriedOver bool              `json:"carriedOver"` // Image is from an earlier version of the save
	Nationality string            `json:"nationality"`
	Appearance  AppearanceLabels  `json:"appearance"` // empty when the dataset has none
	Poses       []PlayerImagePose `json:"poses"`
}

// PlayerImageRef is what a client needs to show an image: enough for its URL.
type PlayerImageRef struct {
	DatasetID   string    `json:"datasetId"` // an earlier version of the save's, when carried over
	PlayerUID   int64     `json:"playerUid,string"`
	GeneratedAt time.Time `json:"generatedAt"`
}

// PlayerImageListResponse is GET /api/player-images/{datasetID}.
type PlayerImageListResponse struct {
	Images []PlayerImageRef `json:"images"`
}

// PlayerImageRequest is the body of a POST.
type PlayerImageRequest struct {
	Pose    string `json:"pose"`
	Mode    string `json:"mode"`    // "new" (default), "edit", which keeps the current image's face, or "face", which uses the player's face picture
	Replace bool   `json:"replace"` // required when the player already has an image
}

func playerImageKey(datasetID string, uid int64, ext string) string {
	return fmt.Sprintf("%s%s/%d.%s", playerImageKeyPrefix, datasetID, uid, ext)
}

func loadPlayerImage(datasetID string, uid int64) (*PlayerImage, error) {
	if configStorage == nil {
		return nil, http.ErrNoLocation
	}
	data, err := configStorage.RetrieveConfig(playerImageKey(datasetID, uid, "json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var img PlayerImage
	if err := json.Unmarshal(data, &img); err != nil {
		return nil, err
	}
	return &img, nil
}

// storePlayerImage writes the picture before its metadata, so metadata never names a missing one.
func storePlayerImage(img *PlayerImage, picture []byte) error {
	meta, err := json.Marshal(img)
	if err != nil {
		return err
	}
	if err := configStorage.StoreConfig(playerImageKey(img.DatasetID, img.PlayerUID, "png"), picture); err != nil {
		return err
	}
	// Before the metadata too: a later import looks here only if this Dataset is marked as used.
	if err := configStorage.StoreConfig(playerImageUsedKey(img.DatasetID), []byte("true")); err != nil {
		return err
	}
	return configStorage.StoreConfig(playerImageKey(img.DatasetID, img.PlayerUID, "json"), meta)
}

const playerImageFraming = "Framing: from the waist up, centred, body running off the bottom edge of the image. " +
	"The whole head, both shoulders and both elbows are inside the frame, with a small gap above the hair and at both sides. " +
	"Raised hands and any ball are inside the frame too. " +
	"Background: fully transparent. Nothing is added around the player: no frame, card, caption, logo, shadow or scenery."

// playerImagePrompt describes the player from the save, without their name. edited is the image to
// edit, nil for a new one. An edit changes the kit too: the player may have moved since.
func playerImagePrompt(p *Player, pose PlayerImagePose, edited *PlayerImage) string {
	if edited != nil {
		return editedPerson(edited.Age, playerAge(p)) + "\n" +
			"Clothing: replace what they wear in the input image with " + playerKit(p) + ".\n" +
			"New pose: " + pose.prompt + ".\n" + playerImageFraming
	}
	return "Photorealistic studio cut-out of one invented professional footballer for a collectible player card.\n" +
		"Person: " + appearancePerson(p) + ".\n" + playerImageScene(p, pose)
}

// playerKit is the home kit of the club they play for (on loan, the loan club), or a plain shirt
// for a player without one.
func playerKit(p *Player) string {
	goalkeeper := containsAnyPosition(p.ShortPositions(), keeperPositions)
	switch {
	case hasNoClub(p) && goalkeeper:
		return "a plain, unbranded long-sleeved green goalkeeper shirt"
	case hasNoClub(p):
		return "a plain, unbranded navy football shirt"
	case goalkeeper:
		return fmt.Sprintf("the home goalkeeper kit of the football club %s, not the outfield players' kit", p.Club())
	default:
		return fmt.Sprintf("the home kit of the football club %s, in the club's real home colours and shirt design", p.Club())
	}
}

// playerImageScene is the part of a prompt that is the same whether the player is described or
// drawn from their face picture.
func playerImageScene(p *Player, pose PlayerImagePose) string {
	return "Clothing: " + playerKit(p) + ".\n" +
		"Pose: " + pose.prompt + ".\n" +
		"Lighting: soft, even studio light, sharp focus, natural skin texture.\n" + playerImageFraming
}

// editedPerson says what an edit keeps. A carried-over image can be years old, so the face ages
// with the player; the ages are 0 when unknown.
func editedPerson(drawnAt, age int) string {
	if drawnAt == 0 || age <= drawnAt {
		return "Show the same person as in the input image in a new pose. Keep their face, hair, skin tone, age and build exactly as they are."
	}
	years := "years"
	if age-drawnAt == 1 {
		years = "year"
	}
	return fmt.Sprintf("Show the same person as in the input image in a new pose, %d %s older. They are %d in the input image and %d now. "+
		"Age the face naturally to look %d, no older and no younger. They must stay clearly recognisable as the same person: "+
		"keep their facial features, hair colour and style, and skin tone.", age-drawnAt, years, drawnAt, age, age)
}

// appearancePerson is, for example, "a 23-year-old man from Brazil, mixed-race, with medium
// brown skin and short black hair". Parts the save doesn't give are left out.
func appearancePerson(p *Player) string {
	who := p.Appearance.term(appearanceGender, genderTerms).prompt
	if who == "" {
		who = "footballer"
	}
	var b strings.Builder
	b.WriteString("a ")
	if age := playerAge(p); age > 0 {
		fmt.Fprintf(&b, "%d-year-old ", age)
	}
	b.WriteString(who)
	if p.Nationality() != "" {
		b.WriteString(" from " + p.Nationality())
	}
	if ethnicity := p.Appearance.term(appearanceEthnicity, ethnicityTerms).prompt; ethnicity != "" {
		b.WriteString(", " + ethnicity)
	}
	if looks := p.Appearance.describe(); looks != "" {
		b.WriteString(", with " + looks)
	}
	return b.String()
}

var errPlayerImageOpaque = errors.New("the image has no transparent background")

// fitPlayerImage crops an image to what is drawn and scales it to fill the card's window, centred
// and standing on its bottom edge, so that every image has the same size on the card whatever
// margins the model left.
func fitPlayerImage(data []byte) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode generated image: %w", err)
	}
	bounds, drawn := src.Bounds(), image.Rectangle{}
	clear := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			_, _, _, alpha := src.At(x, y).RGBA()
			if alpha < 0x1000 { // under 6%: stray haze, not part of the player
				clear++
				continue
			}
			drawn = drawn.Union(image.Rect(x, y, x+1, y+1))
		}
	}
	if drawn.Empty() {
		return nil, errors.New("the generated image is empty")
	}
	if clear < bounds.Dx()*bounds.Dy()/20 {
		return nil, errPlayerImageOpaque
	}
	scale := min(float64(playerImageWidth)/float64(drawn.Dx()), float64(playerImageHeight)/float64(drawn.Dy()))
	w, h := int(float64(drawn.Dx())*scale+0.5), int(float64(drawn.Dy())*scale+0.5)
	left := (playerImageWidth - w) / 2
	dst := image.NewNRGBA(image.Rect(0, 0, playerImageWidth, playerImageHeight))
	draw.CatmullRom.Scale(dst, image.Rect(left, playerImageHeight-h, left+w, playerImageHeight), src, drawn, draw.Src, nil)
	var out bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&out, dst); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// newImageClient ignores LOCAL_LLM_BASE_URL, whose server has no image model. It never retries: a
// call that failed late may have been billed, and trying again is the user's choice.
func newImageClient(apiKey string, cfg llmRequestConfig) (*openai.Client, error) {
	if cfg.baseURL != "" {
		return newHardenedLLMClient(apiKey, cfg.baseURL)
	}
	client := openai.NewClient(option.WithAPIKey(apiKey))
	return &client, nil
}

// requestPlayerImage makes the one call to the provider. current is the image to edit, if any.
func requestPlayerImage(ctx context.Context, client *openai.Client, prompt string, current []byte) (*openai.ImagesResponse, []byte, *llmError) {
	ctx, cancel := context.WithTimeout(ctx, playerImageTimeout)
	defer cancel()
	var resp *openai.ImagesResponse
	var err error
	if current != nil {
		contentType := http.DetectContentType(current)
		filename := "player." + strings.TrimPrefix(contentType, "image/")
		resp, err = client.Images.Edit(ctx, openai.ImageEditParams{
			Image:        openai.ImageEditParamsImageUnion{OfFile: openai.File(bytes.NewReader(current), filename, contentType)},
			Prompt:       prompt,
			Model:        playerImageModel,
			Quality:      openai.ImageEditParamsQuality(playerImageQuality),
			Size:         openai.ImageEditParamsSize(playerImageRequestSize),
			Background:   openai.ImageEditParamsBackgroundTransparent,
			OutputFormat: openai.ImageEditParamsOutputFormatPNG,
		}, option.WithMaxRetries(0))
	} else {
		resp, err = client.Images.Generate(ctx, openai.ImageGenerateParams{
			Prompt:       prompt,
			Model:        playerImageModel,
			Quality:      openai.ImageGenerateParamsQuality(playerImageQuality),
			Size:         openai.ImageGenerateParamsSize(playerImageRequestSize),
			Background:   openai.ImageGenerateParamsBackgroundTransparent,
			OutputFormat: openai.ImageGenerateParamsOutputFormatPNG,
		}, option.WithMaxRetries(0))
	}
	if err != nil {
		return nil, nil, playerImageProviderError(ctx, err)
	}
	if len(resp.Data) == 0 {
		return nil, nil, &llmError{http.StatusBadGateway, "The image service returned no image. Try again."}
	}
	raw, err := base64.StdEncoding.DecodeString(resp.Data[0].B64JSON)
	if err != nil {
		return nil, nil, &llmError{http.StatusBadGateway, "The image service returned an unreadable image. Try again."}
	}
	return resp, raw, nil
}

func playerImageProviderError(ctx context.Context, err error) *llmError {
	RecordError(ctx, err, "image generation failed", WithFeature("player_image"), WithErrorCode("image_generation_failed"))
	var apiErr *openai.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return &llmError{http.StatusGatewayTimeout, "The image took too long to generate. Try again."}
	case !errors.As(err, &apiErr):
		return &llmError{http.StatusBadGateway, "Could not reach the image service. Try again."}
	case apiErr.StatusCode == http.StatusUnauthorized:
		return &llmError{http.StatusBadGateway, "OpenAI rejected the API key. Check it in Settings."}
	case apiErr.StatusCode == http.StatusTooManyRequests:
		return &llmError{http.StatusBadGateway, "OpenAI's rate or spending limit was reached. Wait a moment, or check your account."}
	case apiErr.StatusCode >= http.StatusInternalServerError:
		return &llmError{http.StatusBadGateway, "The image service had a problem. Try again."}
	default:
		return &llmError{http.StatusBadGateway, "OpenAI rejected the request: " + apiErr.Message}
	}
}

// playerImagesInProgress holds the keys being generated, so that a second click can't pay twice.
var playerImagesInProgress sync.Map

// --- HTTP handlers ---

// playerImagesHandler serves /api/player-images/{datasetID} (GET which players have an image),
// /api/player-images/{datasetID}/{playerUID} (GET its metadata, POST to generate) and
// /api/player-images/{datasetID}/{playerUID}/image (GET the PNG).
func playerImagesHandler(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/player-images/"), "/"), "/")
	if len(parts) > 3 || (len(parts) == 3 && parts[2] != "image") {
		WriteErrorResponse(w, r, "invalid_url", "Expected /api/player-images/{datasetID}/{playerUID}", nil, http.StatusBadRequest)
		return
	}
	if _, err := uuid.Parse(parts[0]); err != nil {
		WriteErrorResponse(w, r, "invalid_dataset_id", "Invalid dataset ID format", nil, http.StatusBadRequest)
		return
	}
	if len(parts) == 1 {
		if r.Method != http.MethodGet {
			WriteErrorResponse(w, r, "method_not_allowed", "Method not allowed", nil, http.StatusMethodNotAllowed)
			return
		}
		playerImageListHandler(w, r, parts[0])
		return
	}
	uid, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		WriteErrorResponse(w, r, "invalid_player_uid", "Invalid player UID", nil, http.StatusBadRequest)
		return
	}
	switch {
	case r.Method == http.MethodGet && len(parts) == 3:
		servePlayerImagePicture(w, r, parts[0], uid)
	case r.Method == http.MethodGet:
		playerImageGetHandler(w, r, parts[0], uid)
	case r.Method == http.MethodPost && len(parts) == 2:
		playerImagePostHandler(w, r, parts[0], uid)
	default:
		WriteErrorResponse(w, r, "method_not_allowed", "Method not allowed", nil, http.StatusMethodNotAllowed)
	}
}

// playerImageUIDs returns the players with an image generated in this Dataset itself.
func playerImageUIDs(datasetID string) ([]int64, error) {
	names, err := configStorage.ListConfig(playerImageKeyPrefix + datasetID)
	if err != nil {
		return nil, err
	}
	var uids []int64
	for _, name := range names {
		// The metadata is written last, so its presence means that the picture is there too.
		// used.json and sources.json are not numbers.
		if id, ok := strings.CutSuffix(name, ".json"); ok {
			if uid, err := strconv.ParseInt(id, 10, 64); err == nil {
				uids = append(uids, uid)
			}
		}
	}
	return uids, nil
}

// How many images' metadata a listing reads at once.
const playerImageListReads = 16

// listPlayerImages returns every image that findPlayerImage would, for all players of a Dataset.
func listPlayerImages(datasetID string) ([]PlayerImageRef, error) {
	if configStorage == nil {
		return nil, http.ErrNoLocation
	}
	own, err := playerImageUIDs(datasetID)
	if err != nil {
		return nil, err
	}
	sources, err := playerImageSources(datasetID)
	if err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	for _, uid := range own {
		seen[uid] = true
	}
	// Which sources may have an image of each player this Dataset has none of, newest first.
	carried := map[int64][]string{}
	for _, source := range sources {
		uids, err := playerImageUIDs(source)
		if err != nil {
			return nil, err
		}
		for _, uid := range uids {
			if !seen[uid] {
				carried[uid] = append(carried[uid], source)
			}
		}
	}

	var (
		mu     sync.Mutex
		wg     sync.WaitGroup
		images = []PlayerImageRef{}
		slots  = make(chan struct{}, playerImageListReads)
	)
	read := func(uid int64, find func() (*PlayerImage, error)) {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			img, err := find()
			if err != nil {
				// One unreadable image must not hide the others.
				LogWarn("player-images: load player %d for dataset %s: %v", uid, sanitizeForLogging(datasetID), err)
				return
			}
			if img != nil {
				mu.Lock()
				defer mu.Unlock()
				images = append(images, PlayerImageRef{DatasetID: img.DatasetID, PlayerUID: uid, GeneratedAt: img.GeneratedAt})
			}
		})
	}
	for _, uid := range own {
		read(uid, func() (*PlayerImage, error) { return loadPlayerImage(datasetID, uid) })
	}
	if len(carried) > 0 {
		// Only a carried image has to be compared with the player.
		players, _, err := GetPlayerData(datasetID)
		if err != nil {
			wg.Wait()
			return nil, err
		}
		for i := range players {
			p := &players[i]
			if from := carried[p.UID]; from != nil {
				read(p.UID, func() (*PlayerImage, error) { return findCarriedPlayerImage(from, p) })
			}
		}
	}
	wg.Wait()
	slices.SortFunc(images, func(a, b PlayerImageRef) int { return cmp.Compare(a.PlayerUID, b.PlayerUID) })
	return images, nil
}

func playerImageListHandler(w http.ResponseWriter, r *http.Request, datasetID string) {
	images, err := listPlayerImages(datasetID)
	if err != nil {
		LogWarn("player-images: list for dataset %s: %v", sanitizeForLogging(datasetID), err)
		WriteErrorResponse(w, r, "player_image_unavailable", "The images could not be listed", nil, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(PlayerImageListResponse{Images: images})
}

func servePlayerImagePicture(w http.ResponseWriter, r *http.Request, datasetID string, uid int64) {
	data, err := configStorage.RetrieveConfig(playerImageKey(datasetID, uid, "png"))
	if errors.Is(err, os.ErrNotExist) {
		WriteErrorResponse(w, r, "player_image_not_found", "This player has no dynamic image", nil, http.StatusNotFound)
		return
	}
	if err != nil {
		LogWarn("player-images: load for dataset %s: %v", sanitizeForLogging(datasetID), err)
		WriteErrorResponse(w, r, "player_image_unavailable", "The image could not be read", nil, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	// The client asks with ?v=<generatedAt>, so a new image has a new URL.
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(data)
}

func playerForImage(datasetID string, uid int64) (*Player, *llmError) {
	players, _, err := GetPlayerData(datasetID)
	if err != nil {
		return nil, datasetLLMError(err)
	}
	for i := range players {
		if players[i].UID == uid {
			return &players[i], nil
		}
	}
	return nil, &llmError{http.StatusNotFound, "Player not found in this dataset"}
}

func writePlayerImageError(w http.ResponseWriter, r *http.Request, err *llmError) {
	WriteErrorResponse(w, r, "player_image_failed", err.message, nil, err.status)
}

func writePlayerImageResponse(w http.ResponseWriter, status int, datasetID string, p *Player, img *PlayerImage) {
	poses := make([]PlayerImagePose, 0, len(playerImagePoses))
	for _, pose := range playerImagePoses {
		if pose.offeredTo(p) {
			poses = append(poses, pose)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(PlayerImageResponse{
		Image: img, CarriedOver: img != nil && img.DatasetID != datasetID,
		Nationality: p.Nationality(), Appearance: p.Appearance.labels(), Poses: poses,
	})
}

func playerImageGetHandler(w http.ResponseWriter, r *http.Request, datasetID string, uid int64) {
	player, playerErr := playerForImage(datasetID, uid)
	if playerErr != nil {
		writePlayerImageError(w, r, playerErr)
		return
	}
	img, err := findPlayerImage(datasetID, player)
	if err != nil {
		LogWarn("player-images: load for dataset %s: %v", sanitizeForLogging(datasetID), err)
		WriteErrorResponse(w, r, "player_image_unavailable", "The image could not be read", nil, http.StatusInternalServerError)
		return
	}
	writePlayerImageResponse(w, http.StatusOK, datasetID, player, img)
}

func playerImagePostHandler(w http.ResponseWriter, r *http.Request, datasetID string, uid int64) {
	ctx := r.Context()
	var req PlayerImageRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		WriteErrorResponse(w, r, "invalid_body", "The request body is not valid", nil, http.StatusBadRequest)
		return
	}
	pose, ok := playerImagePose(req.Pose)
	if !ok {
		WriteErrorResponse(w, r, "invalid_pose", "Unknown pose", nil, http.StatusBadRequest)
		return
	}
	if req.Mode == "" {
		req.Mode = playerImageModeNew
	}
	if !slices.Contains([]string{playerImageModeNew, playerImageModeEdit, playerImageModeFace}, req.Mode) {
		WriteErrorResponse(w, r, "invalid_mode", "Unknown mode", nil, http.StatusBadRequest)
		return
	}
	player, playerErr := playerForImage(datasetID, uid)
	if playerErr != nil {
		writePlayerImageError(w, r, playerErr)
		return
	}
	if !pose.offeredTo(player) {
		WriteErrorResponse(w, r, "invalid_pose", "That pose is for another position", nil, http.StatusBadRequest)
		return
	}
	apiKey := r.Header.Get("X-OpenAI-Api-Key")
	if apiKey == "" {
		apiKey = whoToSignEnvAPIKey()
	}
	if apiKey == "" {
		WriteErrorResponse(w, r, "no_api_key", "Add an OpenAI API key in Settings to generate images.", nil, http.StatusBadRequest)
		return
	}

	key := playerImageKey(datasetID, uid, "png")
	if _, busy := playerImagesInProgress.LoadOrStore(key, true); busy {
		WriteErrorResponse(w, r, "player_image_in_progress", "An image of this player is already being generated.", nil, http.StatusConflict)
		return
	}
	defer playerImagesInProgress.Delete(key)

	existing, err := findPlayerImage(datasetID, player)
	if err != nil {
		LogWarn("player-images: load for dataset %s: %v", sanitizeForLogging(datasetID), err)
		WriteErrorResponse(w, r, "player_image_unavailable", "The current image could not be read", nil, http.StatusInternalServerError)
		return
	}
	if existing != nil && !req.Replace {
		WriteErrorResponse(w, r, "player_image_exists", "This player already has a dynamic image. Confirm to replace it.", nil, http.StatusConflict)
		return
	}
	var current []byte
	var prompt string
	switch req.Mode {
	case playerImageModeFace:
		if current, err = playerFacePicture(ctx, datasetID, player); err != nil {
			logWarn(ctx, "player face is not usable", "dataset_id", datasetID, "player_uid", uid, "error", err)
			WriteErrorResponse(w, r, "player_face_unavailable", "This player's face picture could not be read. Turn off the current player face to generate without it.", nil, http.StatusBadRequest)
			return
		}
		prompt = playerFacePrompt(player, pose)
	case playerImageModeEdit:
		if existing == nil {
			WriteErrorResponse(w, r, "player_image_not_found", "There is no image to edit yet", nil, http.StatusBadRequest)
			return
		}
		if current, err = configStorage.RetrieveConfig(playerImageKey(existing.DatasetID, uid, "png")); err != nil {
			WriteErrorResponse(w, r, "player_image_unavailable", "The current image could not be read", nil, http.StatusInternalServerError)
			return
		}
		prompt = playerImagePrompt(player, pose, existing)
	default:
		prompt = playerImagePrompt(player, pose, nil)
	}

	client, err := newImageClient(apiKey, readLLMRequestConfig(r))
	if err != nil {
		WriteErrorResponse(w, r, "invalid_llm_endpoint", err.Error(), nil, http.StatusBadRequest)
		return
	}
	logInfo(ctx, "Generating player image", "dataset_id", datasetID, "player_uid", uid, "pose", pose.ID, "mode", req.Mode)
	resp, raw, genErr := requestPlayerImage(ctx, client, prompt, current)
	if genErr != nil {
		logWarn(ctx, "player image generation failed", "dataset_id", datasetID, "player_uid", uid, "error", genErr.message)
		writePlayerImageError(w, r, genErr)
		return
	}
	picture, err := fitPlayerImage(raw)
	if err != nil {
		logWarn(ctx, "generated player image is not usable", "dataset_id", datasetID, "player_uid", uid, "error", err)
		writePlayerImageError(w, r, &llmError{http.StatusBadGateway, "The generated image could not be used on a card. Try again."})
		return
	}
	img := &PlayerImage{
		DatasetID: datasetID, PlayerUID: uid, PlayerName: player.Name, Age: playerAge(player),
		Pose: pose.ID, Mode: req.Mode, Model: playerImageModel, Quality: playerImageQuality,
		Width: playerImageWidth, Height: playerImageHeight,
		Nationality: player.Nationality(), Appearance: player.Appearance.labels(), Prompt: prompt,
		InputTokens: resp.Usage.InputTokens, OutputTokens: resp.Usage.OutputTokens,
		GeneratedAt: time.Now().UTC(),
	}
	if err := storePlayerImage(img, picture); err != nil {
		LogWarn("player-images: store for dataset %s: %v", sanitizeForLogging(datasetID), err)
		WriteErrorResponse(w, r, "player_image_store_failed", "The image was generated but could not be stored", nil, http.StatusInternalServerError)
		return
	}
	writePlayerImageResponse(w, http.StatusCreated, datasetID, player, img)
}
