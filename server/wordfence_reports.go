package server

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/internal/wordfencereport"
	"github.com/Autumn-27/artex/knowledge"
)

const reportAttachmentMax = 250 << 20

var reportAttachmentID = regexp.MustCompile(`^[A-Za-z0-9_-]{20,80}$`)

type wordfenceReportView struct {
	Schema    string `json:"schema"`
	FindingID int64  `json:"finding_id"`
	*db.WordfenceReport
	CurrentEvidenceVersion int64                 `json:"current_evidence_version"`
	Stale                  bool                  `json:"stale"`
	Missing                []string              `json:"missing_fields"`
	Markdown               string                `json:"markdown"`
	Attachments            []db.ReportAttachment `json:"attachments"`
}

func (s *Server) loadWordfenceReport(r *http.Request, id int64) (*wordfenceReportView, *db.DBFinding, error) {
	f, err := s.m.pg.GetFinding(id)
	if err != nil {
		return nil, nil, err
	}
	if f == nil {
		return nil, nil, db.ErrFindingNotFound
	}
	doc, err := s.m.pg.GetWordfenceReport(r.Context(), id)
	if err != nil {
		return nil, nil, err
	}
	if doc == nil {
		poc := f.Report
		if strings.TrimSpace(poc) == "" {
			poc = f.Evidence
		}
		doc = &db.WordfenceReport{Draft: wordfencereport.New(f.Summary, poc), EvidenceVersion: f.EvidenceVersion, Source: "prefill"}
		if f.Identity != nil {
			doc.Draft.Authentication = f.Identity.Actor
		}
	}
	attachments, err := s.m.pg.ReportAttachments(r.Context(), id)
	if err != nil {
		return nil, nil, err
	}
	view := &wordfenceReportView{Schema: "artex.wordfence_submission.v1", FindingID: id, WordfenceReport: doc, CurrentEvidenceVersion: f.EvidenceVersion, Stale: doc.EvidenceVersion != f.EvidenceVersion, Missing: doc.Draft.Missing(), Markdown: doc.Draft.Markdown(), Attachments: attachments}
	return view, f, nil
}

