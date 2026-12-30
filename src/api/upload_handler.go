package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// getMaxUploadSize reads the MAX_UPLOAD_SIZE environment variable and returns the size in bytes.
// If not set or invalid, defaults to 20MB.
func getMaxUploadSize() int64 {
	envValue := os.Getenv("MAX_UPLOAD_SIZE")

	if envValue == "" {
		return 20 * 1024 * 1024 // Default 20MB
	}

	// Parse as integer (expecting value in MB)
	sizeInMB, err := strconv.Atoi(envValue)
	if err != nil || sizeInMB <= 0 {
		logWarn(context.Background(), "Invalid MAX_UPLOAD_SIZE environment variable '%s', defaulting to 20MB", envValue)
		return 20 * 1024 * 1024 // Default 20MB
	}

	result := int64(sizeInMB) * 1024 * 1024
	return result
}

// getFileSizeLimitErrorMessage returns the user-facing error message with the current upload limit
func getFileSizeLimitErrorMessage() string {
	maxUploadSizeMB := getMaxUploadSize() / (1024 * 1024)
	return fmt.Sprintf("Only 10,000 players or less can be in a given dataset. (Max file size: %dMB)", maxUploadSizeMB)
}

// uploadHandler handles POST requests for uploading HTML player files.
// It parses the file, processes player data concurrently, and stores the results.
func uploadHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if r.Method != http.MethodPost {
		WriteErrorResponse(w, r, "method_not_allowed", "Only POST method is allowed", nil, http.StatusMethodNotAllowed)
		return
	}
	startTime := time.Now()

	// Start comprehensive tracing
	ctx, span := StartSpan(ctx, "upload.handler")
	defer span.End()

	// Track active requests
	IncrementActiveRequests(ctx, "/upload")
	defer DecrementActiveRequests(ctx, "/upload")

	// Record API operation metrics at the end
	defer func() {
		status := http.StatusOK
		//nolint:staticcheck // SA9003: empty branch is intentional for future use
		// TODO: Add span status checking logic here when needed
		RecordAPIOperation(ctx, r.Method, "/upload", status, time.Since(startTime))
	}()

	SetSpanAttributes(ctx,
		attribute.String("http.method", r.Method),
		attribute.String("http.route", "/upload"),
		attribute.Int64("http.request.content_length", r.ContentLength),
	)

	file, ok := readUploadedFile(ctx, w, r)
	if !ok {
		return
	}
	options, ok := readUploadOptions(ctx, w, r)
	if !ok {
		return
	}
	if answerDuplicateUpload(ctx, w, r, file, options) {
		return
	}

	parseStartTime := time.Now()
	if err := EnsureConfigInitialized(5 * time.Second); err != nil {
		logWarn(ctx, "Using fallback calculation configuration", "error", err)
	}
	roleSet := roleSetOfSave(options.saveContext)
	parseTimer := CreateParseTimerWithContext(ctx, "file_parsing")
	parsed, err := ParsePlayers(ctx, bytes.NewReader(file.content), ParseOptions{
		Format: file.format, Stage: "enhanced", Workers: min(runtime.GOMAXPROCS(0), 256),
		RoleSet: roleSet,
	})
	if parsed != nil {
		parseTimer.Finish(int64(parsed.Counts.Accepted), int64(parsed.Counts.Errors))
	} else {
		parseTimer.Finish(0, 1)
	}
	if err != nil {
		WriteErrorResponse(w, r, "parse_error", err.Error(), nil, http.StatusUnprocessableEntity)
		return
	}
	file.content = nil // up to 100 MB that nothing below needs
	playersList := parsed.Players
	finalDatasetCurrencySymbol := parsed.Currency

	parseDuration := time.Since(parseStartTime)
	datasetID := uuid.New().String()
	if options.isReplace() {
		// Consumed only now, so a failed parse leaves the Partial dataset replaceable.
		if !checkPartialDataset(options.replaceDatasetID, options.replaceToken, true) {
			writePartialDatasetUnavailable(w, r)
			return
		}
		datasetID = options.replaceDatasetID
	}

	// Debug logging for dataset upload
	logDebug(ctx, "Dataset upload processing",
		"dataset_id", datasetID,
		"player_count", len(playersList),
		"currency", finalDatasetCurrencySymbol,
		"parse_duration_ms", parseDuration.Milliseconds())

	// Publish at once, without percentiles; the Dataset is persisted once, after percentiles
	// (below). Normalise MBR first: the published Dataset is read-only.
	ctx, storageSpan := StartSpan(ctx, "storage.publish_upload")
	SetSpanAttributes(ctx,
		attribute.String("dataset.id", datasetID),
		attribute.Int("dataset.player_count", len(playersList)),
		attribute.String("dataset.currency", finalDatasetCurrencySymbol),
	)
	keepLeagueTables(ctx, datasetID, options)
	keepSaveContext(ctx, datasetID, options) // first, so that nothing derived misses it
	linkPlayerImages(ctx, datasetID, options)
	// The parsed array becomes the published Dataset's (no copy): from here on it is read-only.
	NormalizeMBRScoresRelativeToMax(playersList)
	published := publishOwnedPlayers(datasetID, playersList, finalDatasetCurrencySymbol, roleSet)
	storageSpan.End()

	logDebug(ctx, "Player data published",
		"dataset_id", datasetID,
		"player_count", len(playersList),
		"parse_duration", parseDuration,
		"currency_symbol", finalDatasetCurrencySymbol)

	// Extract roles from processed players for immediate response
	roles := extractRolesFromPlayers(playersList)

	// The response echoes every player, streamed from the published Dataset.
	response := UploadResponse{
		DatasetID:              datasetID,
		Message:                "File uploaded and processed successfully.",
		DetectedCurrencySymbol: finalDatasetCurrencySymbol,
		Roles:                  roles, // Return available roles
		PercentilesReady:       false, // Percentiles will be calculated asynchronously

		PlayerCount:      len(playersList),
		ParseCounts:      &parsed.Counts,
		ParseDiagnostics: parsed.Diagnostics,
	}
	if options.squadPhase {
		token, err := registerPartialDataset(datasetID)
		if err != nil {
			WriteErrorResponse(w, r, "token_error", "Could not start the save import", nil, http.StatusInternalServerError)
			return
		}
		response.ReplaceToken = token
	}
	if options.careerHistory {
		response.CareerHistoryToken = careerHistoryTokenFor(ctx, datasetID)
	}
	// The save is pending from before the client is answered, so neither a status request nor a
	// shutdown can miss it.
	var finishSave func(error)
	if !options.squadPhase {
		finishSave = datasetSaves.begin(datasetID)
		defer func() {
			if finishSave != nil { // not handed to the background goroutine: a panic
				finishSave(ErrUploadInterrupted)
			}
		}()
	}
	if err := writeUploadEcho(ctx, w, r, response, published, options.echoPlayers); err != nil {
		// The status line has gone: the client sees a truncated body. The Dataset is
		// published, so its percentiles and persist still go ahead.
		logWarn(ctx, "Upload response stream ended early", "dataset_id", datasetID, "error", err)
	}

	if options.squadPhase {
		// A Partial dataset lives in memory until its full upload replaces it: no percentiles
		// (pages compute squad-relative ones per request) and no persist.
		RecordBusinessOperation(ctx, "save_import_squad_published", true, nil)
		return
	}

	// Register the in-progress calculation so the first GET request waits for it
	// instead of re-running percentile calculation from scratch concurrently.
	percentilesDone := registerPendingPercentileCalc(datasetID)
	saveDone := finishSave
	finishSave = nil
	go completeUpload(published, file.hash, percentilesDone, saveDone)

	if uploadPlayerCount != nil {
		uploadPlayerCount.Record(ctx, float64(len(playersList)))
	}
	if uploadDatasetSizeBytes != nil {
		uploadDatasetSizeBytes.Record(ctx, float64(file.size))
	}
	RecordBusinessOperation(ctx, "file_upload_completed", true, nil)
}

