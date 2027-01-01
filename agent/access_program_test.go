package agent

import (
	"testing"

	"github.com/Autumn-27/artex/llmrec"
	"github.com/Autumn-27/norma/llm"
)

func TestOAuthAccessProgramValidation(t *testing.T) {
	for _, raw := range []string{`{}`, `{"access_programs":{}}`, `{"access_programs":{"cyber":"standard"}}`, `{"access_programs":{"cyber":"daybreak_blue"}}`, `{"access_programs":{"cyber":"daybreak_red"}}`} {
		if _, err := ParseExtraBodyForFormat(FormatCodexPlan, raw); err != nil {
			t.Errorf("valid OAuth extra rejected: %s: %v", raw, err)
		}
	}
	for _, raw := range []string{`null`, `[]`, `{"store":true}`, `{"temperature":1}`, `{"access_programs":null}`, `{"access_programs":[]}`, `{"access_programs":{"cyber":null}}`, `{"access_programs":{"cyber":"invented"}}`, `{"access_programs":{"other":"daybreak_blue"}}`, `{"access_programs":{"cyber":"daybreak_blue"},"service_tier":"flex"}`} {
		if _, err := ParseExtraBodyForFormat(FormatCodexPlan, raw); err == nil {
			t.Errorf("invalid OAuth extra accepted: %s", raw)
		}
	}
	if _, err := ParseExtraBodyForFormat(llm.FormatAnthropic, `{"access_programs":{"cyber":"daybreak_blue"}}`); err == nil {
		t.Fatal("non-Responses format accepted extra arguments")
	}
	if _, err := ParseExtraBodyForFormat(llm.FormatOpenAIResponses, `{"service_tier":"flex"}`); err != nil {
		t.Fatal("ordinary Responses extra arguments regressed", err)
	}
}

func TestConnectionAccessProgramEvidence(t *testing.T) {
	blue := `{"status":"completed","access_programs":{"cyber":"daybreak_blue"}}`
	standard := `{"status":"completed","access_programs":{"cyber":"standard"}}`
	sse := func(kind, body string) string {
		return "event: " + kind + "\r\ndata: {\"type\":\"" + kind + "\",\"response\":" + body + "}\r\n\r\n"
	}
	for _, tc := range []struct {
		name                string
		attempts            []llmrec.Attempt
		applied             string
		complete, confirmed bool
	}{
		{"completed JSON", []llmrec.Attempt{{Status: 200, Body: blue}}, "daybreak_blue", true, true},
		{"completed SSE", []llmrec.Attempt{{Status: 200, Body: sse("response.completed", blue)}}, "daybreak_blue", true, true},
		{"standard is not Blue", []llmrec.Attempt{{Status: 200, Body: sse("response.completed", standard)}}, "standard", true, false},
		{"missing metadata", []llmrec.Attempt{{Status: 200, Body: `{"status":"completed"}`}}, "", true, false},
		{"unknown tier", []llmrec.Attempt{{Status: 200, Body: `{"status":"completed","access_programs":{"cyber":"invented"}}`}}, "", true, false},
		{"created is not proof", []llmrec.Attempt{{Status: 200, Body: sse("response.created", blue)}}, "", false, false},
		{"incomplete", []llmrec.Attempt{{Status: 200, Body: sse("response.incomplete", blue)}}, "", false, false},
		{"HTTP error", []llmrec.Attempt{{Status: 403, Body: blue}}, "", false, false},
		{"last retry wins", []llmrec.Attempt{{Status: 200, Body: blue}, {Status: 200, Body: standard}}, "standard", true, false},
		{"last failed retry", []llmrec.Attempt{{Status: 200, Body: blue}, {Status: 500, Body: blue}}, "", false, false},
		{"truncated SSE", []llmrec.Attempt{{Status: 200, Body: `data: {"type":"response.completed","response":`}}, "", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := connectionAccessProgram(`{"access_programs":{"cyber":"daybreak_blue"}}`, tc.attempts)
			if got.Requested != "daybreak_blue" || got.Applied != tc.applied || got.ResponseComplete != tc.complete || got.Confirmed != tc.confirmed {
				t.Fatalf("unexpected access status: %+v", got)
			}
		})
	}
	if got := connectionAccessProgram(`{}`, []llmrec.Attempt{{Status: 200, Body: blue}}); !got.Confirmed || got.Requested != "" {
		t.Fatalf("provider's default grant should be reported: %+v", got)
	}
}
