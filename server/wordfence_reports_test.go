package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/internal/wordfencereport"
)

func TestWordfenceSubmissionDraftEditingAndEvidenceFence(t *testing.T) {
	s, f, request := trafficEvidenceServer(t)
	base := fmt.Sprintf("/api/exploration/findings/%d/wordfence-report", f.FindingID)
	w := request("GET", base, "")
	if w.Code != 200 {
		t.Fatalf("get: %d %s", w.Code, w.Body.String())
	}
	var doc wordfenceReportView
	if err := json.Unmarshal(w.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Revision != 0 || doc.Draft.TermsAgreed || doc.Draft.PoCTested != "unknown" {
		t.Fatal("prefill claimed human confirmation")
	}
	doc.Draft.SoftwareName = "UI fixture, not a vulnerability claim"
	doc.Draft.SoftwareSlug = "fixture"
	doc.Draft.VulnerabilityTypeID = "15"
	doc.Draft.Description = "Manually revised exact description"
	doc.Draft.CWE = "CWE-78"
	input := func(rev, ev int64) string {
		b, _ := json.Marshal(map[string]any{"draft": doc.Draft, "revision": rev, "evidence_version": ev})
		return string(b)
	}
	w = request("PUT", base, input(0, 0))
	if w.Code != 200 {
		t.Fatalf("save: %d %s", w.Code, w.Body.String())
	}
	var saved wordfenceReportView
	_ = json.Unmarshal(w.Body.Bytes(), &saved)
	if saved.Revision != 1 || saved.Source != "manual" || saved.Draft.VulnerabilityType != "Remote Code Execution / Code Injection" {
		t.Fatalf("saved: %+v", saved)
	}
	if w = request("PUT", base, input(0, 0)); w.Code != 409 {
		t.Fatalf("stale revision accepted: %d %s", w.Code, w.Body.String())
	}
	if w = request("PUT", base, input(1, 99)); w.Code != 409 {
		t.Fatalf("stale evidence accepted: %d", w.Code)
	}
	doc.Draft.Impact = strings.Repeat("a", 201)
	if w = request("PUT", base, input(1, 0)); w.Code != 400 {
		t.Fatalf("oversized impact accepted: %d", w.Code)
	}
	w = request("GET", base+"?format=markdown", "")
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Disposition"), "attachment") || !strings.Contains(w.Body.String(), "Manually revised exact description") {
		t.Fatalf("markdown export: %d", w.Code)
	}
	before, _ := s.m.pg.GetFinding(f.FindingID)
	// The same transaction must protect both the manually edited form and Markdown.
	msg, isErr := reportCall(t, s, findingTaskContext(t, s, f.NodeID), f.NodeID, "model must not overwrite human draft", `,"wordfence_report":{"software_type":"WordPress Plugin","vulnerability_type_id":"15"}`)
	if !isErr || !strings.Contains(msg, "manually edited") {
		t.Fatalf("agent overwrote manual draft: %v %s", isErr, msg)
	}
	after, _ := s.m.pg.GetFinding(f.FindingID)
	if before.Report != after.Report || before.VerificationStatus != after.VerificationStatus || before.ReportState != after.ReportState {
		t.Fatal("editor changed finding verification, submission state or protected Markdown")
	}
	if _, err := s.m.pg.Exec(`UPDATE findings SET evidence_version=evidence_version+1 WHERE id=$1`, f.FindingID); err != nil {
		t.Fatal(err)
	}
	w = request("GET", base, "")
	_ = json.Unmarshal(w.Body.Bytes(), &saved)
	if !saved.Stale {
		t.Fatal("new traffic did not invalidate draft evidence version")
	}
	child, err := s.m.CreateTaskWithOptions("inherited report fixture", "", db.TaskCreateOptions{SourceTaskIDs: []int64{findingTaskID(t, s, f.FindingID)}})
	if err != nil {
		t.Fatal(err)
	}
	if w = request("PUT", base+"?context_task="+child.ID, input(1, 1)); w.Code != 403 {
		t.Fatalf("inherited edit accepted: %d", w.Code)
	}
	if w = request("POST", fmt.Sprintf("/api/exploration/findings/%d/report-attachments?context_task=%s", f.FindingID, child.ID), ""); w.Code != 403 {
		t.Fatalf("inherited attachment write accepted: %d", w.Code)
	}
	// No external endpoint is called by form editing or exporting.
}

