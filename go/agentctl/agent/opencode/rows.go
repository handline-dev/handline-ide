package opencode

import (
	"encoding/json"
	"strings"

	"github.com/handline/handline/go/agentctl/agent"
)

// Rows converts the bridge's complete messages and tool events to chat rows.
func Rows(line []byte) []agent.Row {
	var frame struct {
		Type  string         `json:"type"`
		ID    string         `json:"id"`
		Tool  string         `json:"tool"`
		Text  string         `json:"text"`
		Input map[string]any `json:"input"`
		OK    bool           `json:"ok"`
	}
	if json.Unmarshal(line, &frame) != nil {
		return nil
	}
	switch frame.Type {
	case "text", "thinking":
		if strings.TrimSpace(frame.Text) != "" {
			return []agent.Row{{Kind: frame.Type, Body: map[string]any{"text": frame.Text}}}
		}
	case "tool_use":
		if frame.ID != "" {
			return []agent.Row{{Kind: "tool_use", Body: map[string]any{"tool_use": map[string]any{"id": frame.ID, "tool": frame.Tool, "input": frame.Input}}}}
		}
	case "tool_result":
		if frame.ID != "" {
			return []agent.Row{{Kind: "tool_result", Body: map[string]any{"tool_result": map[string]any{"tool_use_id": frame.ID, "ok": frame.OK, "text": frame.Text}}}}
		}
	}
	return nil
}
