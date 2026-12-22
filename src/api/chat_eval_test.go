package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
)

// Chat evals: the Scout Assistant against testdata/chateval/save_players.csv, a save import
// Dataset built by the browser exporter (see build-fixture.mjs) with an in-game date of
// 2027-01-15 and Northbridge FC as the managed club.
//
// TestChatEvalScriptedLoop runs in every `go test`: a scripted stand-in for the Responses API
// drives the real tool loop, so tool dispatch, outputs and the grounding check are exercised
// without a provider. TestChatEvalLive asks a real model the questions in
// testdata/chateval/cases.json and checks which tools it called, which players it cited, what
// it must not say, and that every number in its reply came from a tool result. It is opt-in:
//
//	FMDASH_CHAT_EVAL=1 OPENAI_API_KEY=... go test -run TestChatEvalLive -v .
//
// FMDASH_CHAT_EVAL_MODEL and FMDASH_CHAT_EVAL_BASE_URL override the model and endpoint, and
// FMDASH_CHAT_EVAL_REPORT writes a JSON report of every case.

const (
	chatEvalManagedClub = "Northbridge FC"
	chatEvalGameDate    = "2027-01-15"
)

func loadChatEvalPlayers(t testing.TB) []Player {
	t.Helper()
	_ = EnsureConfigInitialized(10 * time.Second)
	content, err := os.ReadFile("testdata/chateval/save_players.csv")
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParsePlayers(context.Background(), bytes.NewReader(content), ParseOptions{Format: "csv", Stage: "complete", Workers: 1})
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Counts.Errors > 0 || parsed.Counts.Rejected > 0 {
		t.Fatalf("fixture parse: %+v %+v", parsed.Counts, parsed.Diagnostics)
	}
	return parsed.Players
}

// withTempConfigStorage gives the test its own config storage (Managed clubs, Save contexts).
func withTempConfigStorage(t testing.TB) {
	t.Helper()
	previous := configStorage
	configStorage = &localConfigStorage{dir: t.TempDir()}
	t.Cleanup(func() { configStorage = previous })
}

// publishChatEvalDataset publishes the fixture under id, with its Managed club and Save context.
func publishChatEvalDataset(t testing.TB, id string, saveCtx *SaveContext) []Player {
	t.Helper()
	if memCache == nil {
		InitInMemoryCache()
	}
	SetPlayerData(id, loadChatEvalPlayers(t), "£")
	t.Cleanup(func() {
		datasetCache.remove(id)
		removeDuplicateMapping(id)
	})
	team, _ := json.Marshal(ManagedTeam{Club: chatEvalManagedClub, Division: "Premier Division"})
	if err := configStorage.StoreConfig(managedTeamStorageKey(id), team); err != nil {
		t.Fatal(err)
	}
	if saveCtx != nil {
		if err := storeSaveContext(id, saveCtx); err != nil {
			t.Fatal(err)
		}
	}
	players, _, err := GetPlayerData(id)
	if err != nil {
		t.Fatal("fixture dataset not published")
	}
	return players
}

func chatEvalSaveContext() *SaveContext {
	return &SaveContext{SaveName: "Northbridge Career", Build: "27.0.0+2493426", GameDate: chatEvalGameDate, Players: 15, WithClub: 14, WithDivision: 14, WithWage: 14, WithValue: 15, WithStats: 12}
}

func playerByUID(t testing.TB, players []Player, uid int64) *Player {
	t.Helper()
	for i := range players {
		if players[i].UID == uid {
			return &players[i]
		}
	}
	t.Fatalf("no player %d", uid)
	return nil
}

// --- Grounding ---

var (
	chatPlayerToken = regexp.MustCompile(`\[\[player:\d+\]\]`)
	replyNumber     = regexp.MustCompile(`(?i)(\d[\d,]*(?:\.\d+)?)(\s?(?:bn|m|k)\b)?`)
	toolNumber      = regexp.MustCompile(`\d+(?:\.\d+)?`)
)

