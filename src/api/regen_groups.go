package main

import (
	"slices"
	"strings"
)

// Which folders of the regen facepack (REGEN_DIR, or regen/ in S3) can show a player. The folders
// are those of the NewGAN-style pack as it is published, so that installing it is only a copy.

// Positions in ethnicityTerms.
const (
	ethnicityNorthernEuropean = iota
	ethnicityMediterranean
	ethnicityMiddleEastern
	ethnicityAfrican
	ethnicityAsian
	ethnicitySouthEastAsian
	ethnicityPacificIslander
	ethnicityNativeAmerican
	ethnicityNativeAustralian
	ethnicityMixedRace
	ethnicityEastAsian
)

// regenHomes are the nations whose players look at home in a folder, by FIFA code.
var regenHomes = map[string]string{
	// Europe
	"Anglosphere":   "ENG SCO WAL AUS NZL",
	"Ireland":       "IRL NIR",
	"France":        "FRA",
	"Netherlands":   "NED BEL",
	"CentralEurope": "GER AUT SUI LIE LUX",
	"Denmark":       "DEN FRO",
	"Norway":        "NOR",
	"Sweden":        "SWE",
	"Iceland":       "ISL",
	"Finstonia":     "FIN EST",
	"Baltics":       "LTU LVA",
	"Poland":        "POL",
	"WestSlavic":    "CZE SVK",
	"EastSlavic":    "RUS UKR BLR",
	"Hungary":       "HUN",
	"Romania":       "ROU MDA",
	"EastBalkan":    "BGR BUL MKD",
	"WestBalkan":    "SRB CRO BIH MNE SVN",
	"Albania":       "ALB KOS KVX",
	"AlbanianGreek": "GRE CYP",
	"Italia":        "ITA SMR MLT",
	"Spain":         "ESP AND GIB",
	"Portugal":      "POR",
	"Turkish":       "TUR",
	"Caucasus":      "GEO",
	"Armenian":      "ARM",
	"Azerbaijan":    "AZE",
	"Israel":        "ISR",

	// The Americas
	"CaucasianNA":   "USA CAN",
	"Mestizo":       "MEX GUA HON SLV NCA CRC",
	"NorthernSA":    "COL VEN PAN DOM PUR CUB BLZ",
	"IndigenousSA":  "PER BOL ECU",
	"SouthConeSA":   "ARG URU CHI PAR",
	"BrazilMixed":   "BRA",
	"Afrocaribbean": "JAM TRI HAI GUY SUR AIA ANT ARU ATG BAH BER BRB CAY CUW DMA GRN LCA MSR SKN TCA VGB VIN VIR",

	// Africa
	"WestAfrica":     "NGA GHA CIV BEN TOG LBR SLE GUI GNB",
	"SahelianAfrica": "SEN GAM MLI BFA NIG CHA",
	"CentralAfrica":  "CMR GAB CGO COD CTA EQG ANG STP",
	"EastAfrica":     "KEN UGA TAN RWA BDI SSD COM SEY",
	"HornOfAfrica":   "ETH ERI SOM DJI SUD",
	"SouthernAfrica": "RSA ZIM ZAM MWI MOZ BOT NAM LES SWZ MAD",
	"MixedRace":      "CPV",

	// North Africa and Asia
	"Maghreb":      "MAR ALG TUN LBY MTN",
	"Mashriq":      "EGY JOR LBN SYR PLE IRQ",
	"ArabGulf":     "KSA UAE QAT KUW OMA BHR YEM",
	"Iran":         "IRN",
	"Tajikistan":   "TJK AFG",
	"Uzbekistan":   "UZB TKM",
	"CentralAsian": "KAZ KGZ",
	"Mongolia":     "MGL",
	"SouthAsia":    "IND PAK BAN BGD SRI NEP BHU MDV MRI",
	"China":        "CHN TPE HKG MAC",
	"Japan":        "JPN",
	"Korea":        "KOR PRK",
	"Vietnam":      "VIE",
	"MainlandSEA":  "THA LAO CAM MYA",
	"Indonesia":    "IDN TLS",
	"Malaysia":     "MAS BRU",
	"Singapore":    "SGP",
	"Filipino":     "PHI GUM",

	// Oceania
	"PacificIslanders": "ASA COK FIJ NCL PNG SAM SOL TAH TGA VAN",
}

