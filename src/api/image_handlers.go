package main

import (
	"fmt"
	"net/http"
	"os"

	"go.opentelemetry.io/otel/attribute"

	apperrors "api/errors"
)

// facesHandler serves player face images from external API, S3 or local storage
func facesHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ctx, span := StartSpan(ctx, "handlers.faces")
	defer span.End()

	// Only allow GET requests
	if r.Method != http.MethodGet {
		WriteErrorResponse(w, r, "method_not_allowed", "Method not allowed", nil, http.StatusMethodNotAllowed)
		return
	}

	// Extract UID from query parameters
	uid := r.URL.Query().Get("uid")
	if uid == "" {
		logWarn(ctx, "Missing uid parameter in faces request")
		WriteErrorResponse(w, r, "missing_uid_parameter", "Missing 'uid' parameter", nil, http.StatusBadRequest)
		return
	}

	// Validate UID format for security (prevent path injection)
	if err := validateID(uid, 100); err != nil {
		logWarn(ctx, "Invalid UID format", "error", apperrors.WrapErrInvalidUID(sanitizeForLogging(uid), err))
		WriteErrorResponse(w, r, "invalid_uid_format", "Invalid UID format", nil, http.StatusBadRequest)
		return
	}

	logDebug(ctx, "Processing face image request", "uid", sanitizeForLogging(uid))

	// Check if IMAGE_API_URL is configured - if so, redirect to external API
	if imageAPIURL := os.Getenv("IMAGE_API_URL"); imageAPIURL != "" {
		externalURL := fmt.Sprintf("%s/face/%s.png?width=256", imageAPIURL, uid)
		logInfo(ctx, "Redirecting to external image API", "url", externalURL)

		SetSpanAttributes(ctx, attribute.String("resolution.path", "external_redirect"))
		RecordAssetResolution(ctx, "face", "external_redirect")

		// Set appropriate headers for redirect
		setCORSHeaders(w, r)
		http.Redirect(w, r, externalURL, http.StatusFound)
		return
	}

	// Set appropriate headers for image response
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400") // Cache for 24 hours
	setCORSHeaders(w, r)

	// Construct the face image filename
	faceFileName := uid + ".png"

	// Try S3 first if configured
	if s3Storage := underlyingS3Storage(); s3Storage != nil && s3Storage.client != nil {
		logDebug(ctx, "Attempting to retrieve face from S3", "filename", sanitizeForLogging(faceFileName))

		// Get face image from S3
		if err := s3Storage.getFaceImage(ctx, faceFileName, w); err != nil {
			logWarn(ctx, "Failed to retrieve face from S3", "filename", sanitizeForLogging(faceFileName), "error", err)
			// Fall through to local storage
		} else {
			logInfo(ctx, "Successfully served face from S3", "filename", sanitizeForLogging(faceFileName))
			SetSpanAttributes(ctx, attribute.String("resolution.path", "s3_hit"))
			RecordAssetResolution(ctx, "face", "s3_hit")
			return
		}
	}

	// Try local storage as fallback
	facesDir := getFacesDirectory()

	// Safely construct the file path to prevent path injection
	faceFilePath, err := validateAndJoinPath(facesDir, faceFileName)
	if err != nil {
		logWarn(ctx, "Face path validation failed", "error", apperrors.WrapErrInvalidFilePath(sanitizeForLogging(uid), err))
		WriteErrorResponse(w, r, "invalid_file_path", "Invalid file path", nil, http.StatusBadRequest)
		return
	}

	logDebug(ctx, "Attempting to retrieve face from local storage", "path", sanitizeForLogging(faceFilePath))

	// Check if file exists
	if _, err := os.Stat(faceFilePath); os.IsNotExist(err) {
		logWarn(ctx, "Face image not found", "path", sanitizeForLogging(faceFilePath))

		// Attempt regen fallback using the player's nationality (FIFA code).
		if nationality := r.URL.Query().Get("nationality"); nationality != "" {
			if serveRegenFace(ctx, w, r, uid, nationality) {
				logInfo(ctx, "Served regen fallback face", "nationality", sanitizeForLogging(nationality))
				SetSpanAttributes(ctx, attribute.String("resolution.path", "regen_fallback"))
				RecordAssetResolution(ctx, "face", "regen_fallback")
				return
			}
		}

		SetSpanAttributes(ctx, attribute.String("resolution.path", "not_found"))
		RecordAssetResolution(ctx, "face", "not_found")
		WriteErrorResponse(w, r, "image_not_found", "Face image not found", nil, http.StatusNotFound)
		return
	}

	// Serve the file
	http.ServeFile(w, r, faceFilePath)
	logInfo(ctx, "Successfully served face from local storage", "path", sanitizeForLogging(faceFilePath))
	SetSpanAttributes(ctx, attribute.String("resolution.path", "local_hit"))
	RecordAssetResolution(ctx, "face", "local_hit")
}

