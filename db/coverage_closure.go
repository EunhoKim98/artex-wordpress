package db

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode/utf8"
)

// CoverageCandidateID gives legacy callers a stable retry identity per tested
// surface, class, actor and vector when enforcement supplies missing metadata.
func CoverageCandidateID(e CoverageEntry) string {
	key := NormalizeCoverageField(e.Surface) + "\x00" + strings.Join(CanonicalCoverageRiskAreas(e.RiskArea), ",") + "\x00" + NormalizeCoverageField(e.Actor) + "\x00" + normCoverageVector(e.Vector)
	sum := sha256.Sum256([]byte(key))
	return "candidate:" + hex.EncodeToString(sum[:16])
}

// CoverageClosure preserves the reason for closing or deferring a candidate.
// References identify existing evidence, not copies of potentially large output.
type CoverageClosure struct {
	CandidateID    string   `json:"candidate_id"`
	Control        string   `json:"control,omitempty"`
	ControlSurface string   `json:"control_surface,omitempty"`
	ControlMethod  string   `json:"control_method,omitempty"`
	EvidenceRefs   []string `json:"evidence_refs,omitempty"`
	ProofGap       string   `json:"proof_gap,omitempty"`
	ReopenWhen     []string `json:"reopen_when,omitempty"`
}

func (c *CoverageClosure) validate() error {
	if c == nil {
		return nil
	}
	for _, field := range []struct {
		name, value string
		max         int
	}{
		{"candidate_id", c.CandidateID, 128}, {"control", c.Control, 1000},
		{"control_surface", c.ControlSurface, MaxCoverageSurface}, {"control_method", c.ControlMethod, 16}, {"proof_gap", c.ProofGap, 1000},
	} {
		if utf8.RuneCountInString(field.value) > field.max {
			return fmt.Errorf("closure.%s exceeds %d characters", field.name, field.max)
		}
	}
	if len(c.EvidenceRefs) > 20 || len(c.ReopenWhen) > 10 {
		return fmt.Errorf("closure has too many evidence_refs or reopen_when conditions")
	}
	for _, list := range [][]string{c.EvidenceRefs, c.ReopenWhen} {
		for _, value := range list {
			if strings.TrimSpace(value) == "" || utf8.RuneCountInString(value) > 200 {
				return fmt.Errorf("closure references and conditions must contain 1..200 characters")
			}
		}
	}
	return nil
}

// CoverageClosureGap describes structural missing proof. Observations still need
// task/surface/method checks in the agent. It never infers safety from prose.
func CoverageClosureGap(e CoverageEntry) string {
	if e.Closure != nil && strings.TrimSpace(e.Closure.ProofGap) != "" && e.Outcome != OutcomeReported {
		return "unresolved proof gap: " + e.Closure.ProofGap
	}
	if e.Outcome != OutcomeRuledOut {
		return ""
	}
	c := e.Closure
	if c == nil {
		return "missing structured control evidence"
	}
	if strings.TrimSpace(c.ProofGap) != "" {
		return "unresolved proof gap: " + c.ProofGap
	}
	if strings.TrimSpace(c.CandidateID) == "" || strings.TrimSpace(c.Control) == "" || len(c.EvidenceRefs) == 0 {
		return "candidate_id, control and evidence_refs are required for ruled_out"
	}
	surface, method := SplitMethodSurface(NormalizeCoverageField(e.Surface))
	if method == "" {
		method = normCoverageVector(e.Vector)
	}
	if NormalizeCoverageField(c.ControlSurface) != surface {
		return "control belongs to another surface"
	}
	if strings.HasPrefix(method, HTTPVectorPrefix) && normCoverageVector(c.ControlMethod) != method {
		return "control belongs to another HTTP method"
	}
	return ""
}
