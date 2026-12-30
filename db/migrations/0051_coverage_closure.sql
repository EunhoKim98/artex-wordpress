-- Additive candidate closure metadata. Historical rows keep their original verdict.
ALTER TABLE coverage_ledger ADD COLUMN IF NOT EXISTS closure JSONB;
ALTER TABLE coverage_ledger_history ADD COLUMN IF NOT EXISTS closure JSONB;
