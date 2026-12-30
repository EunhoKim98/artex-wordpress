// Package egobridge connects a panel-owned Playwright session to a Windows Ego
// process. Browser traffic returns through the panel's existing task proxy.
package egobridge

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"

	"github.com/gorilla/websocket"
)

const RelayPrefix = "/api/browser/ego/proxy/"

var scopePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
var idPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

type LaunchRequest struct {
	Scope      string `json:"scope"`
	ProxyURL   string `json:"proxy_url"`
	ProxyToken string `json:"proxy_token"`
	CAPin      string `json:"ca_pin,omitempty"`
	Headed     bool   `json:"headed"`
}

func randomID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func randomToken() string {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func authorized(r *http.Request, token string) bool {
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, "Bearer ") {
		return false
	}
	value := strings.TrimPrefix(header, "Bearer ")
	return len(token) >= 32 && subtle.ConstantTimeCompare([]byte(value), []byte(token)) == 1
}

func BaseURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u == nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" && u.Path != "/" {
		return nil, errors.New("bridge base URL must be an HTTP(S) origin without credentials, path, query or fragment")
	}
	if u.Scheme == "http" {
		ip := net.ParseIP(u.Hostname())
		if u.Hostname() != "localhost" && u.Hostname() != "host.docker.internal" && (ip == nil || !ip.IsLoopback()) {
			return nil, errors.New("non-local bridge connections require HTTPS")
		}
	}
	u.Path = ""
	return u, nil
}

func websocketURL(base *url.URL, path string) string {
	u := *base
	u.Path = path
	if u.Scheme == "https" {
		u.Scheme = "wss"
	} else {
		u.Scheme = "ws"
	}
	return u.String()
}
func upgrade(w http.ResponseWriter, r *http.Request) (*websocket.Conn, error) {
	upgrader := websocket.Upgrader{ReadBufferSize: 64 << 10, WriteBufferSize: 64 << 10, CheckOrigin: func(r *http.Request) bool { return r.Header.Get("Origin") == "" }}
	return upgrader.Upgrade(w, r, nil)
}

// Pump sends raw proxy bytes over binary frames. Neither side interprets targets
// here: the panel's task proxy performs the existing destination/policy checks.
func Pump(ctx context.Context, ws *websocket.Conn, conn net.Conn) {
	ws.SetReadLimit(128 << 10)
	var once sync.Once
	closeBoth := func() { once.Do(func() { _ = ws.Close(); _ = conn.Close() }) }
	defer closeBoth()
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			closeBoth()
		case <-done:
		}
	}()
	defer close(done)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer closeBoth()
		buf := make([]byte, 64<<10)
		for {
			n, err := conn.Read(buf)
			if n > 0 {
				if e := ws.WriteMessage(websocket.BinaryMessage, buf[:n]); e != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	for {
		kind, reader, err := ws.NextReader()
		if err != nil {
			break
		}
		if kind != websocket.BinaryMessage {
			break
		}
		if _, err = io.Copy(conn, reader); err != nil {
			break
		}
	}
	closeBoth()
	wg.Wait()
}

func pumpCDP(a, b *websocket.Conn) {
	a.SetReadLimit(32 << 20)
	b.SetReadLimit(32 << 20)
	var once sync.Once
	closeBoth := func() { once.Do(func() { _ = a.Close(); _ = b.Close() }) }
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer closeBoth()
		for {
			kind, data, err := a.ReadMessage()
			if err != nil {
				return
			}
			if err = b.WriteMessage(kind, data); err != nil {
				return
			}
		}
	}()
	for {
		kind, data, err := b.ReadMessage()
		if err != nil {
			break
		}
		if err = a.WriteMessage(kind, data); err != nil {
			break
		}
	}
	closeBoth()
	<-done
}