func wordfenceReportError(w http.ResponseWriter, err error) {
	if errors.Is(err, db.ErrReportRevision) {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	evidenceError(w, err)
}

func (s *Server) wordfenceReportOptions(w http.ResponseWriter, r *http.Request) {
	pack, err := knowledge.Default()
	if err != nil {
		writeErr(w, 500, "CWE catalog unavailable")
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("cwe_query"))
	if len(query) > 200 {
		writeErr(w, 400, "query too long")
		return
	}
	entries, total := []knowledge.Entry{}, 0
	if query != "" {
		entries, total, err = pack.Search("cwe", query, 20)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
	}
	info, _ := pack.SourceInfo("cwe")
	cwes := []map[string]string{}
	for _, e := range entries {
		cwes = append(cwes, map[string]string{"id": e.ID, "name": e.Name})
	}
	writeJSON(w, 200, map[string]any{"vulnerability_types": wordfencereport.Catalog(), "vulnerability_types_source": "operator-provided Wordfence submission dropdown, 2026-12-31", "cwe": cwes, "cwe_total": total, "cwe_source": info})
}

func (s *Server) getWordfenceReport(w http.ResponseWriter, r *http.Request) {
	id, ok := s.findingTrafficAccess(w, r, false)
	if !ok {
		return
	}
	view, f, err := s.loadWordfenceReport(r, id)
	if err != nil {
		wordfenceReportError(w, err)
		return
	}
	switch r.URL.Query().Get("format") {
	case "":
		writeJSON(w, 200, view)
	case "json":
		reportDownloadHeaders(w, "application/json", fmt.Sprintf("finding-%d-wordfence.json", id))
		writeJSON(w, 200, view)
	case "markdown":
		reportDownloadHeaders(w, "text/markdown; charset=utf-8", fmt.Sprintf("finding-%d-wordfence.md", id))
		_, _ = io.WriteString(w, view.Markdown)
	case "zip":
		stage, err := os.MkdirTemp("", "artex-wordfence-export-")
		if err != nil {
			writeErr(w, 500, "export staging unavailable")
			return
		}
		defer os.RemoveAll(stage)
		if err := s.evidenceStore().StageFindingsExport(r.Context(), []*db.DBFinding{f}, stage, true); err != nil {
			wordfenceReportError(w, err)
			return
		}
		proofPath := filepath.Join(stage, "evidence-poc.zip")
		if err := buildSingleFindingPoCZip(proofPath, f, stage, time.Now().UTC()); err != nil {
			wordfenceReportError(w, err)
			return
		}
		archivePath := filepath.Join(stage, "wordfence-submission.zip")
		if err := s.buildWordfenceZip(archivePath, proofPath, view); err != nil {
			writeErr(w, 500, "submission export failed: "+err.Error())
			return
		}
		file, err := os.Open(archivePath)
		if err != nil {
			writeErr(w, 500, "export unavailable")
			return
		}
		defer file.Close()
		name := fmt.Sprintf("finding-%d-wordfence.zip", id)
		reportDownloadHeaders(w, "application/zip", name)
		http.ServeContent(w, r, name, time.Now(), file)
	default:
		writeErr(w, 400, "expected json, markdown or zip")
	}
}

func (s *Server) putWordfenceReport(w http.ResponseWriter, r *http.Request) {
	id, ok := s.findingTrafficAccess(w, r, true)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	var input struct {
		Draft           wordfencereport.Draft `json:"draft"`
		Revision        *int64                `json:"revision"`
		EvidenceVersion *int64                `json:"evidence_version"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if dec.Decode(&input) != nil || dec.Decode(&struct{}{}) != io.EOF || input.Revision == nil || input.EvidenceVersion == nil || *input.Revision < 0 {
		writeErr(w, 400, "draft, revision and evidence_version are required; invalid report input")
		return
	}
	input.Draft.Details.Normalize()
	if err := input.Draft.Validate(); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if err := s.m.pg.SaveWordfenceReport(r.Context(), id, input.Draft, *input.Revision, *input.EvidenceVersion); err != nil {
		wordfenceReportError(w, err)
		return
	}
	view, _, err := s.loadWordfenceReport(r, id)
	if err != nil {
		wordfenceReportError(w, err)
		return
	}
	writeJSON(w, 200, view)
}

func reportDownloadHeaders(w http.ResponseWriter, mediaType, name string) {
	w.Header().Set("Content-Type", mediaType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
}

func (s *Server) reportAttachmentRoot() (*os.Root, error) {
	dir := filepath.Join(s.m.dir, "report-attachments")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return os.OpenRoot(dir)
}

func (s *Server) uploadReportAttachment(w http.ResponseWriter, r *http.Request) {
	id, ok := s.findingTrafficAccess(w, r, true)
	if !ok {
		return
	}
	if r.ContentLength > reportAttachmentMax+(64<<10) {
		writeErr(w, 413, "file must be at most 250 MiB")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, reportAttachmentMax+(64<<10))
	reader, err := r.MultipartReader()
	if err != nil {
		writeErr(w, 400, "multipart file upload required")
		return
	}
	part, err := reader.NextPart()
	if err != nil || part.FormName() != "file" || part.FileName() == "" {
		writeErr(w, 400, "one file field is required")
		return
	}
	defer part.Close()
	name := filepath.Base(strings.ReplaceAll(part.FileName(), "\\", "/"))
	if len(name) > 240 || name == "." || strings.ContainsAny(name, "\x00\r\n") {
		writeErr(w, 400, "invalid filename")
		return
	}
	root, err := s.reportAttachmentRoot()
	if err != nil {
		writeErr(w, 500, "attachment storage unavailable")
		return
	}
	defer root.Close()
	a := db.ReportAttachment{ID: rand.Text(), Name: name}
	file, err := root.OpenFile(a.ID, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		writeErr(w, 500, "attachment creation failed")
		return
	}
	keep := false
	defer func() {
		file.Close()
		if !keep {
			_ = root.Remove(a.ID)
		}
	}()
	head := make([]byte, 512)
	n, readErr := io.ReadFull(part, head)
	if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
		writeErr(w, 400, "upload read failed")
		return
	}
	head = head[:n]
	a.MediaType = http.DetectContentType(head)
	hash := sha256.New()
	a.Size, err = io.Copy(io.MultiWriter(file, hash), io.LimitReader(io.MultiReader(bytes.NewReader(head), part), reportAttachmentMax+1))
	if err != nil || a.Size == 0 || a.Size > reportAttachmentMax {
		writeErr(w, 413, "file must be nonempty and at most 250 MiB")
		return
	}
	if extra, err := reader.NextPart(); err != io.EOF {
		if extra != nil {
			extra.Close()
		}
		writeErr(w, 400, "upload exactly one file per request")
		return
	}
	a.SHA256 = hex.EncodeToString(hash.Sum(nil))
	if err := file.Sync(); err != nil {
		writeErr(w, 500, "attachment write failed")
		return
	}
	if err := s.m.pg.AddReportAttachment(r.Context(), id, a); err != nil {
		wordfenceReportError(w, err)
		return
	}
	keep = true
	writeJSON(w, 201, a)
}

func (s *Server) selectedReportAttachment(w http.ResponseWriter, r *http.Request, write bool) (int64, *db.ReportAttachment, bool) {
	id, ok := s.findingTrafficAccess(w, r, write)
	if !ok {
		return 0, nil, false
	}
	aid := r.PathValue("attachment_id")
	if !reportAttachmentID.MatchString(aid) {
		writeErr(w, 400, "invalid attachment id")
		return 0, nil, false
	}
	list, err := s.m.pg.ReportAttachments(r.Context(), id)
	if err != nil {
		wordfenceReportError(w, err)
		return 0, nil, false
	}
	for _, a := range list {
		if a.ID == aid {
			return id, &a, true
		}
	}
	writeErr(w, 404, "attachment not found for this finding")
	return 0, nil, false
}

func verifyReportAttachment(file *os.File, a db.ReportAttachment) error {
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(file, a.Size+1))
	if err != nil {
		return err
	}
	if n != a.Size || hex.EncodeToString(hash.Sum(nil)) != a.SHA256 {
		return errors.New("attachment integrity check failed")
	}
	_, err = file.Seek(0, io.SeekStart)
	return err
}

func (s *Server) downloadReportAttachment(w http.ResponseWriter, r *http.Request) {
	_, a, ok := s.selectedReportAttachment(w, r, false)
	if !ok {
		return
	}
	root, err := s.reportAttachmentRoot()
	if err != nil {
		writeErr(w, 500, "attachment storage unavailable")
		return
	}
	defer root.Close()
	file, err := root.Open(a.ID)
	if err != nil {
		writeErr(w, 404, "attachment bytes unavailable")
		return
	}
	defer file.Close()
	if err := verifyReportAttachment(file, *a); err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	reportDownloadHeaders(w, "application/octet-stream", a.Name)
	http.ServeContent(w, r, a.Name, a.CreatedAt, file)
}

func (s *Server) deleteReportAttachment(w http.ResponseWriter, r *http.Request) {
	id, a, ok := s.selectedReportAttachment(w, r, true)
	if !ok {
		return
	}
	root, err := s.reportAttachmentRoot()
	if err != nil {
		writeErr(w, 500, "attachment storage unavailable")
		return
	}
	defer root.Close()
	if err := s.m.pg.DeleteReportAttachment(r.Context(), id, a.ID); err != nil {
		wordfenceReportError(w, err)
		return
	}
	// The inaccessible random storage object can be retried by storage maintenance
	// if deletion fails; no dangling attachment link remains in the report.
	_ = root.Remove(a.ID)
	writeJSON(w, 200, map[string]bool{"deleted": true})
}

func (s *Server) buildWordfenceZip(path, proofPath string, view *wordfenceReportView) (err error) {
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, out.Close()) }()
	zw := zip.NewWriter(out)
	defer func() { err = errors.Join(err, zw.Close()) }()
	entry, err := zw.Create("wordfence-report.md")
	if err != nil {
		return err
	}
	if _, err = io.WriteString(entry, view.Markdown); err != nil {
		return err
	}
	entry, err = zw.Create("wordfence-report.json")
	if err != nil {
		return err
	}
	if err = json.NewEncoder(entry).Encode(view); err != nil {
		return err
	}
	proof, err := os.Open(proofPath)
	if err != nil {
		return err
	}
	defer proof.Close()
	entry, err = zw.Create("evidence-poc.zip")
	if err != nil {
		return err
	}
	if _, err = io.Copy(entry, proof); err != nil {
		return err
	}
	root, err := s.reportAttachmentRoot()
	if err != nil {
		return err
	}
	defer root.Close()
	for _, a := range view.Attachments {
		if !reportAttachmentID.MatchString(a.ID) {
			return errors.New("invalid attachment metadata")
		}
		if err := func() error {
			file, err := root.Open(a.ID)
			if err != nil {
				return err
			}
			defer file.Close()
			if err := verifyReportAttachment(file, a); err != nil {
				return err
			}
			name := filepath.Base(strings.ReplaceAll(a.Name, "\\", "/"))
			entry, err := zw.Create("attachments/" + a.ID + "_" + name)
			if err != nil {
				return err
			}
			_, err = io.Copy(entry, file)
			return err
		}(); err != nil {
			return err
		}
	}
	return nil
}
