package server

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/internal/wordfencepolicy"
)

func TestWordfencePlannerRequirementIsWiredEvenWithoutSkill(t *testing.T) {
	skipWithoutDSN(t)
	t.Setenv("ARTEX_WORDPRESS_BOUNTY", "required")
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	previous := agent.ToolAugment()
	defer agent.SetToolAugment(previous)
	dir := t.TempDir()
	wireAgentAugment(m.pg, dir, nil, ExecPrivilege{}, nil)
	_, info, done := agent.ToolAugment()(context.Background(), "planner")
	done()
	if len(info.RequiredSkills) != 1 || info.RequiredSkills[0] != wordfencepolicy.SkillName {
		t.Fatal("planner silently bypassed missing mandatory skill")
	}
	if err := os.MkdirAll(filepath.Join(dir, wordfencepolicy.SkillName), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, wordfencepolicy.SkillName, "SKILL.md"), []byte("---\nname: wordfence-resourceful\ndescription: fixture\n---\nFixture policy."), 0644); err != nil {
		t.Fatal(err)
	}
	tools, info, done := agent.ToolAugment()(context.Background(), "planner")
	defer done()
	if !hasSkillTool(tools) || len(info.RequiredSkills) != 1 {
		t.Fatal("mandatory skill was not exposed with requirement")
	}
}
