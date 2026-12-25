package main

// --- START: Struct Definitions ---

// RoleOverallScore stores the calculated overall score for a player in a specific role.
type RoleOverallScore struct {
	RoleName string `json:"roleName"`
	Score    int    `json:"score"`
}

// Player holds all the information and calculated statistics for a football player.
type Player struct {
	UID                     int64     `json:"uid"`
	Name                    string    `json:"name"`
	Position                string    `json:"position"`
	Age                     string    `json:"age"`
	Club                    string    `json:"club"`
	Division                string    `json:"division"`
	BasedIn                 string    `json:"basedIn,omitempty"`
	TransferValue           string    `json:"transfer_value"`
	Wage                    string    `json:"wage"`
	Personality             string    `json:"personality,omitempty"`
	MediaHandling           string    `json:"media_handling,omitempty"`
	Nationality             string    `json:"nationality"`
	NationalityISO          string    `json:"nationalityIso"`
	NationalityFIFACode     string    `json:"nationality_fifa_code"`
	AttributeMasked         bool      `json:"attributeMasked,omitempty"`
	Attributes              rawStore  `json:"-"`
	NumericAttributes       intStore  `json:"numericAttributes"`
	PerformanceStatsNumeric statStore `json:"performanceStatsNumeric"`
	PerformancePercentiles  pctStore  `json:"performancePercentiles"`
	ParsedPositions         []string  `json:"parsedPositions"`
	ShortPositions          []string  `json:"shortPositions"`
	PositionGroups          []string  `json:"positionGroups"`
	PAC                     int       `json:"pac"`
	SHO                     int       `json:"sho"`
	PAS                     int       `json:"pas"`
	DRI                     int       `json:"dri"`
	DEF                     int       `json:"def"`
	PHY                     int       `json:"phy"`
	GK                      int       `json:"gk,omitempty"`
	DIV                     int       `json:"div,omitempty"`
	HAN                     int       `json:"han,omitempty"`
	REF                     int       `json:"ref,omitempty"`
	KIC                     int       `json:"kic,omitempty"`
	SPD                     int       `json:"spd,omitempty"`
	POS                     int       `json:"pos,omitempty"`
	Overall                 int       `json:"overall"`
	TotalStats              int       `json:"totalStats"`
	MBR                     int       `json:"mbr"`
	CA                      int       `json:"ca"` // fm21-cas Current Ability estimate (0–200 scale)
	BestRoleOverall         string    `json:"bestRoleOverall"`
	RoleSpecificOveralls    roleStore `json:"roleSpecificOveralls"`
	// OutOfPossessionRoles are the FM27 roles without the ball, best first; absent for other
	// RoleSets. They never count towards Overall or BestRoleOverall. Player lists leave them out.
	OutOfPossessionRoles roleStore `json:"outOfPossessionRoles,omitzero"`
	TransferValueAmount  int64     `json:"transferValueAmount"`
	WageAmount           int64     `json:"wageAmount"`

	// Save-only fields (FM27 save imports; FM27 CSV-mod exports also carry Inf). They never
	// enter NumericAttributes, so role ratings, Overall, MBR and the CA estimate can't see them.
	SaveCA           int      `json:"saveCa,omitempty"`          // true CA from the save (1-200); 0 = absent
	PA               int      `json:"pa,omitempty"`              // true PA from the save (1-200); 0 = absent
	HiddenAttributes intStore `json:"hiddenAttributes,omitzero"` // keyed by FM name, 1-20
	Inf              string   `json:"inf,omitempty"`             // FM info flags, e.g. "Inj, Loa"
	ContractEnd      string   `json:"contractEnd,omitempty"`     // ISO date the contract ends
	ContractDays     int      `json:"contractDays,omitempty"`    // days from the save's date to ContractEnd
	Condition        int      `json:"condition,omitempty"`       // physical condition, 1-100 %; 0 = absent
	Sharpness        int      `json:"sharpness,omitempty"`       // match sharpness, 1-100 %; 0 = absent
	TeamSlot         int      `json:"teamSlot,omitempty"`        // which of the club's teams: 1 = first team; 0 = absent
	// ClubJoinDate is the ISO date the player joined their current club; with DoB it gives
	// clubTrainedStatus. SecondNationalities are the player's other nations, as full names.
	ClubJoinDate        string   `json:"clubJoinDate,omitempty"`
	SecondNationalities []string `json:"secondNationalities,omitempty"`
	// Set only for a player on loan: Club is where they play, ParentClub holds their contract.
	ParentClub     string `json:"parentClub,omitempty"`
	ParentDivision string `json:"parentDivision,omitempty"` // tells parent clubs that share a name apart
	LoanEnd        string `json:"loanEnd,omitempty"`        // ISO date the loan ends
	// Appearance is served by /api/player-images only, as labels.
	Appearance Appearance `json:"-"`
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
