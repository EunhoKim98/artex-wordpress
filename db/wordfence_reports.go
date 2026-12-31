package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/Autumn-27/artex/internal/wordfencereport"
)

var ErrReportRevision = errors.New("report changed or was manually edited; refresh before saving")

type WordfenceReport struct {
	Draft           wordfencereport.Draft `json:"draft"`
	Revision        int64                 `json:"revision"`
	EvidenceVersion int64                 `json:"evidence_version"`
	Source          string                `json:"source"`
	UpdatedAt       time.Time             `json:"updated_at"`
}

func (d *DB) GetWordfenceReport(ctx context.Context, id int64) (*WordfenceReport, error) {
	var out WordfenceReport
	var raw []byte
	err := d.QueryRowContext(ctx, `SELECT draft,revision,evidence_version,source,updated_at FROM finding_wordfence_reports WHERE finding_id=$1`, id).Scan(&raw, &out.Revision, &out.EvidenceVersion, &out.Source, &out.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	err = json.Unmarshal(raw, &out.Draft)
	return &out, err
}

// Caller must hold LockFindingEvidenceTx. Manual edits win over later agent writes.
func saveWordfenceReportTx(tx *sql.Tx, id int64, draft wordfencereport.Draft, expected *int64, ev int64, source string) error {
	var revision int64
	var priorSource string
	err := tx.QueryRow(`SELECT revision,source FROM finding_wordfence_reports WHERE finding_id=$1 FOR UPDATE`, id).Scan(&revision, &priorSource)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if expected != nil && revision != *expected || source == "agent" && priorSource == "manual" {
		return ErrReportRevision
	}
	draft.Details.Normalize()
	if err := draft.Validate(); err != nil {
		return err
	}
	raw, err := json.Marshal(draft)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO finding_wordfence_reports(finding_id,draft,revision,evidence_version,source) VALUES($1,$2,1,$3,$4) ON CONFLICT(finding_id) DO UPDATE SET draft=EXCLUDED.draft,revision=finding_wordfence_reports.revision+1,evidence_version=EXCLUDED.evidence_version,source=EXCLUDED.source,updated_at=now()`, id, string(raw), ev, source)
	return err
}

func (d *DB) SaveWordfenceReport(ctx context.Context, id int64, draft wordfencereport.Draft, revision, ev int64) error {
	return d.WithEvidenceTx(ctx, func(tx *sql.Tx) error {
		if err := LockFindingEvidenceTx(tx, id, &ev); err != nil {
			return err
		}
		return saveWordfenceReportTx(tx, id, draft, &revision, ev, "manual")
	})
}

// Markdown and the structured agent draft commit together, using the same evidence fence.
func (d *DB) SetFindingReportWithWordfence(ctx context.Context, nodeID int64, report string, version *int64, details wordfencereport.Details) (n int64, err error) {
	err = d.WithEvidenceTx(ctx, func(tx *sql.Tx) error {
		var id, ev int64
		if err := tx.QueryRow(`SELECT id FROM findings WHERE node_id=$1`, nodeID).Scan(&id); err != nil {
			return err
		}
		if err := LockFindingEvidenceTx(tx, id, version); err != nil {
			return err
		}
		if err := tx.QueryRow(`SELECT evidence_version FROM findings WHERE id=$1`, id).Scan(&ev); err != nil {
			return err
		}
		draft := wordfencereport.New("", "")
		draft.Details = details
		if version == nil && ev > 0 {
			ev = -1
		}
		if err := saveWordfenceReportTx(tx, id, draft, nil, ev, "agent"); err != nil {
			return err
		}
		res, err := tx.Exec(`UPDATE findings SET report=$2,report_evidence_version=$3 WHERE id=$1`, id, report, ev)
		if err != nil {
			return err
		}
		n, err = res.RowsAffected()
		return err
	})
	return
}

type ReportAttachment struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	MediaType string    `json:"media_type"`
	Size      int64     `json:"size"`
	SHA256    string    `json:"sha256"`
	CreatedAt time.Time `json:"created_at"`
}

func (d *DB) ReportAttachments(ctx context.Context, id int64) ([]ReportAttachment, error) {
	rows, err := d.QueryContext(ctx, `SELECT id,name,media_type,size,sha256,created_at FROM finding_report_attachments WHERE finding_id=$1 ORDER BY created_at,id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ReportAttachment{}
	for rows.Next() {
		var a ReportAttachment
		if err := rows.Scan(&a.ID, &a.Name, &a.MediaType, &a.Size, &a.SHA256, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
func (d *DB) AddReportAttachment(ctx context.Context, id int64, a ReportAttachment) error {
	return d.WithEvidenceTx(ctx, func(tx *sql.Tx) error {
		if err := LockFindingEvidenceTx(tx, id, nil); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO finding_report_attachments(id,finding_id,name,media_type,size,sha256) VALUES($1,$2,$3,$4,$5,$6)`, a.ID, id, a.Name, a.MediaType, a.Size, a.SHA256)
		return err
	})
}
func (d *DB) DeleteReportAttachment(ctx context.Context, id int64, attachmentID string) error {
	return d.WithEvidenceTx(ctx, func(tx *sql.Tx) error {
		if err := LockFindingEvidenceTx(tx, id, nil); err != nil {
			return err
		}
		res, err := tx.Exec(`DELETE FROM finding_report_attachments WHERE finding_id=$1 AND id=$2`, id, attachmentID)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return ErrEvidenceNotFound
		}
		return nil
	})
}
