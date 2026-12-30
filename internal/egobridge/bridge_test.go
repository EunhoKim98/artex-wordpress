package egobridge

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestRelayRequiresTokenAndRevokesLiveConnections(t *testing.T) {
	hub := NewRelayHub()
	server := httptest.NewServer(hub)
	defer server.Close()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		c, e := listener.Accept()
		if e == nil {
			defer c.Close()
			_, _ = io.Copy(c, c)
		}
	}()
	lease, err := hub.Register(server.URL, "http://"+listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	headers := http.Header{"Authorization": []string{"Bearer wrong"}}
	dialer := websocket.Dialer{Proxy: nil}
	_, response, err := dialer.Dial(lease.URL, headers)
	if err == nil || response == nil || response.StatusCode != 401 {
		t.Fatal("relay accepted an invalid token")
	}
	headers.Set("Authorization", "Bearer "+lease.Token)
	ws, _, err := dialer.Dial(lease.URL, headers)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	if err = ws.WriteMessage(websocket.BinaryMessage, []byte("task-scoped proxy bytes")); err != nil {
		t.Fatal(err)
	}
	_, data, err := ws.ReadMessage()
	if err != nil || string(data) != "task-scoped proxy bytes" {
		t.Fatalf("tunnel mismatch: %q %v", data, err)
	}
	lease.Close()
	if _, _, err = ws.ReadMessage(); err == nil {
		t.Fatal("revoked tunnel remained open")
	}
}

