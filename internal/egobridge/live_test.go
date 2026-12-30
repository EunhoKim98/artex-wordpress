package egobridge

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Opt-in compatibility check against an installed Windows Ego binary. All page
// content is served by an in-process task proxy; no external targets are used.
func TestInstalledEgoTaskBrowser(t *testing.T) {
	executable := os.Getenv("ARTEX_EGO_TEST_EXECUTABLE")
	if executable == "" || runtime.GOOS != "windows" {
		t.Skip("requires Windows and ARTEX_EGO_TEST_EXECUTABLE")
	}
	var requested atomic.Bool
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Hostname() != "artex-ego-test.invalid" {
			http.Error(w, "only the owned test fixture is allowed", http.StatusForbidden)
			return
		}
		requested.Store(true)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<!doctype html><title>ARTEX Ego bridge verified</title><h1>ARTEX Ego bridge verified</h1>"))
	}))
	defer proxy.Close()
	hub := NewRelayHub()
	defer hub.Close()
	panel := httptest.NewServer(hub)
	defer panel.Close()
	token := randomToken()
	profileRoot := t.TempDir()
	t.Logf("owned test profile root: %s", profileRoot)
	// Windows may briefly retain SQLite handles after the browser and MCP have
	// exited. Bound the wait and fail on persistent locks; never touch profiles
	// outside this test's own temporary directory.
	t.Cleanup(func() {
		parent := filepath.Dir(profileRoot)
		if !strings.HasPrefix(filepath.Base(parent), "TestInstalledEgoTaskBrowser") {
			t.Error("unexpected test profile parent")
			return
		}
		deadline := time.Now().Add(8 * time.Second)
		for {
			err := os.RemoveAll(profileRoot)
			if err == nil {
				return
			}
			if time.Now().After(deadline) {
				t.Errorf("owned Ego profile remained locked: %v", err)
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	})
	host, err := NewHost(HostConfig{Token: token, CallbackBase: panel.URL, ProfileRoot: profileRoot, Executable: executable})
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	bridge := httptest.NewServer(host)
	defer bridge.Close()
	lease, err := hub.Register(panel.URL, proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	client, err := NewClient(ClientConfig{BaseURL: bridge.URL, Token: token})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 65*time.Second)
	defer cancel()
	session, err := client.Start(ctx, LaunchRequest{Scope: "live-" + randomID(), ProxyURL: lease.URL, ProxyToken: lease.Token, Headed: true})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	_ = session.Socket.SetReadDeadline(time.Now().Add(25 * time.Second))
	var sequence int
	var frame map[string]json.RawMessage
	call := func(method string, params any, sid string) map[string]json.RawMessage {
		t.Helper()
		sequence++
		message := map[string]any{"id": sequence, "method": method, "params": params}
		if sid != "" {
			message["sessionId"] = sid
		}
		if err := session.Socket.WriteJSON(message); err != nil {
			t.Fatal(err)
		}
		for {
			var reply struct {
				ID     int                        `json:"id"`
				Result map[string]json.RawMessage `json:"result"`
				Error  json.RawMessage            `json:"error"`
				Method string                     `json:"method"`
				Params map[string]json.RawMessage `json:"params"`
			}
			if err := session.Socket.ReadJSON(&reply); err != nil {
				t.Fatalf("%s: %v", method, err)
			}
			if reply.ID != sequence {
				if reply.Method == "Page.screencastFrame" {
					frame = reply.Params
				}
				continue
			}
			if len(reply.Error) > 0 {
				t.Fatalf("%s: %s", method, reply.Error)
			}
			return reply.Result
		}
	}
	version := call("Browser.getVersion", map[string]any{}, "")
	t.Logf("browser product: %s", version["product"])
	call("Target.setDiscoverTargets", map[string]any{"discover": true}, "")
	created := call("Target.createTarget", map[string]any{"url": "about:blank"}, "")
	var target string
	if err := json.Unmarshal(created["targetId"], &target); err != nil {
		t.Fatal(err)
	}
	attached := call("Target.attachToTarget", map[string]any{"targetId": target, "flatten": true}, "")
	var sid string
	if err := json.Unmarshal(attached["sessionId"], &sid); err != nil {
		t.Fatal(err)
	}
	call("Page.enable", map[string]any{}, sid)
	call("Target.activateTarget", map[string]any{"targetId": target}, "")
	call("Page.bringToFront", map[string]any{}, sid)
	call("Network.enable", map[string]any{}, sid)
	result := call("Page.navigate", map[string]any{"url": "http://artex-ego-test.invalid/"}, sid)
	if value := result["errorText"]; len(value) > 0 && string(value) != `""` {
		t.Fatalf("navigation: %s", value)
	}
	for {
		value := call("Runtime.evaluate", map[string]any{"expression": "document.title", "returnByValue": true}, sid)
		if strings.Contains(string(value["result"]), "ARTEX Ego bridge verified") {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("fixture title was not loaded")
		case <-time.After(100 * time.Millisecond):
		}
	}
	if !requested.Load() {
		t.Fatal("page bypassed the task proxy")
	}
	screenshot := call("Page.captureScreenshot", map[string]any{"format": "png"}, sid)
	var encoded string
	if err := json.Unmarshal(screenshot["data"], &encoded); err != nil {
		t.Fatal(err)
	}
	png, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(png) < 100 {
		t.Fatalf("invalid screenshot: bytes=%d error=%v", len(png), err)
	}
	t.Logf("task proxy navigation and screenshot verified (%d bytes)", len(png))
	call("Page.startScreencast", map[string]any{"format": "png", "maxWidth": 1280, "maxHeight": 800, "everyNthFrame": 1}, sid)
	for frame == nil {
		var event struct {
			Method string                     `json:"method"`
			Params map[string]json.RawMessage `json:"params"`
		}
		if err := session.Socket.ReadJSON(&event); err != nil {
			t.Fatalf("live screen frame: %v", err)
		}
		if event.Method == "Page.screencastFrame" {
			frame = event.Params
		}
	}
	if err := json.Unmarshal(frame["data"], &encoded); err != nil {
		t.Fatal(err)
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data) < 100 {
		t.Fatal("invalid live screen frame")
	}
	call("Page.screencastFrameAck", map[string]any{"sessionId": frame["sessionId"]}, sid)
	call("Page.stopScreencast", map[string]any{}, sid)
	t.Logf("live screen stream and frame acknowledgement verified (%d bytes)", len(data))
	if cli := os.Getenv("ARTEX_EGO_TEST_MCP_CLI"); cli != "" {
		session.Close()
		testInstalledEgoMCP(t, ctx, client, LaunchRequest{Scope: "mcp-" + randomID(), ProxyURL: lease.URL, ProxyToken: lease.Token, Headed: true}, cli)
	}
}

// The optional MCP check uses the operator's installed Playwright MCP CLI,
// connects it to Ego through the authenticated bridge, and never launches stock
// Chromium. Dependencies are not downloaded by the test.
func testInstalledEgoMCP(t *testing.T, ctx context.Context, client *Client, launch LaunchRequest, cli string) {
	t.Helper()
	response, err := client.request(ctx, "POST", "/v1/sessions", launch)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("MCP launch: HTTP %d", response.StatusCode)
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(response.Body).Decode(&created); err != nil || !idPattern.MatchString(created.ID) {
		t.Fatal("invalid MCP session")
	}
	session := &RemoteSession{ID: created.ID, client: client}
	defer session.Close()
	command := exec.CommandContext(ctx, "node", cli, "--cdp-endpoint", websocketURL(client.base, "/v1/sessions/"+created.ID+"/cdp"), "--cdp-header", "Authorization: Bearer "+client.token, "--ignore-roots", "--output-dir", t.TempDir())
	input, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = command.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		// Let the stdio transport disconnect normally before forcing a stop.
		input.Close()
		done := make(chan struct{})
		go func() { _ = command.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			_ = command.Process.Kill()
			<-done
		}
	}()
	encoder := json.NewEncoder(input)
	scanner := bufio.NewScanner(output)
	scanner.Buffer(make([]byte, 8192), 4<<20)
	var sequence int
	call := func(method string, params any) map[string]json.RawMessage {
		t.Helper()
		sequence++
		if err := encoder.Encode(map[string]any{"jsonrpc": "2.0", "id": sequence, "method": method, "params": params}); err != nil {
			t.Fatal(err)
		}
		for scanner.Scan() {
			var reply struct {
				ID     int                        `json:"id"`
				Result map[string]json.RawMessage `json:"result"`
				Error  json.RawMessage            `json:"error"`
			}
			if json.Unmarshal(scanner.Bytes(), &reply) != nil || reply.ID != sequence {
				continue
			}
			if len(reply.Error) > 0 || string(reply.Result["isError"]) == "true" {
				t.Fatalf("MCP %s failed", method)
			}
			return reply.Result
		}
		t.Fatalf("MCP %s ended without a response: %v", method, scanner.Err())
		return nil
	}
	call("initialize", map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{}, "clientInfo": map[string]string{"name": "artex-ego-live-test", "version": "1"}})
	if err := encoder.Encode(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}); err != nil {
		t.Fatal(err)
	}
	tools := call("tools/list", map[string]any{})
	if !strings.Contains(string(tools["tools"]), `"browser_navigate"`) {
		t.Fatal("MCP browser tools unavailable")
	}
	call("tools/call", map[string]any{"name": "browser_navigate", "arguments": map[string]any{"url": "http://artex-ego-test.invalid/"}})
	snapshot := call("tools/call", map[string]any{"name": "browser_snapshot", "arguments": map[string]any{}})
	if !strings.Contains(string(snapshot["content"]), "ARTEX Ego bridge verified") {
		t.Fatal("MCP snapshot did not contain fixture content")
	}
	t.Log("Playwright MCP initialize, tools/list, browser_navigate and browser_snapshot verified against Ego")
}
