package egobridge

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type relayEntry struct {
	token, address string
	active         map[*websocket.Conn]struct{}
}
type RelayHub struct {
	mu      sync.Mutex
	entries map[string]*relayEntry
}
type RelayLease struct {
	URL, Token string
	close      func()
	once       sync.Once
}

func (l *RelayLease) Close() {
	if l != nil {
		l.once.Do(l.close)
	}
}
func NewRelayHub() *RelayHub { return &RelayHub{entries: map[string]*relayEntry{}} }

func (h *RelayHub) Register(callbackBase, proxy string) (*RelayLease, error) {
	base, err := BaseURL(callbackBase)
	if err != nil {
		return nil, err
	}
	target, err := url.Parse(proxy)
	if err != nil || target == nil || target.Scheme != "http" || target.User != nil || target.Path != "" || target.RawQuery != "" || target.Fragment != "" || target.Port() == "" {
		return nil, errors.New("Ego requires the task's plain loopback proxy URL")
	}
	ip := net.ParseIP(target.Hostname())
	if ip == nil || !ip.IsLoopback() {
		return nil, errors.New("Ego task proxy must use a loopback IP literal")
	}
	id, token := randomID(), randomToken()
	entry := &relayEntry{token: token, address: target.Host, active: map[*websocket.Conn]struct{}{}}
	h.mu.Lock()
	h.entries[id] = entry
	h.mu.Unlock()
	return &RelayLease{URL: websocketURL(base, RelayPrefix+id), Token: token, close: func() {
		h.mu.Lock()
		delete(h.entries, id)
		active := make([]*websocket.Conn, 0, len(entry.active))
		for conn := range entry.active {
			active = append(active, conn)
		}
		h.mu.Unlock()
		for _, conn := range active {
			_ = conn.Close()
		}
	}}, nil
}

func (h *RelayHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, RelayPrefix)
	if r.Method != "GET" || !strings.HasPrefix(r.URL.Path, RelayPrefix) || !idPattern.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	h.mu.Lock()
	entry := h.entries[id]
	h.mu.Unlock()
	if entry == nil || !authorized(r, entry.token) {
		http.Error(w, "unauthorized", 401)
		return
	}
	upstream, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(r.Context(), "tcp", entry.address)
	if err != nil {
		http.Error(w, "task proxy unavailable", 502)
		return
	}
	defer upstream.Close()
	ws, err := upgrade(w, r)
	if err != nil {
		return
	}
	defer ws.Close()
	h.mu.Lock()
	current := h.entries[id]
	if current != entry {
		h.mu.Unlock()
		return
	}
	entry.active[ws] = struct{}{}
	h.mu.Unlock()
	defer func() { h.mu.Lock(); delete(entry.active, ws); h.mu.Unlock() }()
	Pump(r.Context(), ws, upstream)
}

// Close revokes every active task relay on panel shutdown.
func (h *RelayHub) Close() {
	h.mu.Lock()
	active := []*websocket.Conn{}
	for _, e := range h.entries {
		for c := range e.active {
			active = append(active, c)
		}
	}
	h.entries = map[string]*relayEntry{}
	h.mu.Unlock()
	for _, c := range active {
		_ = c.Close()
	}
}

func relayLocalConnections(ctx context.Context, ln net.Listener, endpoint, token string) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go func() {
			defer conn.Close()
			headers := http.Header{"Authorization": []string{"Bearer " + token}}
			dialer := websocket.Dialer{Proxy: nil, HandshakeTimeout: 10 * time.Second}
			ws, _, err := dialer.DialContext(ctx, endpoint, headers)
			if err != nil {
				return
			}
			Pump(ctx, ws, conn)
		}()
	}
}
