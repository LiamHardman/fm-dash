package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestFilterChatModels(t *testing.T) {
	got := filterChatModels([]string{
		"gpt-5", "text-embedding-3-small", "whisper-1", "gpt-4o-mini", "tts-1",
		"dall-e-3", "omni-moderation-latest", "gpt-5", "gpt-realtime", "gpt-image-1",
	})
	want := []string{"gpt-4o-mini", "gpt-5"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("filterChatModels = %v, want %v", got, want)
	}

	// Everything filtered -> fall back to the unfiltered list rather than an empty dropdown.
	got = filterChatModels([]string{"whisper-1", "tts-1"})
	if !reflect.DeepEqual(got, []string{"tts-1", "whisper-1"}) {
		t.Fatalf("fallback = %v", got)
	}

	if got := filterChatModels(nil); got == nil || len(got) != 0 {
		t.Fatalf("nil input should give empty non-nil slice, got %#v", got)
	}
}

func TestLLMModelsHandler(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"bad key"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"object":"list","data":[
			{"id":"zeta-model","object":"model","created":0,"owned_by":"x"},
			{"id":"text-embedding-3-large","object":"model","created":0,"owned_by":"x"},
			{"id":"alpha-model","object":"model","created":0,"owned_by":"x"}]}`))
	}))
	defer provider.Close()

	// The local-dev path is the only one that may reach a loopback server; the
	// header-supplied base URL path is SSRF-hardened and would (correctly) refuse it.
	t.Setenv("ENVIRONMENT", "development")
	t.Setenv("LOCAL_LLM_BASE_URL", provider.URL)
	t.Setenv("OPENAI_API_KEY", "")

	call := func(method, key string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/llm/models", nil)
		if key != "" {
			req.Header.Set("X-OpenAI-Api-Key", key)
		}
		rec := httptest.NewRecorder()
		llmModelsHandler(rec, req)
		return rec
	}

	rec := call(http.MethodPost, "test-key")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var body struct{ Models []string }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(body.Models, []string{"alpha-model", "zeta-model"}) {
		t.Fatalf("models = %v", body.Models)
	}

	if rec := call(http.MethodPost, ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing key: status = %d", rec.Code)
	}
	if rec := call(http.MethodPost, "wrong-key"); rec.Code != http.StatusBadGateway {
		t.Fatalf("bad key: status = %d", rec.Code)
	}
	if rec := call(http.MethodGet, "test-key"); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET: status = %d", rec.Code)
	}
}

func TestLLMModelsHandlerRejectsPrivateBaseURL(t *testing.T) {
	t.Setenv("LOCAL_LLM_BASE_URL", "")
	req := httptest.NewRequest(http.MethodPost, "/api/llm/models", nil)
	req.Header.Set("X-OpenAI-Api-Key", "k")
	req.Header.Set("X-OpenAI-Base-URL", "http://169.254.169.254/v1")
	rec := httptest.NewRecorder()
	llmModelsHandler(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 for non-https base URL", rec.Code)
	}
}
