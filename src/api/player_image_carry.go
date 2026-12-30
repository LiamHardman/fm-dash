package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/google/uuid"
)

// Carrying dynamic images over to a newer import of the same save. Every import is a new Dataset,
// so an import records the Datasets its images may come from, and a player without an image of
// their own shows the newest one found there.
//
// A save has no ID of its own, and its name is not a secret. The upload therefore lists the
// Datasets that the browser already knows (previousDatasets), and only those are considered:
// matching names across the whole server could show one user's images to another.

// The most earlier Datasets an upload may offer.
const maxPreviousDatasets = 20

func playerImageSourcesKey(datasetID string) string {
	return playerImageKeyPrefix + datasetID + "/sources.json"
}

// playerImageUsedKey exists once a Dataset has had an image generated.
func playerImageUsedKey(datasetID string) string {
	return playerImageKeyPrefix + datasetID + "/used.json"
}

// parsePreviousDatasets reads the comma-separated previousDatasets field, ignoring what isn't an ID.
func parsePreviousDatasets(raw string) []string {
	var ids []string
	for id := range strings.SplitSeq(raw, ",") {
		if parsed, err := uuid.Parse(strings.TrimSpace(id)); err == nil && len(ids) < maxPreviousDatasets {
			ids = append(ids, parsed.String())
		}
	}
	return ids
}

var saveVersionSuffix = regexp.MustCompile(`(\s*\(v\d+\))+$`)

// baseSaveName is the save's name without the "(v02)" the game gives its rolling backups.
func baseSaveName(name string) string {
	return strings.ToLower(saveVersionSuffix.ReplaceAllString(name, ""))
}

// linkPlayerImages records the Datasets that datasetID's images may come from: the latest earlier
// version of the same save among the offered ones, then that one's own sources. It does nothing
// when they are recorded already, as after the first phase of a two-phase import.
func linkPlayerImages(ctx context.Context, datasetID string, options *uploadOptions) {
	save := options.saveContext
	if configStorage == nil || save == nil || save.SaveName == "" || save.GameDate == "" || len(options.previousDatasets) == 0 {
		return
	}
	if sources, err := playerImageSources(datasetID); err != nil || len(sources) > 0 {
		return
	}
	previous, previousDate := "", ""
	for _, id := range options.previousDatasets {
		if id == datasetID {
			continue
		}
		c := getSaveContext(id)
		if c == nil || c.GameDate == "" || baseSaveName(c.SaveName) != baseSaveName(save.SaveName) {
			continue
		}
		// ISO dates sort as text. The browser lists its newest import first, which wins a tie.
		if c.GameDate <= save.GameDate && c.GameDate > previousDate {
			previous, previousDate = id, c.GameDate
		}
	}
	if previous == "" {
		return
	}
	// The previous Dataset always stays: it may still get an image. Older ones stay only if they
	// have any, so the list doesn't grow with every import.
	sources := []string{previous}
	older, err := playerImageSources(previous)
	if err != nil {
		logWarn(ctx, "Could not read the earlier player image sources", "dataset_id", previous, "error", err.Error())
	}
	for _, id := range older {
		if id == datasetID {
			continue
		}
		if _, err := configStorage.RetrieveConfig(playerImageUsedKey(id)); !errors.Is(err, os.ErrNotExist) {
			sources = append(sources, id)
		}
	}
	data, err := json.Marshal(sources)
	if err == nil {
		err = configStorage.StoreConfig(playerImageSourcesKey(datasetID), data)
	}
	if err != nil {
		logWarn(ctx, "Could not link the earlier player images", "dataset_id", datasetID, "error", err.Error())
	}
}

func playerImageSources(datasetID string) ([]string, error) {
	data, err := configStorage.RetrieveConfig(playerImageSourcesKey(datasetID))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var sources []string
	return sources, json.Unmarshal(data, &sources)
}

// findPlayerImage returns the player's image in this Dataset, else the newest one carried over
// from an earlier version of the save, else nil. A carried one keeps its own DatasetID.
func findPlayerImage(datasetID string, p *Player) (*PlayerImage, error) {
	if configStorage == nil {
		return nil, http.ErrNoLocation
	}
	if img, err := loadPlayerImage(datasetID, p.UID); err != nil || img != nil {
		return img, err
	}
	sources, err := playerImageSources(datasetID)
	if err != nil {
		return nil, err
	}
	return findCarriedPlayerImage(sources, p)
}

// findCarriedPlayerImage returns the player's image in the first of the sources that has one.
func findCarriedPlayerImage(sources []string, p *Player) (*PlayerImage, error) {
	images, errs := make([]*PlayerImage, len(sources)), make([]error, len(sources))
	var wg sync.WaitGroup
	for i, id := range sources {
		wg.Go(func() { images[i], errs[i] = loadPlayerImage(id, p.UID) })
	}
	wg.Wait()
	// An unreadable source is an error, not "no image": the user could pay for a second one.
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	for _, img := range images {
		if img != nil && img.shows(p) {
			return img, nil
		}
	}
	return nil, nil
}

// shows reports whether an image from another Dataset is of this player. The UID alone does not
// say so: another career under the same save name gives its own generated players the same UIDs.
func (img *PlayerImage) shows(p *Player) bool {
	same := func(a, b string) bool { return a == "" || b == "" || a == b }
	looks, age := p.Appearance.labels(), playerAge(p)
	return img.PlayerName == p.Name &&
		same(img.Appearance.Ethnicity, looks.Ethnicity) &&
		same(img.Appearance.SkinTone, looks.SkinTone) &&
		(age == 0 || img.Age <= age)
}

// playerAge is 0 when the Dataset doesn't give one.
func playerAge(p *Player) int {
	age, err := strconv.Atoi(p.Age())
	if err != nil {
		return 0
	}
	return max(age, 0)
}
