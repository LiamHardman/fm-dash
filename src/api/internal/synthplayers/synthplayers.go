// Package synthplayers generates a deterministic, FM27-shaped player export for tests.
//
// The output has the column set and value formats of the CSV the save import worker builds
// (src/utils/fmSave/exportCsv.js): ';'-separated, 121 columns, 1–20 attributes, "£469.1M"
// values, "£16.8K p/w" wages, per-90 stats with two decimals, "-" ratings, "22 (1)" apps,
// float-artefact decimals in Mins/Gl. Each column's empty rate and range follow a profile of a
// real FM27 save, but every name and value is synthetic.
//
// A small share of players carries masked attribute ranges ("8-12"), as HTML exports from a
// scouted view do, so tests also see that exception class.
package synthplayers

import (
	"bufio"
	"fmt"
	"io"
	"math/rand/v2"
	"strconv"
	"strings"
)

// Headers is the export's column order.
var Headers = []string{
	"Player", "Nationality", "Nation", "Club", "Division", "Position", "Based In", "Age", "DoB",
	"Transfer Value", "Wage", "Unique ID", "Left Foot", "Right Foot", "Personality", "Media Handling",
	// Technical, mental, physical (1–20).
	"Corners", "Crossing", "Dribbling", "Finishing", "First Touch", "Free Kick Taking", "Heading",
	"Long Shots", "Long Throws", "Marking", "Passing", "Penalty Taking", "Tackling", "Technique",
	"Aggression", "Anticipation", "Bravery", "Composure", "Concentration", "Decisions",
	"Determination", "Flair", "Leadership", "Off The Ball", "Positioning", "Team Work", "Vision",
	"Work Rate", "Acceleration", "Agility", "Balance", "Jumping Reach", "Natural Fitness", "Pace",
	"Stamina", "Strength",
	// Goalkeeping (1–20).
	"Aerial Reach", "Command Of Area", "Communication", "Eccentricity", "Handling", "Kicking",
	"One On Ones", "Punching", "Reflexes", "Rushing Out (Tendency)", "Throwing",
	// Season statistics.
	"Pas %", "Sv %", "Ps A/90", "Asts/90", "Tck R", "Tck/90", "Cr C/A", "Fouls Against", "Cln/90",
	"Clean Sheets", "Shot/90", "Ch C/90", "Cr C/90", "Rating", "Apps", "Minutes", "Hdrs W/90",
	"Crs A/90", "Average Rating Club", "Drb/90", "KP/90", "xGP/90", "K Tck/90", "Clr/90", "Blk/90",
	"Poss Won/90", "Int/90", "Pres A/90", "Pres C/90", "ShT/90", "Poss Lost/90", "Pr passes/90",
	"Dist/90", "Ps C/90", "Con/90", "Saves/90", "NP-xG/90", "xG/90", "xA/90",
	"Goals per 90 minutes", "Mins/Gl", "Conv %",
	// Ability and hidden attributes.
	"CA", "PA", "Consistency", "Dirtiness", "Important Matches", "Injury Proneness", "Versatility",
	"Adaptability", "Ambition", "Controversy", "Loyalty", "Pressure", "Professionalism",
	"Sportsmanship", "Temperament",
	"Inf", "Contract End", "Contract Days", "Condition %", "Sharpness %", "Team Slot",
}

// A stat column: kind and range. Columns flagged sparse are empty for the ≈12% of players
// with no detailed match data.
type stat struct {
	kind   byte // 'p' percent with sign, 'i' integer, '2' two decimals, 'r' rating ("-" or 2dp), 'a' apps, 'm' mins/goal
	max    float64
	min    float64
	sparse bool
}

