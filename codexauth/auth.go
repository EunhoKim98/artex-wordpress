// Package codexauth manages ARTEX's own Sign in with ChatGPT registration.
// It never reads or copies Codex CLI credentials.
package codexauth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	authBase  = "https://auth.openai.com"
	resource  = "https://api.openai.com/v1"
	planScope = "chatgpt.tokens.use.direct"
)

type credentials struct {
	HostID       string `json:"ext_agent_host_id"`
	ClientID     string `json:"client_id"`
	Subject      string `json:"subject"`
	Email        string `json:"email"`
	IDToken      string `json:"id_token"`
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
	ExpiresAt    int64  `json:"expires_at"`
}

type Status struct {
	Connected  bool   `json:"connected"`
	InProgress bool   `json:"in_progress"`
	Email      string `json:"email,omitempty"`
	Error      string `json:"error,omitempty"`
}

type Manager struct {
	mu      sync.Mutex
	path    string
	loaded  bool
	creds   credentials
	lastErr string
	active  bool
	attempt uint64
	client  *http.Client
	cancel  func()
	// OnChange is set before first use; it runs after credentials change.
	OnChange func()

	// A rate-limited refresh must not be repeated by another caller sharing
	// this manager. The deadline is deliberately shared with all such callers.
	refreshLimit *TokenExchangeError
}

// TokenExchangeError retains the HTTP status and provider-supplied retry
// information without retaining the token endpoint's potentially sensitive body.
type TokenExchangeError struct {
	StatusCode int
	RetryAfter string
	RetryAt    time.Time
}

func (e *TokenExchangeError) HTTPStatusCode() int { return e.StatusCode }

func (e *TokenExchangeError) Error() string {
	message := fmt.Sprintf("ChatGPT 토큰 교환에 실패했습니다 (HTTP %d)", e.StatusCode)
	if e.StatusCode == 0 {
		message = "ChatGPT 토큰 갱신 연결이 일시적으로 실패했습니다"
	}
	if !e.RetryAt.IsZero() {
		message += fmt.Sprintf("; retry available after %s", e.RetryAt.UTC().Format(time.RFC3339))
	}
	return message
}

// A missing, invalid, or already elapsed Retry-After must not create an
// immediate refresh storm. Longer provider-supplied deadlines are preserved.
func tokenRetryAt(value string, now time.Time) time.Time {
	minimum := now.Add(time.Minute)
	value = strings.TrimSpace(value)
	if n, err := strconv.ParseInt(value, 10, 64); err == nil && n >= 0 && n <= int64((1<<63-1)/time.Second) {
		if at := now.Add(time.Duration(n) * time.Second); at.After(minimum) {
			return at
		}
	} else if at, err := http.ParseTime(value); err == nil && at.After(minimum) {
		return at
	}
	return minimum
}

