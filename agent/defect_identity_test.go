package agent

import (
	"encoding/json"
	"github.com/Autumn-27/artex/db"
	"testing"
)

func TestFingerprintPreservesWordPressAction(t *testing.T) {
	a := db.RecordFindingInput{VulnClass: "sqli", Summary: "POST https://app.test/wp-admin/admin-ajax.php?action=export&id=1"}
	b := a
	b.Summary = "POST https://app.test/wp-admin/admin-ajax.php?action=import&id=1"
	if FindingFingerprint(a) == FindingFingerprint(b) {
		t.Fatal("different WordPress actions collapsed")
	}
}

func TestTriagePreservesHTTPMethodBoundary(t *testing.T) {
	payload, _ := json.Marshal(map[string]any{"vulnclass": "sqli", "name": "GET bug", "summary": "GET https://app.test/search?q=1"})
	nodes := []*db.Node{{ID: 1, FindingID: 1, Payload: payload}}
	in := db.RecordFindingInput{VulnClass: "sqli", Summary: "POST https://app.test/search?q=1"}
	if got := triageCandidates(nodes, in); len(got) != 0 {
		t.Fatal("different HTTP method offered as duplicate")
	}
}

func TestStructuredIdentityKeepsDistinctRootCauses(t *testing.T) {
	identity := &db.DefectIdentity{Method: "POST", Actor: "subscriber", EntryPoint: "plugin.export", RootCause: "plugin.export.owner_check", Sink: "plugin.read", Parameter: "id"}
	base := db.RecordFindingInput{VulnClass: "idor", Summary: "POST https://app.test/export?id=1", Identity: identity}
	other := base
	clone := *identity
	clone.RootCause = "plugin.export.capability_check"
	other.Identity = &clone
	if FindingFingerprint(base) == "" || FindingFingerprint(base) == FindingFingerprint(other) {
		t.Fatal("distinct controls collapsed")
	}
	if defectsComparable(base.Identity, other.Identity, base.Summary, other.Summary) {
		t.Fatal("distinct roots offered to model dedup")
	}
	clone.RootCause = ""
	if FindingFingerprint(other) != "" {
		t.Fatal("partial identity used for automatic suppression")
	}
}

func TestCoverageClosureEnforcementPreservesCandidate(t *testing.T) {
	t.Setenv("ARTEX_CANDIDATE_CLOSURE", "enforce")
	d := testDB(t)
	defer d.Close()
	task, err := d.CreateTaskWithOptions("closure enforcement", "review", db.TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task.ID)
	ts := NewToolSet(d.Exploration(task.ExplorationID), "worker")
	ts.SetTaskID(task.ID)
	ts.SetAssetStore(d.Assets(), d.Companies())
	res := callGuardTool(t, ts.recordCoverage(), `{"surface":"/orders","risk_area":"idor_bola","outcome":"ruled_out","reason":"the framework handles it"}`)
	if res.IsError {
		t.Fatal(res.Flatten())
	}
	ledger, err := d.Assets().CoverageLedger(task.ID)
	if err != nil || len(ledger.Entries) != 1 {
		t.Fatalf("ledger missing: %v", err)
	}
	if ledger.Entries[0].Outcome != db.OutcomeNeedsFollowUp || ledger.Entries[0].Closure == nil {
		t.Fatal("unsupported candidate was closed")
	}
}

func TestFindingMetadataAvailableWithLegacySchema(t *testing.T) {
	base := NewToolSet(nil, "worker").addFinding()
	stored := map[string]any{"type": "object", "properties": map[string]any{"summary": map[string]any{"type": "string", "description": "operator guidance"}}}
	decorated := DecorateTool(base, "operator description", stored)
	props := decorated.InputSchema()["properties"].(map[string]any)
	if props["identity"] == nil || props["code_locations"] == nil {
		t.Fatal("legacy database schema hides new metadata")
	}
	if props["summary"].(map[string]any)["description"] != "operator guidance" {
		t.Fatal("operator guidance overwritten")
	}
	if stored["properties"].(map[string]any)["identity"] != nil {
		t.Fatal("shared stored schema was mutated")
	}
}
