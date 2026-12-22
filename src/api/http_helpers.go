package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"

	pb "api/proto"
)

// setCORSHeaders sets secure CORS headers based on the request origin
func setCORSHeaders(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")

	// Define allowed origins for production
	corsOrigins := os.Getenv("CORS_ALLOWED_ORIGINS")
	var allowedOrigins []string
	if corsOrigins != "" {
		allowedOrigins = strings.Split(corsOrigins, ",")
		for i, origin := range allowedOrigins {
			allowedOrigins[i] = strings.TrimSpace(origin)
		}
	} else {
		allowedOrigins = []string{
			"http://localhost:3000",  // Development frontend
			"http://localhost:8080",  // Production nginx
			"https://localhost:8080", // Production nginx with SSL
		}
	}

	// Check if the origin is in our allowed list
	for _, allowedOrigin := range allowedOrigins {
		if origin == allowedOrigin {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			return
		}
	}

	// If no allowed origin matches, don't set CORS headers (more secure default)
	// For completely public APIs, you might set a restrictive default here
}

func writeGenericJSONDataResponse(ctx context.Context, w http.ResponseWriter, r *http.Request, response map[string]interface{}, datasetID, dataType, name string) {
	jsonData, err := json.Marshal(response)
	if err != nil {
		logError(ctx, "Failed to marshal generic data response",
			"error", err,
			"dataset_id", datasetID,
			"type", dataType,
			"name", name)
		WriteErrorResponse(w, r, "response_encoding_failed", "Internal server error", nil, http.StatusInternalServerError)
		return
	}

	protoResponse := &pb.GenericResponse{
		Data: string(jsonData),
	}

	if err := WriteResponse(w, r, protoResponse); err != nil {
		logError(ctx, "Failed to write generic data response",
			"error", err,
			"dataset_id", datasetID,
			"type", dataType,
			"name", name)
		WriteErrorResponse(w, r, "response_error", "Internal server error", nil, http.StatusInternalServerError)
	}
}