func TestClientHostCDPAndTaskProxyRoundTrip(t *testing.T) {
	hub := NewRelayHub()
	panel := httptest.NewServer(hub)
	defer panel.Close()
	defer hub.Close()
	proxy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Close()
	go func() {
		for {
			conn, err := proxy.Accept()
			if err != nil {
				return
			}
			go func() { defer conn.Close(); _, _ = io.Copy(conn, conn) }()
		}
	}()
	browser := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := upgrade(w, r)
		if err != nil {
			return
		}
		defer ws.Close()
		for {
			_, data, err := ws.ReadMessage()
			if err != nil {
				return
			}
			var message map[string]any
			if json.Unmarshal(data, &message) != nil {
				return
			}
			if err = ws.WriteJSON(map[string]any{"id": message["id"], "result": map[string]any{}}); err != nil {
				return
			}
		}
	}))
	defer browser.Close()
	var profiles []string
	var localProxy string
	var mu sync.Mutex
	host, err := NewHost(HostConfig{Token: strings.Repeat("a", 64), CallbackBase: panel.URL, ProfileRoot: t.TempDir(), Start: func(ctx context.Context, args []string, profile string) (*BrowserInstance, error) {
		mu.Lock()
		defer mu.Unlock()
		profiles = append(profiles, profile)
		for _, arg := range args {
			if strings.HasPrefix(arg, "--proxy-server=http://") {
				localProxy = strings.TrimPrefix(arg, "--proxy-server=http://")
			}
			if arg == "--ignore-certificate-errors" {
				t.Error("global certificate bypass")
			}
		}
		done := make(chan struct{})
		var once sync.Once
		return &BrowserInstance{Endpoint: "ws" + strings.TrimPrefix(browser.URL, "http") + "/devtools/browser/test", Done: done, Close: func() { once.Do(func() { close(done) }) }}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	windows := httptest.NewServer(host)
	defer windows.Close()
	client, err := NewClient(ClientConfig{BaseURL: windows.URL, Token: strings.Repeat("a", 64)})
	if err != nil {
		t.Fatal(err)
	}
	for _, scope := range []string{"task-7", "task-8"} {
		lease, err := hub.Register(panel.URL, "http://"+proxy.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		session, err := client.Start(context.Background(), LaunchRequest{Scope: scope, ProxyURL: lease.URL, ProxyToken: lease.Token, Headed: true})
		if err != nil {
			t.Fatal(err)
		}
		if err = session.Socket.WriteJSON(map[string]any{"id": 1, "method": "Target.setDiscoverTargets"}); err != nil {
			t.Fatal(err)
		}
		_, data, err := session.Socket.ReadMessage()
		if err != nil || !strings.Contains(string(data), `"id":1`) {
			t.Fatalf("CDP response %q %v", data, err)
		}
		mu.Lock()
		address := localProxy
		mu.Unlock()
		conn, err := net.DialTimeout("tcp", address, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		_, err = conn.Write([]byte("HTTP proxy bytes"))
		if err != nil {
			t.Fatal(err)
		}
		got := make([]byte, len("HTTP proxy bytes"))
		if _, err = io.ReadFull(conn, got); err != nil || string(got) != "HTTP proxy bytes" {
			t.Fatalf("proxy bytes %q %v", got, err)
		}
		conn.Close()
		session.Close()
		lease.Close()
	}
	mu.Lock()
	defer mu.Unlock()
	if len(profiles) != 2 || profiles[0] == profiles[1] {
		t.Fatal("different tasks reused a profile")
	}
}

func TestRelayRejectsNonLoopbackProxy(t *testing.T) {
	hub := NewRelayHub()
	for _, target := range []string{"http://example.test:80", "http://127.0.0.1:123/x", "http://user:pass@127.0.0.1:123", "http://localhost:123"} {
		if _, err := hub.Register("http://127.0.0.1:8787", target); err == nil {
			t.Fatalf("accepted unsafe proxy %s", target)
		}
	}
}

func TestBridgeRejectsUnauthorizedLaunchAndForeignCallback(t *testing.T) {
	host, err := NewHost(HostConfig{Token: strings.Repeat("a", 64), CallbackBase: "http://127.0.0.1:8787", ProfileRoot: t.TempDir(), Executable: "missing-ego"})
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	server := httptest.NewServer(host)
	defer server.Close()
	req, _ := http.NewRequest("POST", server.URL+"/v1/sessions", strings.NewReader(`{}`))
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 401 {
		t.Fatal("unauthorized launch accepted")
	}
	client, err := NewClient(ClientConfig{BaseURL: server.URL, Token: strings.Repeat("a", 64)})
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Start(context.Background(), LaunchRequest{Scope: "task-1", ProxyURL: "ws://example.test" + RelayPrefix + strings.Repeat("a", 32), ProxyToken: strings.Repeat("b", 64)})
	if err == nil {
		t.Fatal("foreign callback accepted")
	}
}

func TestHostLaunchBoundaries(t *testing.T) {
	host, err := NewHost(HostConfig{Token: strings.Repeat("a", 64), CallbackBase: "http://127.0.0.1:8787", ProfileRoot: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	valid := LaunchRequest{Scope: "task-7", ProxyURL: "ws://127.0.0.1:8787" + RelayPrefix + strings.Repeat("a", 32), ProxyToken: strings.Repeat("b", 64), Headed: true}
	if !host.validRequest(valid) {
		t.Fatal("valid launch was rejected")
	}
	for _, change := range []func(*LaunchRequest){
		func(r *LaunchRequest) { r.Scope = "../personal" },
		func(r *LaunchRequest) { r.ProxyURL = "ws://127.0.0.1:9999" + RelayPrefix + strings.Repeat("a", 32) },
		func(r *LaunchRequest) { r.ProxyURL += "?token=secret" },
		func(r *LaunchRequest) { r.CAPin = "bad-pin" },
		func(r *LaunchRequest) { r.ProxyToken = "" },
	} {
		request := valid
		change(&request)
		if host.validRequest(request) {
			t.Fatal("unsafe launch was accepted")
		}
	}
	request := httptest.NewRequest("GET", "http://bridge/v1/health", nil)
	request.Header.Set("Authorization", strings.Repeat("a", 64))
	response := httptest.NewRecorder()
	host.ServeHTTP(response, request)
	if response.Code != 401 {
		t.Fatal("bare pairing key accepted without Bearer scheme")
	}
}
