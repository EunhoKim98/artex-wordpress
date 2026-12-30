package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/internal/wordfencepolicy"
	"github.com/Autumn-27/norma/llm"
	"github.com/Autumn-27/norma/skill"
	actool "github.com/Autumn-27/norma/tool"
)

func TestPlannerActuallyInvokesRequiredSkill(t *testing.T) {
	r := skill.NewRegistry(skill.Skill{Name: wordfencepolicy.SkillName, Instructions: "fixture policy: plan only eligible local research"})
	calls := 0
	r.OnInvoke = func(skill.Skill) string { calls++; return "" }
	var events []db.Activity
	body, err := loadRequiredSkills(t.Context(), []actool.CoreTool{r.Tool()}, []string{wordfencepolicy.SkillName}, func(a db.Activity) { events = append(events, a) })
	if err != nil || calls != 1 || !strings.Contains(body, "fixture policy") || len(events) == 0 {
		t.Fatalf("mandatory invocation missing: calls=%d body=%q events=%v err=%v", calls, body, events, err)
	}
	if _, err := loadRequiredSkills(t.Context(), nil, []string{wordfencepolicy.SkillName}, nil); err == nil {
		t.Fatal("missing Skill tool must stop planning")
	}
	if _, err := loadRequiredSkills(t.Context(), []actool.CoreTool{skill.NewRegistry().Tool()}, []string{wordfencepolicy.SkillName}, nil); err == nil {
		t.Fatal("missing mandatory skill must stop planning")
	}
}

func TestWordfenceRealPlanningRoundLoadsBeforeProviderAndBlocksUncheckedIntent(t *testing.T) {
	old := ToolAugment()
	defer SetToolAugment(old)
	r := skill.NewRegistry(skill.Skill{Name: wordfencepolicy.SkillName, Instructions: "mandatory fixture eligibility policy"})
	loaded := 0
	r.OnInvoke = func(skill.Skill) string { loaded++; return "" }
	SetToolAugment(func(context.Context, string) ([]actool.CoreTool, DeferredInfo, func()) {
		return []actool.CoreTool{r.Tool()}, DeferredInfo{RequiredSkills: []string{wordfencepolicy.SkillName}}, func() {}
	})
	provider := &progressProbeProvider{response: func(call int, req llm.CompletionRequest) (llm.Message, string, error) {
		if loaded != 1 {
			t.Fatalf("provider ran before mandatory skill: %d", loaded)
		}
		encoded, _ := json.Marshal(req)
		if !strings.Contains(string(encoded), "mandatory fixture eligibility policy") {
			t.Fatal("provider did not receive the actual skill body")
		}
		hasCheck := false
		for _, tool := range req.Tools {
			if tool.Name == "wordfence_scope_check" {
				hasCheck = true
			}
			if tool.Name == "Bash" || tool.Name == "WebFetch" {
				t.Fatalf("planner retained direct execution probe %s", tool.Name)
			}
		}
		if !hasCheck {
			t.Fatal("preflight missing from real model tool list")
		}
		if call == 1 {
			return progressTool("add_intent", map[string]any{"summary": "unapproved research"}), "tool_use", nil
		}
		return progressText("No eligible target is available."), "end_turn", nil
	}}
	p, store, id := progressFixture(t, provider)
	_, _, _ = p.planOnce(t.Context(), id, nil, store, "Select eligible local plugin research", nil, nil, nil)
	if provider.calls == 0 {
		t.Fatal("real planning round did not run")
	}
	ready, err := store.ReadyFrontier(10)
	if err != nil || len(ready) != 0 {
		t.Fatalf("unchecked intent was persisted: %v %v", ready, err)
	}
	provider.calls = 0
	SetToolAugment(func(context.Context, string) ([]actool.CoreTool, DeferredInfo, func()) {
		return nil, DeferredInfo{RequiredSkills: []string{wordfencepolicy.SkillName}}, func() {}
	})
	if _, _, err := p.planOnce(t.Context(), id, nil, store, "Select eligible local plugin research", nil, nil, nil); err == nil || provider.calls != 0 {
		t.Fatal("missing mandatory skill did not stop before the provider")
	}
	t.Setenv("ARTEX_WORDPRESS_BOUNTY", "required")
	SetToolAugment(nil)
	if _, _, err := p.planOnce(t.Context(), id, nil, store, "Select eligible local plugin research", nil, nil, nil); err == nil || provider.calls != 0 {
		t.Fatal("startup without augmentation bypassed the Docker policy")
	}
}

