// Package wordfencepolicy checks a deliberately conservative research shortlist.
package wordfencepolicy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/html"
)

const SkillName = "wordfence-resourceful"
const PolicyURL = "https://www.wordfence.com/threat-intel/bug-bounty-program/"
const ReviewedAt = "2026-12-30"

// Facts independently reviewed from the official page on ReviewedAt. This is
// bounded by Evaluate's expiry, not an inferred replacement for a changed page.
const reviewedPolicySnapshot = "holiday slow-down: only accepting High Threat Vulnerabilities; 1,000+ active installs; until January 15"

type Candidate struct {
	Slug            string `json:"plugin_slug"`
	Version         string `json:"tested_version"`
	Class           string `json:"vulnerability_class"`
	Actor           string `json:"actor"`
	LabURL          string `json:"lab_url"`
	ExtraPrivileges bool   `json:"requires_extra_privileges"`
	UnsafeConfig    bool   `json:"requires_unsafe_configuration"`
}
type Metadata struct {
	Slug           string         `json:"slug"`
	Version        string         `json:"version"`
	ActiveInstalls int            `json:"active_installs"`
	Author         string         `json:"author"`
	AuthorProfile  string         `json:"author_profile"`
	Homepage       string         `json:"homepage"`
	Contributors   map[string]any `json:"contributors"`
	Error          string         `json:"error"`
}
type Verdict struct {
	Eligible         bool      `json:"eligible_for_local_research"`
	Reasons          []string  `json:"reasons"`
	Candidate        Candidate `json:"candidate"`
	Installs         int       `json:"active_installs"`
	PublishedVersion string    `json:"published_version"`
	CheckedAt        time.Time `json:"checked_at"`
	PolicyURL        string    `json:"policy_url"`
	PolicySource     string    `json:"policy_source"`
	PolicyReviewedAt string    `json:"policy_reviewed_at"`
	ValidUntil       time.Time `json:"valid_until"`
}

