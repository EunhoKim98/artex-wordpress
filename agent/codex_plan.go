package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"net/http"
	"strings"
	"sync/atomic"

	"github.com/Autumn-27/norma/llm"
)

// codexPlanProvider adapts norma's stateless Responses protocol to the
// Sign in with ChatGPT plan-usage preview. ARTEX still executes every tool.
type codexPlanProvider struct {
	inner llm.Provider
	token planTokenSource
}

type planTokenSource func(context.Context) (string, error)
type planTrackerKey struct{}
type planTracker struct{ completed atomic.Bool }

const planToolNamespace = "artex"

func planToolName(name string) string { return strings.TrimPrefix(name, planToolNamespace+".") }

func (p *codexPlanProvider) Stream(ctx context.Context, req llm.CompletionRequest) iter.Seq2[llm.StreamEvent, error] {
	return func(yield func(llm.StreamEvent, error) bool) {
		// Local grant failures must surface before the SDK's connection retry
		// loop, which otherwise treats transport Token errors as network failures.
		access, err := p.token(ctx)
		if err != nil {
			yield(llm.StreamEvent{}, fmt.Errorf("ChatGPT 로그인: %w", err))
			return
		}
		if access == "" {
			yield(llm.StreamEvent{}, errors.New("ChatGPT 로그인이 필요합니다"))
			return
		}
		tracker := &planTracker{}
		ctx = context.WithValue(ctx, planTrackerKey{}, tracker)
		var stopped, failed bool
		for event, err := range p.inner.Stream(ctx, req) {
			if err != nil {
				failed = true
				yield(llm.StreamEvent{}, err)
				return
			}
			if event.Type == llm.SEToolUseStart {
				event.ToolName = planToolName(event.ToolName)
			}
			if event.Type == llm.SEMessageDelta && event.StopReason == "max_tokens" {
				failed = true
				yield(llm.StreamEvent{}, errors.New("ChatGPT 플랜 응답이 출력 한도로 인해 완료되지 않았습니다"))
				return
			}
			if !yield(event, nil) {
				stopped = true
				break
			}
		}
		if !stopped && !failed && !tracker.completed.Load() {
			streamErr := errors.New("ChatGPT 플랜 응답이 완료 이벤트 없이 종료되었습니다")
			yield(llm.StreamEvent{}, streamErr)
		}
	}
}

// Complete serves ARTEX's synchronous helpers (including compaction) by
// consuming the required streamed transport and returning one atomic result.
func (p *codexPlanProvider) Complete(ctx context.Context, req llm.CompletionRequest) (llm.Message, string, llm.Usage, error) {
	msg := llm.Message{Role: llm.RoleAssistant}
	var stop string
	var usage llm.Usage
	toolIndex := -1
	for event, err := range p.Stream(ctx, req) {
		if err != nil {
			return llm.Message{}, "", llm.Usage{}, err
		}
		switch event.Type {
		case llm.SETextDelta:
			if len(msg.Content) == 0 || msg.Content[len(msg.Content)-1].Type != llm.BlockText {
				msg.Content = append(msg.Content, llm.TextBlock(""))
			}
			msg.Content[len(msg.Content)-1].Text += event.Text
		case llm.SEThinkingDelta:
			if len(msg.Content) == 0 || msg.Content[len(msg.Content)-1].Type != llm.BlockThinking {
				msg.Content = append(msg.Content, llm.ContentBlock{Type: llm.BlockThinking})
			}
			msg.Content[len(msg.Content)-1].Thinking += event.Text
		case llm.SEToolUseStart:
			msg.Content = append(msg.Content, llm.ContentBlock{Type: llm.BlockToolUse, ID: event.ToolID, Name: event.ToolName})
			toolIndex = len(msg.Content) - 1
		case llm.SEToolInputJSON:
			if toolIndex >= 0 {
				msg.Content[toolIndex].Input = append(msg.Content[toolIndex].Input, event.Text...)
			}
		case llm.SEMessageDelta:
			stop, usage = event.StopReason, event.Usage
		}
	}
	if stop == "" {
		return llm.Message{}, "", llm.Usage{}, errors.New("ChatGPT 플랜 응답에 종료 이벤트가 없습니다")
	}
	return msg, stop, usage, nil
}

type planTransport struct {
	next  http.RoundTripper
	token planTokenSource
}

