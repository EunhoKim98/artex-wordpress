package agent

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Autumn-27/norma/llm"
)

type fakePlanToken struct{ calls int }

func (s *fakePlanToken) Token(context.Context) (string, error) {
	s.calls++
	return "test-plan-token", nil
}

func TestChatGPTPlanWireAndCompletion(t *testing.T) {
	source := &fakePlanToken{}
	cfg := ConfigFrom("codex-plan", "account-model", "https://untrusted.example", "must-not-be-used", "")
	if cfg.NeedsAPIKey() || cfg.Provider() != "codex-plan" {
		t.Fatal("plan format must use OAuth")
	}
	cfg.PlanAuth = source
	cfg.HTTPTransport = roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://api.openai.com/v1/responses" || r.Header.Get("Authorization") != "Bearer test-plan-token" {
			t.Fatalf("unexpected plan route or authentication")
		}
		var body map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if string(body["stream"]) != "true" || string(body["store"]) != "false" || body["max_output_tokens"] != nil {
			t.Fatalf("wrong plan body: %s", body)
		}
		events := "data: {\"type\":\"response.output_text.delta\",\"delta\":\"OK\"}\n\ndata: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"output\":[],\"usage\":{\"input_tokens\":3,\"output_tokens\":1}}}\n\n"
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(events)), Request: r}, nil
	})
	p, err := cfg.NewProvider()
	if err != nil {
		t.Fatal(err)
	}
	msg, _, _, err := p.Complete(context.Background(), llm.CompletionRequest{Messages: []llm.Message{llm.UserText("ping")}})
	if err != nil {
		t.Fatal(err)
	}
	if len(msg.Content) != 1 || msg.Content[0].Text != "OK" || source.calls < 2 {
		t.Fatalf("completion/authentication failed: %+v calls=%d", msg, source.calls)
	}
}

func TestChatGPTPlanFailsWithoutGrant(t *testing.T) {
	if _, err := ConfigFrom("codex-plan", "account-model", "", "", "").NewProvider(); err == nil {
		t.Fatal("missing OAuth source accepted")
	}
}

func TestChatGPTPlanRejectsTruncatedCompletion(t *testing.T) {
	cfg := ConfigFrom("codex-plan", "account-model", "", "", "")
	cfg.PlanAuth = &fakePlanToken{}
	cfg.HTTPTransport = roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("data: {\"type\":\"response.output_text.delta\",\"delta\":\"partial\"}\n\n")), Request: r}, nil
	})
	p, err := cfg.NewProvider()
	if err != nil {
		t.Fatal(err)
	}
	msg, _, _, err := p.Complete(context.Background(), llm.CompletionRequest{Messages: []llm.Message{llm.UserText("ping")}})
	if err == nil || len(msg.Content) != 0 {
		t.Fatalf("truncated stream accepted as a completed response: %+v %v", msg, err)
	}
}

func TestChatGPTPlanTransportRefusesCredentialRedirect(t *testing.T) {
	source := &fakePlanToken{}
	transport := &planTransport{token: source.Token, next: roundTripperFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("request escaped the official API origin")
		return nil, nil
	})}
	for _, target := range []string{"https://api.openai.com.attacker.invalid/v1/responses", "http://api.openai.com/v1/responses", "https://api.openai.com:8443/v1/responses", "https://api.openai.com/v1/other"} {
		req, _ := http.NewRequest("POST", target, strings.NewReader(`{}`))
		if _, err := transport.RoundTrip(req); err == nil {
			t.Fatalf("unsafe plan route accepted: %s", target)
		}
	}
	if source.calls != 0 {
		t.Fatal("credentials were accessed before checking the destination")
	}
}

func TestChatGPTPlanRequestTools(t *testing.T) {
	raw, err := planRequestBody([]byte(`{"input":[{"type":"function_call","name":"artex.inspect"}],"tools":[{"type":"function","name":"inspect"}],"temperature":1,"max_output_tokens":10}`))
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Input         []struct{ Name, Namespace string }
		Tools         []struct{ Type, Name string }
		Temperature   *float64
		Stream, Store bool
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.Input[0].Name != "inspect" || got.Input[0].Namespace != "artex" || got.Tools[0].Type != "namespace" || got.Temperature != nil || !got.Stream || got.Store {
		t.Fatalf("bad namespace transformation: %s", raw)
	}
}
