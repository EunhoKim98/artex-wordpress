package server

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/agent"
)

func TestAllAgentsReceiveNewSkillsByDefault(t *testing.T) {
	skipWithoutDSN(t)
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	dir := t.TempDir()
	const name = "fixture-all-agent-skills"
	if err := os.MkdirAll(filepath.Join(dir, name), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name, "SKILL.md"), []byte("---\nname: "+name+"\ndescription: default visibility fixture\n---\nFixture instructions."), 0644); err != nil {
		t.Fatal(err)
	}
	custom, err := m.pg.CreateAgent("fixture_all_skill_defaults", "Fixture default skills", "")
	if err != nil {
		t.Fatal(err)
	}
	defer m.pg.DeleteAgent(custom.Key)
	defer m.pg.DeleteSkillVisibility(name)
	old := agent.ToolAugment()
	defer agent.SetToolAugment(old)
	wireAgentAugment(m.pg, dir, nil, ExecPrivilege{}, nil)
	agents, err := m.pg.ListAgents()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range agents {
		extra, info, cleanup := agent.ToolAugment()(context.Background(), a.Key)
		cleanup()
		if !hasSkillTool(extra) || !strings.Contains(info.SkillIndex, name) {
			t.Errorf("%s did not receive the default skill", a.Key)
		}
	}
	auto, err := m.pg.GetAgentByKey("auto")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.pg.ToggleSkillVisibility(auto.ID, name, false); err != nil {
		t.Fatal(err)
	}
	extra, _, cleanup := agent.ToolAugment()(context.Background(), "auto")
	cleanup()
	if hasSkillTool(extra) {
		t.Fatal("auto ignored an explicit skill opt-out")
	}
}