// ungroundedNumbers lists the numbers in a reply that no tool output supports. Small whole
// numbers (counts like "two players") and numbers from the question are ignored; amounts
// written as £15M or 630K match a tool's raw amount within 5%, and decimals match after
// rounding.
func ungroundedNumbers(reply, question string, toolOutputs []string) []string {
	var known []float64
	for _, out := range toolOutputs {
		for _, m := range toolNumber.FindAllString(out, -1) {
			if v, err := strconv.ParseFloat(m, 64); err == nil {
				known = append(known, v)
			}
		}
	}
	asked := toolNumber.FindAllString(question, -1)
	var ungrounded []string
	for _, m := range replyNumber.FindAllStringSubmatch(chatPlayerToken.ReplaceAllString(reply, ""), -1) {
		digits := strings.ReplaceAll(m[1], ",", "")
		v, err := strconv.ParseFloat(digits, 64)
		if err != nil || slices.Contains(asked, digits) {
			continue
		}
		scale := strings.ToLower(strings.TrimSpace(m[2]))
		switch scale {
		case "k":
			v *= 1e3
		case "m":
			v *= 1e6
		case "bn":
			v *= 1e9
		}
		if scale == "" && v <= 10 && v == math.Trunc(v) {
			continue
		}
		grounded := slices.ContainsFunc(known, func(k float64) bool {
			if scale != "" {
				return math.Abs(k-v) <= 0.05*math.Abs(k)
			}
			return math.Abs(k-v) <= 0.051 || (v == math.Trunc(v) && math.Abs(k-v) < 0.5)
		})
		if !grounded {
			ungrounded = append(ungrounded, strings.TrimSpace(m[0]))
		}
	}
	return ungrounded
}

// --- A scripted Responses API ---

// scriptedResponses serves /responses from a fixed script: each request gets the next
// response, either function calls or a final structured answer.
type scriptedResponses struct {
	mu       sync.Mutex
	script   []map[string]any
	requests []map[string]any
}

func functionCallsResponse(id string, calls ...[2]string) map[string]any {
	output := make([]map[string]any, len(calls))
	for i, c := range calls {
		output[i] = map[string]any{"type": "function_call", "id": fmt.Sprintf("fc_%s_%d", id, i), "call_id": fmt.Sprintf("call_%s_%d", id, i), "name": c[0], "arguments": c[1], "status": "completed"}
	}
	return map[string]any{"id": id, "object": "response", "status": "completed", "model": "scripted", "output": output}
}

func finalAnswerResponse(id string, answer chatModelResponse) map[string]any {
	text, _ := json.Marshal(answer)
	return map[string]any{"id": id, "object": "response", "status": "completed", "model": "scripted", "output": []map[string]any{{
		"type": "message", "id": "msg_" + id, "role": "assistant", "status": "completed",
		"content": []map[string]any{{"type": "output_text", "text": string(text), "annotations": []any{}}},
	}}}
}

func (s *scriptedResponses) server(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var request map[string]any
		_ = json.Unmarshal(body, &request)
		s.mu.Lock()
		s.requests = append(s.requests, request)
		n := len(s.requests)
		s.mu.Unlock()
		if !strings.HasSuffix(r.URL.Path, "/responses") || n > len(s.script) {
			t.Errorf("unexpected request %d to %s", n, r.URL.Path)
			http.Error(w, "unexpected", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(s.script[n-1])
	}))
	t.Cleanup(srv.Close)
	return srv
}

type observedCall struct{ Name, Args, Output string }

func newEvalSession(client *openai.Client, datasetID, model string, pc llmPromptContext, calls *[]observedCall) *chatSession {
	var mu sync.Mutex
	return &chatSession{
		client: client, datasetID: datasetID, managedClub: chatEvalManagedClub, model: model,
		prompt: pc, sendStatus: func(string) {},
		observe: func(name, args, output string) {
			mu.Lock()
			defer mu.Unlock()
			*calls = append(*calls, observedCall{name, args, output})
		},
	}
}

