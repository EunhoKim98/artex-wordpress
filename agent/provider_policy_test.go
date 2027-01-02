package agent

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Autumn-27/norma/harness"
)

func TestTerminalTextProviderPolicyIsNotTransportFailure(t *testing.T) {
	err := errors.New("openai-responses: This content was flagged for possible cybersecurity risk.")
	summary, detail := terminalText(context.Background(), &harness.Terminal{Reason: harness.ReasonModelError, Err: err, Turns: 1}, &runTrace{})
	if !strings.Contains(summary, "provider_policy_block") || !strings.Contains(detail, "/system/llm/") {
		t.Fatalf("policy rejection lacks actionable diagnosis: %s\n%s", summary, detail)
	}
	for _, wrong := range []string{"transport-layer failure", "retries were exhausted", "redispatch or switch tactics"} {
		if strings.Contains(detail, wrong) {
			t.Errorf("policy error misdiagnosed as %q", wrong)
		}
	}
	if !strings.Contains(detail, err.Error()) {
		t.Fatal("original provider error lost")
	}
}
