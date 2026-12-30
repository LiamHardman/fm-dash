package main

import (
	"context"
	"encoding/json"
	"maps"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"go.opentelemetry.io/otel/attribute"
)

// Deterministic star ratings — ticket 06 of the Scout Report map
// (.scratch/scout-report/issues/06-star-rating-scaling-formula.md). Pure Go, no LLM call,
// so this is served by its own fast GET endpoint (ticket 04) rather than bundled into the
// LLM response — the frontend fires it the instant the tab opens, and again on every
// position-selector change, independent of the "Regenerate" button that gates the LLM call.

// starGrades is the number of steps on the star scale: ten half stars in silver, then ten in
// gold. Stars are sent as one number from 0.5 to 10, where anything above 5 is gold: 5 is five
// silver stars and 5.5 is half a gold star. 0 means not rated.
const starGrades = 20

// starFloor is the share of the benchmark's CA at which the scale starts. CA in a professional
// squad never gets near 0, so a scale from 0 would give even its worst players half the stars.
const starFloor = 0.5

// computeStars rates a CA against the best CA of the players it is compared with. The grades are
// spread evenly from starFloor to the benchmark, so gold starts just above 75% of the benchmark.
func computeStars(subjectCA, benchmarkCA int) float64 {
	if subjectCA == 0 {
		return 0
	}
	if benchmarkCA == 0 {
		return starGrades / 2 // nobody to compare with
	}
	share := float64(subjectCA) / float64(benchmarkCA)
	return starsOfGrade((share - starFloor) / (1 - starFloor) * starGrades)
}

func starsOfGrade(grade float64) float64 {
	return min(max(math.Round(grade), 1), starGrades) / 2
}

// divisionMidGrade is the grade of a typical club's best player in a position: two gold stars.
const divisionMidGrade = 14

// divisionFloor is the share of that player's CA at which the division scale starts. It is higher
// than starFloor because he is a lower benchmark than the best player of all.
const divisionFloor = 0.6

// computeDivisionStars rates a CA against the best player of each club. Their median gets two gold
// stars and the best of them five, so one outstanding player doesn't pull the others down. Grades
// are spread evenly from divisionFloor to the median, and from there to the best.
func computeDivisionStars(subjectCA int, clubBests []int) float64 {
	if len(clubBests) == 0 {
		return computeStars(subjectCA, 0)
	}
	best := slices.Max(clubBests)
	if len(clubBests) == 1 || subjectCA == 0 {
		return computeStars(subjectCA, best) // one club has no typical level
	}
	sorted := slices.Sorted(slices.Values(clubBests))
	n := len(sorted)
	median := float64(sorted[(n-1)/2]+sorted[n/2]) / 2
	ca := float64(subjectCA)
	switch {
	case subjectCA >= best:
		return starsOfGrade(starGrades)
	case ca > median:
		return starsOfGrade(divisionMidGrade + (ca-median)/(float64(best)-median)*(starGrades-divisionMidGrade))
	default:
		return starsOfGrade((ca/median - divisionFloor) / (1 - divisionFloor) * divisionMidGrade)
	}
}

func playsAt(p *Player, position string) bool {
	return slices.ContainsFunc(p.ShortPositions(), func(pos string) bool { return strings.EqualFold(pos, position) })
}

// divisionClubBests is the best CA in the position at each club of subject's division, subject
// included. Clubs without such a player are left out. Where only subject plays there, it is each
// club's best CA in any position, as in benchmarkCA.
func divisionClubBests(players []Player, subject *Player, position string) []int {
	inDivision := func(p *Player) bool { return p.Division() == subject.Division() }
	if subject.SaveCA() == 0 {
		// Outside save imports, a loaned player's row can have another Division than the club's.
		clubs := newClubMetadata(players)
		inDivision = func(p *Player) bool {
			division, _ := clubs.of(p)
			return division == subject.Division()
		}
	}
	atPosition, anywhere := map[string]int{}, map[string]int{}
	hasRival := false
	for i := range players {
		p := &players[i]
		if p.CA() == 0 || !inDivision(p) {
			continue
		}
		anywhere[p.Club()] = max(anywhere[p.Club()], p.CA())
		if playsAt(p, position) {
			atPosition[p.Club()] = max(atPosition[p.Club()], p.CA())
			hasRival = hasRival || p.UID != subject.UID
		}
	}
	if !hasRival {
		atPosition = anywhere
	}
	return slices.Collect(maps.Values(atPosition))
}

// benchmarkCA is the best CA among the other players in scope who play the position. Where nobody
// else plays there, it is the best CA in scope: a lone player isn't good for lack of rivals.
func benchmarkCA(players []Player, subjectUID int64, position string, inScope func(*Player) bool) int {
	atPosition, anywhere := 0, 0
	for i := range players {
		p := &players[i]
		if p.UID == subjectUID || !inScope(p) {
			continue
		}
		anywhere = max(anywhere, p.CA())
		if playsAt(p, position) {
			atPosition = max(atPosition, p.CA())
		}
	}
	if atPosition > 0 {
		return atPosition
	}
	return anywhere
}

