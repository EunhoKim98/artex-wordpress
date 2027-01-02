package llmpool

import (
	"context"
	"errors"
	"testing"
)

func TestProviderPolicyCannotTriggerFailover(t *testing.T) {
	for _, message := range []string{
		"openai-responses: This content was flagged for possible cybersecurity risk.",
		`openai: status 403: {"error":{"code":"access_program_not_enabled"}}`,
		`openai-responses: {"code":"cyber_policy"}`,
	} {
		if shouldFailover(context.Background(), errors.New(message)) {
			t.Errorf("policy rejection triggered failover: %s", message)
		}
	}
}

func TestProviderPolicyLeavesHealthUnchanged(t *testing.T) {
	reg := NewRegistry(nil, nil)
	ctx := context.Background()
	reg.RecordCall(ctx, 17, false, false, errors.New("status 500: down"))
	before := reg.Get(17)
	for i := 0; i < 5; i++ {
		reg.RecordCall(ctx, 17, false, false, errors.New("openai-responses: This content was flagged for possible cybersecurity risk."))
	}
	after := reg.Get(17)
	if before.Fails != after.Fails || before.Trips != after.Trips {
		t.Fatalf("policy changed availability: %+v -> %+v", before, after)
	}
}
