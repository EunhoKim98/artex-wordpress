package db

import (
	"slices"
	"testing"
)

func TestSkillsDefaultToEveryAgentAndKeepExplicitOptOut(t *testing.T) {
	d, err := Open(scratchDSN(t, "skill_defaults"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	catalog := []string{"fixture-a", "fixture-b"}
	agents, err := d.ListAgents()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range agents {
		names, err := d.VisibleSkillNames(a.ID, catalog)
		if err != nil || !slices.Equal(names, catalog) {
			t.Fatalf("%s default skills = %v: %v", a.Key, names, err)
		}
	}
	visible, err := d.SkillAgents("fixture-a")
	if err != nil || len(visible) != len(agents) {
		t.Fatalf("default resource visibility = %v: %v", visible, err)
	}
	auto, err := d.GetAgentByKey("auto")
	if err != nil || auto == nil {
		t.Fatal("auto missing")
	}
	if err := d.ToggleSkillVisibility(auto.ID, "fixture-a", false); err != nil {
		t.Fatal(err)
	}
	names, err := d.VisibleSkillNames(auto.ID, catalog)
	if err != nil || !slices.Equal(names, []string{"fixture-b"}) {
		t.Fatalf("opt-out ignored: %v %v", names, err)
	}
	visible, err = d.SkillAgents("fixture-a")
	if err != nil || slices.Contains(visible, auto.ID) {
		t.Fatal("resource checkbox ignored explicit opt-out")
	}
	if err := d.SetAgentSkillVisibility(auto.ID, nil, catalog...); err != nil {
		t.Fatal(err)
	}
	names, err = d.VisibleSkillNames(auto.ID, catalog)
	if err != nil || len(names) != 0 {
		t.Fatalf("bulk clear ignored implicit defaults: %v %v", names, err)
	}
	catalog = append(catalog, "fixture-new")
	names, err = d.VisibleSkillNames(auto.ID, catalog)
	if err != nil || !slices.Equal(names, []string{"fixture-new"}) {
		t.Fatalf("new skill did not inherit default: %v %v", names, err)
	}
	custom, err := d.CreateAgent("skills_default_fixture", "Skills default fixture", "")
	if err != nil {
		t.Fatal(err)
	}
	names, err = d.VisibleSkillNames(custom.ID, catalog)
	if err != nil || !slices.Equal(names, catalog) {
		t.Fatalf("new agent skills = %v %v", names, err)
	}
	if err := d.SetSkillAgents("fixture-b", []int64{auto.ID}); err != nil {
		t.Fatal(err)
	}
	visible, err = d.SkillAgents("fixture-b")
	if err != nil || !slices.Equal(visible, []int64{auto.ID}) {
		t.Fatalf("explicit initial agent selection = %v %v", visible, err)
	}
	_, counts, _, err := d.AgentBindingCounts(catalog)
	if err != nil {
		t.Fatal(err)
	}
	agents, err = d.ListAgents()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range agents {
		names, err := d.VisibleSkillNames(a.ID, catalog)
		if err != nil || counts[a.ID] != len(names) {
			t.Fatalf("%s count does not match runtime: %d != %v (%v)", a.Key, counts[a.ID], names, err)
		}
	}
}
