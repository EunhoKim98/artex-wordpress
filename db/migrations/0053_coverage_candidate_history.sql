CREATE INDEX IF NOT EXISTS coverage_candidate_history_idx
ON coverage_ledger_history(task_id, (closure->>'candidate_id'), id DESC)
WHERE NULLIF(closure->>'candidate_id','') IS NOT NULL;
