package egobridge

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type BrowserInstance struct {
	Endpoint string
	Done     <-chan struct{}
	Close    func()
}
type HostConfig struct {
	Token, CallbackBase, ProfileRoot, Executable string
	// Start is supplied by tests. Production always starts the fixed Ego binary.
	Start func(context.Context, []string, string) (*BrowserInstance, error)
}
type Host struct {
	cfg      HostConfig
	base     *url.URL
	ctx      context.Context
	cancel   context.CancelFunc
	launchMu sync.Mutex
	mu       sync.Mutex
	session  *hostSession
}
type hostSession struct {
	id       string
	proxy    net.Listener
	browser  *BrowserInstance
	cancel   context.CancelFunc
	once     sync.Once
	mu       sync.Mutex
	cdp      *websocket.Conn
	claimed  bool
	stopped  bool
	upstream *websocket.Conn
}

func NewHost(cfg HostConfig) (*Host, error) {
	if len(cfg.Token) < 32 {
		return nil, errors.New("Ego bridge token must contain at least 32 characters")
	}
	base, err := BaseURL(cfg.CallbackBase)
	if err != nil {
		return nil, err
	}
	if cfg.ProfileRoot == "" {
		return nil, errors.New("Ego profile directory is required")
	}
	cfg.ProfileRoot, err = filepath.Abs(cfg.ProfileRoot)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(cfg.ProfileRoot, 0700); err != nil {
		return nil, err
	}
	cfg.ProfileRoot, err = filepath.EvalSymlinks(cfg.ProfileRoot)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Host{cfg: cfg, base: base, ctx: ctx, cancel: cancel}, nil
}

func (h *Host) validRequest(request LaunchRequest) bool {
	if !scopePattern.MatchString(request.Scope) || len(request.ProxyToken) < 32 {
		return false
	}
	callback, err := url.Parse(request.ProxyURL)
	if err != nil || callback == nil {
		return false
	}
	expectedScheme := "ws"
	if h.base.Scheme == "https" {
		expectedScheme = "wss"
	}
	if callback.Scheme != expectedScheme || callback.Host != h.base.Host || callback.User != nil || callback.RawQuery != "" || callback.Fragment != "" || !strings.HasPrefix(callback.Path, RelayPrefix) || !idPattern.MatchString(strings.TrimPrefix(callback.Path, RelayPrefix)) {
		return false
	}
	if request.CAPin != "" {
		decoded, err := base64.StdEncoding.DecodeString(request.CAPin)
		if err != nil || len(decoded) != 32 {
			return false
		}
	}
	return true
}

func (h *Host) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !authorized(r, h.cfg.Token) {
		http.Error(w, "unauthorized", 401)
		return
	}
	if r.Method == "GET" && r.URL.Path == "/v1/health" {
		info, err := os.Stat(h.cfg.Executable)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"provider": "ego", "installed": err == nil && !info.IsDir()})
		return
	}
	if r.Method == "POST" && r.URL.Path == "/v1/sessions" {
		h.create(w, r)
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 3 || parts[0] != "v1" || parts[1] != "sessions" || !idPattern.MatchString(parts[2]) {
		http.NotFound(w, r)
		return
	}
	h.mu.Lock()
	session := h.session
	h.mu.Unlock()
	if session == nil || session.id != parts[2] {
		http.NotFound(w, r)
		return
	}
	if r.Method == "DELETE" && len(parts) == 3 {
		h.stop(session)
		w.WriteHeader(204)
		return
	}
	if r.Method == "GET" && len(parts) == 4 && parts[3] == "cdp" {
		h.serveCDP(w, r, session)
		return
	}
	http.NotFound(w, r)
}