func TestChatEvalScriptedLoop(t *testing.T) {
	withTempConfigStorage(t)
	const id = "chateval-scripted"
	players := publishChatEvalDataset(t, id, chatEvalSaveContext())
	pc := loadLLMPromptContext(id, players, llmReveal{})

	answer := chatModelResponse{
		Text:              "[[player:1003]] is injured, and [[player:1006]] is down at 83% condition with 65% sharpness — rest him. [[player:1002]] has 166 days left on his deal.",
		ReferencedPlayers: []ChatReferencedPlayer{{UID: 1003, Name: "Dan Okafor"}, {UID: 1006, Name: "Ryan Hale"}, {UID: 1002, Name: "Leo Marsh"}},
	}
	script := &scriptedResponses{script: []map[string]any{
		functionCallsResponse("r1", [2]string{"squad_status", "{}"}),
		functionCallsResponse("r2", [2]string{"get_player", `{"playerUid":1003}`}, [2]string{"search_players", `{"club":"Northbridge FC","injuredOnly":true}`}),
		finalAnswerResponse("r3", answer),
	}}
	srv := script.server(t)
	client := openai.NewClient(option.WithBaseURL(srv.URL+"/"), option.WithAPIKey("test"), option.WithMaxRetries(0))

	var calls []observedCall
	question := "Who in my squad needs a rest?"
	result, _, _, chatErr := runChatbotLoop(context.Background(), newEvalSession(&client, id, "scripted", pc, &calls), buildChatbotSystemPrompt(chatEvalManagedClub, pc), []ChatHistoryTurn{{Role: "user", Text: question}})
	if chatErr != nil {
		t.Fatalf("loop failed: %v", chatErr.message)
	}
	if result.Text != answer.Text {
		t.Errorf("final text = %q", result.Text)
	}
	if got := []string{calls[0].Name, calls[1].Name, calls[2].Name}; !slices.Equal(got, []string{"squad_status", "get_player", "search_players"}) {
		t.Fatalf("tool calls = %v", got)
	}
	if !strings.Contains(calls[0].Output, "injured|1|1003") {
		t.Errorf("squad_status output lacks the injury: %s", calls[0].Output)
	}
	if !strings.Contains(calls[2].Output, "1 matches.") || !strings.Contains(calls[2].Output, "Dan Okafor") {
		t.Errorf("injuredOnly search output: %s", calls[2].Output)
	}

	// The second request carries both tool outputs back, chained to the first response.
	if len(script.requests) != 3 {
		t.Fatalf("%d requests, want 3", len(script.requests))
	}
	first, second := script.requests[0], script.requests[1]
	if !strings.Contains(fmt.Sprint(first["instructions"]), "The in-game date is 2027-01-15") {
		t.Error("the system prompt lacks the save's in-game date")
	}
	var toolNames []string
	for _, tool := range first["tools"].([]any) {
		toolNames = append(toolNames, fmt.Sprint(tool.(map[string]any)["name"]))
	}
	for _, want := range []string{"squad_status", "contract_watch", "get_player"} {
		if !slices.Contains(toolNames, want) {
			t.Errorf("tools %v lack %s", toolNames, want)
		}
	}
	if second["previous_response_id"] != "r1" {
		t.Errorf("previous_response_id = %v", second["previous_response_id"])
	}
	if !strings.Contains(fmt.Sprint(second["input"]), "needs attention") {
		t.Error("the squad_status output was not sent back to the model")
	}

	outputs := make([]string, len(calls))
	for i, c := range calls {
		outputs[i] = c.Output
	}
	if bad := ungroundedNumbers(result.Text, question, outputs); len(bad) > 0 {
		t.Errorf("ungrounded numbers in a grounded reply: %v", bad)
	}
	if bad := ungroundedNumbers("He has 412 days left and is worth £31M.", question, outputs); len(bad) != 2 {
		t.Errorf("invented numbers not caught: %v", bad)
	}
}

// --- Live evals ---

type chatEvalToolExpectation struct {
	AnyOf       []string `json:"anyOf"`       // one of these tools must be called
	ArgsContain []string `json:"argsContain"` // and that call's arguments must contain each string
}

type chatEvalCase struct {
	Name             string                    `json:"name"`
	Question         string                    `json:"question"`
	Reveal           string                    `json:"reveal"`  // as the X-FMDash-LLM-Reveal header
	Partial          bool                      `json:"partial"` // ask while only the squad has loaded
	ExpectTools      []chatEvalToolExpectation `json:"expectTools"`
	MustReference    []int64                   `json:"mustReference"`
	MustNotReference []int64                   `json:"mustNotReference"`
	MustMatch        []string                  `json:"mustMatch"`
	Forbid           []string                  `json:"forbid"`
	AllowDerived     bool                      `json:"allowDerived"` // skip the grounding check (answers that compute differences)
}

type chatEvalCaseReport struct {
	Name       string         `json:"name"`
	Passed     bool           `json:"passed"`
	Failures   []string       `json:"failures,omitempty"`
	Reply      string         `json:"reply"`
	ToolCalls  []observedCall `json:"toolCalls"`
	Ungrounded []string       `json:"ungrounded,omitempty"`
	Seconds    float64        `json:"seconds"`
}

