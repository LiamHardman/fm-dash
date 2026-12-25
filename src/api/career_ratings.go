package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"slices"
	"strconv"
	"time"
)

// The ratings that a player of the managed club had in an earlier month, worked out from that
// month's attributes (attributeProgress) the way an import works out today's. They follow the
// weights and settings of now, so that months compare with each other and with the present.

// progressAttributeCodes are the codes that ratings know the attributes of attributeProgress by.
// The names are those of HISTORY_ATTRIBUTE_KEYS in src/utils/fmSave/attributeHistory.js.
var progressAttributeCodes = map[string]string{
	"aerial_reach": "Aer", "command_of_area": "Cmd", "communication": "Com", "eccentricity": "Ecc",
	"handling": "Han", "kicking": "Kic", "reflexes": "Ref", "rushing_out": "TRO", "punching": "Pun",
	"throwing": "Thr", "one_on_ones": "1v1",

	"crossing": "Cro", "dribbling": "Dri", "finishing": "Fin", "heading": "Hea", "long_shots": "Lon",
	"long_throws": "L Th", "marking": "Mar", "passing": "Pas", "penalty_taking": "Pen",
	"free_kick_taking": "Fre", "tackling": "Tck", "technique": "Tec", "first_touch": "Fir", "corners": "Cor",

	"aggression": "Agg", "anticipation": "Ant", "bravery": "Bra", "vision": "Vis", "decisions": "Dec",
	"determination": "Det", "flair": "Fla", "leadership": "Ldr", "off_the_ball": "OtB",
	"positioning": "Pos", "teamwork": "Tea", "work_rate": "Wor", "composure": "Cmp", "concentration": "Cnt",

	"acceleration": "Acc", "agility": "Agi", "balance": "Bal", "pace": "Pac", "stamina": "Sta",
	"strength": "Str", "jumping_reach": "Jum", "natural_fitness": "Nat",
}

// shownAttributeValue is the 1-20 value the game shows for a stored one, as in
// src/utils/fmSave/layout.js.
func shownAttributeValue(stored int) int { return max(1, (stored+2)/5) }

// PlayerMonthResponse is GET /api/career-history/{datasetID}/{playerUID}/{YYYY-MM}. Its fields
// are named as those of Player, which they take the place of.
type PlayerMonthResponse struct {
	Month                string             `json:"month"`
	NumericAttributes    map[string]int     `json:"numericAttributes"`
	Overall              int                `json:"overall"`
	TotalStats           int                `json:"totalStats"`
	BestRoleOverall      string             `json:"bestRoleOverall"`
	RoleSpecificOveralls []RoleOverallScore `json:"roleSpecificOveralls"`
	OutOfPossessionRoles []RoleOverallScore `json:"outOfPossessionRoles,omitempty"`
	PAC                  int                `json:"pac"`
	SHO                  int                `json:"sho"`
	PAS                  int                `json:"pas"`
	DRI                  int                `json:"dri"`
	DEF                  int                `json:"def"`
	PHY                  int                `json:"phy"`
	GK                   int                `json:"gk"`
	DIV                  int                `json:"div"`
	HAN                  int                `json:"han"`
	REF                  int                `json:"ref"`
	KIC                  int                `json:"kic"`
	SPD                  int                `json:"spd"`
	POS                  int                `json:"pos"`
}

// snapshotOf returns a player's stored attribute values of a month (YYYY-MM), or nil.
func (p *attributeProgress) snapshotOf(uid int64, month string) []int {
	if p == nil {
		return nil
	}
	end, endErr := time.Parse("2006-01", p.End)
	at, err := time.Parse("2006-01", month)
	if endErr != nil || err != nil {
		return nil
	}
	snapshots := p.Players[uid]
	monthsAgo := (end.Year()-at.Year())*12 + int(end.Month()) - int(at.Month())
	i := len(snapshots) - 1 - monthsAgo
	if i < 0 || i >= len(snapshots) {
		return nil
	}
	return snapshots[i]
}

// ratePlayerMonth rates the player on other attribute values, in the positions they have now:
// the save keeps no earlier ones. It leaves player alone.
func ratePlayerMonth(player *Player, attributes []string, values []int, roleSet RoleSet) *Player {
	rated := &Player{
		UID:             player.UID,
		Position:        player.Position,
		ParsedPositions: player.ParsedPositions,
		ShortPositions:  player.ShortPositions,
		PositionGroups:  player.PositionGroups,
	}
	rated.InitAttrs(len(attributes))
	for i, name := range attributes {
		if code, ok := progressAttributeCodes[name]; ok {
			rated.SetAttr(code, shownAttributeValue(values[i]))
		}
	}
	recalculateRatingFields(rated, roleSet)
	rated.TotalStats = CalculateTotalStats(rated)
	return rated
}

func careerHistoryMonthHandler(w http.ResponseWriter, r *http.Request, datasetID, uidText, month string) {
	uid, err := strconv.ParseInt(uidText, 10, 64)
	if err != nil {
		WriteErrorResponse(w, r, "invalid_player_uid", "Invalid player UID", nil, http.StatusBadRequest)
		return
	}
	if !progressMonthPattern.MatchString(month) {
		WriteErrorResponse(w, r, "invalid_month", "Expected a month as YYYY-MM", nil, http.StatusBadRequest)
		return
	}
	h, err := loadCareerHistory(datasetID)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			WriteErrorResponse(w, r, "career_history_not_found", "This dataset has no career history", nil, http.StatusNotFound)
			return
		}
		LogWarn("career-history: load for dataset %s: %v", sanitizeForLogging(datasetID), err)
		WriteErrorResponse(w, r, "career_history_unavailable", "The career history could not be read", nil, http.StatusInternalServerError)
		return
	}
	values := h.Progress.snapshotOf(uid, month)
	if values == nil {
		WriteErrorResponse(w, r, "month_not_found", "The save has no attributes of this player for that month", nil, http.StatusNotFound)
		return
	}
	dataset, err := GetDatasetContext(r.Context(), datasetID)
	if err != nil {
		writeDatasetError(w, r, err, "dataset_not_found", "Dataset not found")
		return
	}
	i := slices.IndexFunc(dataset.Players, func(p Player) bool { return p.UID == uid })
	if i < 0 {
		WriteErrorResponse(w, r, "player_not_found", "Player not found", nil, http.StatusNotFound)
		return
	}
	if err := EnsureConfigInitialized(5 * time.Second); err != nil {
		LogWarn("career-history: rating with default weights: %v", err)
	}
	rated := ratePlayerMonth(&dataset.Players[i], h.Progress.Attributes, values, dataset.RoleSet)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store") // the rating settings can change
	_ = json.NewEncoder(w).Encode(PlayerMonthResponse{
		Month:                month,
		NumericAttributes:    rated.AttrsCopy(),
		Overall:              rated.Overall,
		TotalStats:           rated.TotalStats,
		BestRoleOverall:      rated.BestRoleOverall,
		RoleSpecificOveralls: rated.RoleOverallsCopy(),
		OutOfPossessionRoles: rated.OutOfPossessionRolesCopy(),
		PAC:                  rated.PAC, SHO: rated.SHO, PAS: rated.PAS,
		DRI: rated.DRI, DEF: rated.DEF, PHY: rated.PHY,
		GK: rated.GK, DIV: rated.DIV, HAN: rated.HAN, REF: rated.REF,
		KIC: rated.KIC, SPD: rated.SPD, POS: rated.POS,
	})
}
