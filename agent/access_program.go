package agent

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/Autumn-27/artex/llmrec"
	"github.com/Autumn-27/norma/llm"
)

// ParseExtraBodyForFormat keeps OAuth's limited Responses surface explicit.
// Selecting an access program requests the account's existing entitlement;
// it cannot grant access or replace authentication, model, tools or input.
func ParseExtraBodyForFormat(format llm.Format, raw string) (map[string]json.RawMessage, error) {
	extra, err := ParseExtraBody(raw)
	if err != nil || len(extra) == 0 {
		return extra, err
	}
	if format == llm.FormatOpenAIResponses {
		return extra, nil
	}
	if format != FormatCodexPlan {
		return nil, errors.New("extra arguments require the OpenAI Responses format; ChatGPT OAuth supports only access_programs.cyber")
	}
	if len(extra) != 1 || extra["access_programs"] == nil {
		return nil, errors.New("ChatGPT OAuth supports only access_programs.cyber as an extra argument")
	}
	var programs map[string]json.RawMessage
	if err := json.Unmarshal(extra["access_programs"], &programs); err != nil || programs == nil {
		return nil, errors.New("access_programs must be a JSON object")
	}
	for key, value := range programs {
		var cyber string
		if key != "cyber" || json.Unmarshal(value, &cyber) != nil || !knownCyberProgram(cyber) {
			return nil, errors.New("ChatGPT OAuth access_programs.cyber must be standard, daybreak_blue or daybreak_red")
		}
	}
	return extra, nil
}

func knownCyberProgram(value string) bool {
	return value == "standard" || value == "daybreak_blue" || value == "daybreak_red"
}

// ConnectionAccessProgram separates a requested tier from the provider's
// completed response. A successful text reply alone does not confirm Daybreak.
type ConnectionAccessProgram struct {
	Requested        string `json:"requested,omitempty"`
	Applied          string `json:"applied,omitempty"`
	Confirmed        bool   `json:"confirmed"`
	ResponseComplete bool   `json:"response_complete"`
}

func connectionAccessProgram(raw string, attempts []llmrec.Attempt) ConnectionAccessProgram {
	var requested struct {
		AccessPrograms struct {
			Cyber string `json:"cyber"`
		} `json:"access_programs"`
	}
	_ = json.Unmarshal([]byte(raw), &requested)
	result := ConnectionAccessProgram{Requested: requested.AccessPrograms.Cyber}
	if !knownCyberProgram(result.Requested) {
		result.Requested = ""
	}
	if len(attempts) == 0 {
		return result
	}
	last := attempts[len(attempts)-1]
	if last.Status < 200 || last.Status >= 300 {
		return result
	}
	type response struct {
		Status         string `json:"status"`
		AccessPrograms struct {
			Cyber string `json:"cyber"`
		} `json:"access_programs"`
	}
	observe := func(r response) {
		result.ResponseComplete = r.Status == "completed"
		result.Applied = ""
		if result.ResponseComplete && knownCyberProgram(r.AccessPrograms.Cyber) {
			result.Applied = r.AccessPrograms.Cyber
		}
		result.Confirmed = result.Applied != "" && (result.Requested == "" || result.Requested == result.Applied)
	}
	body := strings.TrimSpace(last.Body)
	if strings.HasPrefix(body, "{") {
		var r response
		if json.Unmarshal([]byte(body), &r) == nil {
			observe(r)
		}
		return result
	}
	// Parse only terminal SSE events, never response.created or partial deltas.
	for _, frame := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n\n") {
		var lines []string
		for _, line := range strings.Split(frame, "\n") {
			if strings.HasPrefix(line, "data:") {
				lines = append(lines, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
			}
		}
		var event struct {
			Type     string   `json:"type"`
			Response response `json:"response"`
		}
		if json.Unmarshal([]byte(strings.Join(lines, "\n")), &event) != nil {
			continue
		}
		switch event.Type {
		case "response.completed":
			observe(event.Response)
		case "response.failed", "response.incomplete", "error":
			observe(response{})
		}
	}
	return result
}
