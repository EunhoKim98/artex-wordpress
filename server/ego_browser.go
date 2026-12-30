package server

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/Autumn-27/artex/internal/egobridge"
)

type egoBrowserConfig struct {
	Client       *egobridge.Client
	Hub          *egobridge.RelayHub
	CallbackBase string
	Err          error
}

func egoBrowserConfigFromEnv() *egoBrowserConfig {
	provider := strings.ToLower(strings.TrimSpace(os.Getenv("ARTEX_BROWSER_PROVIDER")))
	if provider == "" || provider == "chromium" {
		return nil
	}
	cfg := &egoBrowserConfig{Hub: egobridge.NewRelayHub(), CallbackBase: strings.TrimSpace(os.Getenv("ARTEX_EGO_CALLBACK_URL"))}
	if provider != "ego" {
		cfg.Err = errors.New("ARTEX_BROWSER_PROVIDER must be chromium or ego")
		return cfg
	}
	path := strings.TrimSpace(os.Getenv("ARTEX_EGO_BRIDGE_TOKEN_FILE"))
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) > 1024 {
		cfg.Err = errors.New("Ego bridge pairing token file is missing or unreadable (ARTEX_EGO_BRIDGE_TOKEN_FILE)")
		return cfg
	}
	token := strings.TrimSpace(string(raw))
	decoded, err := hex.DecodeString(token)
	if err != nil || len(decoded) != 32 {
		cfg.Err = errors.New("Ego bridge pairing token must contain 64 hexadecimal characters")
		return cfg
	}
	if _, err = egobridge.BaseURL(cfg.CallbackBase); err != nil {
		cfg.Err = fmt.Errorf("ARTEX_EGO_CALLBACK_URL: %w", err)
		return cfg
	}
	cfg.Client, cfg.Err = egobridge.NewClient(egobridge.ClientConfig{BaseURL: strings.TrimSpace(os.Getenv("ARTEX_EGO_BRIDGE_URL")), Token: token})
	return cfg
}

func (s *Server) registerEgoRelayRoutes(mux *http.ServeMux) {
	if s.egoBrowser != nil {
		mux.Handle(egobridge.RelayPrefix, s.egoBrowser.Hub)
	}
}

func (b *sharedBrowser) launchEgo(ctx context.Context, scope, proxy, pin string) error {
	cfg := b.cfg.Ego
	if cfg.Err != nil {
		return cfg.Err
	}
	if cfg.Client == nil || cfg.Hub == nil {
		return errors.New("Ego bridge is not configured")
	}
	lease, err := cfg.Hub.Register(cfg.CallbackBase, proxy)
	if err != nil {
		return fmt.Errorf("Ego task policy proxy: %w", err)
	}
	session, err := cfg.Client.Start(ctx, egobridge.LaunchRequest{Scope: scope, ProxyURL: lease.URL, ProxyToken: lease.Token, CAPin: pin, Headed: true})
	if err != nil {
		lease.Close()
		return err
	}
	var once sync.Once
	cleanup := func() { once.Do(func() { lease.Close(); session.Close() }) }
	conn := newCDPConn(&wsCDPTransport{ws: session.Socket}, b.onEvent)
	b.mu.Lock()
	b.conn, b.cmd, b.remoteStop, b.profileScope, b.proxy, b.caSPKI = conn, nil, cleanup, scope, proxy, pin
	b.pages = map[string]*sbPage{}
	b.sessions = map[string]string{}
	b.captcha = map[string]sbCaptcha{}
	b.viewed, b.castSess, b.pinned = "", "", false
	b.mu.Unlock()
	if _, err = conn.Call(ctx, "", "Target.setDiscoverTargets", map[string]any{"discover": true}); err != nil {
		b.stopLocked()
		return fmt.Errorf("Ego target discovery: %w", err)
	}
	// Ego can start without a regular page target. Seed the live view from a
	// snapshot, and create an owned blank page when the profile has no pages.
	raw, err := conn.Call(ctx, "", "Target.getTargets", nil)
	var targets struct {
		TargetInfos []cdpTargetInfo `json:"targetInfos"`
	}
	if err == nil {
		err = json.Unmarshal(raw, &targets)
	}
	if err != nil {
		b.stopLocked()
		return fmt.Errorf("Ego initial pages: %w", err)
	}
	found := false
	initialTarget := ""
	for _, target := range targets.TargetInfos {
		if target.Type == "page" {
			found = true
			if initialTarget == "" {
				initialTarget = target.TargetID
			}
			event, _ := json.Marshal(map[string]any{"targetInfo": target})
			b.onEvent("Target.targetCreated", "", event)
		}
	}
	if !found {
		created, createErr := conn.Call(ctx, "", "Target.createTarget", map[string]any{"url": "about:blank"})
		err = createErr
		var page struct {
			TargetID string `json:"targetId"`
		}
		if err == nil {
			err = json.Unmarshal(created, &page)
			initialTarget = page.TargetID
		}
		if err != nil || initialTarget == "" {
			b.stopLocked()
			return errors.New("Ego could not create its initial task page")
		}
	}
	if _, err = conn.Call(ctx, "", "Target.activateTarget", map[string]any{"targetId": initialTarget}); err != nil {
		b.stopLocked()
		return fmt.Errorf("Ego initial page activation: %w", err)
	}
	go b.watch(nil, conn, conn.Done())
	go b.captchaLoop(conn)
	return nil
}

const egoBrowserGuidance = "\n\nThe task browser provider is Windows Ego Lite, driven through the configured browser MCP and ARTEX's task proxy. Use the browser MCP tools for browser work. Do not start playwright-cli open, private Chromium/Chrome processes, or connect to the Windows bridge yourself. If the browser tools are unavailable, report the Ego connection blocker and continue tasks that do not need a browser. Each task uses an isolated ARTEX profile, without importing personal browser data."
