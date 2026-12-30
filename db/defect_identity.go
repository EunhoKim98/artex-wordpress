package db

import (
	"encoding/json"
	"strings"
)

// DefectIdentity describes an individual defect, independently of its prose.
type DefectIdentity struct {
	Method     string `json:"method"`
	Actor      string `json:"actor"`
	EntryPoint string `json:"entry_point"`
	RootCause  string `json:"root_cause"`
	Sink       string `json:"sink"`
	Parameter  string `json:"parameter"`
}

// Key refuses partial identities for automatic suppression.
func (d *DefectIdentity) Key() string {
	if d == nil {
		return ""
	}
	normalized := *d
	normalized.Method = strings.ToUpper(strings.TrimSpace(d.Method))
	normalized.Actor = strings.TrimSpace(d.Actor)
	normalized.EntryPoint = strings.TrimSpace(d.EntryPoint)
	normalized.RootCause = strings.TrimSpace(d.RootCause)
	normalized.Sink = strings.TrimSpace(d.Sink)
	normalized.Parameter = strings.TrimSpace(d.Parameter)
	if normalized.Method == "" || normalized.Actor == "" || normalized.EntryPoint == "" || normalized.RootCause == "" || normalized.Sink == "" {
		return ""
	}
	raw, _ := json.Marshal(normalized)
	if len(raw) > 4096 {
		return ""
	}
	return string(raw)
}
