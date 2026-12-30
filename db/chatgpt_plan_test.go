package db

import "testing"

func TestChatGPTPlanProfileRemovesPreviousAPIKey(t *testing.T) {
	d, err := Open(scratchDSN(t, "chatgpt_plan"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	p := &LLMProfile{Name: "test-plan-key-removal", Format: "openai", Model: "fixture", APIKey: "test-api-key"}
	id, err := d.SaveProfile(p)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Exec("DELETE FROM llm_profiles WHERE id=$1", id)
	p.ID, p.Format, p.APIKey = id, "codex-plan", ""
	if _, err := d.SaveProfile(p); err != nil {
		t.Fatal(err)
	}
	saved, err := d.ProfileByID(id)
	if err != nil {
		t.Fatal(err)
	}
	if saved.APIKey != "" || saved.APIKeyHint != "" {
		t.Fatal("plan profile retained a previous provider's API key")
	}
}