func checkChatEvalCase(c chatEvalCase, result *chatModelResponse, calls []observedCall) (failures, ungrounded []string) {
	for _, want := range c.ExpectTools {
		ok := slices.ContainsFunc(calls, func(call observedCall) bool {
			if !slices.Contains(want.AnyOf, call.Name) {
				return false
			}
			for _, s := range want.ArgsContain {
				if !strings.Contains(call.Args, s) {
					return false
				}
			}
			return true
		})
		if !ok {
			failures = append(failures, fmt.Sprintf("expected a call to one of %v with args containing %v", want.AnyOf, want.ArgsContain))
		}
	}
	cited := map[int64]bool{}
	for _, p := range result.ReferencedPlayers {
		cited[p.UID] = true
	}
	for _, uid := range c.MustReference {
		if !cited[uid] && !strings.Contains(result.Text, fmt.Sprintf("[[player:%d]]", uid)) {
			failures = append(failures, fmt.Sprintf("did not cite player %d", uid))
		}
	}
	for _, uid := range c.MustNotReference {
		if cited[uid] {
			failures = append(failures, fmt.Sprintf("cited player %d", uid))
		}
	}
	for _, pattern := range c.MustMatch {
		if !regexp.MustCompile(pattern).MatchString(result.Text) {
			failures = append(failures, fmt.Sprintf("reply does not match %q", pattern))
		}
	}
	for _, pattern := range c.Forbid {
		if loc := regexp.MustCompile(pattern).FindString(result.Text); loc != "" {
			failures = append(failures, fmt.Sprintf("reply says forbidden %q", loc))
		}
	}
	if !c.AllowDerived {
		outputs := make([]string, len(calls))
		for i, call := range calls {
			outputs[i] = call.Output
		}
		if ungrounded = ungroundedNumbers(result.Text, c.Question, outputs); len(ungrounded) > 0 {
			failures = append(failures, fmt.Sprintf("numbers not from any tool result: %v", ungrounded))
		}
	}
	return failures, ungrounded
}

func TestChatEvalCasesAreWellFormed(t *testing.T) {
	cases := readChatEvalCases(t)
	if len(cases) < 5 {
		t.Fatalf("only %d cases", len(cases))
	}
	for _, c := range cases {
		if c.Name == "" || c.Question == "" {
			t.Errorf("case %+v needs a name and question", c)
		}
		for _, pattern := range append(slices.Clone(c.MustMatch), c.Forbid...) {
			if _, err := regexp.Compile(pattern); err != nil {
				t.Errorf("%s: %v", c.Name, err)
			}
		}
		for _, want := range c.ExpectTools {
			for _, name := range want.AnyOf {
				if _, ok := chatbotToolFriendlyLabels[name]; !ok {
					t.Errorf("%s: unknown tool %q", c.Name, name)
				}
			}
		}
	}
}

func readChatEvalCases(t *testing.T) []chatEvalCase {
	t.Helper()
	data, err := os.ReadFile("testdata/chateval/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Version int            `json:"version"`
		Cases   []chatEvalCase `json:"cases"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Cases
}

func TestChatEvalLive(t *testing.T) {
	if os.Getenv("FMDASH_CHAT_EVAL") != "1" {
		t.Skip("set FMDASH_CHAT_EVAL=1 and OPENAI_API_KEY to run the live chat evals")
	}
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		t.Fatal("OPENAI_API_KEY is required")
	}
	opts := []option.RequestOption{option.WithAPIKey(apiKey)}
	if base := os.Getenv("FMDASH_CHAT_EVAL_BASE_URL"); base != "" {
		opts = append(opts, option.WithBaseURL(base))
	}
	client := openai.NewClient(opts...)
	model := os.Getenv("FMDASH_CHAT_EVAL_MODEL")
	if model == "" {
		model = chatbotModel
	}

	withTempConfigStorage(t)
	const id = "chateval-live"
	players := publishChatEvalDataset(t, id, chatEvalSaveContext())
	var reports []chatEvalCaseReport
	for _, c := range readChatEvalCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", nil)
			req.Header.Set(llmRevealHeader, c.Reveal)
			if c.Partial {
				token, _ := registerPartialDataset(id)
				t.Cleanup(func() { checkPartialDataset(id, token, true) })
			}
			pc := loadLLMPromptContext(id, players, readLLMReveal(req))
			var calls []observedCall
			started := time.Now()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			result, _, _, chatErr := runChatbotLoop(ctx, newEvalSession(&client, id, model, pc, &calls), buildChatbotSystemPrompt(chatEvalManagedClub, pc), []ChatHistoryTurn{{Role: "user", Text: c.Question}})
			report := chatEvalCaseReport{Name: c.Name, ToolCalls: calls, Seconds: time.Since(started).Seconds()}
			if chatErr != nil {
				report.Failures = []string{"chat failed: " + chatErr.message}
			} else {
				report.Reply = result.Text
				report.Failures, report.Ungrounded = checkChatEvalCase(c, result, calls)
			}
			report.Passed = len(report.Failures) == 0
			reports = append(reports, report)
			for _, f := range report.Failures {
				t.Error(f)
			}
			t.Logf("reply: %s", report.Reply)
		})
	}
	passed := 0
	for _, r := range reports {
		if r.Passed {
			passed++
		}
	}
	t.Logf("chat evals: %d/%d passed with %s", passed, len(reports), model)
	if path := os.Getenv("FMDASH_CHAT_EVAL_REPORT"); path != "" {
		data, _ := json.MarshalIndent(map[string]any{"model": model, "passed": passed, "total": len(reports), "cases": reports}, "", "  ")
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Error(err)
		}
	}
}
