package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"
)

// The face picture that a dynamic image can be drawn from: the one /api/faces shows for the player.

const (
	// With playerImageTimeout, still inside the route's 120 s.
	playerFaceTimeout  = 8 * time.Second
	playerFaceMaxBytes = 10 << 20
)

// playerFaceTypes are the formats that the image model accepts.
var playerFaceTypes = []string{"image/png", "image/jpeg", "image/webp"}

// playerFacePrompt says nothing about the person, whom the input picture shows: what the save says
// of their age, nationality and looks could contradict it. p is only for their kit.
func playerFacePrompt(p *Player, pose PlayerImagePose) string {
	return "Photorealistic studio cut-out of the person in the input image, for a collectible player card.\n" +
		"Person: keep their face, facial hair, hair, skin tone and apparent age exactly as in the input image, clearly recognisable as the same person. " +
		"The input image may show only the head: draw the rest of the body to match it. Ignore its clothing, pose, lighting and background.\n" +
		playerImageScene(p, pose)
}

// responseBuffer is an http.ResponseWriter that keeps the response in memory.
type responseBuffer struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (b *responseBuffer) Header() http.Header { return b.header }

func (b *responseBuffer) WriteHeader(status int) {
	if b.status == 0 {
		b.status = status
	}
}

func (b *responseBuffer) Write(data []byte) (int, error) {
	b.WriteHeader(http.StatusOK)
	return b.body.Write(data)
}

// playerFacePicture asks facesHandler, so that the model gets the same face that the user sees,
// whether it comes from the external image service, S3, the local files or the generated faces.
func playerFacePicture(ctx context.Context, datasetID string, p *Player) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, playerFaceTimeout)
	defer cancel()
	query := url.Values{"uid": {strconv.FormatInt(p.UID, 10)}, "nationality": {p.NationalityFIFACode()}, "dataset": {datasetID}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "/api/faces?"+query.Encode(), http.NoBody)
	if err != nil {
		return nil, err
	}
	face := &responseBuffer{header: http.Header{}}
	facesHandler(face, req)

	status, data := face.status, face.body.Bytes()
	if status == http.StatusFound {
		if status, data, err = downloadPlayerFace(ctx, face.header.Get("Location")); err != nil {
			return nil, err
		}
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("face picture: status %d", status)
	}
	if len(data) > playerFaceMaxBytes {
		return nil, errors.New("face picture: too large")
	}
	if contentType := http.DetectContentType(data); !slices.Contains(playerFaceTypes, contentType) {
		return nil, fmt.Errorf("face picture: unexpected type %s", contentType)
	}
	return data, nil
}

// downloadPlayerFace reads a face from the external image service (IMAGE_API_URL).
func downloadPlayerFace(ctx context.Context, address string) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, http.NoBody)
	if err != nil {
		return 0, nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("face picture: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, playerFaceMaxBytes+1))
	return resp.StatusCode, data, err
}