func TestWordfenceBountyReportRequiresStructuredFields(t *testing.T) {
	s, f, _ := trafficEvidenceServer(t)
	t.Setenv("ARTEX_WORDPRESS_BOUNTY", "required")
	ctx := findingTaskContext(t, s, f.NodeID)
	msg, isErr := reportCall(t, s, ctx, f.NodeID, "## Exact local report", "")
	if !isErr || !strings.Contains(msg, "requires wordfence_report") {
		t.Fatalf("unstructured bounty report accepted: %v %s", isErr, msg)
	}
	msg, isErr = reportCall(t, s, ctx, f.NodeID, "## Exact local report", `,"wordfence_report":{"software_type":"WordPress Plugin","vulnerability_type_id":"15","description":"Observed facts","poc_tested":"yes","terms_agreed":true,"ai_used":"no"}`)
	if isErr {
		t.Fatalf("structured report rejected: %s", msg)
	}
	doc, err := s.m.pg.GetWordfenceReport(t.Context(), f.FindingID)
	if err != nil || doc == nil {
		t.Fatal("missing structured draft", err)
	}
	if doc.Draft.PoCTested != "unknown" || doc.Draft.TermsAgreed || doc.Draft.AIUsed != "yes" {
		t.Fatal("model could set human declarations or hide AI use")
	}
}

func TestWordfenceAttachmentsAndSubmissionZip(t *testing.T) {
	s, f, request := trafficEvidenceServer(t)
	base := fmt.Sprintf("/api/exploration/findings/%d", f.FindingID)
	token, err := signJWT(s.jwtKey)
	if err != nil {
		t.Fatal(err)
	}
	upload := func(name string, data []byte) *httptest.ResponseRecorder {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		part, _ := writer.CreateFormFile("file", name)
		_, _ = part.Write(data)
		_ = writer.Close()
		r := httptest.NewRequest("POST", base+"/report-attachments", &body)
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", writer.FormDataContentType())
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		return w
	}
	data := []byte("raw captured evidence fixture; not a vulnerability claim\n")
	w := upload("../proof.txt", data)
	if w.Code != 201 {
		t.Fatalf("upload: %d %s", w.Code, w.Body.String())
	}
	var a db.ReportAttachment
	_ = json.Unmarshal(w.Body.Bytes(), &a)
	if a.Name != "proof.txt" || a.Size != int64(len(data)) || len(a.SHA256) != 64 {
		t.Fatalf("bad manifest: %+v", a)
	}
	fileURL := base + "/report-attachments/" + a.ID
	w = request("GET", fileURL, "")
	if w.Code != 200 || !bytes.Equal(data, w.Body.Bytes()) || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("download: %d %s", w.Code, w.Body.String())
	}
	w = request("GET", base+"/wordfence-report?format=zip", "")
	if w.Code != 200 {
		t.Fatalf("ZIP: %d %s", w.Code, w.Body.String())
	}
	zr, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	entries := map[string][]byte{}
	for _, entry := range zr.File {
		if strings.Contains(entry.Name, "../") {
			t.Fatal("unsafe ZIP path")
		}
		reader, _ := entry.Open()
		contents, err := io.ReadAll(reader)
		_ = reader.Close()
		if err != nil {
			t.Fatal(err)
		}
		entries[entry.Name] = contents
	}
	if len(entries["wordfence-report.json"]) == 0 || len(entries["wordfence-report.md"]) == 0 || len(entries["evidence-poc.zip"]) == 0 || !bytes.Equal(entries["attachments/"+a.ID+"_proof.txt"], data) {
		t.Fatal("ZIP lost report, proof bundle or original attachment")
	}
	// Header-level overflow rejection must not allocate or write a 250 MiB body.
	r := httptest.NewRequest("POST", base+"/report-attachments", strings.NewReader(""))
	r.ContentLength = reportAttachmentMax + (64 << 10) + 1
	r.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, r)
	if rec.Code != 413 {
		t.Fatalf("oversized upload: %d", rec.Code)
	}
	if w = upload("empty.txt", nil); w.Code != 413 {
		t.Fatalf("empty upload: %d", w.Code)
	}
	if w = request("GET", base+"/report-attachments/invalid", ""); w.Code != 400 {
		t.Fatalf("invalid ID: %d", w.Code)
	}
	if err := os.WriteFile(filepath.Join(s.m.dir, "report-attachments", a.ID), []byte("tampered"), 0o600); err != nil {
		t.Fatal(err)
	}
	if w = request("GET", fileURL, ""); w.Code != 409 {
		t.Fatalf("tampered download accepted: %d", w.Code)
	}
	if w = request("DELETE", fileURL, ""); w.Code != 200 {
		t.Fatalf("delete: %d", w.Code)
	}
	if w = request("GET", fileURL, ""); w.Code != 404 {
		t.Fatalf("deleted link still downloadable: %d", w.Code)
	}
}