var stats = map[string]stat{
	"Pas %": {kind: 'p', max: 100}, "Sv %": {kind: 'i', max: 100, sparse: true},
	"Ps A/90": {kind: '2', max: 90}, "Asts/90": {kind: '2', max: 1.5}, "Tck R": {kind: 'i', max: 100},
	"Tck/90": {kind: '2', max: 6}, "Cr C/A": {kind: 'i', max: 100, sparse: true},
	"Fouls Against": {kind: 'i', max: 60}, "Cln/90": {kind: '2', max: 1}, "Clean Sheets": {kind: 'i', max: 18},
	"Shot/90": {kind: '2', max: 6}, "Ch C/90": {kind: '2', max: 2, sparse: true},
	"Cr C/90": {kind: '2', max: 4, sparse: true}, "Rating": {kind: 'r'}, "Apps": {kind: 'a'},
	"Minutes": {kind: 'i', max: 4345}, "Hdrs W/90": {kind: '2', max: 8, sparse: true},
	"Crs A/90": {kind: '2', max: 12, sparse: true}, "Average Rating Club": {kind: 'r'},
	"Drb/90": {kind: '2', max: 6, sparse: true}, "KP/90": {kind: '2', max: 4, sparse: true},
	"xGP/90": {kind: '2', min: -1.5, max: 1.5, sparse: true}, "K Tck/90": {kind: '2', max: 1.2, sparse: true},
	"Clr/90": {kind: '2', max: 6, sparse: true}, "Blk/90": {kind: '2', max: 2, sparse: true},
	"Poss Won/90": {kind: '2', max: 15, sparse: true}, "Int/90": {kind: '2', max: 5, sparse: true},
	"Pres A/90": {kind: '2', max: 12, sparse: true}, "Pres C/90": {kind: '2', max: 4, sparse: true},
	"ShT/90": {kind: '2', max: 3}, "Poss Lost/90": {kind: '2', max: 20, sparse: true},
	"Pr passes/90": {kind: '2', max: 12, sparse: true}, "Dist/90": {kind: '2', max: 13, sparse: true},
	"Ps C/90": {kind: '2', max: 80}, "Con/90": {kind: '2', max: 3}, "Saves/90": {kind: 'i', max: 6, sparse: true},
	"NP-xG/90": {kind: '2', max: 1}, "xG/90": {kind: '2', max: 1}, "xA/90": {kind: '2', max: 0.6},
	"Goals per 90 minutes": {kind: '2', max: 1.2}, "Mins/Gl": {kind: 'm'}, "Conv %": {kind: 'p', max: 40},
}

var (
	positions = []string{
		"GK", "D (C)", "D (R)", "D (L)", "D (RC)", "D (LC)", "D (RLC)", "WB (R)", "WB (L)", "DM",
		"M (C)", "M (R)", "M (L)", "M (RL)", "AM (C)", "AM (R)", "AM (L)", "AM (RLC)", "ST (C)",
		"D (C), DM", "D/WB (R)", "D/WB (L)", "DM, M (C)", "M/AM (R)", "M/AM (L)", "AM (C), ST (C)",
		"AM (RL), ST (C)", "M (C), AM (C)",
	}
	personalities = []string{"Balanced", "Fairly Determined", "Resolute", "Professional",
		"Light-Hearted", "Model Citizen", "Spineless", "Driven", "Fairly Ambitious", "Unambitious"}
	media = []string{"Evasive", "Media-friendly", "Reserved", "Confrontational", "Outspoken, Evasive",
		"Short-tempered, Media-friendly", "Volatile"}
	syllables = []string{"ka", "lo", "ren", "mi", "do", "sa", "vic", "tor", "an", "el", "ri", "co",
		"ma", "lu", "ber", "nik", "os", "ta", "ve", "jo", "han", "is", "ur", "ge"}
	inf = []string{"Wnt", "Inj", "Ret", "Unh", "Lst", "Wnt, Inj"}
)

func name(r *rand.Rand, parts int) string {
	words := make([]string, parts)
	for p := range words {
		var w strings.Builder
		for range 2 + r.IntN(2) {
			w.WriteString(syllables[r.IntN(len(syllables))])
		}
		s := w.String()
		words[p] = strings.ToUpper(s[:1]) + s[1:]
	}
	return strings.Join(words, " ")
}

func money(r *rand.Rand, scale float64) string {
	v := scale * r.ExpFloat64()
	switch {
	case v >= 1e6:
		return "£" + strconv.FormatFloat(v/1e6, 'f', 1, 64) + "M"
	case v >= 1e3:
		return "£" + strconv.FormatFloat(v/1e3, 'f', 1, 64) + "K"
	default:
		return "£" + strconv.Itoa(int(v))
	}
}