// uploadedFile is the player export sent to /api/upload, inflated if it was compressed.
type uploadedFile struct {
	name    string // as uploaded
	format  string // csv or html
	content []byte
	size    int64  // bytes received, before inflating
	hash    string // of content, for duplicate detection
}

// readUploadedFile reads and checks the uploaded file. When it cannot, it answers the request
// and returns false.
func readUploadedFile(ctx context.Context, w http.ResponseWriter, r *http.Request) (*uploadedFile, bool) {
	// Check Content-Length first for a quick answer, though it can be spoofed.
	if r.ContentLength > getMaxUploadSize() {
		logWarn(ctx, "Upload rejected: Content-Length exceeds limit",
			"content_length_bytes", r.ContentLength,
			"max_size_bytes", getMaxUploadSize())
		SetSpanAttributes(ctx, attribute.String("upload.rejection_reason", "content_length_exceeded"))
		WriteErrorResponse(w, r, "content_length_exceeded", getFileSizeLimitErrorMessage(), nil, http.StatusRequestEntityTooLarge)
		return nil, false
	}

	// ParseMultipartForm will also respect the maxMemory argument for in-memory parts,
	// but the total request size is what we're primarily concerned with for the file part.
	// We'll check the actual file size after getting the file.
	if err := r.ParseMultipartForm(32 << 20); err != nil { // 32MB for other form data, not the file itself immediately
		WriteErrorResponse(w, r, "multipart_parse_failed", "Error parsing multipart form: "+err.Error(), nil, http.StatusBadRequest)
		return nil, false
	}

	AddSpanEvent(ctx, "multipart.form.parsed")

	file, handler, err := r.FormFile("playerFile")
	if err != nil {
		WriteErrorResponse(w, r, "file_retrieval_failed", "Error retrieving the file: "+err.Error(), nil, http.StatusBadRequest)
		return nil, false
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			RecordError(ctx, closeErr, "Failed to close uploaded file")
		}
	}()

	// Validate actual file size by reading content (more secure than relying on headers)
	limitedReader := http.MaxBytesReader(w, file, getMaxUploadSize())
	fileContent, err := io.ReadAll(limitedReader)
	if err != nil {
		logWarn(ctx, "Upload rejected: File content exceeds size limit or read error",
			"max_size_bytes", getMaxUploadSize(),
			"filename", handler.Filename)
		WriteErrorResponse(w, r, "file_size_exceeded", getFileSizeLimitErrorMessage(), nil, http.StatusRequestEntityTooLarge)
		return nil, false
	}

	actualFileSize := int64(len(fileContent))
	SetSpanAttributes(ctx,
		attribute.String("file.name", handler.Filename),
		attribute.Int64("file.size", actualFileSize),
		attribute.String("file.content_type", handler.Header.Get("Content-Type")),
		attribute.Int64("file.size_from_header", handler.Size),
	)

	logDebug(ctx, "File uploaded",
		"filename", handler.Filename,
		"size_bytes", actualFileSize)

	// Enforce the 50MB limit on the actual file size
	if actualFileSize > getMaxUploadSize() {
		logWarn(ctx, "Upload rejected: File size exceeds limit",
			"filename", handler.Filename,
			"file_size_bytes", actualFileSize,
			"max_size_bytes", getMaxUploadSize())
		SetSpanAttributes(ctx, attribute.String("upload.rejection_reason", "file_size_exceeded"))
		WriteErrorResponse(w, r, "file_size_exceeded", getFileSizeLimitErrorMessage(), nil, http.StatusRequestEntityTooLarge)
		return nil, false
	}

	// The browser FM27 save import sends a gzipped CSV; inflate it before hashing so
	// duplicate detection and format detection see the export itself.
	filename, fileContent, err := decodeCompressedUpload(handler.Filename, fileContent)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, errDecompressedUploadTooLarge) {
			status = http.StatusRequestEntityTooLarge
		}
		WriteErrorResponse(w, r, "decompression_failed", err.Error(), nil, status)
		return nil, false
	}

	format := "html"
	if strings.HasSuffix(strings.ToLower(filename), ".csv") {
		format = "csv"
	}
	return &uploadedFile{
		name: handler.Filename, format: format, content: fileContent,
		size: actualFileSize, hash: calculateFileHash(fileContent),
	}, true
}

