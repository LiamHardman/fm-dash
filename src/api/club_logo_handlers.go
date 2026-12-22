package main

import (
	"encoding/json"
	"net/http"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// teamMatchHandler handles team name to ID matching
func teamMatchHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ctx, span := StartSpan(ctx, "handlers.teamMatch")
	defer span.End()

	if r.Method != http.MethodGet {
		WriteErrorResponse(w, r, "method_not_allowed", "Only GET method is allowed", nil, http.StatusMethodNotAllowed)
		return
	}

	teamName := r.URL.Query().Get("name")
	if teamName == "" {
		logWarn(ctx, "Missing 'name' parameter in team match request")
		WriteErrorResponse(w, r, "missing_name_parameter", "Missing 'name' parameter", nil, http.StatusBadRequest)
		return
	}

	logDebug(ctx, "Processing team match request", "teamName", teamName, "originalLength", len(teamName))

	// Get team match results
	matches := findTeamMatches(teamName)
	if teamMatchTopScore != nil && len(matches) > 0 {
		teamMatchTopScore.Record(ctx, matches[0].Score)
	}

	// Log detailed results for troubleshooting
	if len(matches) == 0 {
		logWarn(ctx, "No team matches found", "teamName", teamName)
	} else {
		logDebug(ctx, "Team matches found",
			"teamName", teamName,
			"matchCount", len(matches),
			"bestMatch", matches[0].Name,
			"bestScore", matches[0].Score,
			"bestID", matches[0].ID)

		// Log top 3 matches for debugging
		for i, match := range matches {
			if i >= 3 {
				break
			}
			logDebug(ctx, "Match result",
				"rank", i+1,
				"teamName", teamName,
				"matchName", match.Name,
				"matchID", match.ID,
				"score", match.Score)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=3600") // Cache for 1 hour
	setCORSHeaders(w, r)

	if err := json.NewEncoder(w).Encode(matches); err != nil {
		logError(ctx, "Error encoding team match response", "error", err, "teamName", teamName)
		WriteErrorResponse(w, r, "response_encoding_failed", "Error encoding response", nil, http.StatusInternalServerError)
	}
}

// clubLogoResolveHandler resolves a club name to a safe-to-display logo URL.
func clubLogoResolveHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ctx, span := StartSpan(ctx, "handlers.clubLogoResolve")
	defer span.End()

	if r.Method != http.MethodGet {
		WriteErrorResponse(w, r, "method_not_allowed", "Only GET method is allowed", nil, http.StatusMethodNotAllowed)
		return
	}

	teamName := r.URL.Query().Get("name")
	if teamName == "" {
		logWarn(ctx, "Missing 'name' parameter in club logo resolve request")
		WriteErrorResponse(w, r, "missing_name_parameter", "Missing 'name' parameter", nil, http.StatusBadRequest)
		return
	}

	resolution := resolveClubLogo(teamName)
	logDebug(ctx, "Club logo resolved",
		"teamName", teamName,
		"status", resolution.Status,
		"teamID", resolution.TeamID,
		"teamNameResolved", resolution.TeamName,
		"score", resolution.Score)
	SetSpanAttributes(ctx, attribute.String("club_logo.status", resolution.Status))
	if clubLogoResolveStatusTotal != nil {
		clubLogoResolveStatusTotal.Add(ctx, 1, metric.WithAttributes(attribute.String("status", resolution.Status)))
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	setCORSHeaders(w, r)

	if err := json.NewEncoder(w).Encode(resolution); err != nil {
		logError(ctx, "Error encoding club logo resolve response", "error", err, "teamName", teamName)
		WriteErrorResponse(w, r, "response_encoding_failed", "Error encoding response", nil, http.StatusInternalServerError)
	}
}

// clubLogoOverridesHandler manages user-confirmed and user-rejected club logo overrides.
// GET  /api/club-logo/overrides          â†’ returns the full overrides map
// POST /api/club-logo/overrides          â†’ body {"name":"LOSC","teamId":"858"} confirms; {"name":"LOSC","teamId":""} rejects
// DELETE /api/club-logo/overrides?name=X â†’ removes an override
func clubLogoOverridesHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ctx, span := StartSpan(ctx, "handlers.clubLogoOverrides")
	defer span.End()
	setCORSHeaders(w, r)

	switch r.Method {
	case http.MethodGet:
		overrides := ListLogoOverrides()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if err := json.NewEncoder(w).Encode(overrides); err != nil {
			logError(ctx, "Error encoding overrides", "error", err)
		}

	case http.MethodPost:
		var body struct {
			Name   string `json:"name"`
			TeamID string `json:"teamId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Name == "" {
			WriteErrorResponse(w, r, "invalid_body", "invalid body: name is required", nil, http.StatusBadRequest)
			return
		}
		if err := SetLogoOverride(body.Name, body.TeamID); err != nil {
			logError(ctx, "Error saving logo override", "error", err)
			WriteErrorResponse(w, r, "save_failed", "failed to save override", nil, http.StatusInternalServerError)
			return
		}
		logDebug(ctx, "Logo override saved", "name", body.Name, "teamId", body.TeamID)
		action := "confirm"
		if body.TeamID == "" {
			action = "reject"
		}
		if clubLogoOverrideWritesTotal != nil {
			clubLogoOverrideWritesTotal.Add(ctx, 1, metric.WithAttributes(attribute.String("action", action)))
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))

	case http.MethodDelete:
		name := r.URL.Query().Get("name")
		if name == "" {
			WriteErrorResponse(w, r, "missing_name_parameter", "name query parameter is required", nil, http.StatusBadRequest)
			return
		}
		if err := DeleteLogoOverride(name); err != nil {
			logError(ctx, "Error deleting logo override", "error", err)
			WriteErrorResponse(w, r, "delete_failed", "failed to delete override", nil, http.StatusInternalServerError)
			return
		}
		logDebug(ctx, "Logo override deleted", "name", name)
		if clubLogoOverrideWritesTotal != nil {
			clubLogoOverrideWritesTotal.Add(ctx, 1, metric.WithAttributes(attribute.String("action", "delete")))
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))

	default:
		WriteErrorResponse(w, r, "method_not_allowed", "method not allowed", nil, http.StatusMethodNotAllowed)
	}
}
