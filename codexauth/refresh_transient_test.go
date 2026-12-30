package codexauth

import (
	"context"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestTransientRefreshSharesCooldownAndKeepsOnlyUnexpiredAccess(t *testing.T) {
	for _, status := range []int{503, 0, 401} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var calls atomic.Int32
			m := &Manager{path: filepath.Join(t.TempDir(), "grant.json"), client: &http.Client{Transport: testRoundTripper(func(r *http.Request) (*http.Response, error) {
				calls.Add(1)
				if status == 0 {
					return nil, errors.New("private transport details")
				}
				return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("private grant details"))}, nil
			})}}
			m.save(credentials{ClientID: "fixture", AccessToken: "valid", RefreshToken: "refresh", Scope: planScope, ExpiresAt: time.Now().Add(time.Minute).Unix()})
			var wg sync.WaitGroup
			for range 8 {
				wg.Go(func() {
					token, err := m.Token(context.Background())
					if status == 401 {
						if err == nil || token != "" {
							t.Error("permanent rejection ignored")
						}
					} else if err != nil || token != "valid" {
						t.Errorf("valid fallback unavailable: %v", err)
					}
				})
			}
			wg.Wait()
			if status != 401 {
				if calls.Load() != 1 {
					t.Fatalf("refresh storm: %d", calls.Load())
				}
				m.mu.Lock()
				m.creds.ExpiresAt = time.Now().Add(-time.Second).Unix()
				m.mu.Unlock()
				tok, err := m.Token(context.Background())
				if err == nil || tok != "" || calls.Load() != 1 {
					t.Fatal("expired token or another refresh admitted")
				}
				if strings.Contains(err.Error(), "private") {
					t.Fatal("private details leaked")
				}
			}
		})
	}
}