// uploadOptions are the form fields that go with the file.
type uploadOptions struct {
	// A browser save import uploads in two phases (see save_import.go): a Partial dataset of
	// the managed club's squad, then the whole table replacing it under the same id.
	squadPhase       bool
	replaceDatasetID string // empty unless this upload replaces a Partial dataset
	replaceToken     string
	echoPlayers      bool // false (echo=none) answers without the player rows
	careerHistory    bool // a Career history follows, and needs an upload token
	saveContext      *SaveContext
	leagueTables     *LeagueTablesDocument
	previousDatasets []string // the browser's earlier imports (player_image_carry.go)
}

func (o *uploadOptions) isReplace() bool { return o.replaceDatasetID != "" }

// readUploadOptions reads the form fields. When they are invalid, it answers the request and
// returns false.
func readUploadOptions(ctx context.Context, w http.ResponseWriter, r *http.Request) (*uploadOptions, bool) {
	o := &uploadOptions{
		squadPhase:       r.FormValue("importPhase") == "squad",
		replaceDatasetID: r.FormValue("replaceDatasetId"),
		replaceToken:     r.FormValue("replaceToken"),
		echoPlayers:      r.FormValue("echo") != "none",
		previousDatasets: parsePreviousDatasets(r.FormValue("previousDatasets")),
	}
	o.careerHistory = r.FormValue("careerHistory") == "pending" && !o.squadPhase
	if o.squadPhase && o.isReplace() {
		WriteErrorResponse(w, r, "invalid_import_phase", "A squad upload cannot replace a dataset", nil, http.StatusBadRequest)
		return nil, false
	}
	if o.isReplace() && !checkPartialDataset(o.replaceDatasetID, o.replaceToken, false) {
		writePartialDatasetUnavailable(w, r)
		return nil, false
	}
	// The Save context (save_context.go) is metadata: a bad one is logged and dropped rather
	// than failing the import.
	if raw := r.FormValue("saveContext"); raw != "" {
		saveContext, err := parseSaveContext(raw)
		if err != nil {
			logWarn(ctx, "Ignoring invalid save context", "error", err.Error())
		} else {
			o.saveContext = saveContext
		}
	}
	// So are the league tables (league_tables.go).
	if raw := r.FormValue("leagueTables"); raw != "" {
		leagueTables, err := parseLeagueTables(raw)
		if err != nil {
			logWarn(ctx, "Ignoring invalid league tables", "error", err.Error())
		} else {
			o.leagueTables = leagueTables
		}
	}
	SetSpanAttributes(ctx,
		attribute.Bool("upload.squad_phase", o.squadPhase),
		attribute.Bool("upload.replace", o.isReplace()),
		attribute.Bool("upload.echo_players", o.echoPlayers),
	)
	return o, true
}

