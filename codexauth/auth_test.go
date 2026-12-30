package codexauth

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type testRoundTripper func(*http.Request) (*http.Response, error)

func (f testRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestStoreRequiresChatGPTGrant(t *testing.T) {
	store := &Manager{path: filepath.Join(t.TempDir(), "chatgpt.json")}
	if _, err := store.Token(context.Background()); err == nil {
		t.Fatal("missing ChatGPT grant was accepted")
	}
}

func TestBeginHandlesDeniedCallbackAndClosesAttempt(t *testing.T) {
	t.Setenv("ARTEX_CHATGPT_CALLBACK_PORT", "")
	store := &Manager{path: filepath.Join(t.TempDir(), "chatgpt.json")}
	authorize, err := store.Begin()
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(authorize)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("client_id") != "dynamic_agent_client" || q.Get("ext_agent_host_id") == "" || q.Get("code_challenge") == "" {
		t.Fatalf("incomplete authorization URL: %v", q)
	}
	bad, err := http.Get(q.Get("redirect_uri") + "?state=wrong&error=access_denied")
	if err != nil {
		t.Fatal(err)
	}
	bad.Body.Close()
	if bad.StatusCode != http.StatusBadRequest || !store.Status().InProgress {
		t.Fatalf("unrelated callback interrupted sign-in: status=%d store=%+v", bad.StatusCode, store.Status())
	}
	callback := q.Get("redirect_uri") + "?state=" + url.QueryEscape(q.Get("state")) + "&error=access_denied"
	resp, err := http.Get(callback)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest || store.Status().InProgress || store.Status().Error == "" {
		t.Fatalf("callback status=%d store=%+v", resp.StatusCode, store.Status())
	}
}

func TestGatewayCallbackFixedPortAndLoopbackRedirect(t *testing.T) {
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	_ = probe.Close()
	t.Setenv("ARTEX_CHATGPT_CALLBACK_PORT", strconv.Itoa(port))
	store := &Manager{path: filepath.Join(t.TempDir(), "chatgpt.json")}
	authorize, err := store.Begin()
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(authorize)
	if err != nil {
		t.Fatal(err)
	}
	redirect := u.Query().Get("redirect_uri")
	want := "http://127.0.0.1:" + strconv.Itoa(port) + "/auth/callback"
	if redirect != want {
		t.Fatalf("redirect=%q want %q", redirect, want)
	}
	callback := redirect + "?state=" + url.QueryEscape(u.Query().Get("state")) + "&error=access_denied"
	resp, err := http.Get(callback)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
}

func TestGatewayCallbackOccupiedPortFails(t *testing.T) {
	listener, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	t.Setenv("ARTEX_CHATGPT_CALLBACK_PORT", strconv.Itoa(listener.Addr().(*net.TCPAddr).Port))
	store := &Manager{path: filepath.Join(t.TempDir(), "chatgpt.json")}
	if _, err := store.Begin(); err == nil {
		t.Fatal("occupied callback port was accepted")
	}
}

func TestNativeCallbackRandomLoopback(t *testing.T) {
	t.Setenv("ARTEX_CHATGPT_CALLBACK_PORT", "")
	store := &Manager{path: filepath.Join(t.TempDir(), "chatgpt.json")}
	authorize, err := store.Begin()
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(authorize)
	if err != nil {
		t.Fatal(err)
	}
	redirect := u.Query().Get("redirect_uri")
	if !strings.HasPrefix(redirect, "http://127.0.0.1:") {
		t.Fatalf("redirect=%q", redirect)
	}
	callback := redirect + "?state=" + url.QueryEscape(u.Query().Get("state")) + "&error=access_denied"
	resp, err := http.Get(callback)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
}

func TestStorePersistsSecretsOwnerOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chatgpt.json")
	store := &Manager{path: path}
	if err := store.save(credentials{HostID: "urn:uuid:test", ClientID: "issued", AccessToken: "access", RefreshToken: "refresh", Scope: "chatgpt.tokens.use.direct", ExpiresAt: 4102444800}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("mode=%#o", info.Mode().Perm())
	}
	got, err := store.Token(context.Background())
	if err != nil || got != "access" {
		t.Fatalf("token=%q err=%v", got, err)
	}
}

func TestRefreshRateLimitStopsConcurrentTokenRequests(t *testing.T) {
	var calls atomic.Int32
	store := &Manager{
		path: filepath.Join(t.TempDir(), "chatgpt.json"),
		client: &http.Client{Transport: testRoundTripper(func(r *http.Request) (*http.Response, error) {
			calls.Add(1)
			if r.Method != http.MethodPost || r.URL.Path != "/api/accounts/oauth/token" {
				t.Errorf("unexpected request: %s %s", r.Method, r.URL)
			}
			return &http.Response{StatusCode: http.StatusTooManyRequests, Header: http.Header{"Retry-After": {"120"}}, Body: io.NopCloser(strings.NewReader("rate limited")), Request: r}, nil
		})},
	}
	// The token remains valid, but is inside the early-refresh window. A 429
	// must reuse it without issuing repeated refreshes during the cooldown.
	if err := store.save(credentials{ClientID: "issued", AccessToken: "access", RefreshToken: "refresh", Scope: planScope, ExpiresAt: time.Now().Add(time.Minute).Unix()}); err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			got, err := store.Token(context.Background())
			if got != "access" || err != nil {
				t.Errorf("valid access-token fallback: token=%q error=%v", got, err)
			}
		})
	}
	group.Wait()
	if calls.Load() != 1 {
		t.Fatalf("refresh POSTs=%d, want 1", calls.Load())
	}
}

func TestRefreshRateLimitFailsAfterAccessTokenExpires(t *testing.T) {
	limit := &TokenExchangeError{StatusCode: http.StatusTooManyRequests, RetryAfter: "120", RetryAt: time.Now().Add(2 * time.Minute)}
	store := &Manager{path: filepath.Join(t.TempDir(), "chatgpt.json"), refreshLimit: limit}
	if err := store.save(credentials{ClientID: "issued", AccessToken: "expired", RefreshToken: "refresh", Scope: planScope, ExpiresAt: time.Now().Add(-time.Second).Unix()}); err != nil {
		t.Fatal(err)
	}
	got, err := store.Token(context.Background())
	var exchangeErr *TokenExchangeError
	if got != "" || !errors.As(err, &exchangeErr) || exchangeErr != limit {
		t.Fatalf("expired token=%q error=%v", got, err)
	}
}

func TestTokenRetryAtHonorsLongerProviderDeadline(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		value string
		want  time.Duration
	}{
		{"120", 2 * time.Minute},
		{now.Add(3 * time.Minute).Format(http.TimeFormat), 3 * time.Minute},
		{"0", time.Minute},
		{"", time.Minute},
		{"invalid", time.Minute},
	} {
		if got := tokenRetryAt(tc.value, now).Sub(now); got != tc.want {
			t.Errorf("Retry-After %q: got %v, want %v", tc.value, got, tc.want)
		}
	}
}
