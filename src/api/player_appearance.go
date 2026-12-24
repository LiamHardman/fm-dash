package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Appearance is what a save says a player looks like, packed into one integer so that it costs
// every player 8 bytes and rides in StoredPlayer.ints. 0 means nothing is known, as for CSV
// imports and saves imported before the columns existed. Each part is stored as its value + 1,
// with 0 for absent. The bit layout is persisted: do not move a part.
type Appearance int

type appearancePart struct{ shift, bits int }

var (
	appearanceGender     = appearancePart{0, 2}
	appearanceEthnicity  = appearancePart{2, 5}
	appearanceSkinTone   = appearancePart{7, 5}
	appearanceHairColour = appearancePart{12, 5}
	appearanceHairLength = appearancePart{17, 3}
)

func (a Appearance) get(p appearancePart) (value int, ok bool) {
	v := int(a) >> p.shift & (1<<p.bits - 1)
	return v - 1, v > 0
}

func (a Appearance) with(p appearancePart, value int) Appearance {
	mask := 1<<p.bits - 1
	return Appearance(int(a)&^(mask<<p.shift) | (value+1)&mask<<p.shift)
}

const maxSkinTone = 20 // 0 is the lightest

// The labels of the save export's columns (src/utils/fmSave/appearance.js), and what each means
// in an image prompt. Positions are persisted: append only.
type appearanceTerm struct{ label, prompt string }

var (
	genderTerms    = []appearanceTerm{{"Male", "man"}, {"Female", "woman"}}
	ethnicityTerms = []appearanceTerm{
		{"Northern European", "Northern European"},
		{"Mediterranean/Hispanic", "Mediterranean or Hispanic"},
		{"North African/Middle Eastern", "North African or Middle Eastern"},
		{"African/Caribbean", "Black African or Caribbean"},
		{"Asian", "South or Central Asian"},
		{"South East Asian", "Southeast Asian"},
		{"Pacific Islander", "Pacific Islander"},
		{"Native American", "Indigenous American"},
		{"Native Australian", "Aboriginal Australian"},
		{"Mixed Race", "mixed-race"},
		{"East Asian", "East Asian"},
	}
	hairColourTerms = []appearanceTerm{
		{"Blonde", "blonde"},
		{"Light Blonde", "light blonde"},
		{"Dark Blonde", "dark blonde"},
		{"Light Brown", "light brown"},
		{"Brown", "medium brown"},
		{"Dark Brown", "dark brown"},
		{"Very Dark Brown", "very dark brown"},
		{"Black", "black"},
		{"Jet Black", "jet black"},
		{"Red", "red"},
		{"Ginger", "ginger"},
		{"Auburn", "auburn"},
		{"Grey", "grey"},
		{"Light Grey", "light grey"},
		{"Dark Grey", "dark grey"},
	}
	hairLengthTerms = []appearanceTerm{
		{"Cropped", "very closely cropped"},
		{"Short", "short"},
		{"Medium", "medium-length"},
		{"Long", "long"},
		{"Bald", "bald"},
	}
)

const hairLengthBald = 4

// setAppearanceCell reads one appearance column of a save export. An unknown label is left out.
func (p *Player) setAppearanceCell(header, cell string) {
	set := func(part appearancePart, terms []appearanceTerm) {
		if i := slices.IndexFunc(terms, func(t appearanceTerm) bool { return t.label == cell }); i >= 0 {
			p.Appearance = p.Appearance.with(part, i)
		}
	}
	switch header {
	case "Gender":
		set(appearanceGender, genderTerms)
	case "Ethnicity":
		set(appearanceEthnicity, ethnicityTerms)
	case "Hair Colour":
		set(appearanceHairColour, hairColourTerms)
	case "Hair Length":
		set(appearanceHairLength, hairLengthTerms)
	case "Skin Tone":
		if tone, err := strconv.Atoi(cell); err == nil && tone >= 0 && tone <= maxSkinTone {
			p.Appearance = p.Appearance.with(appearanceSkinTone, tone)
		}
	}
}

func skinTonePrompt(tone int) string {
	switch {
	case tone <= 2:
		return "fair"
	case tone <= 5:
		return "light"
	case tone <= 8:
		return "light olive"
	case tone <= 11:
		return "tan"
	case tone <= 14:
		return "medium brown"
	case tone <= 17:
		return "dark brown"
	default:
		return "very dark brown"
	}
}

// AppearanceLabels is Appearance for people to read. Empty fields are unknown.
type AppearanceLabels struct {
	Gender     string `json:"gender,omitempty"`
	Ethnicity  string `json:"ethnicity,omitempty"`
	SkinTone   string `json:"skinTone,omitempty"`
	HairColour string `json:"hairColour,omitempty"`
	HairLength string `json:"hairLength,omitempty"`
}

func (a Appearance) term(part appearancePart, terms []appearanceTerm) appearanceTerm {
	if i, ok := a.get(part); ok && i < len(terms) {
		return terms[i]
	}
	return appearanceTerm{}
}

func (a Appearance) labels() AppearanceLabels {
	l := AppearanceLabels{
		Gender:     a.term(appearanceGender, genderTerms).label,
		Ethnicity:  a.term(appearanceEthnicity, ethnicityTerms).label,
		HairColour: a.term(appearanceHairColour, hairColourTerms).label,
		HairLength: a.term(appearanceHairLength, hairLengthTerms).label,
	}
	if tone, ok := a.get(appearanceSkinTone); ok {
		prompt := skinTonePrompt(tone)
		l.SkinTone = strings.ToUpper(prompt[:1]) + prompt[1:]
	}
	return l
}

// describe is a's skin and hair as a phrase for an image prompt, "" when neither is known.
func (a Appearance) describe() string {
	var parts []string
	if tone, ok := a.get(appearanceSkinTone); ok {
		parts = append(parts, skinTonePrompt(tone)+" skin")
	}
	colour := a.term(appearanceHairColour, hairColourTerms).prompt
	length := a.term(appearanceHairLength, hairLengthTerms).prompt
	if i, ok := a.get(appearanceHairLength); ok && i == hairLengthBald {
		parts = append(parts, "a completely bald, clean-shaven head")
	} else if colour != "" || length != "" {
		parts = append(parts, strings.TrimSpace(fmt.Sprintf("%s %s", length, colour))+" hair")
	}
	return strings.Join(parts, " and ")
}
