package llmpolicy

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestAccessPolicyErrorClassification(t *testing.T) {
	for _, message := range []string{"openai-responses: This content was flagged for possible cybersecurity risk.", `HTTP 403: {"code":"access_program_not_enabled"}`, `{"code":"cyber_policy"}`, "invalid_access_program", "unsupported_access_program"} {
		err := fmt.Errorf("worker: %w", errors.New(message))
		if !IsAccessPolicyError(err) {
			t.Errorf("policy error not recognized: %s", message)
		}
		if !strings.Contains(ExplainAccessPolicyError(err), "/system/llm/") {
			t.Error("missing operator guidance")
		}
	}
	for _, err := range []error{nil, errors.New("status 401: unauthorized"), errors.New("status 429: rate limited"), errors.New("connection reset by peer"), errors.New("status 400: unknown parameter safety_identifier"), errors.New("cyber_policy_setting_file missing")} {
		if IsAccessPolicyError(err) {
			t.Errorf("ordinary failure treated as policy: %v", err)
		}
		if err != nil && ExplainAccessPolicyError(err) != err.Error() {
			t.Error("ordinary error text changed")
		}
	}
}
