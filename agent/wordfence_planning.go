package agent

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/internal/wordfencepolicy"
	"github.com/Autumn-27/norma/llm"
	"github.com/Autumn-27/norma/permission"
	actool "github.com/Autumn-27/norma/tool"
	"os"
	"strings"
	"sync"
	"time"
)

type wordfenceCheck func(context.Context, wordfencepolicy.Candidate) (wordfencepolicy.Verdict, error)

// Docker enables this fork's policy by default; unset preserves native library
// compatibility. Any nonempty typo other than an explicit "off" stays locked.
func WordfenceBountyRequired() bool {
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("ARTEX_WORDPRESS_BOUNTY")))
	return mode != "" && mode != "off"
}

func loadRequiredSkills(ctx context.Context, tools []actool.CoreTool, names []string, emit func(db.Activity)) (string, error) {
	if len(names) == 0 {
		return "", nil
	}
	var loader actool.CoreTool
	for _, tool := range tools {
		if tool.Name() == "Skill" {
			loader = tool
			break
		}
	}
	if loader == nil {
		return "", fmt.Errorf("mandatory planner Skill tool is unavailable")
	}
	var body strings.Builder
	for _, name := range names {
		input, _ := json.Marshal(map[string]string{"name": name})
		callID := "required-skill-" + rand.Text()
		if emit != nil {
			emit(db.Activity{Worker: "planner", Kind: "tool_use", Tool: "Skill", ToolUseID: callID, Summary: "Mandatory skill: " + name, Detail: string(input)})
		}
		result, err := loader.Call(ctx, input, &actool.ToolContext{AgentID: "planner", ToolUseID: callID})
		failed := err != nil || result.IsError
		if emit != nil {
			emit(db.Activity{Worker: "planner", Kind: "tool_result", Tool: "Skill", ToolUseID: callID, IsError: failed, Summary: "Mandatory skill: " + name, Detail: result.Flatten()})
		}
		if failed {
			return "", fmt.Errorf("mandatory planner skill %s could not be loaded", name)
		}
		before := body.Len()
		for _, message := range result.Extra {
			for _, block := range message.Content {
				if block.Type == llm.BlockText {
					body.WriteString("\n\n")
					body.WriteString(block.Text)
				}
			}
		}
		if body.Len() == before {
			return "", fmt.Errorf("mandatory planner skill %s returned no instructions", name)
		}
	}
	return body.String(), nil
}

type wordfenceTicket struct {
	Candidate  wordfencepolicy.Candidate
	Issued     time.Time
	ValidUntil time.Time
}
type wordfenceIntentGate struct {
	actool.CoreTool
	mu      *sync.Mutex
	tickets map[string]wordfenceTicket
}

