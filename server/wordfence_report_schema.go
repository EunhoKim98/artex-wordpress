package server

import (
	"encoding/json"
	"log"

	"github.com/Autumn-27/artex/internal/wordfencereport"
)

const previousFindingReportDescription = "Write/update the [detailed report] of a registered vulnerability (full Markdown text, replaces the old content wholesale). Pass as finding_id the id report_finding returned (the number in \"finding recorded: <id>\"). A report should cover: vulnerability overview, impact and harm, reproduction steps, evidence/PoC, and fix recommendations."

// Append the new property on upgraded installations without replacing bindings,
// enabled flags, operator descriptions or previously customized properties.
func (s *Server) seedWordfenceReportSchema() {
	raw, err := json.Marshal(wordfenceDetailsSchema())
	if err != nil {
		return
	}
	_, err = s.m.pg.Exec(`UPDATE tools SET
schema=CASE WHEN COALESCE(schema->'properties','{}'::jsonb) ? 'wordfence_report' THEN schema ELSE jsonb_set(schema,'{properties,wordfence_report}',$1::jsonb,true) END,
description=CASE WHEN description=$2 THEN $3 ELSE description END,updated_at=now()
WHERE key='update_finding_report' AND system AND (NOT(COALESCE(schema->'properties','{}'::jsonb) ? 'wordfence_report') OR description=$2)`, string(raw), previousFindingReportDescription, s.toolUpdateFindingReport().Description())
	if err != nil {
		log.Printf("[tools] Wordfence report schema upgrade: %v", err)
	}
}

func wordfenceDetailsSchema() map[string]any {
	props := map[string]any{}
	for _, key := range []string{"software_type", "software_name", "software_slug", "version_operator", "affected_versions", "description", "vulnerability_type", "impact", "cwe", "authentication", "code_references", "references", "researchers", "poc_format", "poc", "environment"} {
		props[key] = map[string]any{"type": "string", "description": "Wordfence submission field; use only observed facts, empty if unknown"}
	}
	ids := []string{""}
	for _, t := range wordfencereport.Catalog() {
		ids = append(ids, t.ID)
	}
	props["vulnerability_type_id"] = map[string]any{"type": "string", "enum": ids, "description": "Exact Wordfence dropdown ID: 15 RCE, 25 upload leading to RCE, 27 PHP-inclusive read, 31 PHP-inclusive deletion, 51 options update ONLY if default_role is writable, 1 admin auth bypass, 5 admin privilege escalation. The full list is an editor catalog, not permission to investigate excluded classes."}
	props["impact"] = map[string]any{"type": "string", "maxLength": 200, "description": "One factual sentence, at most 200 characters"}
	props["software_type"] = map[string]any{"type": "string", "enum": []string{"WordPress Plugin", "WordPress Theme", "WordPress Core", ""}}
	return map[string]any{"type": "object", "properties": props, "additionalProperties": false, "description": "Technical submission draft only. Human PoC certification, AI disclosure, previous reports and terms are host-managed separately. Do not set human declarations. Existing human edits are protected."}
}