// keepSaveContext stores the upload's Save context, if it has one, for a Dataset.
func keepSaveContext(ctx context.Context, datasetID string, options *uploadOptions) {
	if options.saveContext == nil {
		return
	}
	if err := storeSaveContext(datasetID, options.saveContext); err != nil {
		logWarn(ctx, "Could not store the save context", "dataset_id", datasetID, "error", err.Error())
	}
}

func writePartialDatasetUnavailable(w http.ResponseWriter, r *http.Request) {
	WriteErrorResponse(w, r, "partial_dataset_unavailable", "The dataset to replace is not a pending save import on this server", nil, http.StatusConflict)
}

// answerDuplicateUpload answers with the stored Dataset when the same file was uploaded before,
// and reports whether it did.
func answerDuplicateUpload(ctx context.Context, w http.ResponseWriter, r *http.Request, file *uploadedFile, options *uploadOptions) bool {
	ctx, span := StartSpan(ctx, "duplicate.check")
	defer span.End()
	datasetID, isDuplicate := checkForDuplicateUpload(file.hash)
	shortHash := file.hash[:16] + "..." // enough to correlate log lines
	SetSpanAttributes(ctx,
		attribute.String("file.hash", shortHash),
		attribute.Bool("duplicate.found", isDuplicate),
	)
	// A Partial dataset is never persisted, and a replace must land on its own id: neither
	// short-circuits to an existing Dataset.
	if !isDuplicate || options.squadPhase || options.isReplace() {
		return false
	}

	existing, err := GetDatasetContext(r.Context(), datasetID)
	if err != nil {
		// Process the file as a new upload. The mapping goes only if the Dataset is gone, not
		// when storage could not say.
		logWarn(ctx, "Existing dataset for a duplicate upload could not be loaded",
			"filename", file.name, "dataset_id", datasetID, "error", err)
		if datasetMissing(err) {
			removeDuplicateMapping(datasetID)
		}
		return false
	}

	// The same players rated on the other game's roles: a save import of an export that was
	// uploaded as a file, or the reverse.
	if existing.RoleSet != roleSetOfSave(options.saveContext) {
		return false
	}

	logInfo(ctx, "Duplicate upload detected, redirecting to existing dataset",
		"filename", file.name, "existing_dataset_id", datasetID, "file_hash", shortHash)
	SetSpanAttributes(ctx,
		attribute.String("duplicate.existing_dataset_id", datasetID),
		attribute.String("duplicate.action", "redirect_to_existing"),
	)
	// An earlier importer did not read the leagues' reputations: importing the save again adds them.
	if options.saveContext != nil && len(options.saveContext.Leagues) > 0 && !options.squadPhase {
		keepSaveContext(ctx, datasetID, options)
		invalidateDatasetCache(datasetID)
	}
	keepLeagueTables(ctx, datasetID, options) // likewise
	linkPlayerImages(ctx, datasetID, options)
	// Answer with the existing Dataset's echo, in the normal upload shape, so the client needs
	// no load afterwards. A duplicate mapping exists only once the Dataset has been persisted,
	// which is after its percentiles.
	response := UploadResponse{
		DatasetID:              datasetID,
		Message:                "Duplicate file detected. Redirected to existing dataset.",
		DetectedCurrencySymbol: existing.Currency,
		Roles:                  extractRolesFromPlayers(existing.Players),
		PercentilesReady:       true,
		PlayerCount:            len(existing.Players),
	}
	if options.careerHistory {
		response.CareerHistoryToken = careerHistoryTokenFor(ctx, datasetID)
	}
	if err := writeUploadEcho(ctx, w, r, response, existing, options.echoPlayers); err != nil {
		logWarn(ctx, "Duplicate upload response stream ended early", "dataset_id", datasetID, "error", err)
	}
	RecordBusinessOperation(ctx, "duplicate_upload_detected", true, nil)
	return true
}

