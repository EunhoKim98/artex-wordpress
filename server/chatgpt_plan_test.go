package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/codexauth"
)

// The connection-test handler must use the same server-owned grant as runtime
// conversations. No real credentials or external requests are used here.
func TestChatGPTPlanConnectionTestUsesServerGrant(t *testing.T) {
	path := filepath.Join(t.TempDir(), "grant.json")
	raw, _ := json.Marshal(map[string]any{
		"access_token": "fixture-plan-token", "refresh_token": "fixture-refresh",
		"scope": "chatgpt.tokens.use.direct", "expires_at": time.Now().Add(time.Hour).Unix(),
	})
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	var hits atomic.Int32
	var blueHits atomic.Int32
	fake, roots := newTestTLSServer(t, []string{"api.openai.com"}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Host != "api.openai.com" || r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "Bearer fixture-plan-token" {
			t.Error("connection test did not use the official route and server grant")
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body["stream"] != true || body["store"] != false || body["model"] != "account-model" {
			t.Error("connection test did not preserve the plan request contract")
		}
		if programs, ok := body["access_programs"].(map[string]any); ok && programs["cyber"] == "daybreak_blue" {
			blueHits.Add(1)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"type\":\"response.output_text.delta\",\"delta\":\"OK\"}\n\ndata: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"output\":[],\"usage\":{\"input_tokens\":3,\"output_tokens\":1}}}\n\n"))
	}))
	t.Cleanup(fake.Close)
	s := &Server{chatGPT: codexauth.New(path), modelLookupIP: publicLookup, modelRootCAs: roots}
	s.modelDialContext = dialTestServerForHosts(map[string]string{"api.openai.com:443": fake.Listener.Addr().String()}, failDials(t, "unexpected plan destination"))
	for _, streaming := range []bool{true, false} {
		resp := postJSON(t, s.testLLM, "/api/llm/test", map[string]any{
			"provider": "codex-plan", "model": "account-model", "streaming": streaming,
			"base_url": "https://untrusted.example", "api_key": "must-not-be-used",
		})
		if resp["ok"] != true || resp["reply"] != "OK" {
			t.Fatalf("connected plan failed its connection test: %v", resp)
		}
	}
	if hits.Load() != 2 {
		t.Fatalf("expected two authenticated completions, got %d", hits.Load())
	}
	resp := postJSON(t, s.testLLM, "/api/llm/test", map[string]any{
		"provider": "codex-plan", "model": "account-model", "extra_body": blueExtraBody,
	})
	if resp["ok"] != true || blueHits.Load() != 1 {
		t.Fatalf("OAuth connection test must forward the selected access program: %v", resp)
	}
	access, ok := resp["access_program"].(map[string]any)
	if !ok || access["requested"] != "daybreak_blue" || access["confirmed"] != false {
		t.Fatalf("missing response metadata must not confirm Daybreak: %v", access)
	}
	s.chatGPT = codexauth.New(filepath.Join(t.TempDir(), "missing.json"))
	resp = postJSON(t, s.testLLM, "/api/llm/test", map[string]any{"provider": "codex-plan", "model": "account-model"})
	if resp["ok"] != false || hits.Load() != 3 {
		t.Fatal("disconnected plan must fail before sending a request")
	}
}

func TestChatGPTPlanModels(t *testing.T) {
	for _, raw := range []string{`{"models":[{"slug":"account-model","visibility":"list"},{"slug":"hidden","visibility":"hidden"}]}`, `{"data":[{"id":"account-model"},{"id":"account-model"}]}`} {
		got, err := parsePlanModels([]byte(raw))
		if err != nil || len(got) != 1 || got[0] != "account-model" {
			t.Fatalf("model catalog: %v %v", got, err)
		}
	}
}

func TestChatGPTPlanConnectionChangesRequireAdministrator(t *testing.T) {
	s := &Server{chatGPT: codexauth.New(filepath.Join(t.TempDir(), "grant.json"))}
	for _, handler := range []func(*httptest.ResponseRecorder){
		func(w *httptest.ResponseRecorder) {
			s.chatGPTPlanSignIn(w, withPrincipal(httptest.NewRequest("POST", "/", nil), Principal{Username: "other"}))
		},
		func(w *httptest.ResponseRecorder) {
			s.chatGPTPlanDisconnect(w, withPrincipal(httptest.NewRequest("POST", "/", nil), Principal{Username: "other"}))
		},
		func(w *httptest.ResponseRecorder) { s.chatGPTPlanCancel(w, httptest.NewRequest("POST", "/", nil)) },
	} {
		w := httptest.NewRecorder()
		handler(w)
		if w.Code != 403 {
			t.Fatalf("connection mutation allowed without administrator: %d", w.Code)
		}
	}
	cfg := s.guardModelConfig(agent.ConfigFrom("codex-plan", "account-model", "https://untrusted.example", "unsafe-key", ""))
	if cfg.PlanAuth != s.chatGPT || cfg.APIKey != "" || cfg.BaseURL != agent.ChatGPTPlanBaseURL || !cfg.Stream {
		t.Fatal("guard did not bind the server grant to the official route")
	}
}
