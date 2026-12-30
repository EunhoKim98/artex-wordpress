package report

import (
	"encoding/json"
	"github.com/Autumn-27/artex/db"
	"testing"
)

func TestFindingsSARIFKeepsUnknownLocationsUnknown(t *testing.T) {
	raw, err := FindingsSARIF([]*db.DBFinding{{ID: 1, Name: "Owner check", VulnClass: "idor", Severity: "high", Status: "confirmed", VerificationStatus: "verified", EvidenceVersion: 2, ReportEvidenceVersion: 1}})
	if err != nil {
		t.Fatal(err)
	}
	var data map[string]any
	if err = json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if data["version"] != "2.1.0" {
		t.Fatal("wrong SARIF version")
	}
	run := data["runs"].([]any)[0].(map[string]any)
	result := run["results"].([]any)[0].(map[string]any)
	if _, ok := result["locations"]; ok {
		t.Fatal("fabricated a location")
	}
	if result["properties"].(map[string]any)["verified"] != false {
		t.Fatal("stale evidence shown as verified")
	}
}

func TestFindingsSARIFPreservesRealLocations(t *testing.T) {
	raw, err := FindingsSARIF([]*db.DBFinding{{ID: 2, Name: "Owner check", VulnClass: "idor", CodeLocations: []db.CodeLocation{{File: "src/orders.go", StartLine: 10}, {File: "../outside.go", StartLine: 2}}}})
	if err != nil {
		t.Fatal(err)
	}
	var data map[string]any
	_ = json.Unmarshal(raw, &data)
	result := data["runs"].([]any)[0].(map[string]any)["results"].([]any)[0].(map[string]any)
	locations, ok := result["locations"].([]any)
	if !ok || len(locations) != 1 {
		t.Fatalf("real location missing or unsafe location exported: %v", result["locations"])
	}
}
