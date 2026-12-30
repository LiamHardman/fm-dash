package main

// --- START: Struct Definitions ---

// RoleOverallScore stores the calculated overall score for a player in a specific role.
type RoleOverallScore struct {
	RoleName string `json:"roleName"`
	Score    int    `json:"score"`
}

// UploadResponse is the JSON response sent after a successful file upload and parse.
type UploadResponse struct {
	DatasetID              string            `json:"datasetId"`
	Message                string            `json:"message"`
	DetectedCurrencySymbol string            `json:"detectedCurrencySymbol,omitempty"`
	Players                []Player          `json:"players,omitempty"` // Return processed players
	Roles                  []string          `json:"roles,omitempty"`   // Return available roles
	PercentilesReady       bool              `json:"percentilesReady"`  // Indicate if percentiles are ready
	PlayerCount            int               `json:"playerCount"`       // Total player count
	ParseCounts            *ParseCounts      `json:"parseCounts,omitempty"`
	ParseDiagnostics       []ParseDiagnostic `json:"parseDiagnostics,omitempty"`
	// ReplaceToken lets a save import's full upload replace this Partial dataset (save_import.go).
	ReplaceToken string `json:"replaceToken,omitempty"`
	// CareerHistoryToken lets a save import PUT the dataset's Career history (career_history.go).
	CareerHistoryToken string `json:"careerHistoryToken,omitempty"`
}

// PlayerDataWithCurrency is the JSON response for fetching player data, including the currency.
type PlayerDataWithCurrency struct {
	Players        []Player `json:"players"`
	CurrencySymbol string   `json:"currencySymbol"`
}

// --- END: Struct Definitions ---
