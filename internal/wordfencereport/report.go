// Package wordfencereport describes an editable submission draft, never a submission.
package wordfencereport

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Details are factual fields that a reporter may draft from recorded evidence.
type Details struct {
	SoftwareType        string `json:"software_type"`
	SoftwareName        string `json:"software_name"`
	SoftwareSlug        string `json:"software_slug"`
	VersionOperator     string `json:"version_operator"`
	AffectedVersions    string `json:"affected_versions"`
	Description         string `json:"description"`
	VulnerabilityType   string `json:"vulnerability_type"`
	VulnerabilityTypeID string `json:"vulnerability_type_id"`
	Impact              string `json:"impact"`
	CWE                 string `json:"cwe"`
	Authentication      string `json:"authentication"`
	CodeReferences      string `json:"code_references"`
	References          string `json:"references"`
	Researchers         string `json:"researchers"`
	PoCFormat           string `json:"poc_format"`
	PoC                 string `json:"poc"`
	Environment         string `json:"environment"`
}

// Human declarations are separate from model-writable Details.
type Draft struct {
	Details
	PoCTested           string `json:"poc_tested"`
	AIUsed              string `json:"ai_used"`
	CVERequested        string `json:"cve_requested"`
	OtherVendorReported string `json:"other_vendor_reported"`
	OtherDetails        string `json:"other_details"`
	TermsAgreed         bool   `json:"terms_agreed"`
}

func New(description, poc string) Draft {
	return Draft{Details: Details{SoftwareType: "WordPress Plugin", VersionOperator: "<=", Description: description, PoCFormat: "Markdown", PoC: poc}, PoCTested: "unknown", AIUsed: "yes", CVERequested: "unknown", OtherVendorReported: "unknown"}
}

func (d Draft) Validate() error {
	if d.CWE != "" && !regexp.MustCompile(`^CWE-[1-9][0-9]*$`).MatchString(d.CWE) {
		return fmt.Errorf("select a CWE ID such as CWE-78; names are search terms, not IDs")
	}
	if d.VulnerabilityTypeID != "" {
		found := false
		for _, t := range Catalog() {
			if t.ID == d.VulnerabilityTypeID && t.Label == d.VulnerabilityType {
				found = true
			}
		}
		if !found {
			return fmt.Errorf("vulnerability type must match the supplied Wordfence dropdown ID and label")
		}
	}
	if d.SoftwareType != "" && d.SoftwareType != "WordPress Plugin" && d.SoftwareType != "WordPress Theme" && d.SoftwareType != "WordPress Core" {
		return fmt.Errorf("invalid software_type")
	}
	if utf8.RuneCountInString(d.Impact) > 200 || strings.ContainsAny(d.Impact, "\r\n") {
		return fmt.Errorf("impact must be one line of at most 200 characters")
	}
	for _, v := range []string{d.PoCTested, d.AIUsed, d.CVERequested, d.OtherVendorReported} {
		if v != "unknown" && v != "yes" && v != "no" {
			return fmt.Errorf("declarations must be unknown, yes or no")
		}
	}
	for _, v := range []string{d.SoftwareName, d.SoftwareSlug, d.AffectedVersions, d.VulnerabilityType, d.Authentication, d.CWE, d.VersionOperator, d.PoCFormat} {
		if utf8.RuneCountInString(v) > 500 {
			return fmt.Errorf("short report field exceeds 500 characters")
		}
	}
	for _, v := range []string{d.Description, d.CodeReferences, d.References, d.Researchers, d.PoC, d.Environment, d.OtherDetails} {
		if len(v) > 512<<10 {
			return fmt.Errorf("report field exceeds 512 KiB")
		}
	}
	return nil
}

// Missing distinguishes an incomplete editable draft from a ready-to-review one.
// It does not certify a finding, current program eligibility or legal consent.
func (d Draft) Missing() []string {
	missing := []string{}
	for _, f := range [][2]string{{"Type of Software", d.SoftwareType}, {"Software Name", d.SoftwareName}, {"Software Slug", d.SoftwareSlug}, {"Affected Version(s)", d.AffectedVersions}, {"Description of Vulnerability", d.Description}, {"Vulnerability Type", d.VulnerabilityType}, {"Impact Statement", d.Impact}, {"Common Weakness (CWE) Type", d.CWE}, {"Authentication Level Required", d.Authentication}, {"Proof of Concept", d.PoC}, {"Environment, settings and configuration", d.Environment}} {
		if strings.TrimSpace(f[1]) == "" {
			missing = append(missing, f[0])
		}
	}
	if d.PoCTested != "yes" {
		missing = append(missing, "Step-by-step PoC certification")
	}
	if d.AIUsed == "unknown" {
		missing = append(missing, "AI use disclosure")
	}
	if d.CVERequested == "unknown" {
		missing = append(missing, "CVE requested from another CNA")
	}
	if d.OtherVendorReported == "unknown" {
		missing = append(missing, "Reported to another vendor")
	}
	if !d.TermsAgreed {
		missing = append(missing, "Submission terms acknowledgement")
	}
	if d.VulnerabilityTypeID == "" {
		missing = append(missing, "Vulnerability Type dropdown ID")
	}
	return missing
}

func (d Draft) Markdown() string {
	var b strings.Builder
	b.WriteString("# Wordfence submission draft\n\nLocal draft only. Review against the current submission form before submitting.\n\n")
	if d.VulnerabilityTypeID != "" {
		fmt.Fprintf(&b, "Vulnerability Type dropdown ID: %s\n\n", d.VulnerabilityTypeID)
	}
	for _, f := range [][2]string{{"Type of Software", d.SoftwareType}, {"Software Name", d.SoftwareName}, {"Software Slug", d.SoftwareSlug}, {"Affected Version(s)", strings.TrimSpace(d.VersionOperator + " " + d.AffectedVersions)}, {"Description of Vulnerability", d.Description}, {"Vulnerability Type", d.VulnerabilityType}, {"Impact Statement", d.Impact}, {"Common Weakness (CWE) Type", d.CWE}, {"Authentication Level Required", d.Authentication}, {"References to Affected Code", d.CodeReferences}, {"References", d.References}, {"Contributing Researchers", d.Researchers}, {"Proof of Concept Format", d.PoCFormat}, {"Proof of Concept", d.PoC}, {"Environment, Settings and Configuration", d.Environment}, {"PoC Tested Step-by-Step", d.PoCTested}, {"AI Used", d.AIUsed}, {"CVE Requested from Another CNA", d.CVERequested}, {"Reported to Another Vendor", d.OtherVendorReported}, {"Other Details", d.OtherDetails}, {"Submission Terms Acknowledged", fmt.Sprint(d.TermsAgreed)}} {
		fmt.Fprintf(&b, "## %s\n\n%s\n\n", f[0], f[1])
	}
	return b.String()
}
