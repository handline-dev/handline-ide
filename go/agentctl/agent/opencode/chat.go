package opencode

import (
	"encoding/json"

	"github.com/handline/handline/go/agentctl/agent"
)

var _ agent.Chat = Driver{}

func (Driver) ChatOnly() bool { return true }

func (Driver) Init() ([]byte, string) { return []byte(`{"type":"noop"}`), `"hl":"opencode-init"` }

func line(value any) []byte { encoded, _ := json.Marshal(value); return encoded }

func (Driver) UserLine(uuid, text string) []byte {
	return line(map[string]any{"type": "user", "uuid": uuid, "text": text})
}

func (Driver) InterruptLine(id string) []byte {
	return line(map[string]any{"type": "interrupt", "id": id})
}

func (Driver) StopTaskLine(string, string) []byte { return nil }
func (Driver) Env() []string                      { return nil }
func (Driver) Rows(frame []byte) []agent.Row      { return Rows(frame) }

func (Driver) Usage(frame []byte) (agent.Usage, bool) {
	var message struct {
		Type        string   `json:"type"`
		Session     string   `json:"session"`
		Request     string   `json:"req"`
		Model       string   `json:"model"`
		Started     int64    `json:"started"`
		ReportedUSD *float64 `json:"reported_usd"`
		Usage       *struct {
			Input      int64 `json:"inputTokens"`
			Output     int64 `json:"outputTokens"`
			CacheRead  int64 `json:"cachedReadTokens"`
			CacheWrite int64 `json:"cachedWriteTokens"`
			Thinking   int64 `json:"thoughtTokens"`
		} `json:"usage"`
	}
	if json.Unmarshal(frame, &message) != nil || message.Type != "result" || message.Session == "" || message.Request == "" || message.Usage == nil {
		return agent.Usage{}, false
	}
	return agent.Usage{Session: message.Session, Request: message.Request, Model: message.Model, Started: message.Started,
		Input: message.Usage.Input, Output: message.Usage.Output + message.Usage.Thinking, CacheRead: message.Usage.CacheRead,
		CacheWrite: message.Usage.CacheWrite, Thinking: message.Usage.Thinking, ReportedUSD: message.ReportedUSD}, true
}

func (Driver) Answer(ask agent.Event, answer agent.AskAnswer) []byte {
	return line(map[string]any{"type": "answer", "request": ask.Request, "allow": answer.Allow, "always": len(answer.Rules) > 0})
}

func (Driver) Unserved(agent.Event) []byte { return nil }

func (Driver) Read(frame []byte) agent.Event {
	var message struct {
		Type    string         `json:"type"`
		Session string         `json:"session"`
		Start   string         `json:"launch"`
		UUID    string         `json:"uuid"`
		State   string         `json:"state"`
		Request string         `json:"request"`
		Tool    string         `json:"tool"`
		Input   map[string]any `json:"input"`
		Subtype string         `json:"subtype"`
		IsError bool           `json:"is_error"`
	}
	if json.Unmarshal(frame, &message) != nil {
		return agent.Event{}
	}
	switch message.Type {
	case "init":
		return agent.Event{Kind: agent.EventInit, SessionID: message.Session, Start: message.Start}
	case "command":
		return agent.Event{Kind: agent.EventCommand, UUID: message.UUID, State: message.State}
	case "state":
		return agent.Event{Kind: agent.EventState, State: message.State}
	case "ask":
		return agent.Event{Kind: agent.EventAsk, Request: message.Request, Tool: message.Tool, Input: message.Input}
	case "result":
		return agent.Event{Kind: agent.EventResult, SessionID: message.Session, Subtype: message.Subtype, IsError: message.IsError}
	}
	return agent.Event{}
}