// regenShows are the ethnicities whose players a folder can show.
var regenShows = map[int][]string{
	ethnicityNorthernEuropean: {
		"Anglosphere", "Ireland", "France", "Netherlands", "CentralEurope", "Denmark", "Norway", "Sweden", "Iceland", "Finstonia",
		"Baltics", "Poland", "WestSlavic", "EastSlavic", "Hungary", "Romania", "EastBalkan", "WestBalkan", "Albania", "AlbanianGreek",
		"Italia", "Spain", "Portugal", "Turkish", "Caucasus", "Armenian", "Azerbaijan", "Israel", "CaucasianNA", "SouthConeSA",
	},
	ethnicityMediterranean: {
		"France", "Hungary", "Romania", "EastBalkan", "WestBalkan", "Albania", "AlbanianGreek", "Italia", "Spain", "Portugal", "Turkish",
		"Caucasus", "Armenian", "Azerbaijan", "Israel", "SouthConeSA", "Mestizo", "Maghreb", "Mashriq", "Iran", "Tajikistan", "Uzbekistan",
	},
	ethnicityMiddleEastern: {
		"Turkish", "Caucasus", "Armenian", "Azerbaijan", "Israel", "Maghreb", "Mashriq", "ArabGulf", "Iran", "Tajikistan", "Uzbekistan",
	},
	ethnicityAfrican: {
		"Afrocaribbean", "WestAfrica", "SahelianAfrica", "CentralAfrica", "EastAfrica", "HornOfAfrica", "SouthernAfrica",
	},
	ethnicityAsian:            {"SouthAsia", "Tajikistan", "Uzbekistan", "CentralAsian", "Singapore"},
	ethnicitySouthEastAsian:   {"Vietnam", "MainlandSEA", "Indonesia", "Malaysia", "Singapore", "Filipino"},
	ethnicityPacificIslander:  {"PacificIslanders"},
	ethnicityNativeAmerican:   {"IndigenousSA"},
	ethnicityNativeAustralian: {"PacificIslanders"},
	ethnicityMixedRace:        {"MixedRace", "BrazilMixed", "NorthernSA"},
	ethnicityEastAsian:        {"China", "Japan", "Korea", "Mongolia", "CentralAsian", "Uzbekistan", "Vietnam", "Singapore"},
}