// New keeps the grant in the server-owned persistent key directory.
func New(path string) *Manager {
	return &Manager{path: path, client: &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (m *Manager) httpClient() *http.Client {
	if m.client != nil {
		client := *m.client
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		return &client
	}
	return &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (m *Manager) load() error {
	if m.path == "" {
		return errors.New("사용자 설정 디렉터리를 찾을 수 없습니다")
	}
	if m.loaded {
		return nil
	}
	raw, err := os.ReadFile(m.path)
	if errors.Is(err, os.ErrNotExist) {
		m.loaded = true
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &m.creds); err != nil {
		return err
	}
	m.loaded = true
	return nil
}

// save must be called while m.mu is held, except in package-local tests.
func (m *Manager) save(c credentials) error {
	if err := os.MkdirAll(filepath.Dir(m.path), 0700); err != nil {
		return err
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(m.path), "chatgpt-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := f.Chmod(0600); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(raw); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), m.path); err != nil {
		return err
	}
	m.creds = c
	m.loaded = true
	return nil
}

func hasScope(scopes, name string) bool {
	for _, s := range strings.Fields(scopes) {
		if s == name {
			return true
		}
	}
	return false
}

func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.load(); err != nil {
		return Status{Error: err.Error()}
	}
	c := m.creds
	return Status{Connected: c.RefreshToken != "" && hasScope(c.Scope, planScope), InProgress: m.active, Email: c.Email, Error: m.lastErr}
}

func (m *Manager) Token(ctx context.Context) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := m.load(); err != nil {
		return "", err
	}
	c := m.creds
	if c.RefreshToken == "" || !hasScope(c.Scope, planScope) {
		return "", errors.New("ARTEX 설정에서 ChatGPT 플랜을 연결해 주세요")
	}
	if m.refreshLimit != nil {
		if time.Now().Before(m.refreshLimit.RetryAt) {
			// Do not issue another refresh POST during the shared cooldown. An
			// access token that has not actually expired remains safe to use.
			if c.AccessToken != "" && time.Now().Unix() < c.ExpiresAt {
				return c.AccessToken, nil
			}
			return "", m.refreshLimit
		}
		m.refreshLimit = nil
	}
	if c.AccessToken != "" && time.Now().Unix()+120 < c.ExpiresAt {
		return c.AccessToken, nil
	}
	values := url.Values{"grant_type": {"refresh_token"}, "client_id": {c.ClientID}, "refresh_token": {c.RefreshToken}, "resource": {resource}}
	refreshCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	response, err := m.exchange(refreshCtx, values)
	cancel()
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		var networkErr *url.Error
		if errors.As(err, &networkErr) {
			err = &TokenExchangeError{StatusCode: 0, RetryAt: time.Now().Add(30 * time.Second)}
		}
		var exchangeErr *TokenExchangeError
		if errors.As(err, &exchangeErr) && (exchangeErr.StatusCode == http.StatusTooManyRequests || exchangeErr.StatusCode >= 500 || exchangeErr.StatusCode == 0) {
			if exchangeErr.RetryAt.IsZero() {
				exchangeErr.RetryAt = tokenRetryAt(exchangeErr.RetryAfter, time.Now())
			}
			m.refreshLimit = exchangeErr
			if c.AccessToken != "" && time.Now().Unix() < c.ExpiresAt {
				return c.AccessToken, nil
			}
		}
		return "", err
	}
	if !hasScope(response.Scope, planScope) {
		return "", errors.New("ChatGPT 플랜 사용 권한이 없습니다")
	}
	c.AccessToken, c.RefreshToken, c.Scope = response.AccessToken, response.RefreshToken, response.Scope
	c.ExpiresAt = time.Now().Unix() + int64(response.ExpiresIn)
	if err := m.save(c); err != nil {
		return "", err
	}
	return c.AccessToken, nil
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	Scope        string `json:"scope"`
	ExpiresIn    int    `json:"expires_in"`
}

