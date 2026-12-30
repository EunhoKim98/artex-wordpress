package wordfencepolicy

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type fixtureTransport func(*http.Request) (*http.Response, error)

func (f fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestMetadataGateUsesReviewedSnapshotWhenOfficialSiteChallenges(t *testing.T) {
	s := NewService()
	s.Now = func() time.Time { return time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC) }
	calls := 0
	s.Client.Transport = fixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() == PolicyURL {
			return &http.Response{StatusCode: 202, Body: io.NopCloser(strings.NewReader("challenge")), Header: make(http.Header)}, nil
		}
		if r.URL.Scheme != "https" || r.URL.Host != "api.wordpress.org" || r.URL.Query().Get("request[slug]") != "local-fixture" {
			t.Fatalf("unexpected source: %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"slug":"local-fixture","version":"2.0","active_installs":10000,"author":"Independent fixture author"}`)), Header: make(http.Header)}, nil
	})
	c, _ := eligibleFixture()
	v, err := s.Check(context.Background(), c)
	if err != nil || !v.Eligible {
		t.Fatalf("reviewed snapshot and official metadata should work: %+v %v", v, err)
	}
	if calls != 2 {
		t.Fatalf("expected only the two official sources, got %d requests", calls)
	}
	if _, err := s.Check(context.Background(), Candidate{Slug: "../../elsewhere"}); err == nil || calls != 2 {
		t.Fatal("untrusted slug selected a network destination")
	}
}

func TestChangedOfficialPolicyCannotFallBackToOlderAllowlist(t *testing.T) {
	s := NewService()
	s.Now = func() time.Time { return time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC) }
	s.Client.Transport = fixtureTransport(func(r *http.Request) (*http.Response, error) {
		body := `{"slug":"local-fixture","version":"2.0","active_installs":10000,"author":"Independent fixture author"}`
		if r.URL.String() == PolicyURL {
			body = "Program temporarily closed"
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})
	c, _ := eligibleFixture()
	v, err := s.Check(context.Background(), c)
	if err != nil || v.Eligible {
		t.Fatalf("changed policy widened scope: %+v %v", v, err)
	}
}

func TestOfficialOutageDoesNotUseSnapshot(t *testing.T) {
	s := NewService()
	s.Client.Transport = fixtureTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != PolicyURL {
			t.Fatal("policy outage fetched plugin metadata anyway")
		}
		return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader("temporarily unavailable")), Header: make(http.Header)}, nil
	})
	c, _ := eligibleFixture()
	if _, err := s.Check(context.Background(), c); err == nil {
		t.Fatal("official outage silently used older rules")
	}
}