func (h *Host) create(w http.ResponseWriter, r *http.Request) {
	var request LaunchRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil || !h.validRequest(request) {
		http.Error(w, "invalid launch request or callback origin", 400)
		return
	}
	h.launchMu.Lock()
	defer h.launchMu.Unlock()
	h.mu.Lock()
	busy := h.session != nil
	h.mu.Unlock()
	if busy {
		http.Error(w, "Ego task browser is busy", 409)
		return
	}
	if h.ctx.Err() != nil {
		http.Error(w, "bridge is shutting down", 503)
		return
	}
	sum := sha256.Sum256([]byte(request.Scope))
	profile := filepath.Join(h.cfg.ProfileRoot, hex.EncodeToString(sum[:16]))
	if err := os.MkdirAll(profile, 0700); err != nil {
		http.Error(w, "profile unavailable", 503)
		return
	}
	resolved, err := filepath.EvalSymlinks(profile)
	if err != nil || resolved != profile {
		http.Error(w, "profile must not be a symlink", 400)
		return
	}
	proxy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		http.Error(w, "proxy listener unavailable", 503)
		return
	}
	args := BrowserArgs(profile, "http://"+proxy.Addr().String(), request.CAPin, request.Headed)
	start := h.cfg.Start
	if start == nil {
		start = func(ctx context.Context, args []string, profile string) (*BrowserInstance, error) {
			return startBrowser(ctx, h.cfg.Executable, args, profile)
		}
	}
	startup, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	browser, err := start(startup, args, profile)
	startupErr := startup.Err()
	cancel()
	if err != nil || startupErr != nil {
		proxy.Close()
		if browser != nil && browser.Close != nil {
			browser.Close()
		}
		log.Printf("[ego] browser startup failed: error=%v context=%v", err, startupErr)
		http.Error(w, "Ego could not start; install Ego Lite and check the bridge executable path", 503)
		return
	}
	if browser == nil || browser.Close == nil || !validBrowserEndpoint(browser.Endpoint) {
		proxy.Close()
		if browser != nil && browser.Close != nil {
			browser.Close()
		}
		http.Error(w, "invalid Ego CDP endpoint", 503)
		return
	}
	ctx, sessionCancel := context.WithCancel(h.ctx)
	session := &hostSession{id: randomID(), proxy: proxy, browser: browser, cancel: sessionCancel}
	h.mu.Lock()
	h.session = session
	h.mu.Unlock()
	go relayLocalConnections(ctx, proxy, request.ProxyURL, request.ProxyToken)
	go func() {
		select {
		case <-browser.Done:
			h.stop(session)
		case <-ctx.Done():
		}
	}()
	go func() {
		timer := time.NewTimer(30 * time.Second)
		defer timer.Stop()
		select {
		case <-timer.C:
			session.mu.Lock()
			claimed := session.claimed
			session.mu.Unlock()
			if !claimed {
				h.stop(session)
			}
		case <-ctx.Done():
		}
	}()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(201)
	_ = json.NewEncoder(w).Encode(map[string]string{"id": session.id})
}

func (h *Host) serveCDP(w http.ResponseWriter, r *http.Request, session *hostSession) {
	session.mu.Lock()
	if session.claimed || session.stopped {
		session.mu.Unlock()
		http.Error(w, "CDP session is already owned", 409)
		return
	}
	session.claimed = true
	session.mu.Unlock()
	dialer := websocket.Dialer{Proxy: nil, HandshakeTimeout: 10 * time.Second}
	browser, _, err := dialer.DialContext(r.Context(), session.browser.Endpoint, nil)
	if err != nil {
		h.stop(session)
		http.Error(w, "Ego CDP unavailable", 502)
		return
	}
	defer browser.Close()
	client, err := upgrade(w, r)
	if err != nil {
		h.stop(session)
		return
	}
	session.mu.Lock()
	if session.stopped {
		session.mu.Unlock()
		client.Close()
		return
	}
	session.cdp, session.upstream = client, browser
	session.mu.Unlock()
	defer h.stop(session)
	pumpCDP(client, browser)
}

func (h *Host) stop(session *hostSession) {
	session.once.Do(func() {
		session.cancel()
		session.proxy.Close()
		session.mu.Lock()
		session.stopped = true
		if session.upstream != nil {
			session.upstream.Close()
		}
		if session.cdp != nil {
			session.cdp.Close()
		}
		session.mu.Unlock()
		session.browser.Close()
		h.mu.Lock()
		if h.session == session {
			h.session = nil
		}
		h.mu.Unlock()
	})
}
func (h *Host) Close() {
	h.cancel()
	h.launchMu.Lock()
	defer h.launchMu.Unlock()
	h.mu.Lock()
	session := h.session
	h.mu.Unlock()
	if session != nil {
		h.stop(session)
	}
}

func validBrowserEndpoint(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u == nil {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	return u.Scheme == "ws" && ip != nil && ip.IsLoopback() && u.Port() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && strings.HasPrefix(u.Path, "/devtools/browser/")
}

// BrowserArgs is fixed by the bridge. A paired panel cannot supply arbitrary
// flags, choose a personal profile, disable TLS checks or bypass the task proxy.
func BrowserArgs(profile, proxy, pin string, headed bool) []string {
	args := []string{
		"--remote-debugging-address=127.0.0.1", "--remote-debugging-port=0",
		"--user-data-dir=" + profile, "--no-first-run", "--no-default-browser-check",
		"--disable-sync", "--disable-background-networking", "--disable-component-update",
		"--disable-default-apps", "--disable-quic",
		"--force-webrtc-ip-handling-policy=disable_non_proxied_udp",
		"--window-size=1280,800", "--proxy-server=" + proxy, "--proxy-bypass-list=<-loopback>",
	}
	if !headed {
		args = append(args, "--headless=new")
	}
	if pin != "" {
		args = append(args, "--ignore-certificate-errors-spki-list="+pin)
	}
	return append(args, "about:blank")
}

func (h *Host) String() string { return fmt.Sprintf("Ego bridge (callback %s)", h.base.Host) }