// completeUpload calculates the percentiles of a newly published Dataset, publishes the enriched
// version and saves it. It runs after the client has been answered.
func completeUpload(published *Dataset, fileHash string, percentilesDone chan struct{}, saveDone func(error)) {
	ctx, asyncSpan := StartSpan(context.Background(), "async.percentile_calculation")
	defer asyncSpan.End()

	SetSpanAttributes(ctx,
		attribute.String("dataset.id", published.ID),
		attribute.Int("player_count", len(published.Players)),
	)

	logInfo(ctx, "Starting async percentile calculation for dataset %s", published.ID)
	startTime := time.Now()

	// Copy-on-write: the enriched version is a new header array over the published players,
	// each with fresh percentile storage; everything else stays shared (and unwritten).
	enriched := slices.Clone(published.Players)
	resetPercentileOverlay(enriched)
	CalculatePlayerPerformancePercentiles(enriched)

	// Log top 25 MBR players after calculations are complete
	logTop25OverallPlayers(enriched)

	// Publish the enriched Dataset, then signal completion: the publication must come
	// before completePendingPercentileCalc unblocks any waiting GET handler. The persist
	// comes last; readers do not wait for it.
	ds := publishOwnedPlayers(published.ID, enriched, published.Currency, published.RoleSet)
	completePendingPercentileCalc(published.ID, percentilesDone)
	calculationTime := time.Since(startTime)
	saveDone(persistUploadedDataset(ctx, ds, fileHash))

	logInfo(ctx, "Completed async percentile calculation for dataset %s in %v", published.ID, calculationTime)

	if fileProcessingDuration != nil {
		fileProcessingDuration.Record(ctx, calculationTime.Seconds(), metric.WithAttributes(
			attribute.String("processing.operation", "percentile_calculation"),
		))
	}
	RecordBusinessOperation(ctx, "async_percentile_calculation_completed", true, nil)
}

