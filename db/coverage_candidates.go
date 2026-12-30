package db

import (
	"context"
	"database/sql"
	"encoding/json"
)

// The current surface/risk ledger intentionally stays backward-compatible. The
// append-only history also retains independently addressable sibling candidates.
const coverageCandidatesSQL = `SELECT surface,risk_area,actor,vector,outcome,evidence,reason,worker,COALESCE(intent_id,0),closure
FROM (SELECT DISTINCT ON (closure->>'candidate_id') * FROM coverage_ledger_history
 WHERE task_id=$1 AND NULLIF(closure->>'candidate_id','') IS NOT NULL
 ORDER BY closure->>'candidate_id',id DESC) candidates ORDER BY id DESC`

func coverageCandidates(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, taskID int64) ([]CoverageEntry, error) {
	rows, err := q.QueryContext(ctx, coverageCandidatesSQL, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := []CoverageEntry{}
	for rows.Next() {
		var e CoverageEntry
		var raw []byte
		if err = rows.Scan(&e.Surface, &e.RiskArea, &e.Actor, &e.Vector, &e.Outcome, &e.Evidence, &e.Reason, &e.Worker, &e.IntentID, &raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &e.Closure); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}
