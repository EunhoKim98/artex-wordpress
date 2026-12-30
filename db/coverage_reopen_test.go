package db

import (
	"context"
	"testing"
)

func TestReopenCoverageConsumesConditionAndKeepsHistory(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	defer d.Close()
	task, err := d.CreateTaskWithOptions("reopen candidate", "review", TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task.ID)
	as := d.Assets()
	entry := CoverageEntry{Surface: "https://a.test/orders", RiskArea: "idor_bola", Outcome: OutcomeNeedsFollowUp, Closure: &CoverageClosure{CandidateID: "orders", ProofGap: "missing credentials", ReopenWhen: []string{"credentials_available"}}}
	if err = as.RecordCoverage(task.ID, entry); err != nil {
		t.Fatal(err)
	}
	for i, want := range []int{1, 0} {
		got, err := as.ReopenCoverageCandidates(context.Background(), task.ID, "credentials_available")
		if err != nil || got != want {
			t.Fatalf("round %d: reopened=%d want=%d err=%v", i, got, want, err)
		}
	}
	ledger, err := as.CoverageLedger(task.ID)
	if err != nil || len(ledger.Gaps) == 0 {
		t.Fatalf("reopened candidate silently became safe: %v", err)
	}
	var history int
	if err = d.QueryRow("SELECT count(*) FROM coverage_ledger_history WHERE task_id=$1", task.ID).Scan(&history); err != nil || history != 2 {
		t.Fatalf("history=%d %v", history, err)
	}
}