func (t *planTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" || req.URL.Host != "api.openai.com" || req.URL.Path != "/v1/responses" || req.URL.User != nil {
		return nil, errors.New("ChatGPT 플랜 요청에는 공식 OpenAI 엔드포인트만 사용할 수 있습니다")
	}
	// Re-read after the SDK's rate-limit wait and on every transmission. A
	// preflight token can expire while queued; Manager.Token refreshes it here.
	access, err := t.token(req.Context())
	if err != nil {
		return planAuthRejection(req, err.Error()), nil
	}
	if access == "" {
		return planAuthRejection(req, "ChatGPT 로그인이 필요합니다"), nil
	}

	old, err := io.ReadAll(req.Body)
	_ = req.Body.Close()
	if err != nil {
		return nil, err
	}
	body, err := planRequestBody(old)
	if err != nil {
		return nil, err
	}
	copyReq := req.Clone(req.Context())
	copyReq.Body = io.NopCloser(bytes.NewReader(body))
	copyReq.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }
	copyReq.ContentLength = int64(len(body))
	copyReq.Header.Set("Authorization", "Bearer "+access)
	resp, err := t.next.RoundTrip(copyReq)
	if err != nil {
		return nil, err
	}
	if tr, ok := req.Context().Value(planTrackerKey{}).(*planTracker); ok && resp.StatusCode == http.StatusOK {
		resp.Body = &trackedPlanBody{ReadCloser: resp.Body, tracker: tr}
	}
	return resp, nil
}

// The SDK retries every RoundTripper error as a network failure. Represent a
// local permanent grant rejection as a nonretryable 401 without sending traffic.
// This also handles a grant revoked after preflight or during a rate-limit wait.
func planAuthRejection(req *http.Request, message string) *http.Response {
	if req.Body != nil {
		_ = req.Body.Close()
	}
	body, _ := json.Marshal(map[string]any{"error": map[string]string{"code": "local_plan_authentication_failed", "message": message}})
	return &http.Response{StatusCode: http.StatusUnauthorized, Status: "401 Unauthorized", Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body)), Request: req}
}

func planRequestBody(raw []byte) ([]byte, error) {
	var body map[string]json.RawMessage
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, err
	}
	if rawInput := body["input"]; len(rawInput) > 0 {
		var input []map[string]json.RawMessage
		if err := json.Unmarshal(rawInput, &input); err != nil {
			return nil, err
		}
		for _, item := range input {
			var kind, name string
			_ = json.Unmarshal(item["type"], &kind)
			_ = json.Unmarshal(item["name"], &name)
			if string(item["role"]) == `"system"` {
				item["role"] = json.RawMessage(`"developer"`)
			}
			if kind == "function_call" && name != "" {
				item["name"], _ = json.Marshal(planToolName(name))
				item["namespace"], _ = json.Marshal(planToolNamespace)
			}
		}
		encoded, err := json.Marshal(input)
		if err != nil {
			return nil, err
		}
		body["input"] = encoded
	}
	for _, key := range []string{"background", "conversation", "max_output_tokens", "max_tool_calls", "metadata", "moderation", "multi_agent", "prompt", "prompt_cache_retention", "safety_identifier", "temperature", "top_logprobs", "top_p", "truncation", "user", "previous_response_id"} {
		delete(body, key)
	}
	body["store"] = json.RawMessage("false")
	body["stream"] = json.RawMessage("true")
	if rawTools := body["tools"]; len(rawTools) > 0 {
		var tools []json.RawMessage
		if err := json.Unmarshal(rawTools, &tools); err != nil {
			return nil, err
		}
		if len(tools) > 0 {
			ns, err := json.Marshal(struct {
				Type        string            `json:"type"`
				Name        string            `json:"name"`
				Description string            `json:"description"`
				Tools       []json.RawMessage `json:"tools"`
			}{"namespace", planToolNamespace, "ARTEX tools", tools})
			if err != nil {
				return nil, err
			}
			body["tools"] = append(append([]byte{'['}, ns...), ']')
		}
	}
	return json.Marshal(body)
}

type trackedPlanBody struct {
	io.ReadCloser
	tracker *planTracker
	pending string
}

func (b *trackedPlanBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if n > 0 {
		b.pending += string(p[:n])
		for {
			end := strings.IndexByte(b.pending, '\n')
			if end < 0 {
				break
			}
			line := strings.TrimSpace(b.pending[:end])
			b.pending = b.pending[end+1:]
			if strings.HasPrefix(line, "data:") {
				var event struct {
					Type string `json:"type"`
				}
				if json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(line, "data:"))), &event) == nil && event.Type == "response.completed" {
					b.tracker.completed.Store(true)
				}
			}
		}
		if len(b.pending) > 1<<20 {
			b.pending = ""
		}
	}
	return n, err
}
