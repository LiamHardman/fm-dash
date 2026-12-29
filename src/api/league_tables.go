package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"
)

// A save import's league tables: the current table of every league that is active in the save,
// decoded by the browser parser (src/utils/fmSave/leagueTables.js). The upload carries them as
// the leagueTables form field; they are kept beside the Dataset in config storage (like the Save
// context) and served by GET /api/league-tables/{datasetID}.

const (
	leagueTablesKeyPrefix   = "league-tables/"
	leagueTablesVersion     = 1
	maxLeagueTablesBytes    = 2 << 20 // about 70 KB with 14 nations active
	maxLeagueTables         = 500
	maxLeagueTablePhases    = 10
	maxLeagueTableTeams     = 64 // in a table; MAX_TEAMS in leagueTables.js
	leagueTableRecordFields = 7
)

// LeagueTableRecord is played, won, drawn, lost, goals for, goals against and points.
type LeagueTableRecord []int

// LeagueTableRow is one team of a table. Points can differ from what the results give: they have
// deductions, and points carried over from an earlier phase.
type LeagueTableRow struct {
	Club     string            `json:"club"`
	Reserves bool              `json:"reserves,omitempty"` // not the club's first team
	All      LeagueTableRecord `json:"all"`
	Home     LeagueTableRecord `json:"home"`
	Away     LeagueTableRecord `json:"away"`
}

// LeagueTables is a league's season so far. Most have one phase of one table; a league that splits
// has a later phase with a table for each group.
type LeagueTables struct {
	ID      int64                `json:"id"` // the competition's id in the game's database
	Name    string               `json:"name"`
	Country string               `json:"country"`
	Women   bool                 `json:"women,omitempty"`
	Phases  [][][]LeagueTableRow `json:"phases"`
}

// LeagueTablesDocument is the JSON of GET /api/league-tables/{datasetID}, and of the upload.
type LeagueTablesDocument struct {
	Version int            `json:"version"`
	Leagues []LeagueTables `json:"leagues"`
}

func leagueTablesStorageKey(datasetID string) string {
	return fmt.Sprintf("%s%s.json", leagueTablesKeyPrefix, datasetID)
}

func (r LeagueTableRecord) valid() bool {
	if len(r) != leagueTableRecordFields {
		return false
	}
	for _, n := range r[:leagueTableRecordFields-1] {
		if n < 0 {
			return false
		}
	}
	return r[0] == r[1]+r[2]+r[3]
}

func (l *LeagueTables) clean() error {
	l.Name, l.Country = cleanSaveText(l.Name), cleanSaveText(l.Country)
	if l.Name == "" {
		return errors.New("a league has no name")
	}
	if len(l.Phases) == 0 || len(l.Phases) > maxLeagueTablePhases {
		return fmt.Errorf("league %q has %d phases", l.Name, len(l.Phases))
	}
	for _, tables := range l.Phases {
		if len(tables) == 0 || len(tables) > maxLeagueTableTeams {
			return fmt.Errorf("a phase of league %q has %d tables", l.Name, len(tables))
		}
		for _, rows := range tables {
			if len(rows) < 2 || len(rows) > maxLeagueTableTeams {
				return fmt.Errorf("a table of league %q has %d teams", l.Name, len(rows))
			}
			for i := range rows {
				row := &rows[i]
				row.Club = cleanSaveText(row.Club)
				if row.Club == "" || !row.All.valid() || !row.Home.valid() || !row.Away.valid() {
					return fmt.Errorf("a table of league %q has an invalid row", l.Name)
				}
			}
		}
	}
	return nil
}

// parseLeagueTables decodes and checks an upload's leagueTables field.
func parseLeagueTables(raw string) (*LeagueTablesDocument, error) {
	if len(raw) > maxLeagueTablesBytes {
		return nil, errors.New("leagueTables is too large")
	}
	var doc LeagueTablesDocument
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return nil, fmt.Errorf("leagueTables is not valid JSON: %w", err)
	}
	if doc.Version != leagueTablesVersion {
		return nil, fmt.Errorf("leagueTables version %d is not supported", doc.Version)
	}
	if len(doc.Leagues) == 0 || len(doc.Leagues) > maxLeagueTables {
		return nil, fmt.Errorf("leagueTables has %d leagues", len(doc.Leagues))
	}
	for i := range doc.Leagues {
		if err := doc.Leagues[i].clean(); err != nil {
			return nil, err
		}
	}
	return &doc, nil
}

// keepLeagueTables stores the upload's league tables, if it has any, for a Dataset. Without them
// the import still succeeds.
func keepLeagueTables(ctx context.Context, datasetID string, options *uploadOptions) {
	if options.leagueTables == nil || configStorage == nil {
		return
	}
	encoded, err := json.Marshal(options.leagueTables)
	if err == nil {
		err = configStorage.StoreConfig(leagueTablesStorageKey(datasetID), encoded)
	}
	if err != nil {
		logWarn(ctx, "Could not store the league tables", "dataset_id", datasetID, "error", err.Error())
	}
}

// getLeagueTables returns the Dataset's league tables: without leagues when it has none (not a
// save import, or imported before they were read).
func getLeagueTables(datasetID string) LeagueTablesDocument {
	none := LeagueTablesDocument{Version: leagueTablesVersion, Leagues: []LeagueTables{}}
	if configStorage == nil {
		return none
	}
	data, err := configStorage.RetrieveConfig(leagueTablesStorageKey(datasetID))
	if err != nil {
		return none
	}
	var doc LeagueTablesDocument
	if json.Unmarshal(data, &doc) != nil || doc.Leagues == nil {
		return none
	}
	return doc
}

// leagueTablesHandler serves GET /api/league-tables/{datasetID}.
func leagueTablesHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		WriteErrorResponse(w, r, "method_not_allowed", "Only GET method is allowed", nil, http.StatusMethodNotAllowed)
		return
	}
	datasetID := strings.TrimPrefix(r.URL.Path, "/api/league-tables/")
	if _, err := uuid.Parse(datasetID); err != nil {
		WriteErrorResponse(w, r, "invalid_dataset_id", "Invalid dataset ID format", nil, http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	setCORSHeaders(w, r)
	if err := json.NewEncoder(w).Encode(getLeagueTables(datasetID)); err != nil {
		logError(r.Context(), "Error encoding league tables", "dataset_id", sanitizeForLogging(datasetID), "error", err)
	}
}