// regenElsewhere are the folders for players whose ethnicity the home folder of their nation does
// not show. Keys are a FIFA code, else a home folder, else "" for everywhere else. The choices
// follow where most families of that background in that country come from.
var regenElsewhere = map[int]map[string]string{
	ethnicityNorthernEuropean: {
		"":            "Anglosphere",
		"BrazilMixed": "SouthConeSA", "NorthernSA": "SouthConeSA", "Mestizo": "SouthConeSA", "IndigenousSA": "SouthConeSA",
		"CentralAsian": "EastSlavic", "Uzbekistan": "EastSlavic", "Tajikistan": "EastSlavic", "Mongolia": "EastSlavic",
		"Maghreb": "France",
	},
	ethnicityMediterranean: {
		"":            "Italia Spain Portugal",
		"BrazilMixed": "Portugal SouthConeSA", "NorthernSA": "Mestizo", "IndigenousSA": "Mestizo", "CaucasianNA": "Mestizo",
		"CentralEurope": "Italia WestBalkan", "EastSlavic": "Caucasus", "CentralAsian": "Caucasus", "ArabGulf": "Mashriq",
	},
	ethnicityMiddleEastern: {
		"":       "Mashriq",
		"France": "Maghreb", "Spain": "Maghreb", "Italia": "Maghreb", "Portugal": "Maghreb", "SahelianAfrica": "Maghreb",
		"Netherlands": "Maghreb Turkish", "CentralEurope": "Turkish Mashriq", "EastBalkan": "Turkish", "EastSlavic": "Caucasus",
		"CentralAsian": "Uzbekistan", "SouthAsia": "Iran", "HornOfAfrica": "ArabGulf", "EastAfrica": "ArabGulf",
	},
	ethnicityAfrican: {
		"":            "WestAfrica",
		"Anglosphere": "WestAfrica Afrocaribbean", "AUS": "EastAfrica", "NZL": "EastAfrica",
		"Netherlands": "Afrocaribbean WestAfrica", "BEL": "CentralAfrica WestAfrica",
		"France": "WestAfrica CentralAfrica", "Portugal": "CentralAfrica WestAfrica",
		"Denmark": "HornOfAfrica WestAfrica", "Norway": "HornOfAfrica WestAfrica", "Sweden": "HornOfAfrica WestAfrica",
		"Finstonia": "HornOfAfrica WestAfrica", "Israel": "HornOfAfrica",
		"CaucasianNA": "Afroamerican", "BrazilMixed": "Afrocaribbean", "NorthernSA": "Afrocaribbean", "Mestizo": "Afrocaribbean",
		"IndigenousSA": "Afrocaribbean", "SouthConeSA": "Afrocaribbean",
		"Maghreb": "SahelianAfrica", "Mashriq": "SahelianAfrica", "ArabGulf": "HornOfAfrica",
	},
	ethnicityAsian: {"": "SouthAsia", "EastSlavic": "CentralAsian", "Mongolia": "CentralAsian", "Iran": "Tajikistan"},
	ethnicitySouthEastAsian: {
		"": "MainlandSEA", "Netherlands": "Indonesia", "CaucasianNA": "Filipino Vietnam", "ArabGulf": "Filipino", "PacificIslanders": "Filipino",
	},
	ethnicityPacificIslander:  {"": "PacificIslanders"},
	ethnicityNativeAmerican:   {"": "IndigenousSA"},
	ethnicityNativeAustralian: {"": "PacificIslanders"},
	ethnicityMixedRace:        {"": "MixedRace", "SouthConeSA": "NorthernSA", "Mestizo": "NorthernSA", "IndigenousSA": "NorthernSA"},
	ethnicityEastAsian: {
		"": "China", "BrazilMixed": "Japan", "IndigenousSA": "Japan China", "CaucasianNA": "China Korea", "EastSlavic": "CentralAsian",
		"Tajikistan": "CentralAsian", "SouthAsia": "MainlandSEA",
	},
}

// regenWomen gives the women's folder (under WF/) that matches a men's one. There are fewer.
var regenWomen = map[string]string{
	"Anglosphere": "England", "Ireland": "England", "France": "France", "Netherlands": "Germany", "CentralEurope": "Germany",
	"Denmark": "Denmark", "Norway": "Norway", "Sweden": "Sweden", "Iceland": "Norway", "Finstonia": "Sweden", "Baltics": "Poland",
	"Poland": "Poland", "WestSlavic": "WestSlavic", "EastSlavic": "EastSlavic", "Hungary": "WestSlavic", "Romania": "Serbia",
	"EastBalkan": "Serbia", "WestBalkan": "Serbia", "Albania": "Serbia", "AlbanianGreek": "Italy", "Italia": "Italy", "Spain": "Spain",
	"Portugal": "Portugal", "Turkish": "Serbia", "Caucasus": "Serbia", "Armenian": "Serbia", "Azerbaijan": "Serbia", "Israel": "Maghreb",
	"CaucasianNA": "CaucasianNA", "Mestizo": "Mexico", "NorthernSA": "BrazilMixed", "IndigenousSA": "Andean", "SouthConeSA": "SouthConeSA",
	"BrazilMixed": "BrazilMixed", "MixedRace": "BrazilMixed", "Afrocaribbean": "African", "Afroamerican": "African",
	"WestAfrica": "African", "SahelianAfrica": "African", "CentralAfrica": "African", "EastAfrica": "African", "HornOfAfrica": "African",
	"SouthernAfrica": "African", "Maghreb": "Maghreb", "Mashriq": "Maghreb", "ArabGulf": "Middle-East", "Iran": "Middle-East",
	"Tajikistan": "Uzbekistan", "Uzbekistan": "Uzbekistan", "CentralAsian": "Kazakhstan", "Mongolia": "Kazakhstan",
	"SouthAsia": "SouthAsia", "China": "China", "Japan": "Japan", "Korea": "Korea", "Vietnam": "Thailand", "MainlandSEA": "Thailand",
	"Indonesia": "Philippines", "Malaysia": "Philippines", "Singapore": "Philippines", "Filipino": "Philippines",
	"PacificIslanders": "Melanesia",
}

