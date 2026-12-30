package intercept

import "testing"

func TestWordfenceMetadataInputDoesNotDeclareProbeTarget(t *testing.T) {
	if got := ExtractTargets("wordfence_scope_check", []byte(`{"plugin_slug":"fixture","lab_url":"http://host.docker.internal:8880/"}`)); len(got) != 0 {
		t.Fatalf("metadata-only preflight was treated as a lab connection: %+v", got)
	}
	if got := ExtractTargets("WebFetch", []byte(`{"url":"http://host.docker.internal:8880/"}`)); len(got) != 1 {
		t.Fatal("real target traffic lost approval enforcement")
	}
}
