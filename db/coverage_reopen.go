package db

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// ReopenCoverageCandidates consumes an operator-observed condition once per
// candidate. Evidence history is retained and vulnerable/waived cells stay intact.
func (s *AssetStore) ReopenCoverageCandidates(ctx context.Context, taskID int64, condition string) (int, error) {
	condition = strings.TrimSpace(condition)
	if taskID <= 0 || condition == "" || len(condition) > 200 {
		return 0, fmt.Errorf("valid task and 1..200 byte condition required")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err = lockCoverageTask(ctx, tx, taskID); err != nil {
		return 0, err
	}
	candidates, err := coverageCandidates(ctx, tx, taskID)
	if err != nil {
		return 0, err
	}
	entries := []CoverageEntry{}
	for _, e := range candidates {
		if e.Outcome == OutcomeReported || e.Closure == nil || !slices.Contains(e.Closure.ReopenWhen, condition) {
			continue
		}
		e.Closure.ReopenWhen = slices.DeleteFunc(e.Closure.ReopenWhen, func(v string) bool { return v == condition })
		e.Closure.ProofGap = "Retry requested after condition changed: " + condition
		e.Outcome = OutcomeNeedsFollowUp
		e.Reason = "Reopened after " + condition
		entries = append(entries, e)
	}
	if err = writeCoverageEntriesLocked(ctx, tx, taskID, entries); err != nil {
		return 0, err
	}
	for _, e := range entries {
		if _, err = tx.ExecContext(ctx, `UPDATE coverage_frontier SET state='untested',intent_id=NULL,updated_at=now()
 WHERE task_id=$1 AND surface=$2 AND risk_area=$3 AND actor=$4 AND vector=$5 AND state NOT IN ('vulnerable','waived')`, taskID, e.Surface, e.RiskArea, e.Actor, e.Vector); err != nil {
			return 0, err
		}
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return len(entries), nil
}
