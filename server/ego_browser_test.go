package server

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/internal/egobridge"
	"github.com/Autumn-27/artex/traffic"
	"github.com/gorilla/websocket"
)

func TestEgoConfigurationRequiresPairingAndNeverFallsBack(t *testing.T) {
	t.Setenv("ARTEX_BROWSER_PROVIDER", "ego")
	t.Setenv("ARTEX_EGO_BRIDGE_URL", "http://host.docker.internal:9477")
	t.Setenv("ARTEX_EGO_CALLBACK_URL", "http://127.0.0.1:8787")
	tokenPath := filepath.Join(t.TempDir(), "bridge.token")
	if err := os.WriteFile(tokenPath, []byte(strings.Repeat("a", 64)), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ARTEX_EGO_BRIDGE_TOKEN_FILE", tokenPath)
	cfg := egoBrowserConfigFromEnv()
	if cfg == nil || cfg.Err != nil || cfg.Client == nil {
		t.Fatalf("valid Ego configuration rejected: %+v", cfg)
	}
	b := newSharedBrowser(context.Background(), sharedBrowserConfig{Ego: cfg, Headed: true, ProfileDir: t.TempDir()})
	defer b.Stop()
	if err := b.requireHeadedDisplay(); err != nil {
		t.Fatal("remote Windows Ego incorrectly requires a Linux DISPLAY")
	}
	m := &db.MCPServer{Name: "browser", Transport: "stdio", Command: "playwright-mcp", Args: encodeJSON([]string{"--headless"})}
	row, shared, cleanup := prepareSharedBrowserMCP(context.Background(), b, m, agent.RunInfo{TaskID: 7}, "task-test")
	if cleanup != nil {
		cleanup()
	}
	if row != nil || shared {
		t.Fatal("failed Ego preparation fell back to the Chromium MCP")
	}
}

// Exercise the production outer handler: the callback has its own short-lived
// capability, so it must not require the operator's JWT or route permissions.
func TestEgoRelayThroughProductionHandler(t *testing.T) {
	hub := egobridge.NewRelayHub()
	defer hub.Close()
	s := &Server{egoBrowser: &egoBrowserConfig{Hub: hub}}
	panel := httptest.NewServer(s.handlerFor(newAPIMux()))
	defer panel.Close()
	proxy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Close()
	go func() {
		conn, err := proxy.Accept()
		if err == nil {
			defer conn.Close()
			_, _ = io.Copy(conn, conn)
		}
	}()
	lease, err := hub.Register(panel.URL, "http://"+proxy.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	request, _ := http.NewRequest("GET", strings.Replace(lease.URL, "ws://", "http://", 1), nil)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 401 {
		t.Fatalf("unauthorized relay: %d", response.StatusCode)
	}
	headers := http.Header{"Authorization": []string{"Bearer " + lease.Token}}
	ws, _, err := websocket.DefaultDialer.Dial(lease.URL, headers)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	_ = ws.SetReadDeadline(time.Now().Add(3 * time.Second))
	if err = ws.WriteMessage(websocket.BinaryMessage, []byte("production proxy")); err != nil {
		t.Fatal(err)
	}
	_, data, err := ws.ReadMessage()
	if err != nil || string(data) != "production proxy" {
		t.Fatalf("relay: %q %v", data, err)
	}
}

func TestEgoMissingConfigurationIsExplicit(t *testing.T) {
	t.Setenv("ARTEX_BROWSER_PROVIDER", "ego")
	t.Setenv("ARTEX_EGO_BRIDGE_TOKEN_FILE", "")
	cfg := egoBrowserConfigFromEnv()
	if cfg == nil || cfg.Err == nil {
		t.Fatal("missing pairing configuration silently selected Chromium")
	}
}

func TestEgoTaskBrowserLifecycle(t *testing.T) {
	t.Setenv("ARTEX_SANDBOX", "off")
	hub := egobridge.NewRelayHub()
	defer hub.Close()
	panel := httptest.NewServer(hub)
	defer panel.Close()
	mockCDP := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		for {
			var request struct {
				ID     int64  `json:"id"`
				Method string `json:"method"`
			}
			if err := ws.ReadJSON(&request); err != nil {
				return
			}
			result := json.RawMessage(`{}`)
			if request.Method == "Target.getTargets" {
				result = json.RawMessage(`{"targetInfos":[]}`)
			}
			if request.Method == "Target.createTarget" {
				result = json.RawMessage(`{"targetId":"ego-start-page"}`)
				if err := ws.WriteJSON(map[string]any{"method": "Target.targetCreated", "params": map[string]any{"targetInfo": map[string]any{"targetId": "ego-start-page", "type": "page", "url": "about:blank", "title": ""}}}); err != nil {
					return
				}
			}
			if err := ws.WriteJSON(map[string]any{"id": request.ID, "result": result}); err != nil {
				return
			}
		}
	}))
	defer mockCDP.Close()
	var profiles []string
	var mu sync.Mutex
	host, err := egobridge.NewHost(egobridge.HostConfig{
		Token: strings.Repeat("a", 64), CallbackBase: panel.URL, ProfileRoot: t.TempDir(),
		Start: func(_ context.Context, _ []string, profile string) (*egobridge.BrowserInstance, error) {
			mu.Lock()
			profiles = append(profiles, profile)
			mu.Unlock()
			done := make(chan struct{})
			var once sync.Once
			return &egobridge.BrowserInstance{Endpoint: "ws" + strings.TrimPrefix(mockCDP.URL, "http") + "/devtools/browser/mock", Done: done, Close: func() { once.Do(func() { close(done) }) }}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	windows := httptest.NewServer(host)
	defer windows.Close()
	client, err := egobridge.NewClient(egobridge.ClientConfig{BaseURL: windows.URL, Token: strings.Repeat("a", 64)})
	if err != nil {
		t.Fatal(err)
	}
	b := newSharedBrowser(context.Background(), sharedBrowserConfig{
		Ego: &egoBrowserConfig{Client: client, Hub: hub, CallbackBase: panel.URL}, Headed: true,
		TaskProxy: func(id string) (*traffic.BrowserProxy, error) {
			return traffic.StartBrowserProxy(traffic.BrowserProxyConfig{TaskID: id, AllowUnauthenticated: true, Dial: func(context.Context, string, string, traffic.DialFunc) (net.Conn, error) {
				return nil, context.Canceled
			}})
		},
	})
	defer b.Stop()
	for _, task := range []string{"7", "8"} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := b.EnsureTask(ctx, "task-"+task, "", "", "test", task)
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		st := b.Status()
		if !st.Running || st.Provider != "ego" || st.ProfileScope != "task-"+task {
			t.Fatalf("status: %+v", st)
		}
		if len(st.Tabs) != 1 || st.Tabs[0].URL != "about:blank" {
			t.Fatalf("Ego without startup tabs did not acquire a page: %+v", st.Tabs)
		}
	}
	b.Stop()
	if b.Status().Running {
		t.Fatal("Ego remained running after Stop")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(profiles) != 2 || profiles[0] == profiles[1] {
		t.Fatalf("task profiles: %v", profiles)
	}
}
