package report

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"sort"
	"strings"

	"github.com/Autumn-27/artex/db"
)

// FindingsSARIF exports known evidence without inventing source locations.
// This is a findings export, not a claim that the originating scan completed.
func FindingsSARIF(findings []*db.DBFinding) ([]byte, error) {
	rules := map[string]any{}
	results := []any{}
	for _, f := range findings {
		if f == nil {
			continue
		}
		rule := f.VulnClass
		if rule == "" {
			rule = "uncategorized"
		}
		rules[rule] = map[string]any{"id": rule, "shortDescription": map[string]string{"text": rule}}
		identityKey := fmt.Sprintf("finding:%d", f.ID)
		if key := f.Identity.Key(); key != "" {
			assets := append([]int64(nil), f.AssetIDs...)
			sort.Slice(assets, func(i, j int) bool { return assets[i] < assets[j] })
			identityKey = fmt.Sprintf("%s|%v|%s", rule, assets, key)
		}
		hash := sha256.Sum256([]byte(identityKey))
		level := "warning"
		if f.Severity == "critical" || f.Severity == "high" {
			level = "error"
		}
		verified := f.Status == db.FindingConfirmed && f.VerificationStatus == db.VerificationVerified && f.EvidenceVersion == f.ReportEvidenceVersion
		result := map[string]any{"ruleId": rule, "level": level, "message": map[string]string{"text": findingTitle(f)},
			"partialFingerprints": map[string]string{"artex/finding/v1": hex.EncodeToString(hash[:])},
			"properties":          map[string]any{"finding_id": f.ID, "severity": f.Severity, "status": f.Status, "verified": verified}}
		locations := []any{}
		for _, loc := range f.CodeLocations {
			if loc.File == "" || strings.ContainsAny(loc.File, "\\:\x00\r\n") || path.IsAbs(loc.File) || path.Clean(loc.File) != loc.File || loc.File == ".." || strings.HasPrefix(loc.File, "../") || loc.StartLine < 1 {
				continue
			}
			uri := (&url.URL{Path: loc.File}).EscapedPath()
			locations = append(locations, map[string]any{"physicalLocation": map[string]any{"artifactLocation": map[string]any{"uri": uri}, "region": map[string]any{"startLine": loc.StartLine}}})
		}
		if len(locations) > 0 {
			result["locations"] = locations
		}
		results = append(results, result)
	}
	keys := make([]string, 0, len(rules))
	for key := range rules {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	ruleList := []any{}
	for _, key := range keys {
		ruleList = append(ruleList, rules[key])
	}
	return json.MarshalIndent(map[string]any{"version": "2.1.0", "$schema": "https://json.schemastore.org/sarif-2.1.0.json", "runs": []any{map[string]any{
		"tool": map[string]any{"driver": map[string]any{"name": "ARTEX", "rules": ruleList}}, "results": results,
	}}}, "", "  ")
}
