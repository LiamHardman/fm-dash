package main

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	apperrors "api/errors"
)

// fmAttributeKeys is the set of FM attributes that can be masked. Package-level to
// avoid allocating a new map on every RecalculatePlayerRatings call.
var fmAttributeKeys = map[string]bool{
	"Acc": true, "Pac": true, "Str": true, "Sta": true, "Nat": true, "Bal": true, "Jum": true, "Agi": true,
	"Agg": true, "Ant": true, "Bra": true, "Cmp": true, "Cnt": true, "Dec": true, "Det": true, "Fla": true,
	"Ldr": true, "OtB": true, "Pos": true, "Tea": true, "Vis": true, "Wor": true,
	"Cor": true, "Cro": true, "Dri": true, "Fin": true, "Fir": true, "Fre": true, "Hea": true, "Lon": true,
	"L Th": true, "Mar": true, "Pas": true, "Pen": true, "Tck": true, "Tec": true,
	"Aer": true, "Cmd": true, "Com": true, "Ecc": true, "Han": true, "Kic": true, "1v1": true, "Ref": true,
	"TRO": true, "Thr": true, "Pun": true,
	"Left Foot": true, "Right Foot": true,
}

// Memory pools for reducing allocations during role calculations
var (
	roleSlicePool = sync.Pool{
		New: func() interface{} {
			return make([]struct {
				name    string
				weights map[string]int
			}, 0, 24)
		},
	}

	processedRoleNamesPool = sync.Pool{
		New: func() interface{} {
			return make(map[string]struct{}, 16)
		},
	}
)

// fastParseInt provides optimized integer parsing with fast paths
func fastParseInt(s string) (int, error) {
	if s == "" {
		return 0, apperrors.ErrEmptyString
	}

	// Fast path for single digit numbers (common for FM attributes 1-20)
	if len(s) == 1 {
		if s[0] >= '0' && s[0] <= '9' {
			return int(s[0] - '0'), nil
		}
		return 0, apperrors.ErrInvalidCharacter
	}

	// Fast path for two digit numbers (also common for FM attributes)
	if len(s) == 2 {
		if s[0] >= '1' && s[0] <= '9' && s[1] >= '0' && s[1] <= '9' {
			return int(s[0]-'0')*10 + int(s[1]-'0'), nil
		}
	}

	// Fallback to standard parsing for larger numbers
	return strconv.Atoi(s)
}

// fastParseFloat provides optimized float parsing for performance stats
func fastParseFloat(s string) (float64, error) {
	if s == "" {
		return 0, apperrors.ErrEmptyString
	}

	// Fast path for simple integers that don't need float parsing
	if !strings.Contains(s, ".") && !strings.Contains(s, "e") && !strings.Contains(s, "E") {
		if val, err := fastParseInt(s); err == nil {
			return float64(val), nil
		}
	}

	return strconv.ParseFloat(s, 64)
}

