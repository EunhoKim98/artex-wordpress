package wordfencepolicy

import (
	"strings"
	"testing"
	"time"
)

const currentPolicyFixture = "holiday slow-down: only accepting High Threat Vulnerabilities; 1,000+ active installs; until January 15"

func eligibleFixture() (Candidate, Metadata) {
	return Candidate{Slug: "local-fixture", Version: "2.0", Class: "remote_code_execution", Actor: "unauthenticated", LabURL: "http://host.docker.internal:8880/"}, Metadata{Slug: "local-fixture", Version: "2.0", ActiveInstalls: 10000, Author: "Independent fixture author"}
}

func TestStrictResearchShortlist(t *testing.T) {
	now := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name    string
		change  func(*Candidate, *Metadata)
		allowed bool
		reason  string
	}{
		{"RCE", func(*Candidate, *Metadata) {}, true, ""},
		{"below holiday threshold", func(_ *Candidate, m *Metadata) { m.ActiveInstalls = 999 }, false, "installation"},
		{"SQLi during holiday", func(c *Candidate, _ *Metadata) { c.Class = "sql_injection" }, false, "High Threat"},
		{"XXE is not an automatically accepted class", func(c *Candidate, _ *Metadata) { c.Class = "xxe" }, false, "High Threat"},
		{"Author role", func(c *Candidate, _ *Metadata) { c.Actor = "author" }, false, "role"},
		{"custom permission", func(c *Candidate, _ *Metadata) { c.ExtraPrivileges = true }, false, "privilege"},
		{"unsafe configuration", func(c *Candidate, _ *Metadata) { c.UnsafeConfig = true }, false, "configuration"},
		{"public site", func(c *Candidate, _ *Metadata) { c.LabURL = "https://customer.example/" }, false, "local lab"},
		{"old version", func(c *Candidate, _ *Metadata) { c.Version = "1.0" }, false, "latest"},
		{"closed plugin", func(_ *Candidate, m *Metadata) { m.Error = "closed" }, false, "metadata"},
		{"excluded vendor", func(_ *Candidate, m *Metadata) { m.Author = "Team Yoast" }, false, "vendor"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, m := eligibleFixture()
			tc.change(&c, &m)
			v := Evaluate(c, m, currentPolicyFixture, now)
			if v.Eligible != tc.allowed {
				t.Fatalf("eligible=%v, want %v: %+v", v.Eligible, tc.allowed, v)
			}
			if tc.reason != "" && !strings.Contains(strings.Join(v.Reasons, " "), tc.reason) {
				t.Fatalf("missing reason %q: %+v", tc.reason, v)
			}
		})
	}
}

func TestUnknownOrExpiredPolicyCannotExpandScope(t *testing.T) {
	c, m := eligibleFixture()
	for _, tc := range []struct {
		text string
		now  time.Time
	}{
		{"challenge page", time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)},
		{currentPolicyFixture, time.Date(2027, 1, 16, 0, 0, 0, 0, time.UTC)},
	} {
		if v := Evaluate(c, m, tc.text, tc.now); v.Eligible {
			t.Fatal("unverified policy admitted a candidate")
		}
	}
}
