package server

import (
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/codexauth"
)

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