// getFacesDirectory returns the directory path for local face storage
func getFacesDirectory() string {
	facesDir := os.Getenv("FACES_DIR")
	if facesDir == "" {
		facesDir = "./faces" // Default to "./faces" directory
	}
	return facesDir
}

// logosHandler serves team logo images from external API, S3 or local storage
func logosHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ctx, span := StartSpan(ctx, "handlers.logos")
	defer span.End()

	// Only allow GET requests
	if r.Method != http.MethodGet {
		WriteErrorResponse(w, r, "method_not_allowed", "Method not allowed", nil, http.StatusMethodNotAllowed)
		return
	}

	// Extract team ID from query parameters
	teamID := r.URL.Query().Get("teamId")
	if teamID == "" {
		logWarn(ctx, "Missing teamId parameter in logos request")
		WriteErrorResponse(w, r, "missing_team_id_parameter", "Missing 'teamId' parameter", nil, http.StatusBadRequest)
		return
	}

	// Validate team ID format for security (prevent path injection)
	if err := validateID(teamID, 100); err != nil {
		logWarn(ctx, "Invalid team ID format", "error", apperrors.WrapErrInvalidTeamID(sanitizeForLogging(teamID), err))
		WriteErrorResponse(w, r, "invalid_team_id_format", "Invalid team ID format", nil, http.StatusBadRequest)
		return
	}

	logDebug(ctx, "Processing team logo request", "teamId", sanitizeForLogging(teamID))

	// Check if IMAGE_API_URL is configured - if so, redirect to external API
	if externalURL := externalTeamLogoURL(teamID); externalURL != "" {
		logInfo(ctx, "Redirecting to external image API", "url", externalURL)

		SetSpanAttributes(ctx, attribute.String("resolution.path", "external_redirect"))
		RecordAssetResolution(ctx, "logo", "external_redirect")

		// Set appropriate headers for redirect
		setCORSHeaders(w, r)
		http.Redirect(w, r, externalURL, http.StatusFound)
		return
	}

	// Set appropriate headers for image response
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400") // Cache for 24 hours
	setCORSHeaders(w, r)

	// Construct the logo image filename
	logoFileName := teamID + ".png"

	// Try S3 first if configured
	if s3Storage := underlyingS3Storage(); s3Storage != nil && s3Storage.client != nil {
		logDebug(ctx, "Attempting to retrieve logo from S3", "filename", sanitizeForLogging(logoFileName))

		// Get logo image from S3
		if err := s3Storage.getTeamLogo(ctx, logoFileName, w); err != nil {
			logWarn(ctx, "Failed to retrieve logo from S3", "filename", sanitizeForLogging(logoFileName), "error", err)
			// Fall through to local storage
		} else {
			logDebug(ctx, "Successfully served logo from S3", "filename", sanitizeForLogging(logoFileName))
			SetSpanAttributes(ctx, attribute.String("resolution.path", "s3_hit"))
			RecordAssetResolution(ctx, "logo", "s3_hit")
			return
		}
	}

	// Try local storage as fallback.
	logoFilePath, err := localTeamLogoPathForHandler(teamID)
	if err != nil && !os.IsNotExist(err) {
		logWarn(ctx, "Logo path validation failed", "error", apperrors.WrapErrInvalidFilePathForTeamID(sanitizeForLogging(teamID), err))
		WriteErrorResponse(w, r, "invalid_file_path", "Invalid file path", nil, http.StatusBadRequest)
		return
	}

	logInfo(ctx, "Attempting to retrieve logo from local storage", "path", sanitizeForLogging(logoFilePath))

	// Check if file exists
	if err != nil || logoFilePath == "" {
		logWarn(ctx, "Team logo not found", "path", sanitizeForLogging(logoFilePath))
		SetSpanAttributes(ctx, attribute.String("resolution.path", "not_found"))
		RecordAssetResolution(ctx, "logo", "not_found")
		WriteErrorResponse(w, r, "logo_not_found", "Team logo not found", nil, http.StatusNotFound)
		return
	}

	// Serve the file
	http.ServeFile(w, r, logoFilePath)
	logInfo(ctx, "Successfully served logo from local storage", "path", sanitizeForLogging(logoFilePath))
	SetSpanAttributes(ctx, attribute.String("resolution.path", "local_hit"))
	RecordAssetResolution(ctx, "logo", "local_hit")
}

// getLogosDirectory returns the directory path for local logo storage
func getLogosDirectory() string {
	logosDir := os.Getenv("LOGOS_DIR")
	if logosDir == "" {
		logosDir = "./logos" // Default to "./logos" directory
	}
	return logosDir
}
