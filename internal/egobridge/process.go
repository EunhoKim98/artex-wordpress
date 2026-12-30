package egobridge

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

func FindEgo() string {
	roots := []string{os.Getenv("LOCALAPPDATA"), os.Getenv("ProgramFiles"), os.Getenv("ProgramW6432"), os.Getenv("ProgramFiles(x86)")}
	for _, root := range roots {
		if root == "" {
			continue
		}
		candidate := filepath.Join(root, "Citro Labs", "ego lite", "Application", "ego.exe")
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

func startBrowser(ctx context.Context, executable string, args []string, profile string) (*BrowserInstance, error) {
	if executable == "" {
		return nil, errors.New("Ego Lite is not installed")
	}
	portFile := filepath.Join(profile, "DevToolsActivePort")
	if err := os.Remove(portFile); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	command := exec.Command(executable, args...)
	if err := command.Start(); err != nil {
		return nil, err
	}
	done := make(chan struct{})
	go func() { _ = command.Wait(); close(done) }()
	stop := func() {
		if command.Process != nil {
			_ = command.Process.Kill()
		}
	}
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		if raw, err := os.ReadFile(portFile); err == nil {
			lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
			if len(lines) >= 2 {
				port, err := strconv.Atoi(strings.TrimSpace(lines[0]))
				endpoint := "ws://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) + strings.TrimSpace(lines[1])
				if err == nil && port > 0 && port <= 65535 && validBrowserEndpoint(endpoint) {
					_ = os.Remove(portFile)
					var once sync.Once
					return &BrowserInstance{Endpoint: endpoint, Done: done, Close: func() {
						once.Do(func() {
							dialer := websocket.Dialer{Proxy: nil, HandshakeTimeout: time.Second}
							if ws, _, err := dialer.Dial(endpoint, nil); err == nil {
								_ = ws.SetWriteDeadline(time.Now().Add(time.Second))
								_ = ws.WriteJSON(map[string]any{"id": 1, "method": "Browser.close"})
								ws.Close()
							}
							select {
							case <-done:
							case <-time.After(time.Second):
								stop()
							}
						})
					}}, nil
				}
			}
		}
		select {
		case <-done:
			return nil, errors.New("Ego exited before opening its task CDP endpoint")
		case <-ctx.Done():
			stop()
			return nil, errors.New("Ego did not open its task CDP endpoint before the startup deadline")
		case <-tick.C:
		}
	}
}