// Generate writes a header and n players, deterministically for a given seed.
func Generate(w io.Writer, n int, seed uint64) error {
	r := rand.New(rand.NewPCG(seed, 0x5eed))
	bw := bufio.NewWriterSize(w, 1<<16) // keeps the first write error for Flush to return
	_, _ = bw.WriteString(strings.Join(Headers, ";"))
	_ = bw.WriteByte('\n')
	cells := make([]string, len(Headers))
	for i := range n {
		ability := 1 + r.IntN(20)
		attr := func() string {
			v := ability + r.IntN(9) - 4
			v = min(max(v, 1), 20)
			return strconv.Itoa(v)
		}
		masked := r.IntN(50) == 0 // ≈2% of players come from a scouted (masked) view
		noDetail := r.IntN(100) < 12
		played := r.IntN(100) < 34
		contractYears := 0
		for j, h := range Headers {
			var v string
			switch h {
			case "Player":
				v = name(r, 1+r.IntN(2))
			case "Nationality":
				if r.IntN(100) == 0 {
					v = name(r, 1)
				}
			case "Nation":
				if r.IntN(100) > 0 {
					v = strings.ToUpper(syllables[r.IntN(len(syllables))] + syllables[r.IntN(len(syllables))])[:3]
				}
			case "Club":
				if r.IntN(100) >= 6 {
					v = name(r, 1+r.IntN(2))
				}
			case "Division":
				if r.IntN(100) >= 59 {
					v = "Division " + strconv.Itoa(1+r.IntN(400))
				}
			case "Position":
				v = positions[r.IntN(len(positions))]
			case "Based In":
				if r.IntN(100) >= 6 {
					v = name(r, 1)
				}
			case "Age":
				v = strconv.Itoa(15 + r.IntN(25))
			case "DoB":
				v = fmt.Sprintf("%d/%d/%d", 1+r.IntN(28), 1+r.IntN(12), 1986+r.IntN(25))
			case "Transfer Value":
				if r.IntN(100) >= 42 {
					v = money(r, 400_000)
				}
			case "Wage":
				if r.IntN(100) >= 4 {
					v = money(r, 4_000) + " p/w"
				}
			case "Unique ID":
				v = strconv.Itoa(147781 + i*17 + r.IntN(17))
			case "Left Foot", "Right Foot":
				v = strconv.Itoa(1 + r.IntN(20))
			case "Personality":
				v = personalities[r.IntN(len(personalities))]
			case "Media Handling":
				v = media[r.IntN(len(media))]
			case "CA":
				v = strconv.Itoa(1 + ability*9 + r.IntN(18))
			case "PA":
				v = strconv.Itoa(min(199, 1+ability*9+r.IntN(30)))
			case "Inf":
				if r.IntN(100) >= 92 {
					v = inf[r.IntN(len(inf))]
				}
			case "Contract End":
				contractYears = r.IntN(5)
				v = strconv.Itoa(2049+contractYears) + "-06-30"
			case "Contract Days":
				v = strconv.Itoa(378 + 365*contractYears)
			case "Condition %", "Sharpness %":
				v = strconv.Itoa(70 + r.IntN(31))
			case "Team Slot":
				v = strconv.Itoa(1 + r.IntN(3))
			default:
				s, isStat := stats[h]
				if !isStat {
					v = attr()
					if masked && r.IntN(3) == 0 {
						lo, _ := strconv.Atoi(v)
						lo = max(1, lo-2)
						v = strconv.Itoa(lo) + "-" + strconv.Itoa(min(20, lo+4))
					}
					break
				}
				if s.sparse && noDetail {
					break
				}
				switch s.kind {
				case 'p':
					v = strconv.Itoa(int(s.max*r.Float64())) + "%"
				case 'i':
					v = strconv.Itoa(int(s.max * r.Float64()))
				case '2':
					v = strconv.FormatFloat(s.min+(s.max-s.min)*r.Float64()*r.Float64(), 'f', 2, 64)
				case 'r':
					if played {
						v = strconv.FormatFloat(5.5+2.5*r.Float64(), 'f', 2, 64)
					} else {
						v = "-"
					}
				case 'a':
					if r.IntN(100) < 11 {
						v = fmt.Sprintf("%d (%d)", r.IntN(40), 1+r.IntN(12))
					} else {
						v = strconv.Itoa(r.IntN(50))
					}
				case 'm':
					switch k := r.IntN(100); {
					case k < 96:
						v = strconv.Itoa(r.IntN(3694))
					case k < 98:
						v = strconv.FormatFloat(float64(r.IntN(3694))+r.Float64(), 'f', 1, 64)
					default:
						v = strconv.FormatFloat(float64(r.IntN(3694))/float64(3+r.IntN(9)), 'f', 12, 64)
					}
				}
			}
			cells[j] = v
		}
		_, _ = bw.WriteString(strings.Join(cells, ";"))
		_ = bw.WriteByte('\n')
	}
	return bw.Flush()
}
