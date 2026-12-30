package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/Autumn-27/artex/agent"
)

func (s *Server) chatGPTPlanStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, s.chatGPT.Status())
}

// ARTEX profiles are server-wide. Only the built-in administrator may change
// the shared grant; every callback rechecks the original authenticated session.
func (s *Server) chatGPTPlanAdmin(w http.ResponseWriter, r *http.Request) bool {
	p, ok := requestPrincipal(r)
	if !ok || !strings.EqualFold(p.Username, "ARTEX") {
		writeErr(w, 403, "only the ARTEX administrator can manage the shared ChatGPT connection")
		return false
	}
	return true
}

func (s *Server) chatGPTPlanSignIn(w http.ResponseWriter, r *http.Request) {
	if !s.chatGPTPlanAdmin(w, r) {
		return
	}
	token := extractToken(r)
	authorizationURL, err := s.chatGPT.BeginWithAuthority(func(ctx context.Context) error {
		p, err := s.principalForToken(ctx, token)
		if err != nil || !strings.EqualFold(p.Username, "ARTEX") {
			return errors.New("the administrator session is no longer authorized; sign in to ARTEX again")
		}
		return nil
	})
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]string{"authorization_url": authorizationURL})
}

func (s *Server) chatGPTPlanCancel(w http.ResponseWriter, r *http.Request) {
	if !s.chatGPTPlanAdmin(w, r) {
		return
	}
	s.chatGPT.Cancel()
	writeJSON(w, 200, s.chatGPT.Status())
}

func (s *Server) chatGPTPlanDisconnect(w http.ResponseWriter, r *http.Request) {
	if !s.chatGPTPlanAdmin(w, r) {
		return
	}
	confirmed, err := s.chatGPT.Disconnect(r.Context())
	if err != nil {
		writeErr(w, 500, "could not remove the ChatGPT connection")
		return
	}
	writeJSON(w, 200, struct {
		Connected           bool `json:"connected"`
		InProgress          bool `json:"in_progress"`
		RevocationConfirmed bool `json:"revocation_confirmed"`
	}{RevocationConfirmed: confirmed})
}

func parsePlanModels(raw []byte) ([]string, error) {
	var catalog struct {
		Models []struct{ Slug, Visibility string } `json:"models"`
		Data   []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &catalog); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, m := range catalog.Models {
		if m.Slug != "" && m.Visibility == "list" {
			seen[m.Slug] = true
		}
	}
	for _, m := range catalog.Data {
		if m.ID != "" {
			seen[m.ID] = true
		}
	}
	models := make([]string, 0, len(seen))
	for m := range seen {
		models = append(models, m)
	}
	sort.Strings(models)
	return models, nil
}

func (s *Server) pgListPlanModels(w http.ResponseWriter, r *http.Request, proxy string) {
	fail := func(err error) { writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error()}) }
	cfg := agent.ConfigFrom("codex-plan", "", "", "", proxy)
	if err := s.checkModelRoute(r.Context(), cfg); err != nil {
		fail(err)
		return
	}
	access, err := s.chatGPT.Token(r.Context())
	if err != nil {
		fail(err)
		return
	}
	cfg = s.guardModelConfig(cfg)
	client := &http.Client{Transport: cfg.HTTPTransport, Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(r.Context(), "GET", agent.ChatGPTPlanBaseURL+"/models", nil)
	if err != nil {
		fail(err)
		return
	}
	req.Header.Set("Authorization", "Bearer "+access)
	resp, err := client.Do(req)
	if err != nil {
		fail(errors.New("could not reach the ChatGPT model list"))
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		fail(fmt.Errorf("ChatGPT model list returned HTTP %d", resp.StatusCode))
		return
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		fail(err)
		return
	}
	models, err := parsePlanModels(raw)
	if err != nil {
		fail(errors.New("invalid ChatGPT model list"))
		return
	}
	if len(models) == 0 {
		fail(errors.New("no models are available to this ChatGPT account"))
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "models": models})
}