// parseCellsToPlayer converts a slice of string cells (a row from the HTML table)
// into a Player struct, based on the provided headers.
func parseCellsToPlayer(cells, headers []string) (Player, error) {
	if len(headers) == 0 {
		return Player{}, apperrors.ErrCannotProcessRow
	}

	// Ensure cells slice is at least as long as headers, padding with empty strings if necessary.
	if len(cells) < len(headers) {
		diff := len(headers) - len(cells)
		padding := make([]string, diff) // Slice of empty strings
		cells = append(cells, padding...)
	}

	player := Player{}
	player.InitRawAttrs(defaultAttributeCapacity)
	player.InitAttrs(defaultAttributeCapacity)
	player.InitStats(len(PerformanceStatKeys))
	player.InitPercentiles()

	// Headers that are known not to be player attributes (e.g., "Rec" for recommendations).
	knownNonAttributeHeaders := map[string]bool{
		"Rec": true, "Salary": true, // "Salary" is often "Wage"
	}
	foundName := false

	for i, headerNameClean := range headers {
		cellValue := ""
		if i < len(cells) { // Should always be true due to padding
			cellValue = strings.TrimSpace(cells[i])
		}

		isAnAttributeField := true // Assume it's an attribute unless handled otherwise

		switch headerNameClean {
		case "UID", "uid", "Uid", "ID", "id", "Id", "Player ID", "PlayerId", "player_id", "unique_id", "UniqueId", "Unique ID":
			uid, err := strconv.ParseInt(cellValue, 10, 64)
			if err != nil {
				// Log the error or handle it as needed. For now, we'll default to 0.
				uid = 0
			}
			player.UID = uid
			isAnAttributeField = false
		case "Name":
			player.Name = cellValue
			if cellValue != "" {
				foundName = true
			}
			isAnAttributeField = false
		case "Position":
			// The FM27 CSV mod appends the best role ("D (C) Centre-Back");
			// keep the role as an attribute so position parsing sees only codes.
			position, role := SplitPositionAndRole(cellValue)
			player.Position = position
			if role != "" {
				player.SetRawAttr("Role", role)
			}
			isAnAttributeField = false
		case "Age":
			player.Age = cellValue
			isAnAttributeField = false
		case "Club":
			player.Club = cellValue
			isAnAttributeField = false
		case "Division":
			player.Division = cellValue
			isAnAttributeField = false
		case "Based in":
			player.BasedIn = cellValue
			isAnAttributeField = false
		case "Transfer Value":
			originalDisplay, numericValue, _ := ParseMonetaryValueGo(cellValue)
			player.TransferValue = originalDisplay
			player.TransferValueAmount = numericValue
			isAnAttributeField = false
		case "Wage":
			player.Wage, player.WageAmount, _ = ParseMonetaryValueGo(cellValue)
			isAnAttributeField = false
		case "wage", "Salary", "salary", "Wages", "wages":
			player.Wage, player.WageAmount, _ = ParseMonetaryValueGo(cellValue)
			isAnAttributeField = false
		case "Personality":
			player.Personality = cellValue
			isAnAttributeField = false
		case "Media Handling":
			player.MediaHandling = cellValue
			isAnAttributeField = false
		case "Nationality":
			player.Nationality = cellValue
			isAnAttributeField = false
		case "Nat": // This header is ambiguous: could be Nationality (3-letter code) or Natural Fitness (attribute)
			// Handle masked Natural Fitness attribute first
			if cellValue == "-" {
				// This is a masked Natural Fitness attribute, store it as an attribute
				player.SetRawAttr(headerNameClean, cellValue)
				// Don't overwrite nationality if it's already been set
				isAnAttributeField = true
			} else {
				// Attempt to parse as int or range (for Natural Fitness attribute) using optimized parsing
				valInt, err := fastParseInt(cellValue)
				isValidRange := strings.Contains(cellValue, "-") && len(strings.Split(cellValue, "-")) == 2

				if (err == nil && valInt >= 1 && valInt <= 20) || isValidRange {
					// This is Natural Fitness (numeric attribute or range like "16-18")
					player.SetRawAttr(headerNameClean, cellValue) // Store "Nat" as an attribute
					// Don't overwrite nationality if it's already been set
					isAnAttributeField = true
				} else {
					// Only process as Nationality if we haven't already set nationality from a previous "Nat" column
					if player.Nationality == "" && player.NationalityFIFACode == "" {
						// Assume it's Nationality (FIFA code)
						fifaCode := strings.ToUpper(cellValue)
						player.NationalityFIFACode = fifaCode
						if fullName, ok := FifaCountryCodes[fifaCode]; ok {
							player.Nationality = fullName
						} else {
							player.Nationality = cellValue // Fallback to the provided value if code not found
						}
						if isoCode, ok := FifaToISO2[fifaCode]; ok {
							player.NationalityISO = isoCode
						} else {
							// Basic fallback for ISO code if FIFA code is unknown
							if len(fifaCode) >= 2 {
								player.NationalityISO = strings.ToLower(fifaCode[:2])
							} else {
								player.NationalityISO = strings.ToLower(fifaCode)
							}
						}
						isAnAttributeField = false // Processed as Nationality
					} else {
						// Nationality already set, this must be a non-numeric Natural Fitness value
						// Store as attribute but don't overwrite nationality
						player.SetRawAttr(headerNameClean, cellValue)
						isAnAttributeField = true
					}
				}
			}
		case "CA":
			player.SaveCA = parseBoundedInt(cellValue, 1, 200)
			isAnAttributeField = false
		case "PA":
			player.PA = parseBoundedInt(cellValue, 1, 200)
			isAnAttributeField = false
		case "Inf":
			player.Inf = cellValue
			isAnAttributeField = false
		case "Contract End":
			if _, err := time.Parse(time.DateOnly, cellValue); err == nil {
				player.ContractEnd = cellValue
			}
			isAnAttributeField = false
		case "Contract Days":
			player.ContractDays = parseBoundedInt(cellValue, 1, math.MaxInt32)
			isAnAttributeField = false
		case "Condition %":
			player.Condition = parseBoundedInt(cellValue, 1, 100)
			isAnAttributeField = false
		case "Sharpness %":
			player.Sharpness = parseBoundedInt(cellValue, 1, 100)
			isAnAttributeField = false
		case "Team Slot":
			player.TeamSlot = parseBoundedInt(cellValue, 1, 100)
			isAnAttributeField = false
		case "Club Join Date":
			if _, err := time.Parse(time.DateOnly, cellValue); err == nil {
				player.ClubJoinDate = cellValue
			}
			isAnAttributeField = false
		case "Second Nations":
			player.SecondNationalities = parseSecondNations(cellValue)
			isAnAttributeField = false
		case "Parent Club":
			player.ParentClub = cellValue
			isAnAttributeField = false
		case "Parent Division":
			player.ParentDivision = cellValue
			isAnAttributeField = false
		case "Loan End":
			if _, err := time.Parse(time.DateOnly, cellValue); err == nil {
				player.LoanEnd = cellValue
			}
			isAnAttributeField = false
		case "Gender", "Ethnicity", "Skin Tone", "Hair Colour", "Hair Length":
			player.setAppearanceCell(headerNameClean, cellValue)
			isAnAttributeField = false
		case "Consistency", "Dirtiness", "Important Matches", "Injury Proneness", "Versatility",
			"Adaptability", "Ambition", "Controversy", "Loyalty", "Pressure", "Professionalism",
			"Sportsmanship", "Temperament":
			// Hidden attributes stay out of NumericAttributes, which feeds ratings and the CA estimate.
			if value := parseBoundedInt(cellValue, 1, 20); value != 0 {
				if !player.HasHidden() {
					player.InitHidden(len(HiddenAttributeHeaders))
				}
				player.SetHidden(headerNameClean, value)
			}
			isAnAttributeField = false
		case "Left Foot", "Right Foot":
			// These are often descriptive (e.g., "Very Strong") or ratings.
			// Treat as attributes if not empty.
			if cellValue != "" && cellValue != "-" {
				player.SetRawAttr(headerNameClean, cellValue)
			} else {
				isAnAttributeField = false
			}
		default:
			// If not explicitly handled, it's potentially an attribute or a performance stat.
			// Attributes map will store it. Numeric conversion and performance stat parsing
			// will be handled in EnhancePlayerWithCalculations.
		}

		if isAnAttributeField {
			if _, isKnownNonAttr := knownNonAttributeHeaders[headerNameClean]; !isKnownNonAttr {
				if headerNameClean != "" && cellValue != "" {
					// Include all attributes, even those with "-" (masked) values
					// The frontend will handle displaying masked attributes appropriately
					player.SetRawAttr(headerNameClean, cellValue)
				}
			}
		}
	}

	if !foundName {
		// Check if the row has any meaningful data at all before discarding
		isPotentiallyMeaningfulRow := false
		for _, cellContent := range cells {
			if strings.TrimSpace(cellContent) != "" {
				isPotentiallyMeaningfulRow = true
				break
			}
		}
		if isPotentiallyMeaningfulRow {
			return Player{}, apperrors.WrapErrSkippedRowNameMissing(strings.Join(GetFirstNCells(cells, 5), ", "))
		}

		return Player{}, apperrors.ErrSkippedRowEmpty
	}

	return player, nil
}

