package server

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/norma/harness"
)

func TestProviderPolicyDoesNotRetryWorkerOrStream(t *testing.T) {
	err := errors.New("openai-responses: This content was flagged for possible cybersecurity risk.")
	if retryableWorkerModelError(harness.ReasonModelError, err) {
		t.Error("policy rejection must not rerun the worker")
	}
	if isRetryableStreamError(err) {
		t.Error("policy rejection must not retry the stream")
	}
}

func TestProviderPolicyDoesNotAdvanceTaskChain(t *testing.T) {
	defer withZeroRetryBackoff()()
	resetLLMFailStreaksForTest()
	defer resetLLMFailStreaksForTest()
	for _, stream := range []bool{false, true} {
		t.Run(fmt.Sprintf("stream=%v", stream), func(t *testing.T) {
			err := errors.New("openai-responses: This content was flagged for possible cybersecurity risk.")
			provider := &scriptedLLMProvider{err: err}
			advanced := 0
			hooks := taskLLMStreamHooks{
				current: func(context.Context) (taskLLMSelection, error) {
					return taskLLMSelection{provider: provider, profileID: 81, retry: agent.RetryConfig{StreamAttempts: 2}}, nil
				},
				exhaust: func(taskLLMSelection, error) (db.TaskLLMTransition, error) {
					advanced++
					return db.TaskLLMTransition{}, nil
				},
			}
			for i := 0; i < 3; i++ {
				runLogicalCall(context.Background(), stream, "policy-test", hooks)
			}
			if provider.calls != 3 || advanced != 0 {
				t.Fatalf("policy calls=%d chain advances=%d, want 3 and 0", provider.calls, advanced)
			}
		})
	}
}
