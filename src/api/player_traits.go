package main

import (
	"encoding/json"
	"slices"
	"strings"
)

// Traits are the player traits (preferred moves) of a save, a bit each, as the game stores them.
// 0 means none, or none known: CSV imports and saves imported before the column existed.
type Traits uint64

// traitLabels are the labels of the save export's Traits column (src/utils/fmSave/traits.js), by
// bit. The bits are persisted: do not move a label. "" is a bit that the export leaves out.
var traitLabels = [64]string{
	"Runs with ball down left",
	"Runs with ball down right",
	"Runs with ball through centre",
	"Gets into opposition area",
	"Moves into channels",
	"Gets forward whenever possible",
	"Plays short simple passes",
	"Tries killer balls often",
	"Shoots from distance",
	"Shoots with power",
	"Places shots",
	"Curls ball",
	"Likes to round keeper",
	"Likes to try to beat offside trap",
	"Uses outside of foot",
	"Marks opponent tightly",
	"Winds up opponents",
	"Argues with officials",
	"Plays with back to goal",
	"Comes deep to get ball",
	"Plays one-twos",
	"Likes to lob keeper",
	"Dictates tempo",
	"Attempts overhead kicks",
	"Looks for pass rather than attempting to score",
	"Plays no through balls",
	"Stops play",
	"Knocks ball past opponent",
	"Moves ball to right foot before dribble attempt",
	"Moves ball to left foot before dribble attempt",
	"Dwells on ball",
	"Arrives late in opponents' area",
	"Tries to play way out of trouble",
	"Stays back at all times",
	"Avoids using weaker foot",
	"Tries tricks",
	"Tries long range free kicks",
	"Dives into tackles",
	"Does not dive into tackles",
	"Cuts inside from both wings",
	"Hugs line",
	"Gets crowd going",
	"Tries first time shots",
	"Tries long range passes",
	"Likes ball played into feet",
	"Hits free kicks with power",
	"Likes to beat opponent repeatedly",
	"Likes to switch ball to wide areas",
	"",
	"Plays football for as long as possible",
	"Possesses long flat throw",
	"Runs with ball often",
	"Runs with ball rarely",
	"",
	"Does not move into channels",
	"Plays ball with feet",
	"Refrains from taking long shots",
	"Cuts inside from left wing",
	"Cuts inside from right wing",
	"Crosses early",
	"Brings ball out of defence",
	"Demands to take free kicks",
	"Demands to take penalties",
	"Will retire at top",
}

// parseTraits reads the Traits column: labels joined with ", ". An unknown label is left out.
func parseTraits(cell string) Traits {
	var t Traits
	for label := range strings.SplitSeq(cell, ",") {
		if label = strings.TrimSpace(label); label == "" {
			continue
		}
		if bit := slices.Index(traitLabels[:], label); bit >= 0 {
			t |= 1 << bit
		}
	}
	return t
}

func (t Traits) labels() []string {
	labels := []string{}
	for bit, label := range traitLabels {
		if label != "" && t&(1<<bit) != 0 {
			labels = append(labels, label)
		}
	}
	return labels
}

// MarshalJSON writes the labels.
func (t Traits) MarshalJSON() ([]byte, error) { return json.Marshal(t.labels()) }

// UnmarshalJSON reads what MarshalJSON wrote.
func (t *Traits) UnmarshalJSON(b []byte) error {
	var labels []string
	if err := json.Unmarshal(b, &labels); err != nil {
		return err
	}
	*t = parseTraits(strings.Join(labels, ","))
	return nil
}