// EnhancePlayerWithCalculations populates the calculated fields of a Player struct,
// such as numeric attributes, FIFA stats, overall scores, parsed positions, etc.
// It modifies the player struct pointed to.
func EnhancePlayerWithCalculations(player *Player) {
	if err := enhancePlayerWithCalculations(player); err != nil {
		LogWarn("Player enhancement failed: %v", err)
	}
}

func enhancePlayerWithCalculations(player *Player) (processingErr error) {
	defer func() {
		if r := recover(); r != nil {
			processingErr = fmt.Errorf("player calculation panic: %v", r)
		}
	}()
	// Ensure maps are initialized and create working copies to prevent race conditions
	// Use mutex to prevent race conditions during concurrent map initialization and processing
	if !player.HasAttrs() {
		player.InitAttrs(player.RawAttrCount())
	}
	if !player.HasStats() {
		player.InitStats(len(PerformanceStatKeys))
	}

	// Apply string interning optimization for memory efficiency (after all map operations)
	// Use enhanced version with compression for better memory savings
	if memOptConfig.UseStringInterning {
		EnhancedOptimizePlayerStrings(player)
	}

	// Note: OptimizedPlayer conversion disabled here as it's inefficient to convert back immediately
	// OptimizedPlayer should be used in storage and processing layers, not during enhancement
	// The conversion happens in storage layers where memory benefits are actually realized
	// Converting here and back would negate the memory savings

	// Convert string attributes to numeric and parse performance stats
	for key, valStr := range player.RawAttrs() {
		// Check if it's a known attribute that should be numeric (1-20)
		// This list should match attributes used in calculations.
		isNumericTechnicalAttribute := false
		switch key {
		// Physical
		case "Acc", "Pac", "Str", "Sta", "Nat", "Bal", "Jum", "Agi":
			isNumericTechnicalAttribute = true
		// Mental
		case "Agg", "Ant", "Bra", "Cmp", "Cnt", "Dec", "Det", "Fla", "Ldr", "OtB", "Pos", "Tea", "Vis", "Wor":
			isNumericTechnicalAttribute = true
		// Technical
		case "Cor", "Cro", "Dri", "Fin", "Fir", "Fre", "Hea", "Lon", "L Th", "Mar", "Pas", "Pen", "Tck", "Tec":
			isNumericTechnicalAttribute = true
		// Goalkeeping (handled separately if needed, but good to parse if present)
		case "Aer", "Cmd", "Com", "Ecc", "Han", "Kic", "1v1", "Ref", "TRO", "Thr", "Pun":
			isNumericTechnicalAttribute = true
		}

		if isNumericTechnicalAttribute {
			// Check for masked attributes like "10-15" or completely masked "-"
			// Note: We're already holding the mutex, so no additional locking needed
			switch {
			case valStr == "-":
				// Completely masked attribute
				player.SetAttr(key, 0) // Default to 0 for completely masked
				player.AttributeMasked = true
			case strings.Contains(valStr, "-"):
				parts := strings.Split(valStr, "-")
				if len(parts) == 2 {
					val1, err1 := fastParseInt(strings.TrimSpace(parts[0]))
					val2, err2 := fastParseInt(strings.TrimSpace(parts[1]))

					if err1 == nil && err2 == nil {
						player.SetAttr(key, (val1+val2)/2)
						player.AttributeMasked = true
					} else {
						player.SetAttr(key, 0) // Default on parsing error
					}
				} else {
					player.SetAttr(key, 0) // Default if split is not two parts
				}
			default:
				valInt, err := fastParseInt(valStr)
				if err == nil {
					player.SetAttr(key, valInt)
				} else {
					player.SetAttr(key, 0) // Default to 0 if not a valid number
				}
			}
		} else {
			// If not a technical/mental/physical/GK attribute, check if it's a performance stat
			isPerfStat := false
			for _, perfKey := range PerformanceStatKeys { // PerformanceStatKeys from config.go
				if key == perfKey {
					isPerfStat = true
					break
				}
			}
			if isPerfStat {
				if valStr != "-" && valStr != "" {
					statStrCleaned := strings.ReplaceAll(valStr, "%", "") // Remove percentage sign for parsing

					// Handle specific cases for different performance stats
					var parsedValue float64
					var err error

					switch key {
					case "Mins":
						// Handle comma-separated minutes like "1,980"
						minsCleaned := strings.ReplaceAll(statStrCleaned, ",", "")
						parsedValue, err = fastParseFloat(minsCleaned)
					case "Apps":
						// Handle appearances with substitutes like "22 (4)" or "22(4)".
						if strings.Contains(statStrCleaned, "(") {
							parts := strings.SplitN(statStrCleaned, "(", 2)
							if len(parts) == 2 {
								mainApps, err1 := fastParseFloat(strings.TrimSpace(parts[0]))
								subAppsStr := strings.TrimRight(strings.TrimSpace(parts[1]), ")")
								subApps, err2 := fastParseFloat(subAppsStr)
								if err1 == nil && err2 == nil {
									parsedValue = mainApps + subApps
									err = nil
								} else {
									err = apperrors.ErrFailedToParseAppearances
								}
							} else {
								err = apperrors.ErrInvalidAppearancesFormat
							}
						} else {
							// Simple number
							parsedValue, err = fastParseFloat(statStrCleaned)
						}
					default:
						// Default parsing - remove commas for any other stats that might have them
						statStrCleaned = strings.ReplaceAll(statStrCleaned, ",", "")
						parsedValue, err = fastParseFloat(statStrCleaned)
					}

					if err == nil {
						// Note: We're already holding the mutex, so no additional locking needed
						player.SetStat(key, parsedValue)
					}
					// Don't store anything for unparseable stats - absence from map indicates missing data
				}
				// Don't store anything for missing stats ("-") - absence from map indicates missing data
			}
			// If it's neither a known numeric attribute nor a performance stat, it remains in player.Attributes as a string.
		}
	}

	// The player's per-player data is complete: trim it, and drop the raw text its values render
	// back to.
	player.compactStorage()

	// The calculations below only read the attributes.
	var numericAttrsCopy attrSource = player

	// Parse positions
	player.ParsedPositions = ParsePlayerPositionsGo(player.Position)          // from positions.go
	player.PositionGroups = GetPlayerPositionGroupsGo(player.ParsedPositions) // from positions.go

	// Derive short positions (e.g., DC, ST)
	shortPosSet := make(map[string]struct{})
	for _, pPos := range player.ParsedPositions { // e.g., pPos = "Centre Back"
		if shortKey, ok := parsedPositionToBaseRoleKeyGo[pPos]; ok && shortKey != "" { // parsedPositionToBaseRoleKeyGo from positions.go
			shortPosSet[shortKey] = struct{}{}
		} else if pPos == "Goalkeeper" { // Explicit fallback for GK if map somehow misses it
			shortPosSet["GK"] = struct{}{}
		}
	}
	player.ShortPositions = make([]string, 0, len(shortPosSet))
	for sp := range shortPosSet {
		player.ShortPositions = append(player.ShortPositions, sp)
	}
	// Sort short positions according to display preference
	sort.Slice(player.ShortPositions, func(i, j int) bool {
		orderI, okI := ShortPositionOrderMap[player.ShortPositions[i]] // ShortPositionOrderMap from positions.go
		orderJ, okJ := ShortPositionOrderMap[player.ShortPositions[j]]
		if !okI {
			orderI = len(ShortPositionDisplayOrder) + i // Place unknown ones at the end (ShortPositionDisplayOrder from positions.go)
		}
		if !okJ {
			orderJ = len(ShortPositionDisplayOrder) + j
		}
		return orderI < orderJ
	})

	// Determine if player is a goalkeeper first
	isGoalkeeper := false
	for _, posGroup := range player.PositionGroups {
		if posGroup == "Goalkeepers" {
			isGoalkeeper = true
			break
		}
	}

	// Calculate FIFA-style category stats based on player type
	// Use the previously created safe copy of NumericAttributes
	if isGoalkeeper {
		// Goalkeepers get goalkeeper-specific stats
		if GetUseScaledRatings() {
			player.GK = CalculateFifaStatGo(numericAttrsCopy, "GK")
			player.DIV = CalculateFifaStatGo(numericAttrsCopy, "DIV")
			player.HAN = CalculateFifaStatGo(numericAttrsCopy, "HAN")
			player.REF = CalculateFifaStatGo(numericAttrsCopy, "REF")
			player.KIC = CalculateFifaStatGo(numericAttrsCopy, "KIC")
			player.SPD = CalculateFifaStatGo(numericAttrsCopy, "SPD")
			player.POS = CalculateFifaStatGo(numericAttrsCopy, "POS")
		} else {
			player.GK = CalculateFifaStatGoLinear(numericAttrsCopy, "GK")
			player.DIV = CalculateFifaStatGoLinear(numericAttrsCopy, "DIV")
			player.HAN = CalculateFifaStatGoLinear(numericAttrsCopy, "HAN")
			player.REF = CalculateFifaStatGoLinear(numericAttrsCopy, "REF")
			player.KIC = CalculateFifaStatGoLinear(numericAttrsCopy, "KIC")
			player.SPD = CalculateFifaStatGoLinear(numericAttrsCopy, "SPD")
			player.POS = CalculateFifaStatGoLinear(numericAttrsCopy, "POS")
		}
		// Set outfield stats to 0 for goalkeepers
		player.PAC = 0
		player.SHO = 0
		player.PAS = 0
		player.DRI = 0
		player.DEF = 0
		player.PHY = 0
	} else {
		// Outfield players get outfield stats
		if GetUseScaledRatings() {
			player.PAC = CalculateFifaStatGo(numericAttrsCopy, "PAC") // CalculateFifaStatGo from calculations.go
			player.SHO = CalculateFifaStatGo(numericAttrsCopy, "SHO")
			player.PAS = CalculateFifaStatGo(numericAttrsCopy, "PAS")
			player.DRI = CalculateFifaStatGo(numericAttrsCopy, "DRI")
			player.DEF = CalculateFifaStatGo(numericAttrsCopy, "DEF")
			player.PHY = CalculateFifaStatGo(numericAttrsCopy, "PHY")
		} else {
			player.PAC = CalculateFifaStatGoLinear(numericAttrsCopy, "PAC")
			player.SHO = CalculateFifaStatGoLinear(numericAttrsCopy, "SHO")
			player.PAS = CalculateFifaStatGoLinear(numericAttrsCopy, "PAS")
			player.DRI = CalculateFifaStatGoLinear(numericAttrsCopy, "DRI")
			player.DEF = CalculateFifaStatGoLinear(numericAttrsCopy, "DEF")
			player.PHY = CalculateFifaStatGoLinear(numericAttrsCopy, "PHY")
		}
		// Set goalkeeper stats to 0 for outfield players
		player.GK = 0
		player.DIV = 0
		player.HAN = 0
		player.REF = 0
		player.KIC = 0
		player.SPD = 0
		player.POS = 0
	}

	// Calculate TotalStats (sum of all physical, mental, and technical attributes)
	player.TotalStats = CalculateTotalStats(numericAttrsCopy)

	// --- START: Overall Calculation (Optimized) ---
	maxRoleBasedOverall := 0
	bestRoleName := ""
	calculatedRoleOveralls := make([]RoleOverallScore, 0, 8) // Increased estimate capacity

	// Get processedRoleNames from pool and ensure it's clean
	processedRoleNames := processedRoleNamesPool.Get().(map[string]struct{})
	defer func() {
		// Clear the map and return to pool
		for k := range processedRoleNames {
			delete(processedRoleNames, k)
		}
		processedRoleNamesPool.Put(processedRoleNames)
	}()

	muPrecomputedRoleWeights.RLock()
	currentPrecomputedWeights := precomputedRoleWeights // Use a local copy of the map pointer (precomputedRoleWeights from config.go)
	muPrecomputedRoleWeights.RUnlock()

	shouldUseFallback := len(currentPrecomputedWeights) == 0
	if shouldUseFallback {
		muRoleSpecificOverallWeights.RLock()
		if len(roleSpecificOverallWeights) > 0 { // roleSpecificOverallWeights from config.go
			// Only log this warning once to avoid spam
			LogWarn("precomputedRoleWeights is empty. Falling back to iterating roleSpecificOverallWeights (SLOW PATH). Check init logs.")
		} else {
			shouldUseFallback = false
		}
		muRoleSpecificOverallWeights.RUnlock()
	}

	switch {
	case shouldUseFallback:
		muRoleSpecificOverallWeights.RLock()
		fallbackWeights := roleSpecificOverallWeights
		muRoleSpecificOverallWeights.RUnlock()

		// Get matchingRoles slice from pool
		matchingRoles := roleSlicePool.Get().([]struct {
			name    string
			weights map[string]int
		})
		matchingRoles = matchingRoles[:0] // Reset length but keep capacity
		//nolint:staticcheck // SA6002: slice type is appropriate for sync.Pool
		defer roleSlicePool.Put(matchingRoles)

		// Collect all matching roles first (avoid redundant string operations)
		for _, shortPosKey := range player.ShortPositions {
			posPrefix := shortPosKey + " - "
			isGK := shortPosKey == "GK"

			for roleFullName, specificWeights := range fallbackWeights {
				if _, alreadyProcessed := processedRoleNames[roleFullName]; alreadyProcessed {
					continue
				}

				if strings.HasPrefix(roleFullName, posPrefix) || (isGK && roleFullName == "GK - Goalkeeper - Defend") {
					matchingRoles = append(matchingRoles, struct {
						name    string
						weights map[string]int
					}{name: roleFullName, weights: specificWeights})
					processedRoleNames[roleFullName] = struct{}{}
				}
			}
		}

		// Batch process all matching roles
		for _, role := range matchingRoles {
			var overallForThisRole int
			// Use the previously created safe copy of NumericAttributes
			if GetUseScaledRatings() {
				overallForThisRole = CalculateOverallForRoleGo(numericAttrsCopy, role.weights)
			} else {
				overallForThisRole = CalculateOverallForRoleGoLinear(numericAttrsCopy, role.weights)
			}

			calculatedRoleOveralls = append(calculatedRoleOveralls, RoleOverallScore{RoleName: role.name, Score: overallForThisRole})
			if overallForThisRole > maxRoleBasedOverall {
				maxRoleBasedOverall = overallForThisRole
				bestRoleName = role.name
			}
		}

		if len(calculatedRoleOveralls) == 0 && len(player.ShortPositions) > 0 {
			LogWarn("Fallback Warning: Player with ShortPositions found no matching roles in fallback roleSpecificOverallWeights. Role-based overall will be 0. - player_name: %s, short_positions: %v", player.Name, player.ShortPositions)
		}

	case len(player.ShortPositions) > 0:
		foundAnyRoleMatch := false

		// Get allApplicableRoles slice from pool
		allApplicableRoles := roleSlicePool.Get().([]struct {
			name    string
			weights map[string]int
		})
		allApplicableRoles = allApplicableRoles[:0] // Reset length but keep capacity
		//nolint:staticcheck // SA6002: slice type is appropriate for sync.Pool
		defer roleSlicePool.Put(allApplicableRoles)

		// Collect all applicable roles from all positions in one pass
		for _, shortKey := range player.ShortPositions {
			if applicableRoles, found := currentPrecomputedWeights[shortKey]; found {
				foundAnyRoleMatch = true
				for _, roleData := range applicableRoles {
					if _, alreadyProcessed := processedRoleNames[roleData.RoleName]; !alreadyProcessed {
						allApplicableRoles = append(allApplicableRoles, struct {
							name    string
							weights map[string]int
						}{name: roleData.RoleName, weights: roleData.Weights})
						processedRoleNames[roleData.RoleName] = struct{}{}
					}
				}
			}
		}

		// Batch process all applicable roles
		for _, role := range allApplicableRoles {
			var overallForThisRole int
			// Use the previously created safe copy of NumericAttributes
			if GetUseScaledRatings() {
				overallForThisRole = CalculateOverallForRoleGo(numericAttrsCopy, role.weights)
			} else {
				overallForThisRole = CalculateOverallForRoleGoLinear(numericAttrsCopy, role.weights)
			}

			calculatedRoleOveralls = append(calculatedRoleOveralls, RoleOverallScore{RoleName: role.name, Score: overallForThisRole})
			if overallForThisRole > maxRoleBasedOverall {
				maxRoleBasedOverall = overallForThisRole
				bestRoleName = role.name
			}
		}

		if !foundAnyRoleMatch && len(player.ShortPositions) > 0 {
			LogWarn("Warning: Player with ShortPositions found no matching roles in precomputedRoleWeights. Role-based overall will be 0. - player_name: %s, short_positions: %v", player.Name, player.ShortPositions)
		}
	default:
		// This case means player has no short positions, so maxRoleBasedOverall will naturally be 0.
	}

	roles := calculatedRoleOveralls
	sort.Slice(roles, func(i, j int) bool {
		if roles[i].Score != roles[j].Score {
			return roles[i].Score > roles[j].Score
		}
		return roles[i].RoleName < roles[j].RoleName
	})
	player.SetRoleOveralls(roles)

	// Set the best role name
	player.BestRoleOverall = bestRoleName
	if player.RoleOverallCount() > 0 {
		// Equal-scoring roles used to depend on randomized map iteration order.
		player.BestRoleOverall = player.RoleOverallAt(0).RoleName
	}

	// Calculate overall as the mean of every distinct role-style category (duty variants like
	// Cover/Defend/Stopper collapsed to their best score) — see CalculateMeanCategoryOverall.
	meanRoleBasedOverall := CalculateMeanCategoryOverall(calculatedRoleOveralls)

	// Set Overall to the mean-of-categories score when one can be calculated.
	// Preserve imported/precomputed overalls for sparse test or cached records.
	if meanRoleBasedOverall > 0 || player.Overall == 0 {
		player.Overall = meanRoleBasedOverall
	}
	// Current Ability: the save's true CA when the import carries one (the CA source is then
	// "save"), otherwise the fm21-cas estimate - AFTER ShortPositions are derived.
	player.CA = currentAbility(player)

	// Calculate Moneyball Rating (MBR) - AFTER Overall and CA are calculated
	player.MBR = CalculateMoneyballRating(player)

	// --- END: Overall Calculation ---

	// Check ALL attributes for masking and set the AttributeMasked flag
	// This is more comprehensive than only checking technical attributes above
	player.AttributeMasked = false

	for key, value := range player.RawAttrs() {
		// Only check FM attributes, not performance stats
		if !fmAttributeKeys[key] {
			continue
		}

		// Check for completely masked attributes (-)
		if value == "-" {
			player.AttributeMasked = true
			break
		}
		// Check for range attributes (e.g., "10-15", "12-18")
		if strings.Contains(value, "-") {
			parts := strings.Split(value, "-")
			if len(parts) == 2 {
				// Verify both parts are numeric to ensure it's a range, not something like "Real Madrid-B"
				_, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
				_, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
				if err1 == nil && err2 == nil {
					player.AttributeMasked = true
					break
				}
			}
		}
	}
	return nil
}