func (g *wordfenceIntentGate) AcceptsRawInput() bool { return true }
func (g *wordfenceIntentGate) InputSchema() map[string]any {
	raw, _ := json.Marshal(g.CoreTool.InputSchema())
	var schema map[string]any
	_ = json.Unmarshal(raw, &schema)
	props, _ := schema["properties"].(map[string]any)
	if props == nil {
		props = map[string]any{}
		schema["properties"] = props
	}
	props["wordfence_gate_id"] = map[string]any{"type": "string", "description": "Required preflight gate_id from wordfence_scope_check for this plugin/version/class/actor. For a mixed batch give each item its own gate_id."}
	return schema
}
func (g *wordfenceIntentGate) Call(ctx context.Context, in json.RawMessage, tc *actool.ToolContext) (actool.Result, error) {
	var request map[string]any
	if json.Unmarshal(in, &request) != nil || request == nil {
		return actool.Errorf("Wordfence: expected an intent object"), nil
	}
	items := []map[string]any{request}
	if batch, exists := request["intents"]; exists {
		values, ok := batch.([]any)
		if !ok || len(values) == 0 {
			return actool.Errorf("Wordfence: empty or invalid intent batch"), nil
		}
		items = nil
		for _, value := range values {
			item, ok := value.(map[string]any)
			if !ok {
				return actool.Errorf("Wordfence: invalid intent item"), nil
			}
			items = append(items, item)
		}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, item := range items {
		id, _ := item["wordfence_gate_id"].(string)
		if id == "" {
			id, _ = request["wordfence_gate_id"].(string)
		}
		ticket, ok := g.tickets[id]
		if !ok || time.Since(ticket.Issued) > 30*time.Minute || !time.Now().Before(ticket.ValidUntil) {
			return actool.Errorf("Wordfence preflight required: call wordfence_scope_check, then pass its eligible gate_id; no intent was queued"), nil
		}
		c := ticket.Candidate
		summary, ok := item["summary"].(string)
		if !ok || strings.TrimSpace(summary) == "" {
			return actool.Errorf("Wordfence: intent summary is required"), nil
		}
		item["summary"] = summary + fmt.Sprintf("\n[Mandatory Wordfence research contract: %s@%s; class=%s; attacker=%s; lab=%s. Investigate only this checked class/version/role on the owned lab. No public-site probes, class relabeling, extra privilege grants, unsafe settings, or claims of guaranteed acceptance. Re-check the official policy and evidence before preparing a submission.]", c.Slug, c.Version, c.Class, c.Actor, c.LabURL)
		delete(item, "wordfence_gate_id")
	}
	delete(request, "wordfence_gate_id")
	raw, _ := json.Marshal(request)
	return g.CoreTool.Call(ctx, raw, tc)
}

func wordfencePlanningTools(tools []actool.CoreTool, check wordfenceCheck) []actool.CoreTool {
	tickets := map[string]wordfenceTicket{}
	mu := &sync.Mutex{}
	var out []actool.CoreTool
	for _, tool := range tools {
		// Research execution belongs to the worker after preflight. Keep the
		// planner's file/graph readers and public metadata discovery tools.
		name := tool.Name()
		if name == "Bash" || name == "py_exec" || name == "WebFetch" || name == "ExecuteExtraTool" || name == "Task" || strings.HasPrefix(name, "shell_") || strings.HasPrefix(name, "mcp__") {
			continue
		}
		if name == "add_intent" {
			tool = &wordfenceIntentGate{CoreTool: tool, mu: mu, tickets: tickets}
		}
		out = append(out, tool)
	}
	properties := map[string]any{}
	for _, key := range []string{"plugin_slug", "tested_version", "vulnerability_class", "actor", "lab_url"} {
		properties[key] = map[string]any{"type": "string"}
	}
	for _, key := range []string{"requires_extra_privileges", "requires_unsafe_configuration"} {
		properties[key] = map[string]any{"type": "boolean"}
	}
	out = append(out, actool.Build(actool.Spec{
		Name: "wordfence_scope_check", Description: "Read official plugin metadata and check the reviewed Resourceful Researcher policy. Returns a gate_id only for eligible local research, never confirms a vulnerability or guarantees bounty acceptance. Pass that ID to add_intent.",
		Schema:   map[string]any{"type": "object", "properties": properties, "required": []string{"plugin_slug", "tested_version", "vulnerability_class", "actor", "lab_url", "requires_extra_privileges", "requires_unsafe_configuration"}, "additionalProperties": false},
		ReadOnly: func(json.RawMessage) bool { return true }, Concurrent: func(json.RawMessage) bool { return false }, Permissions: func(context.Context, json.RawMessage, permission.Context) permission.Decision {
			return permission.Allowed()
		},
		Run: func(ctx context.Context, in json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			var candidate wordfencepolicy.Candidate
			if json.Unmarshal(in, &candidate) != nil {
				return actool.Errorf("invalid Wordfence preflight input"), nil
			}
			verdict, err := check(ctx, candidate)
			if err != nil {
				return actool.Errorf("Wordfence eligibility is unverified: " + err.Error()), nil
			}
			response := struct {
				wordfencepolicy.Verdict
				GateID string `json:"gate_id,omitempty"`
			}{Verdict: verdict}
			if verdict.Eligible && !time.Now().Before(verdict.ValidUntil) {
				response.Eligible = false
				response.Reasons = append(response.Reasons, "reviewed policy expired before gate issuance")
			}
			if response.Eligible {
				id := rand.Text()
				mu.Lock()
				tickets[id] = wordfenceTicket{Candidate: verdict.Candidate, Issued: time.Now(), ValidUntil: verdict.ValidUntil}
				mu.Unlock()
				response.GateID = id
			}
			data, _ := json.Marshal(response)
			return actool.Text(string(data)), nil
		},
	}))
	return out
}
