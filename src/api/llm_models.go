package main

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"
)

// llmModelsHandler lists the models available from the caller's configured LLM provider
// so Settings can offer them in a dropdown instead of a free-text field. It uses the same
// headers as the three LLM features (API key, optional base URL) and the same
// newLLMClient, so a custom endpoint goes through the identical SSRF-hardened client --
// this route must not become a way around that.
//
// POST rather than GET: the request carries the user's API key, and POST keeps any
// intermediary from caching the response against a URL.
func llmModelsHandler(w http.ResponseWriter, r *http.Request) {
	setCORSHeaders(w, r)
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		writeLLMModelsError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	apiKey := r.Header.Get("X-OpenAI-Api-Key")
	if apiKey == "" {
		apiKey = whoToSignEnvAPIKey()
	}
	if apiKey == "" {
		writeLLMModelsError(w, http.StatusBadRequest, "no API key provided — add one above first")
		return
	}

	client, err := newLLMClient(apiKey, readLLMRequestConfig(r))
	if err != nil {
		writeLLMModelsError(w, http.StatusBadRequest, err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	var ids []string
	pager := client.Models.ListAutoPaging(ctx)
	for pager.Next() {
		ids = append(ids, pager.Current().ID)
		if len(ids) >= 5000 { // defensive cap against a misbehaving endpoint
			break
		}
	}
	if err := pager.Err(); err != nil {
		logWarn(r.Context(), "Listing LLM models failed", "error", err.Error())
		writeLLMModelsError(w, http.StatusBadGateway, "could not list models from the provider — check your API key and base URL")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string][]string{"models": filterChatModels(ids)})
}

// nonChatModelMarkers identifies model IDs that can't drive the Responses API text/tool
// loops (embeddings, speech, images, moderation, legacy completions-only models). OpenAI's
// /v1/models returns all of these alongside chat models, which would bury the useful ones.
var nonChatModelMarkers = []string{
	"embedding", "tts", "whisper", "dall-e", "moderation", "transcribe",
	"-image", "gpt-image", "realtime", "-audio", "babbage", "davinci", "sora",
}

// filterChatModels drops non-chat models, de-duplicates, and sorts the rest. If filtering
// would remove everything (an unfamiliar provider's naming), the unfiltered list is
// returned instead so the dropdown is never needlessly empty.
func filterChatModels(ids []string) []string {
	seen := make(map[string]bool, len(ids))
	var all, chat []string
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		all = append(all, id)
		lower := strings.ToLower(id)
		keep := true
		for _, marker := range nonChatModelMarkers {
			if strings.Contains(lower, marker) {
				keep = false
				break
			}
		}
		if keep {
			chat = append(chat, id)
		}
	}
	result := chat
	if len(result) == 0 {
		result = all
	}
	sort.Strings(result)
	if result == nil {
		result = []string{}
	}
	return result
}

func writeLLMModelsError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