// scoutReportStars computes both scopes for a given subject player. squadClub is the
// managed team's own club (not necessarily the subject's own club, since the subject may
// be an external transfer target being compared against the manager's own squad).
func scoutReportStars(players []Player, subject *Player, position, squadClub string) (squadStars, divisionStars float64) {
	squad := benchmarkCA(players, subject.UID, position, func(p *Player) bool { return p.Club() == squadClub })
	return computeStars(subject.CA(), squad), computeDivisionStars(subject.CA(), divisionClubBests(players, subject, position))
}

// savedReportStars returns a function that rates players of a dataset as of now. Saved reports
// use it instead of the stars stored with them, which may be on an older scale. Without the
// dataset, a managed team or the player, the stars are 0.
func savedReportStars(ctx context.Context, datasetID string) func(playerUID int64, position string) (squadStars, divisionStars float64) {
	unrated := func(int64, string) (float64, float64) { return 0, 0 }
	managedTeam, err := loadManagedTeam(datasetID)
	if err != nil {
		return unrated
	}
	players, _, err := GetPlayerDataContext(ctx, datasetID)
	if err != nil {
		return unrated
	}
	return func(playerUID int64, position string) (float64, float64) {
		i := slices.IndexFunc(players, func(p Player) bool { return p.UID == playerUID })
		if i < 0 {
			return 0, 0
		}
		return scoutReportStars(players, &players[i], position, managedTeam.Club)
	}
}

func filterByClub(players []Player, club string) []Player {
	out := make([]Player, 0, len(players))
	for _, p := range players {
		if p.Club() == club {
			out = append(out, p)
		}
	}
	return out
}

type scoutReportStarsResponse struct {
	SquadStars    float64 `json:"squadStars"`
	DivisionStars float64 `json:"divisionStars"`
}

// scoutReportStarsHandler serves GET /api/scout-report-stars/{datasetId}?playerUid=&position=
func scoutReportStarsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		WriteErrorResponse(w, r, "method_not_allowed", "Only GET method is allowed", nil, http.StatusMethodNotAllowed)
		return
	}

	datasetID := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/scout-report-stars/"), "/")
	if datasetID == "" {
		WriteErrorResponse(w, r, "invalid_dataset_id", "Dataset ID is missing in the request path", nil, http.StatusBadRequest)
		return
	}

	playerUIDStr := r.URL.Query().Get("playerUid")
	position := r.URL.Query().Get("position")
	if playerUIDStr == "" || position == "" {
		WriteErrorResponse(w, r, "missing_params", "playerUid and position are both required", nil, http.StatusBadRequest)
		return
	}
	playerUID, err := strconv.ParseInt(playerUIDStr, 10, 64)
	if err != nil {
		WriteErrorResponse(w, r, "invalid_player_uid", "playerUid must be an integer", nil, http.StatusBadRequest)
		return
	}

	players, _, err := GetPlayerDataContext(r.Context(), datasetID)
	if err != nil {
		writeDatasetError(w, r, err, "dataset_not_found", "Dataset not found")
		return
	}

	var subject *Player
	for i := range players {
		if players[i].UID == playerUID {
			subject = &players[i]
			break
		}
	}
	if subject == nil {
		WriteErrorResponse(w, r, "player_not_found", "Player not found in dataset", nil, http.StatusNotFound)
		return
	}

	managedTeam, err := loadManagedTeam(datasetID)
	if err != nil {
		WriteErrorResponse(w, r, "managed_team_not_set", "Set your managed team before generating a Scout Report", nil, http.StatusBadRequest)
		return
	}

	squadStars, divisionStars := scoutReportStars(players, subject, position, managedTeam.Club)
	RecordScoutReportSubjectStars(r.Context(), squadStars, divisionStars)
	SetSpanAttributes(r.Context(),
		attribute.Int64("fm24.scout_report.subject_uid", playerUID),
		attribute.String("fm24.scout_report.position", position),
		attribute.Float64("fm24.scout_report.subject_squad_stars", squadStars),
		attribute.Float64("fm24.scout_report.subject_division_stars", divisionStars),
	)

	setCORSHeaders(w, r)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(scoutReportStarsResponse{SquadStars: squadStars, DivisionStars: divisionStars}); err != nil {
		LogWarn("scout-report-stars: failed to encode response: %v", err)
	}
}

// loadManagedTeam reads the managed team for a dataset, or returns an error if unset —
// shared by the stars endpoint and the LLM-backed scout-report endpoint.
func loadManagedTeam(datasetID string) (*ManagedTeam, error) {
	if configStorage == nil {
		return nil, http.ErrNoLocation
	}
	data, err := configStorage.RetrieveConfig(managedTeamStorageKey(datasetID))
	if err != nil {
		return nil, err
	}
	var team ManagedTeam
	if err := json.Unmarshal(data, &team); err != nil {
		return nil, err
	}
	return &team, nil
}