// recalculateRatingFields recomputes the FIFA stats, role-specific overalls, Overall,
// BestRoleOverall and AttributeMasked from the player's numeric attributes and the current
// rating settings. It writes struct fields and a new RoleSpecificOveralls slice only.
func recalculateRatingFields(player *Player) {
	if player.AttrCount() == 0 && player.RawAttrCount() == 0 && player.Overall > 0 {
		return
	}

	// Determine if player is a goalkeeper first
	isGoalkeeper := false
	for _, posGroup := range player.PositionGroups {
		if posGroup == "Goalkeepers" {
			isGoalkeeper = true
			break
		}
	}

	// Calculate FIFA-style category stats based on player type and current setting
	if isGoalkeeper {
		// Goalkeepers get goalkeeper-specific stats
		if GetUseScaledRatings() {
			player.GK = CalculateFifaStatGo(player, "GK")
			player.DIV = CalculateFifaStatGo(player, "DIV")
			player.HAN = CalculateFifaStatGo(player, "HAN")
			player.REF = CalculateFifaStatGo(player, "REF")
			player.KIC = CalculateFifaStatGo(player, "KIC")
			player.SPD = CalculateFifaStatGo(player, "SPD")
			player.POS = CalculateFifaStatGo(player, "POS")
		} else {
			player.GK = CalculateFifaStatGoLinear(player, "GK")
			player.DIV = CalculateFifaStatGoLinear(player, "DIV")
			player.HAN = CalculateFifaStatGoLinear(player, "HAN")
			player.REF = CalculateFifaStatGoLinear(player, "REF")
			player.KIC = CalculateFifaStatGoLinear(player, "KIC")
			player.SPD = CalculateFifaStatGoLinear(player, "SPD")
			player.POS = CalculateFifaStatGoLinear(player, "POS")
		}
		// Set outfield stats to 0 for goalkeepers
		player.PAC = 0
		player.SHO = 0
		player.PAS = 0
		player.DRI = 0
		player.DEF = 0
		player.PHY = 0
	} else {
		// Outfield players get outfield stats
		if GetUseScaledRatings() {
			player.PAC = CalculateFifaStatGo(player, "PAC")
			player.SHO = CalculateFifaStatGo(player, "SHO")
			player.PAS = CalculateFifaStatGo(player, "PAS")
			player.DRI = CalculateFifaStatGo(player, "DRI")
			player.DEF = CalculateFifaStatGo(player, "DEF")
			player.PHY = CalculateFifaStatGo(player, "PHY")
		} else {
			player.PAC = CalculateFifaStatGoLinear(player, "PAC")
			player.SHO = CalculateFifaStatGoLinear(player, "SHO")
			player.PAS = CalculateFifaStatGoLinear(player, "PAS")
			player.DRI = CalculateFifaStatGoLinear(player, "DRI")
			player.DEF = CalculateFifaStatGoLinear(player, "DEF")
			player.PHY = CalculateFifaStatGoLinear(player, "PHY")
		}
		// Set goalkeeper stats to 0 for outfield players
		player.GK = 0
		player.DIV = 0
		player.HAN = 0
		player.REF = 0
		player.KIC = 0
		player.SPD = 0
		player.POS = 0
	}

	// Recalculate role-specific overalls
	maxRoleBasedOverall := 0
	bestRoleName := ""

	// Get current precomputed role weights
	muPrecomputedRoleWeights.RLock()
	currentPrecomputedWeights := precomputedRoleWeights
	muPrecomputedRoleWeights.RUnlock()

	// Clear existing role overalls and recalculate
	roles := make([]RoleOverallScore, 0)

	// Process all applicable roles for this player
	processedRoleNames := make(map[string]struct{})

	for _, shortKey := range player.ShortPositions {
		if applicableRoles, found := currentPrecomputedWeights[shortKey]; found {
			for _, roleData := range applicableRoles {
				if _, alreadyProcessed := processedRoleNames[roleData.RoleName]; alreadyProcessed {
					continue
				}

				var overallForThisRole int
				if GetUseScaledRatings() {
					overallForThisRole = CalculateOverallForRoleGo(player, roleData.Weights)
				} else {
					overallForThisRole = CalculateOverallForRoleGoLinear(player, roleData.Weights)
				}

				roles = append(roles, RoleOverallScore{
					RoleName: roleData.RoleName,
					Score:    overallForThisRole,
				})

				if overallForThisRole > maxRoleBasedOverall {
					maxRoleBasedOverall = overallForThisRole
					bestRoleName = roleData.RoleName
				}

				processedRoleNames[roleData.RoleName] = struct{}{}
			}
		}
	}

	// Sort role-specific overalls by score (highest first)
	sort.Slice(roles, func(i, j int) bool {
		if roles[i].Score != roles[j].Score {
			return roles[i].Score > roles[j].Score
		}
		return roles[i].RoleName < roles[j].RoleName
	})
	player.SetRoleOveralls(roles)

	// Calculate overall as the mean of every distinct role-style category (see
	// CalculateMeanCategoryOverall).
	meanRoleBasedOverall := CalculateMeanCategoryOverall(roles)

	// Update overall and best role
	player.BestRoleOverall = bestRoleName
	if player.RoleOverallCount() > 0 {
		player.BestRoleOverall = player.RoleOverallAt(0).RoleName
	}
	if meanRoleBasedOverall > 0 || player.Overall == 0 {
		player.Overall = meanRoleBasedOverall
	}
	// Check ALL attributes for masking and set the AttributeMasked flag
	// This ensures the flag is updated even during recalculations
	player.AttributeMasked = false

	for key, value := range player.RawAttrs() {
		// Only check FM attributes, not performance stats
		if !fmAttributeKeys[key] {
			continue
		}

		// Check for completely masked attributes (-)
		if value == "-" {
			player.AttributeMasked = true
			break
		}
		// Check for range attributes (e.g., "10-15", "12-18")
		if strings.Contains(value, "-") {
			parts := strings.Split(value, "-")
			if len(parts) == 2 {
				// Verify both parts are numeric to ensure it's a range, not something like "Real Madrid-B"
				_, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
				_, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
				if err1 == nil && err2 == nil {
					player.AttributeMasked = true
					break
				}
			}
		}
	}
}