func (m *Manager) exchange(ctx context.Context, values url.Values) (tokenResponse, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", authBase+"/api/accounts/oauth/token", strings.NewReader(values.Encode()))
	if err != nil {
		return tokenResponse{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := m.httpClient().Do(req)
	if err != nil {
		return tokenResponse{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		err := &TokenExchangeError{StatusCode: resp.StatusCode, RetryAfter: resp.Header.Get("Retry-After")}
		if resp.StatusCode == http.StatusTooManyRequests {
			err.RetryAt = tokenRetryAt(err.RetryAfter, time.Now())
		}
		return tokenResponse{}, err
	}
	var out tokenResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return out, err
	}
	if out.AccessToken == "" || out.RefreshToken == "" || out.Scope == "" || out.ExpiresIn <= 0 {
		return out, errors.New("ChatGPT 토큰 응답이 완전하지 않습니다")
	}
	return out, nil
}

func randomURLSafe(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func callbackListenAddress() (string, error) {
	raw := os.Getenv("ARTEX_CHATGPT_CALLBACK_PORT")
	if raw == "" {
		return "127.0.0.1:0", nil
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 {
		return "", fmt.Errorf("ARTEX_CHATGPT_CALLBACK_PORT must be a port from 1 to 65535")
	}
	return net.JoinHostPort("0.0.0.0", strconv.Itoa(port)), nil
}

// Begin starts one local loopback OAuth attempt and returns its authorization URL.
func (m *Manager) Begin() (string, error) { return m.begin(nil) }
func (m *Manager) begin(authority func(context.Context) error) (string, error) {
	m.mu.Lock()
	if err := m.load(); err != nil {
		m.mu.Unlock()
		return "", err
	}
	if m.active {
		m.mu.Unlock()
		return "", errors.New("ChatGPT 로그인이 이미 진행 중입니다")
	}
	listenAddr, err := callbackListenAddress()
	if err != nil {
		m.mu.Unlock()
		return "", err
	}
	listener, err := net.Listen("tcp", listenAddr)
	if err != nil {
		m.mu.Unlock()
		return "", err
	}
	state, err := randomURLSafe(32)
	if err != nil {
		listener.Close()
		m.mu.Unlock()
		return "", err
	}
	nonce, err := randomURLSafe(32)
	if err != nil {
		listener.Close()
		m.mu.Unlock()
		return "", err
	}
	verifier, err := randomURLSafe(32)
	if err != nil {
		listener.Close()
		m.mu.Unlock()
		return "", err
	}
	c := m.creds
	if c.HostID == "" {
		c.HostID = "urn:uuid:" + uuid.NewString()
		if err := m.save(c); err != nil {
			listener.Close()
			m.mu.Unlock()
			return "", err
		}
	}
	clientID := c.ClientID
	if clientID == "" {
		clientID = "dynamic_agent_client"
	}
	redirectHost := listener.Addr().String()
	if os.Getenv("ARTEX_CHATGPT_CALLBACK_PORT") != "" {
		redirectHost = net.JoinHostPort("127.0.0.1", strconv.Itoa(listener.Addr().(*net.TCPAddr).Port))
	}
	redirect := "http://" + redirectHost + "/auth/callback"
	digest := sha256.Sum256([]byte(verifier))
	values := url.Values{"client_id": {clientID}, "ext_agent_host_id": {c.HostID}, "response_type": {"code"}, "redirect_uri": {redirect}, "scope": {"openid profile email offline_access resource.invoke chatgpt.tokens.use.direct"}, "resource": {resource}, "state": {state}, "nonce": {nonce}, "code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(digest[:])}}
	if clientID == "dynamic_agent_client" {
		values.Set("agent_name_hint", "ARTEX")
	} else if c.IDToken != "" {
		values.Set("id_token_hint", c.IDToken)
	}
	m.active = true
	m.cancel = func() { _ = listener.Close() }
	m.attempt++
	attempt := m.attempt
	m.lastErr = ""
	m.mu.Unlock()
	server := &http.Server{ReadHeaderTimeout: 10 * time.Second}
	timer := time.AfterFunc(5*time.Minute, func() {
		_ = listener.Close()
		m.mu.Lock()
		if m.attempt == attempt && m.active {
			m.active = false
			m.lastErr = "ChatGPT 로그인 시간이 초과되었습니다"
		}
		m.mu.Unlock()
	})
	server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.URL.Path != "/auth/callback" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("state") != state {
			http.Error(w, "OAuth 상태 값이 일치하지 않습니다", http.StatusBadRequest)
			return
		}
		defer listener.Close()
		defer timer.Stop()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		ctx = context.WithValue(ctx, callbackAuthorityKey{}, authority)
		err := m.finish(ctx, r.URL.Query(), state, nonce, verifier, redirect, clientID, attempt)
		m.mu.Lock()
		if m.attempt == attempt {
			m.lastErr = ""
			if err != nil {
				m.lastErr = err.Error()
			}
			m.active = false
		}
		m.mu.Unlock()
		if err != nil {
			http.Error(w, "ARTEX ChatGPT 로그인에 실패했습니다: "+err.Error(), 400)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, "<html lang=\"ko\"><body>ARTEX ChatGPT 로그인이 완료되었습니다. 이 창을 닫아도 됩니다.</body></html>")
	})
	go func() { _ = server.Serve(listener) }()
	return authBase + "/api/accounts/authorize?" + values.Encode(), nil
}

func (m *Manager) finish(ctx context.Context, q url.Values, state, nonce, verifier, redirect, requestedClientID string, attempt uint64) error {
	if q.Get("state") != state {
		return errors.New("OAuth 상태 값이 일치하지 않습니다")
	}
	if q.Get("error") != "" {
		return fmt.Errorf("인증이 거부되었습니다: %s", q.Get("error"))
	}
	code := q.Get("code")
	if code == "" {
		return errors.New("인증 코드가 없습니다")
	}
	clientID := q.Get("client_id")
	if requestedClientID == "dynamic_agent_client" {
		if clientID == "" || clientID == requestedClientID {
			return errors.New("발급된 클라이언트 ID가 없습니다")
		}
	} else {
		if clientID != "" && clientID != requestedClientID {
			return errors.New("OAuth 클라이언트 ID가 일치하지 않습니다")
		}
		clientID = requestedClientID
	}
	values := url.Values{"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {code}, "code_verifier": {verifier}, "redirect_uri": {redirect}, "resource": {resource}}
	response, err := m.exchange(ctx, values)
	if err != nil {
		return err
	}
	if !hasScope(response.Scope, planScope) {
		return errors.New("ChatGPT 플랜 사용 권한이 승인되지 않았습니다")
	}
	identity, err := m.verifyIDToken(ctx, response.IDToken, clientID, nonce)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.attempt != attempt || !m.active {
		return errors.New("ChatGPT 로그인 시도가 만료되었습니다")
	}
	if m.creds.Subject != "" && requestedClientID != "dynamic_agent_client" && m.creds.Subject != identity.Subject {
		return errors.New("ChatGPT 계정이 일치하지 않습니다")
	}
	c := m.creds
	c.ClientID, c.Subject, c.Email, c.IDToken = clientID, identity.Subject, identity.Email, response.IDToken
	c.AccessToken, c.RefreshToken, c.Scope, c.ExpiresAt = response.AccessToken, response.RefreshToken, response.Scope, time.Now().Unix()+int64(response.ExpiresIn)
	if err := callbackAuthority(ctx); err != nil {
		return err
	}
	if err := m.save(c); err != nil {
		return err
	}
	if m.OnChange != nil {
		go m.OnChange()
	}
	return nil
}

// Cancel invalidates late callbacks without changing an existing connection.
func (m *Manager) Cancel() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cancelLocked()
}

func (m *Manager) cancelLocked() {
	m.attempt++
	m.active = false
	m.lastErr = ""
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
}

// Disconnect attempts remote revocation, then removes the local session tokens.
// The issued client/account mapping and installation host ID survive sign-out.
func (m *Manager) Disconnect(ctx context.Context) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.load(); err != nil {
		return false, err
	}
	m.cancelLocked()
	confirmed := m.creds.RefreshToken == ""
	if !confirmed {
		confirmed = m.revoke(ctx, m.creds) == nil
	}
	c := m.creds
	c.AccessToken, c.RefreshToken, c.IDToken, c.Scope, c.ExpiresAt = "", "", "", "", 0
	if err := m.save(c); err != nil {
		return false, err
	}
	m.refreshLimit = nil
	if m.OnChange != nil {
		go m.OnChange()
	}
	return confirmed, nil
}

func (m *Manager) revoke(ctx context.Context, c credentials) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", authBase+"/.well-known/openid-configuration", nil)
	if err != nil {
		return err
	}
	resp, err := m.httpClient().Do(req)
	if err != nil {
		return err
	}
	var discovery struct {
		Endpoint string `json:"revocation_endpoint"`
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return errors.New("revocation discovery failed")
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&discovery)
	resp.Body.Close()
	if err != nil {
		return err
	}
	u, err := url.Parse(discovery.Endpoint)
	if err != nil || u.Scheme != "https" || u.Host != "auth.openai.com" || u.User != nil {
		return errors.New("unexpected revocation endpoint")
	}
	values := url.Values{"token": {c.RefreshToken}, "token_type_hint": {"refresh_token"}, "client_id": {c.ClientID}}
	req, err = http.NewRequestWithContext(ctx, "POST", u.String(), strings.NewReader(values.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err = m.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return errors.New("remote revocation was not confirmed")
	}
	return nil
}

type identityClaims struct {
	Email string `json:"email"`
	Nonce string `json:"nonce"`
	jwt.RegisteredClaims
}

func (m *Manager) verifyIDToken(ctx context.Context, raw, clientID, nonce string) (*identityClaims, error) {
	if raw == "" {
		return nil, errors.New("ID 토큰이 없습니다")
	}
	request, err := http.NewRequestWithContext(ctx, "GET", authBase+"/.well-known/openid-configuration", nil)
	if err != nil {
		return nil, err
	}
	response, err := m.httpClient().Do(request)
	if err != nil {
		return nil, err
	}
	var discovery struct {
		JWKSURI string `json:"jwks_uri"`
	}
	if response.StatusCode != 200 {
		response.Body.Close()
		return nil, fmt.Errorf("OIDC 설정 조회 실패 (HTTP %d)", response.StatusCode)
	}
	err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&discovery)
	response.Body.Close()
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(discovery.JWKSURI)
	if err != nil || u.Scheme != "https" || u.Host != "auth.openai.com" {
		return nil, errors.New("예상하지 못한 JWKS 엔드포인트입니다")
	}
	request, err = http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if err != nil {
		return nil, err
	}
	response, err = m.httpClient().Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != 200 {
		response.Body.Close()
		return nil, fmt.Errorf("JWKS 조회 실패 (HTTP %d)", response.StatusCode)
	}
	var jwks struct {
		Keys []struct {
			KID string `json:"kid"`
			KTY string `json:"kty"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&jwks)
	response.Body.Close()
	if err != nil {
		return nil, err
	}
	claims := &identityClaims{}
	token, err := jwt.NewParser(jwt.WithValidMethods([]string{"RS256"}), jwt.WithIssuer(authBase), jwt.WithAudience(clientID), jwt.WithExpirationRequired()).ParseWithClaims(raw, claims, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		for _, key := range jwks.Keys {
			if key.KID != kid || key.KTY != "RSA" {
				continue
			}
			nb, e1 := base64.RawURLEncoding.DecodeString(key.N)
			eb, e2 := base64.RawURLEncoding.DecodeString(key.E)
			if e1 != nil || e2 != nil || len(eb) == 0 || len(eb) > 4 {
				break
			}
			var exponent uint64
			for _, v := range eb {
				exponent = exponent<<8 | uint64(v)
			}
			if exponent < 3 || exponent > 1<<31 {
				break
			}
			return &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: int(exponent)}, nil
		}
		return nil, errors.New("ID 토큰 서명 키를 찾을 수 없습니다")
	})
	if err != nil {
		return nil, fmt.Errorf("유효하지 않은 ID 토큰: %w", err)
	}
	if !token.Valid {
		return nil, errors.New("유효하지 않은 ID 토큰입니다")
	}
	if claims.Subject == "" || claims.Nonce != nonce {
		return nil, errors.New("ID 토큰의 계정 또는 nonce 값이 일치하지 않습니다")
	}
	return claims, nil
}
