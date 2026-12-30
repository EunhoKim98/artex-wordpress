package db

import (
	"encoding/json"
	"testing"
)

func TestCoverageClosureSurvivesAndRemainsOpenWithoutControl(t *testing.T) {
	var e CoverageEntry
	raw := []byte(`{"surface":"https://app.test/orders","risk_area":"idor_bola","outcome":"ruled_out","reason":"a library handles this","closure":{"candidate_id":"orders-owner","proof_gap":"ownership check not observed","reopen_when":["credentials_available"]}}`)
	if err := json.Unmarshal(raw, &e); err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(e)
	var stored map[string]any
	_ = json.Unmarshal(encoded, &stored)
	if stored["closure"] == nil {
		t.Fatal("candidate closure metadata was discarded")
	}
	ledger := BuildCoverageLedger([]CoverageEntry{e}, nil, CoverageCompleteness{})
	if len(ledger.Gaps) == 0 {
		t.Fatal("unsupported ruled_out must remain a gap")
	}
}
