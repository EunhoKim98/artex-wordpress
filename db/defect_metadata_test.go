package db

import (
	"encoding/json"
	"testing"
)

func TestFindingMetadataRoundTripsThroughDetailsAndExport(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	defer d.Close()
	task, err := d.CreateTask("metadata", "review", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task.ID)
	var in RecordFindingInput
	raw := []byte(`{"VulnClass":"idor","Summary":"GET https://a.test/orders/1","Severity":"high","identity":{"method":"GET","actor":"user_a","entry_point":"orders.show","root_cause":"orders.owner_check","sink":"orders.read","parameter":"id"},"code_locations":[{"file":"src/orders.go","start_line":10,"end_line":12,"label":"root control"}]}`)
	if err = json.Unmarshal(raw, &in); err != nil {
		t.Fatal(err)
	}
	in.TaskID = task.ID
	stored, err := d.Exploration(task.ExplorationID).RecordFinding(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteFinding(stored.FindingID)
	detail, err := d.GetFinding(stored.FindingID)
	if err != nil {
		t.Fatal(err)
	}
	exports, err := d.ListFindingsForExport(FindingFilter{}, []int64{stored.FindingID})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range append(exports, detail) {
		raw, _ := json.Marshal(f)
		var view map[string]any
		_ = json.Unmarshal(raw, &view)
		if view["identity"] == nil || view["code_locations"] == nil {
			t.Fatalf("metadata absent: identity=%v locations=%v", view["identity"], view["code_locations"])
		}
	}
}
