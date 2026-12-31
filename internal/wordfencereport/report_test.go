package wordfencereport

import (
	"strings"
	"testing"
)

func TestDraftDoesNotInventHumanDeclarations(t *testing.T) {
	d := New("Observed description", "Recorded walkthrough")
	if d.PoCTested != "unknown" || d.TermsAgreed || d.CVERequested != "unknown" || d.OtherVendorReported != "unknown" || d.AIUsed != "yes" {
		t.Fatal("human declarations or AI use were fabricated")
	}
	if len(d.Missing()) == 0 {
		t.Fatal("incomplete prefill was marked complete")
	}
	d.Impact = strings.Repeat("가", 200)
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	d.Impact += "가"
	if d.Validate() == nil {
		t.Fatal("oversized impact accepted")
	}
	d.Impact = "two\nlines"
	if d.Validate() == nil {
		t.Fatal("multiline impact accepted")
	}
	d.Impact = ""
	d.CWE = "command injection"
	if d.Validate() == nil {
		t.Fatal("search text saved as a CWE identifier")
	}
}

func TestCatalogUsesOperatorSuppliedIDsAndOptionsCaveat(t *testing.T) {
	catalog := Catalog()
	if len(catalog) != 54 {
		t.Fatalf("want 54 types, got %d", len(catalog))
	}
	seen := map[string]bool{}
	for _, entry := range catalog {
		if seen[entry.ID] {
			t.Fatal("duplicate ID", entry.ID)
		}
		seen[entry.ID] = true
	}
	d := New("", "")
	d.VulnerabilityTypeID = "51"
	d.Details.Normalize()
	if !strings.Contains(d.VulnerabilityType, "ONLY USE IF DEFAULT_ROLE_CAN_BE_UPDATED") && !strings.Contains(d.VulnerabilityType, "ONLY USE IF DEFAULT_ROLE CAN BE UPDATED") {
		t.Fatal("options impact caveat lost")
	}
	if d.Validate() != nil {
		t.Fatal("canonical catalog item rejected")
	}
	d.VulnerabilityType = "Settings Update"
	if d.Validate() == nil {
		t.Fatal("ID/label mismatch accepted")
	}
	d.VulnerabilityTypeID = "9999"
	if d.Validate() == nil {
		t.Fatal("invented dropdown ID accepted")
	}
}

func TestMarkdownKeepsSubmissionFieldsAndUncertainty(t *testing.T) {
	d := New("Exact description", "1. Perform the recorded step.\n2. Observe the actual result.")
	d.VulnerabilityTypeID = "15"
	d.Details.Normalize()
	d.SoftwareSlug = "fixture"
	d.Environment = "WordPress version: not yet confirmed"
	md := d.Markdown()
	for _, want := range []string{"Software Slug\n\nfixture", "Vulnerability Type dropdown ID: 15", "Remote Code Execution / Code Injection", "Environment, Settings and Configuration", "AI Used\n\nyes", "PoC Tested Step-by-Step\n\nunknown", "Submission Terms Acknowledged\n\nfalse"} {
		if !strings.Contains(md, want) {
			t.Fatalf("export lost %q", want)
		}
	}
}
