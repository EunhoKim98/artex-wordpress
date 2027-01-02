package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/codexauth"
	"github.com/Autumn-27/artex/db"
)

func TestChatGPTPlanRuntimeForwardsSavedAccessProgram(t *testing.T) {
	m, s := runtimeGuardServer(t)
	path := filepath.Join(t.TempDir(), "grant.json")
	raw, _ := json.Marshal(map[string]any{"access_token": "fixture", "refresh_token": "fixture", "scope": "chatgpt.tokens.use.direct", "expires_at": time.Now().Add(time.Hour).Unix()})
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	s.chatGPT = codexauth.New(path)
	var hits atomic.Int32
	fake, roots := newTestTLSServer(t, []string{"api.openai.com"}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		var body struct {
			Model          string
			AccessPrograms map[string]string `json:"access_programs"`
			Stream         bool
			Store          bool
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body.Model != "account-model" || body.AccessPrograms["cyber"] != "daybreak_blue" || !body.Stream || body.Store || r.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("runtime lost saved OAuth/Daybreak settings")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"OK\"}\n\ndata: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"output\":[],\"access_programs\":{\"cyber\":\"standard\"},\"usage\":{\"input_tokens\":3,\"output_tokens\":1}}}\n\n")
	}))
	t.Cleanup(fake.Close)
	s.modelRootCAs, s.modelLookupIP = roots, publicLookup
	s.modelDialContext = dialTestServerForHosts(map[string]string{"api.openai.com:443": fake.Listener.Addr().String()}, failDials(t, "unexpected runtime destination"))
	id, err := m.pg.SaveProfile(&db.LLMProfile{Name: fmt.Sprintf("runtime-plan-%d", time.Now().UnixNano()), Format: "codex-plan", Model: "account-model", BaseURL: agent.ChatGPTPlanBaseURL, ExtraBody: blueExtraBody, Streaming: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = m.pg.Exec(`DELETE FROM llm_profiles WHERE id=$1`, id) })
	prov, cfg, ok := s.providerForProfile(id)
	if !ok {
		t.Fatal("saved OAuth provider unavailable")
	}
	if err := completeOnce(prov); err != nil {
		t.Fatal(err)
	}
	if err := m.pg.SetActiveProfile(id); err != nil {
		t.Fatal(err)
	}
	if err := s.applyLLM(cfg); err != nil {
		t.Fatal(err)
	}
	s.cfgMu.Lock()
	direct := s.llmDirect
	s.cfgMu.Unlock()
	if err := completeOnce(direct); err != nil {
		t.Fatal(err)
	}
	for _, conv := range []*db.Conversation{{AgentKey: "auto"}, {AgentKey: "auto", LLMProfileID: &id}} {
		chat := s.resolveChatAgent(conv)
		if chat == nil {
			t.Fatal("Auto conversation has no runtime")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		_, err := chat.Chat(ctx, "auto", fmt.Sprintf("access-fixture-%d", hits.Load()), "Reply OK.", 5, 20*time.Second, false, nil)
		cancel()
		if err != nil {
			t.Fatal(err)
		}
	}
	if hits.Load() != 4 {
		t.Fatalf("requests=%d want 4 (profile, global, Auto, pinned Auto)", hits.Load())
	}
}