// HiddenAttributeHeaders are the hidden and personality attribute columns of a save
// export, in export order. They parse into Player.HiddenAttributes.
var HiddenAttributeHeaders = []string{
	"Consistency", "Dirtiness", "Important Matches", "Injury Proneness", "Versatility",
	"Adaptability", "Ambition", "Controversy", "Loyalty", "Pressure", "Professionalism",
	"Sportsmanship", "Temperament",
}

// parseSecondNations reads a "Second Nations" cell: comma-separated FIFA codes (or nation
// names where the save's nation has no code), resolved to full names like Nationality.
func parseSecondNations(cell string) []string {
	if strings.TrimSpace(cell) == "" {
		return nil
	}
	var nations []string
	for _, part := range strings.Split(cell, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if name, ok := FifaCountryCodes[strings.ToUpper(part)]; ok {
			part = name
		}
		nations = append(nations, safeNationalityInterning.SafeIntern(part))
	}
	return nations
}

// parseBoundedInt parses an integer cell in [minimum, maximum]; anything else is 0 (absent).
func parseBoundedInt(cell string, minimum, maximum int) int {
	value, err := strconv.Atoi(cell)
	if err != nil || value < minimum || value > maximum {
		return 0
	}
	return value
}

// currentAbility is the CA every consumer reads: SaveCA when present, else the estimate.
func currentAbility(player *Player) int {
	if player.SaveCA > 0 {
		return player.SaveCA
	}
	return CalculateCAS(player)
}
