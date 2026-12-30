package codexauth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestAuthorizationPersistsOnlyVerifiedIdentity(t *testing.T) {
	t.Setenv("ARTEX_CHATGPT_CALLBACK_PORT", "")
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	m := New(filepath.Join(t.TempDir(), "connection.json"))
	authorization, err := m.BeginWithAuthority(func(context.Context) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer m.Cancel()
	u, _ := url.Parse(authorization)
	q := u.Query()
	claims := &identityClaims{Email: "test@example.invalid", Nonce: q.Get("nonce"), RegisteredClaims: jwt.RegisteredClaims{
		Issuer: authBase, Audience: jwt.ClaimStrings{"issued-test-client"}, Subject: "test-user", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = "test-key"
	signed, err := token.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	m.client.Transport = testRoundTripper(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "auth.openai.com" {
			t.Fatalf("unexpected auth destination %s", r.URL.Host)
		}
		var result any
		switch r.URL.Path {
		case "/api/accounts/oauth/token":
			if err := r.ParseForm(); err != nil {
				t.Fatal(err)
			}
			challenge := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
			if r.Form.Get("client_id") != "issued-test-client" || r.Form.Get("redirect_uri") != q.Get("redirect_uri") || base64.RawURLEncoding.EncodeToString(challenge[:]) != q.Get("code_challenge") {
				t.Fatal("code exchange did not preserve PKCE/client/redirect")
			}
			result = map[string]any{"access_token": "test-access", "refresh_token": "test-refresh", "id_token": signed, "scope": planScope, "expires_in": 3600}
		case "/.well-known/openid-configuration":
			result = map[string]string{"jwks_uri": authBase + "/test-jwks"}
		case "/test-jwks":
			result = map[string]any{"keys": []any{map[string]string{"kid": "test-key", "kty": "RSA", "n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()), "e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes())}}}
		default:
			t.Fatalf("unexpected auth path %s", r.URL.Path)
		}
		raw, _ := json.Marshal(result)
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(raw))), Request: r}, nil
	})
	callback := q.Get("redirect_uri") + "?" + url.Values{"state": {q.Get("state")}, "code": {"test-code"}, "client_id": {"issued-test-client"}}.Encode()
	resp, err := http.Get(callback)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 || !m.Status().Connected || m.Status().Email != "test@example.invalid" {
		t.Fatalf("authorization failed: status=%d %+v", resp.StatusCode, m.Status())
	}
	loaded := New(m.path)
	if access, err := loaded.Token(context.Background()); err != nil || access != "test-access" {
		t.Fatal("verified grant did not survive restart")
	}
	// Validation must reject a mismatched nonce even with a valid signature.
	if _, err := m.verifyIDToken(context.Background(), signed, "issued-test-client", "wrong-nonce"); err == nil {
		t.Fatal("wrong nonce accepted")
	}
	if _, err := m.verifyIDToken(context.Background(), signed, "another-client", q.Get("nonce")); err == nil {
		t.Fatal("wrong audience accepted")
	}
}

func TestCancelAndDisconnectPreserveHostIdentity(t *testing.T) {
	t.Setenv("ARTEX_CHATGPT_CALLBACK_PORT", "")
	m := New(filepath.Join(t.TempDir(), "connection.json"))
	authorization, err := m.Begin()
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(authorization)
	host := u.Query().Get("ext_agent_host_id")
	m.Cancel()
	if m.Status().InProgress {
		t.Fatal("cancel did not clear pending state")
	}
	if err := m.save(credentials{HostID: host, ClientID: "issued-client", Subject: "test-user", RefreshToken: "test-refresh", AccessToken: "test-access", Scope: planScope}); err != nil {
		t.Fatal(err)
	}
	m.client.Transport = testRoundTripper(func(r *http.Request) (*http.Response, error) {
		body := `{"revocation_endpoint":"https://auth.openai.com/test-revoke"}`
		if r.URL.Path == "/test-revoke" {
			_ = r.ParseForm()
			if r.Form.Get("token") != "test-refresh" || r.Form.Get("client_id") != "issued-client" {
				t.Fatal("wrong revocation request")
			}
			body = ""
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})
	if confirmed, err := m.Disconnect(context.Background()); err != nil || !confirmed {
		t.Fatal(err)
	}
	reopened := New(m.path)
	if reopened.Status().Connected {
		t.Fatal("disconnect left persisted credentials")
	}
	authorization, err = reopened.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Cancel()
	u, _ = url.Parse(authorization)
	if u.Query().Get("ext_agent_host_id") != host || u.Query().Get("client_id") != "issued-client" || u.Query().Get("id_token_hint") != "" {
		t.Fatal("disconnect lost registration identity or retained session tokens")
	}
}