func TestWordfenceIntentRequiresFreshPreflightTicket(t *testing.T) {
	var dispatched string
	base := actool.Build(actool.Spec{Name: "add_intent", Schema: map[string]any{"type": "object", "properties": map[string]any{}}, Run: func(_ context.Context, in json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
		dispatched = string(in)
		return actool.Text("created"), nil
	}})
	check := func(_ context.Context, c wordfencepolicy.Candidate) (wordfencepolicy.Verdict, error) {
		return wordfencepolicy.Verdict{Eligible: c.Class == "remote_code_execution", Candidate: c, ValidUntil: time.Now().Add(time.Hour)}, nil
	}
	tools := wordfencePlanningTools([]actool.CoreTool{base}, check)
	var gate, add actool.CoreTool
	for _, tool := range tools {
		if tool.Name() == "wordfence_scope_check" {
			gate = tool
		}
		if tool.Name() == "add_intent" {
			add = tool
		}
	}
	if gate == nil {
		t.Fatal("planner has no deterministic preflight tool")
	}
	res, _ := add.Call(t.Context(), json.RawMessage(`{"summary":"test without eligibility"}`), nil)
	if !res.IsError || dispatched != "" {
		t.Fatal("unchecked intent reached the queue")
	}
	res, _ = gate.Call(t.Context(), json.RawMessage(`{"plugin_slug":"fixture","tested_version":"1.0","vulnerability_class":"remote_code_execution","actor":"unauthenticated","lab_url":"http://host.docker.internal:8880/"}`), nil)
	var verdict struct {
		GateID string `json:"gate_id"`
	}
	if err := json.Unmarshal([]byte(res.Flatten()), &verdict); err != nil || verdict.GateID == "" {
		t.Fatalf("eligible research has no ticket: %s", res.Flatten())
	}
	input, _ := json.Marshal(map[string]any{"summary": "review fixture", "wordfence_gate_id": verdict.GateID})
	res, _ = add.Call(t.Context(), input, nil)
	if res.IsError || !strings.Contains(dispatched, "fixture@1.0") || strings.Contains(dispatched, "wordfence_gate_id") {
		t.Fatalf("worker did not receive the checked contract: %s / %s", res.Flatten(), dispatched)
	}
	dispatched = ""
	batch, _ := json.Marshal(map[string]any{"intents": []map[string]any{{"summary": "first", "wordfence_gate_id": verdict.GateID}, {"summary": "unapproved"}}})
	res, _ = add.Call(t.Context(), batch, nil)
	if !res.IsError || dispatched != "" {
		t.Fatal("mixed batch partially bypassed preflight")
	}
	res, _ = gate.Call(t.Context(), json.RawMessage(`{"plugin_slug":"fixture","vulnerability_class":"sql_injection"}`), nil)
	if strings.Contains(res.Flatten(), `"gate_id":"`) {
		t.Fatal("ineligible class received an authorization ticket")
	}
	g := add.(*wordfenceIntentGate)
	g.mu.Lock()
	ticket := g.tickets[verdict.GateID]
	ticket.Issued = time.Now().Add(-31 * time.Minute)
	g.tickets[verdict.GateID] = ticket
	g.mu.Unlock()
	res, _ = add.Call(t.Context(), input, nil)
	if !res.IsError || dispatched != "" {
		t.Fatal("expired eligibility ticket reached dispatch")
	}
	g.mu.Lock()
	ticket.Issued = time.Now()
	ticket.ValidUntil = time.Now().Add(-time.Second)
	g.tickets[verdict.GateID] = ticket
	g.mu.Unlock()
	res, _ = add.Call(t.Context(), input, nil)
	if !res.IsError || dispatched != "" {
		t.Fatal("ticket outlived the reviewed policy window")
	}
}
