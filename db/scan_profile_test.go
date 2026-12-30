package db

import (
	"encoding/json"
	"testing"
)

func TestScanProfileCapsTimeoutAndSurvivesReload(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	defer d.Close()
	var opts TaskCreateOptions
	if err := json.Unmarshal([]byte(`{"ScanMode":"quick","TimeoutSeconds":9000}`), &opts); err != nil {
		t.Fatal(err)
	}
	task, err := d.CreateTaskWithOptions("CI review", "review changed code", opts)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task.ID)
	if task.TimeoutSeconds != 600 {
		t.Fatalf("quick timeout=%d, want 600", task.TimeoutSeconds)
	}
	loaded, err := d.GetTask(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(loaded)
	var data map[string]any
	_ = json.Unmarshal(raw, &data)
	if data["scan_mode"] != "quick" {
		t.Fatalf("scan profile lost after reload: %v", data["scan_mode"])
	}
}
