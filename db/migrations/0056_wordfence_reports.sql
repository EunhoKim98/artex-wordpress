CREATE TABLE IF NOT EXISTS finding_wordfence_reports (
    finding_id BIGINT PRIMARY KEY REFERENCES findings(id) ON DELETE CASCADE,
    draft JSONB NOT NULL,
    revision BIGINT NOT NULL DEFAULT 1,
    evidence_version BIGINT NOT NULL,
    source TEXT NOT NULL CHECK (source IN ('agent', 'manual')),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS finding_report_attachments (
    id TEXT PRIMARY KEY,
    finding_id BIGINT NOT NULL REFERENCES findings(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    media_type TEXT NOT NULL,
    size BIGINT NOT NULL CHECK (size > 0 AND size <= 262144000),
    sha256 TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS finding_report_attachments_finding_idx
ON finding_report_attachments(finding_id, created_at, id);