func Evaluate(c Candidate, m Metadata, officialPolicy string, now time.Time) Verdict {
	v := Verdict{Candidate: c, Installs: m.ActiveInstalls, PublishedVersion: m.Version, CheckedAt: now.UTC(), PolicyURL: PolicyURL, Reasons: []string{}}
	deny := func(why string) { v.Reasons = append(v.Reasons, why) }
	// This reviewed snapshot never silently widens when the temporary window ends.
	text := strings.ToLower(strings.Join(strings.Fields(officialPolicy), " "))
	start := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	end := time.Date(2027, 1, 16, 0, 0, 0, 0, time.UTC)
	v.ValidUntil = end
	if now.Before(start) || !now.Before(end) || !strings.Contains(text, "holiday slow-down") || !strings.Contains(text, "only accepting") || !strings.Contains(text, "high threat vulnerabilities") || !strings.Contains(text, "1,000+") || !strings.Contains(text, "january 15") {
		deny("current official policy is unrecognized or the reviewed snapshot has expired; operator review required")
	}
	if !ValidSlug(c.Slug) || m.Error != "" || m.Slug != c.Slug || m.Version == "" || m.Author == "" {
		deny("official plugin metadata is missing, closed, or mismatched")
	}
	if !versionPattern.MatchString(c.Version) || c.Version != m.Version {
		deny("test the latest published version")
	}
	if m.ActiveInstalls < 1000 {
		deny("active installation count is below the holiday minimum of 1000")
	}
	if c.Actor != "unauthenticated" && c.Actor != "subscriber" && c.Actor != "customer" {
		deny("attacker role must be unauthenticated or a default low-privilege role")
	}
	if c.ExtraPrivileges {
		deny("administrator-granted extra privileges are excluded")
	}
	if c.UnsafeConfig {
		deny("unsafe or nonstandard configuration prerequisites are excluded")
	}
	allowed := map[string]bool{"remote_code_execution": true, "arbitrary_php_file_upload": true, "arbitrary_php_file_read": true, "arbitrary_php_file_deletion": true, "arbitrary_options_update": true, "authentication_bypass_to_admin": true, "privilege_escalation_to_admin": true}
	if !allowed[c.Class] {
		deny("class is outside the current High Threat shortlist; SQLi and XXE must not be relabeled to bypass this gate")
	}
	u, err := url.Parse(c.LabURL)
	if err != nil || u.User != nil || u.Scheme != "http" || (u.Hostname() != "host.docker.internal" && u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost") || u.Port() != "8880" {
		deny("validation requires the owned local lab on port 8880")
	} else {
		v.Candidate.LabURL = "http://host.docker.internal:8880/"
	}
	contributors, _ := json.Marshal(m.Contributors)
	owner := strings.ToLower(m.Author + " " + m.AuthorProfile + " " + m.Homepage + " " + string(contributors))
	for _, excluded := range []string{"automattic", "facebook", "meta platforms", "google", "siteground", "yoast"} {
		if strings.Contains(owner, excluded) {
			deny("excluded vendor detected: " + excluded)
		}
	}
	v.Eligible = len(v.Reasons) == 0
	return v
}

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
var versionPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._+\-]{0,63}$`)

func ValidSlug(s string) bool { return len(s) > 0 && len(s) <= 100 && slugPattern.MatchString(s) }

// Service only reads two fixed official origins. Plugin names cannot select URLs.
type Service struct {
	Client               *http.Client
	Now                  func() time.Time
	mu                   sync.Mutex
	policy, policySource string
	metadata             map[string]Metadata
}
type sourceHTTPError struct{ Status int }

func (e *sourceHTTPError) Error() string {
	return fmt.Sprintf("official source returned HTTP %d", e.Status)
}
func NewService() *Service {
	return &Service{Now: time.Now, Client: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, metadata: map[string]Metadata{}}
}
func (s *Service) get(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ARTEX-WordPress/wordfence-scope-check")
	r, err := s.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("official source unavailable")
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, &sourceHTTPError{Status: r.StatusCode}
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 2<<20+1))
	if err != nil || len(b) > 2<<20 {
		return nil, fmt.Errorf("official response unavailable or too large")
	}
	return b, nil
}
func htmlText(b []byte) string {
	z := html.NewTokenizer(strings.NewReader(string(b)))
	var text strings.Builder
	for {
		switch z.Next() {
		case html.ErrorToken:
			return text.String()
		case html.TextToken:
			text.WriteString(z.Token().Data)
			text.WriteByte(' ')
		}
	}
}
func (s *Service) Check(ctx context.Context, c Candidate) (Verdict, error) {
	if !ValidSlug(c.Slug) {
		return Verdict{}, fmt.Errorf("invalid WordPress.org plugin slug")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.policy == "" {
		b, err := s.get(ctx, PolicyURL)
		if err != nil {
			var status *sourceHTTPError
			if !errors.As(err, &status) || status.Status != 202 {
				return Verdict{}, err
			}
			s.policy = reviewedPolicySnapshot
			s.policySource = "reviewed_snapshot"
		} else {
			s.policy = htmlText(b)
			s.policySource = "live_official"
		}
	}
	m, ok := s.metadata[c.Slug]
	if !ok {
		q := url.Values{"action": {"plugin_information"}, "request[slug]": {c.Slug}}
		b, err := s.get(ctx, "https://api.wordpress.org/plugins/info/1.2/?"+q.Encode())
		if err != nil {
			return Verdict{}, err
		}
		if json.Unmarshal(b, &m) != nil {
			return Verdict{}, fmt.Errorf("official plugin metadata is invalid")
		}
		s.metadata[c.Slug] = m
	}
	v := Evaluate(c, m, s.policy, s.Now())
	v.PolicySource = s.policySource
	if s.policySource == "reviewed_snapshot" {
		v.PolicyReviewedAt = ReviewedAt
	} else {
		v.PolicyReviewedAt = v.CheckedAt.Format("2006-01-02")
	}
	return v, nil
}
