package main

import (
	"context"
	"hash/fnv"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/minio/minio-go/v7"
)

// Regen faces stand in for players without a face of their own, mostly the ones the game
// generates. regen_groups.go decides which folders suit a player.

const (
	regenListings     = 16 // folders listed at once
	regenListAttempts = 3
)

// regenPack is the regen facepack's file names by folder. It is listed in the background, as a
// pack has hundreds of thousands of files: wait for ready before reading the rest.
type regenPack struct {
	ready    chan struct{}
	files    map[string][]string // sorted
	localDir string              // "" when the pack is in S3
}

var regenFaces = &regenPack{ready: make(chan struct{})}

// initRegenCache starts listing the pack in S3 (if configured) or the local directory.
func initRegenCache() {
	pack := &regenPack{ready: make(chan struct{})}
	list := pack.listLocal
	if s3 := underlyingS3Storage(); s3 != nil && s3.client != nil {
		list = s3.listRegenFolder
	} else {
		pack.localDir = getRegenDirectory()
	}
	regenFaces = pack
	go pack.load(regenFolders(), list)
}

// load lists each folder and then marks the pack ready.
func (p *regenPack) load(folders []string, list func(folder string) ([]string, error)) {
	defer close(p.ready)
	start := time.Now()
	lists := make([][]string, len(folders))
	slots := make(chan struct{}, regenListings)
	var wg sync.WaitGroup
	for i, folder := range folders {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			names, err := list(folder)
			if err != nil {
				LogWarn("Could not list the regen faces in %s: %v", folder, err)
			}
			slices.Sort(names)
			lists[i] = names
		})
	}
	wg.Wait()

	p.files = make(map[string][]string, len(folders))
	count := 0
	for i, folder := range folders {
		if len(lists[i]) > 0 {
			p.files[folder] = lists[i]
			count += len(lists[i])
		}
	}
	LogInfo("Regen faces: %d in %d of %d folders, listed in %s", count, len(p.files), len(folders), time.Since(start).Round(time.Millisecond))
}

func isRegenFace(name string) bool { return strings.EqualFold(filepath.Ext(name), ".png") }

// listRegenFolder lists the faces under regen/<folder>/, in the same bucket as the faces.
func (s *S3Storage) listRegenFolder(folder string) (names []string, err error) {
	prefix := "regen/" + folder + "/"
	for attempt := range regenListAttempts {
		time.Sleep(time.Duration(attempt) * time.Second)
		names, err = nil, nil
		for object := range s.client.ListObjects(context.Background(), regenS3Bucket(s), minio.ListObjectsOptions{Prefix: prefix}) {
			if object.Err != nil {
				err = object.Err
				break
			}
			if name := strings.TrimPrefix(object.Key, prefix); isRegenFace(name) {
				names = append(names, name)
			}
		}
		if err == nil {
			return names, nil
		}
	}
	return nil, err
}

func (p *regenPack) listLocal(folder string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(p.localDir, filepath.FromSlash(folder)))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() && isRegenFace(entry.Name()) {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}

// getRegenDirectory returns the local regen directory path.
func getRegenDirectory() string {
	if d := os.Getenv("REGEN_DIR"); d != "" {
		return d
	}
	return "./regen"
}

// regenS3Bucket returns the S3 bucket to use for regen images (same as faces).
func regenS3Bucket(s3 *S3Storage) string {
	if b := os.Getenv("S3_FACES_BUCKET"); b != "" {
		return b
	}
	return s3.bucketName
}

// pick returns the player's face in the given folders: always the same one while the pack does not
// change, and different ones for players generated together, who have consecutive UIDs.
func (p *regenPack) pick(uid string, folders []string) (folder, name string, ok bool) {
	total := 0
	for _, folder := range folders {
		total += len(p.files[folder])
	}
	if total == 0 {
		return "", "", false
	}
	number, err := strconv.ParseUint(uid, 10, 64)
	if err != nil {
		h := fnv.New64a()
		_, _ = h.Write([]byte(uid))
		number = h.Sum64()
	}
	index := int(number % uint64(total))
	for _, folder := range folders {
		files := p.files[folder]
		if index < len(files) {
			return folder, files[index], true
		}
		index -= len(files)
	}
	return "", "", false
}

// regenLookOf reads what the Dataset says of the player's looks. Without the Dataset or the player,
// only the nation is known.
func regenLookOf(ctx context.Context, datasetID, uid, nation string) regenLook {
	look := regenLook{nation: strings.ToUpper(nation)}
	id, err := strconv.ParseInt(uid, 10, 64)
	if datasetID == "" || err != nil {
		return look
	}
	players, _, err := GetPlayerDataContext(ctx, datasetID)
	if err != nil {
		logWarn(ctx, "No Dataset to choose a regen face from", "error", err)
		return look
	}
	var p *Player
	for i := range players {
		if players[i].UID == id {
			p = &players[i]
			break
		}
	}
	if p == nil {
		return look
	}
	look.appearance = p.Appearance
	if code := p.NationalityFIFACode(); code != "" {
		look.nation = code
	}
	for _, name := range p.SecondNationalities() {
		if code := fifaCodeOf[name]; code != "" {
			look.otherNations = append(look.otherNations, code)
		}
	}
	return look
}

// fifaCodeOf is FifaCountryCodes by name.
var fifaCodeOf = func() map[string]string {
	codes := make(map[string]string, len(FifaCountryCodes))
	for code, name := range FifaCountryCodes {
		if regenHome[code] != "" {
			codes[name] = code
		}
	}
	return codes
}()

// serveRegenFace writes a regen face that suits the player. It writes nothing if it returns false.
func serveRegenFace(ctx context.Context, w http.ResponseWriter, r *http.Request, uid string, look regenLook) bool {
	pack := regenFaces
	select {
	case <-pack.ready:
	case <-ctx.Done():
		return false
	}
	folder, name, ok := pack.pick(uid, look.folders())
	if !ok {
		return false
	}
	if pack.localDir != "" {
		http.ServeFile(w, r, filepath.Join(pack.localDir, filepath.FromSlash(folder), name))
		return true
	}
	s3 := underlyingS3Storage()
	if s3 == nil {
		return false
	}
	if err := s3.getRegenImage(ctx, folder, name, w); err != nil {
		logWarn(ctx, "Failed to serve a regen face from S3", "folder", folder, "file", name, "error", err)
		return false
	}
	return true
}