// extractRolesFromPlayers extracts unique roles from the player data
func extractRolesFromPlayers(players []Player) []string {
	roleSet := make(map[string]bool)

	for _, player := range players {
		// Extract roles from role-specific overalls
		for _, roleOverall := range player.RoleOveralls() {
			if roleOverall.RoleName != "" {
				roleSet[roleOverall.RoleName] = true
			}
		}

		// Extract roles from position groups
		for _, positionGroup := range player.PositionGroups() {
			if positionGroup != "" {
				roleSet[positionGroup] = true
			}
		}
	}

	// Convert map to slice
	roles := make([]string, 0, len(roleSet))
	for role := range roleSet {
		roles = append(roles, role)
	}

	// Sort for consistent output
	sort.Strings(roles)
	return roles
}

// basicEchoPlayer fills the upload echo's defaults into the echo's copy of a player: empty
// storage and slices for missing ones, and 50 for an Overall of 0. It gives the copy new storage,
// never writing into the shared player's.
func basicEchoPlayer(p *Player) {
	if !p.HasRawAttrs() {
		p.InitRawAttrs(0)
	}
	if !p.HasAttrs() {
		p.InitAttrs(0)
	}
	if !p.HasStats() {
		p.InitStats(0)
	}
	if !p.HasPercentiles() {
		p.InitPercentiles()
	}
	orEmpty := func(list []string) []string {
		if list == nil {
			return []string{}
		}
		return list
	}
	p.SetPositionLists(orEmpty(p.ParsedPositions()), orEmpty(p.ShortPositions()), orEmpty(p.PositionGroups()))
	if !p.HasRoleOveralls() {
		p.SetRoleOveralls(make([]RoleOverallScore, 0))
	}
	if p.Overall() == 0 {
		p.SetOverall(50) // Default value
	}
}

// writeUploadEcho streams an upload response: response's fields, in UploadResponse's order, with
// ds's players as the echo (each with the upload defaults, and without percentiles: the echo
// never carries them) and the list's attributeFormats.
func writeUploadEcho(ctx context.Context, w http.ResponseWriter, r *http.Request, response UploadResponse, ds *Dataset, echoPlayers bool) error {
	w.Header().Set("Content-Type", "application/json")
	setCORSHeaders(w, r)
	o := &jsonObjectWriter{w: w}
	o.field("datasetId", response.DatasetID)
	o.field("message", response.Message)
	if response.DetectedCurrencySymbol != "" {
		o.field("detectedCurrencySymbol", response.DetectedCurrencySymbol)
	}
	list := playerList{players: ds.Players, overlay: func(row *Player) {
		row.ClearPercentiles()
		basicEchoPlayer(row)
	}}
	if echoPlayers && list.len() > 0 {
		o.players(ctx, "players", list)
	}
	if response.ReplaceToken != "" {
		o.field("replaceToken", response.ReplaceToken)
	}
	if response.CareerHistoryToken != "" {
		o.field("careerHistoryToken", response.CareerHistoryToken)
	}
	if len(response.Roles) > 0 {
		o.field("roles", response.Roles)
	}
	o.field("percentilesReady", response.PercentilesReady)
	o.field("playerCount", response.PlayerCount)
	if response.ParseCounts != nil {
		o.field("parseCounts", response.ParseCounts)
	}
	if len(response.ParseDiagnostics) > 0 {
		o.field("parseDiagnostics", response.ParseDiagnostics)
	}
	if echoPlayers {
		o.field("attributeFormats", list.formats().listFormats())
	}
	return o.close()
}