// regenWomenOf are the nations that have a women's folder of their own, but not a men's one.
var regenWomenOf = map[string]string{
	"AUS": "Australia", "NZL": "Australia",
	"ASA": "Polynesia", "COK": "Polynesia", "SAM": "Polynesia", "TAH": "Polynesia", "TGA": "Polynesia",
}

const regenWomenPrefix = "WF/"

// regenHome is regenHomes by nation.
var regenHome = func() map[string]string {
	homes := map[string]string{}
	for folder, nations := range regenHomes {
		for _, nation := range strings.Fields(nations) {
			homes[nation] = folder
		}
	}
	return homes
}()

// regenLook is what the choice of a regen face depends on.
type regenLook struct {
	nation       string   // FIFA code
	otherNations []string // FIFA codes
	appearance   Appearance
}

// folders returns the folders with faces that fit the player; none when nothing is known of them.
func (l regenLook) folders() []string {
	men := l.menFolders()
	if gender, ok := l.appearance.get(appearanceGender); !ok || genderTerms[gender].label != "Female" {
		return men
	}
	women := make([]string, 0, len(men))
	for _, folder := range men {
		name := regenWomen[folder]
		if own := regenWomenOf[l.nation]; own != "" && folder == regenHome[l.nation] {
			name = own
		}
		if name = regenWomenPrefix + name; !slices.Contains(women, name) {
			women = append(women, name)
		}
	}
	return women
}

func (l regenLook) menFolders() []string {
	home := regenHome[l.nation]
	ethnicity, known := l.appearance.get(appearanceEthnicity)
	if !known || ethnicity >= len(ethnicityTerms) {
		if home == "" {
			return nil
		}
		return []string{home}
	}
	// A French player of African descent who is also Senegalese looks at home in Senegal.
	for _, nation := range append([]string{l.nation}, l.otherNations...) {
		if folder := regenHome[nation]; slices.Contains(regenShows[ethnicity], folder) {
			return []string{folder}
		}
	}
	for _, key := range []string{l.nation, home} {
		if folders := regenElsewhere[ethnicity][key]; folders != "" {
			return strings.Fields(folders)
		}
	}
	return strings.Fields(regenElsewhere[ethnicity][""])
}

// regenFolders lists every folder that a player can get a face from.
func regenFolders() []string {
	var folders []string
	add := func(names ...string) { folders = append(folders, names...) }
	for folder := range regenHomes {
		add(folder)
	}
	for _, elsewhere := range regenElsewhere {
		for _, names := range elsewhere {
			add(strings.Fields(names)...)
		}
	}
	for _, women := range []map[string]string{regenWomen, regenWomenOf} {
		for _, name := range women {
			add(regenWomenPrefix + name)
		}
	}
	slices.Sort(folders)
	return slices.Compact(folders)
}