func TestWordfenceCatalogHTTP(t *testing.T) {
	s, _, request := trafficEvidenceServer(t)
	initial := request("GET", "/api/wordfence/report-options?cwe_query=", "")
	if initial.Code != 200 {
		t.Fatalf("initial editor catalog rejected empty CWE search: %d %s", initial.Code, initial.Body.String())
	}
	var empty struct {
		Types []wordfencereport.VulnerabilityType `json:"vulnerability_types"`
		CWE   []any                               `json:"cwe"`
	}
	_ = json.Unmarshal(initial.Body.Bytes(), &empty)
	if len(empty.Types) != 54 || len(empty.CWE) != 0 {
		t.Fatal("initial catalog must provide types without requiring a CWE search")
	}
	w := request("GET", "/api/wordfence/report-options?cwe_query=CWE-78", "")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var response struct {
		Types []wordfencereport.VulnerabilityType `json:"vulnerability_types"`
		CWE   []struct {
			ID string `json:"id"`
		} `json:"cwe"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &response)
	if len(response.Types) != 54 || len(response.CWE) != 1 || response.CWE[0].ID != "CWE-78" {
		t.Fatalf("catalog mismatch: %+v", response)
	}
	old, err := s.m.pg.GetTool("update_finding_report")
	if err != nil || old == nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bindings, _ := json.Marshal(old.Agents)
		_ = s.m.pg.UpdateTool(old.Key, old.Description, old.Schema, bindings, old.Enabled)
	})
	if err := s.m.pg.UpdateTool(old.Key, "operator description", json.RawMessage(`{"type":"object","properties":{"report":{"type":"string","description":"operator report rule"}}}`), json.RawMessage(`["reporter"]`), false); err != nil {
		t.Fatal(err)
	}
	s.seedWordfenceReportSchema()
	upgraded, err := s.m.pg.GetTool(old.Key)
	if err != nil {
		t.Fatal(err)
	}
	if upgraded.Enabled || upgraded.Description != "operator description" || !strings.Contains(string(upgraded.Schema), "wordfence_report") || !strings.Contains(string(upgraded.Schema), "operator report rule") {
		t.Fatal("schema upgrade lost custom settings or the new property")
	}
	if err := s.m.pg.UpdateTool(old.Key, previousFindingReportDescription, upgraded.Schema, json.RawMessage(`["reporter"]`), false); err != nil {
		t.Fatal(err)
	}
	s.seedWordfenceReportSchema()
	upgraded, err = s.m.pg.GetTool(old.Key)
	if err != nil || !strings.Contains(upgraded.Description, "wordfence_report is mandatory") {
		t.Fatal("old default description did not receive the new report contract", err)
	}
}

func TestWordfenceReportRoutesRequireSession(t *testing.T) {
	s, f, _ := trafficEvidenceServer(t)
	base := fmt.Sprintf("/api/exploration/findings/%d", f.FindingID)
	for _, route := range [][2]string{{"GET", "/api/wordfence/report-options"}, {"GET", base + "/wordfence-report"}, {"PUT", base + "/wordfence-report"}, {"POST", base + "/report-attachments"}, {"GET", base + "/report-attachments/abcdefghijklmnopqrstuv"}, {"DELETE", base + "/report-attachments/abcdefghijklmnopqrstuv"}} {
		r := httptest.NewRequest(route[0], route[1], nil)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != 401 {
			t.Fatalf("route lacks session protection: %v %d", route, w.Code)
		}
	}
}