// logTop25OverallPlayers logs the top 25 players by overall rating with their MBR breakdown
func logTop25OverallPlayers(players []Player) {
	// Sort an index slice: players may be a shared Dataset.
	order := datasetIndices(len(players))
	sort.Slice(order, func(i, j int) bool {
		return players[order[i]].Overall() > players[order[j]].Overall()
	})

	// Log top 25
	LogInfo("=== TOP 25 OVERALL RATING PLAYERS (WITH MBR BREAKDOWN) ===")
	for i := 0; i < 25 && i < len(order); i++ {
		player := players[order[i]]
		ageInt, _ := strconv.Atoi(player.Age())
		valueScore := getExpectedValuePerRating(float64(player.Overall()))
		baseRating := player.Overall() / 2
		ageModifier := getAgeModifier(ageInt)
		mentalityModifier := getMentalityModifier(player.Personality())
		valueScoreContribution := int(valueScore * 1.5)

		// Calculate value score for logging
		var calculatedValueScore float64
		overall := float64(projectedOverall(ageInt, player.Overall(), player.CA(), player.PA()))
		transferValueMillions := float64(player.TransferValueAmount) / 1000000.0

		if transferValueMillions > 0 {
			valuePerRating := transferValueMillions / overall
			logValuePerRating := math.Log10(valuePerRating + 1)
			baseEfficiency := overall / (logValuePerRating + 1)

			switch {
			case overall >= 80:
				calculatedValueScore = baseEfficiency * 1.2
			case overall >= 70:
				calculatedValueScore = baseEfficiency * 1.0
			case overall >= 60:
				calculatedValueScore = baseEfficiency * 0.9
			case overall >= 55:
				calculatedValueScore = baseEfficiency * 0.8
			default:
				calculatedValueScore = baseEfficiency * 0.6
			}

			expectedValuePerRating := getExpectedValuePerRating(overall)
			if valuePerRating < expectedValuePerRating*0.7 {
				calculatedValueScore *= 1.3
			} else if valuePerRating < expectedValuePerRating*0.85 {
				calculatedValueScore *= 1.15
			}
		}

		// Calculate salary penalty for logging
		salaryPenalty := getSalaryPenalty(player.TransferValueAmount, player.WageAmount)

		// Calculate transfer value penalty for logging
		var transferValuePenalty int
		if player.TransferValueAmount > 0 {
			transferValueMillions := float64(player.TransferValueAmount) / 1000000.0
			valuePerRating := transferValueMillions / overall
			expectedValuePerRating := getExpectedValuePerRating(overall)
			priceMultiplier := valuePerRating / expectedValuePerRating

			switch {
			case priceMultiplier >= 5.0:
				transferValuePenalty = -40
			case priceMultiplier >= 4.0:
				transferValuePenalty = -30
			case priceMultiplier >= 3.0:
				transferValuePenalty = -20
			case priceMultiplier >= 2.5:
				transferValuePenalty = -15
			case priceMultiplier >= 2.0:
				transferValuePenalty = -10
			case priceMultiplier >= 1.5:
				transferValuePenalty = -5
			case priceMultiplier <= 0.5:
				transferValuePenalty = 5
			case priceMultiplier <= 0.7:
				transferValuePenalty = 2
			default:
				transferValuePenalty = 0
			}
		}

		LogInfo("Rank %d: %s (Age: %d, Overall: %d, Club: %s) - MBR: %d",
			i+1, player.Name, ageInt, player.Overall(), player.Club(), player.MBR())
		LogInfo("  Breakdown: Base=%d, Age=%d, Mentality=%d, ValueScore=%.2f (contribution=%d), TransferValuePenalty=%d, SalaryPenalty=%d, Potential=%d",
			baseRating, ageModifier, mentalityModifier, calculatedValueScore, valueScoreContribution, transferValuePenalty, salaryPenalty,
			getPotentialModifier(ageInt, player.CA(), player.PA()))
		LogInfo("  Transfer Value: %s (Â£%d), Wage: Â£%d/week", player.TransferValue(), player.TransferValueAmount, player.WageAmount)
	}
	LogInfo("=== END TOP 25 OVERALL RATING PLAYERS ===")
}
