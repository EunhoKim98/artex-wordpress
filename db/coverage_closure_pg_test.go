package db

import "testing"

func TestCoverageCandidatesDoNotOverwriteEachOtherOnSameSurface(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	defer d.Close()
	task, err := d.CreateTask("candidate preservation", "review", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task.ID)
	as := d.Assets()
	entry := CoverageEntry{Surface: "https://a.test/orders", RiskArea: "idor_bola", Outcome: OutcomeNeedsFollowUp, Closure: &CoverageClosure{CandidateID: "owner", ProofGap: "missing account", ReopenWhen: []string{"credentials_available"}}}
	if err = as.RecordCoverage(task.ID, entry); err != nil {
		t.Fatal(err)
	}
	entry.Closure = &CoverageClosure{CandidateID: "capability", Control: "specific guard", ControlSurface: entry.Surface, EvidenceRefs: []string{"fact 12"}}
	entry.Outcome = OutcomeRuledOut
	entry.Reason = "guard observed"
	if err = as.RecordCoverage(task.ID, entry); err != nil {
		t.Fatal(err)
	}
	ledger, err := as.CoverageLedger(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(ledger.Gaps) == 0 {
		t.Fatal("an unresolved sibling candidate was lost when another candidate closed")
	}
}

func TestCoverageClosurePersistsInLedgerAndHistory(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	defer d.Close()
	task, err := d.CreateTaskWithOptions("closure persistence", "review", TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task.ID)
	entry := CoverageEntry{Surface: "https://a.test/orders", RiskArea: "idor_bola", Outcome: OutcomeNeedsFollowUp, Closure: &CoverageClosure{CandidateID: "orders", ProofGap: "missing credentials", ReopenWhen: []string{"credentials_available"}}}
	as := d.Assets()
	if err := as.RecordCoverage(task.ID, entry); err != nil {
		t.Fatal(err)
	}
	ledger, err := as.CoverageLedger(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(ledger.Entries) != 1 || ledger.Entries[0].Closure == nil || ledger.Entries[0].Closure.CandidateID != "orders" {
		t.Fatalf("metadata lost: %+v", ledger)
	}
	var id string
	if err := d.QueryRow("SELECT closure->>'candidate_id' FROM coverage_ledger_history WHERE task_id=$1", task.ID).Scan(&id); err != nil || id != "orders" {
		t.Fatalf("history lost closure: %q %v", id, err)
	}
}
