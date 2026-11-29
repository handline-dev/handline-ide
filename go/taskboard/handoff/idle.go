package handoff

import (
	"encoding/json"
	"os"
	"strings"
)

// didNoWork is whether the agent's session has done nothing since it began: since its newest SessionStart at most one prompt was
// typed (the wake's or the launch's) and the transcript has no tool call after the start. A compact is not a start: the session goes
// on from before it. A session restarted again before it acted has nothing to hand over, so it is not asked and its record carries the
// note before it. Anything not known (no start event, no transcript, a start older than the tail read) counts as work.
func (e *Env) didNoWork(agent string) (bool, error) {
	var id, ts int64
	var payload *string
	err := e.DB.QueryRow("SELECT id, ts, payload FROM events WHERE agent = ? AND kind = 'SessionStart' "+
		"AND COALESCE(json_extract(payload, '$.source'), '') != 'compact' ORDER BY id DESC LIMIT 1", agent).Scan(&id, &ts, &payload)
	if isNoRows(err) || err == nil && payload == nil {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if n, err := e.promptsSince(agent, id); err != nil || n > 1 {
		return false, err
	}
	var start struct {
		Transcript string `json:"transcript_path"`
	}
	if json.Unmarshal([]byte(*payload), &start) != nil || start.Transcript == "" {
		return false, nil
	}
	return noToolCallSince(start.Transcript, float64(ts)), nil
}

// noToolCallSince is whether the transcript at path has no main-conversation tool call written at or after since (epoch seconds), read
// back from its end until a line older than since; false when it cannot be read that far.
func noToolCallSince(path string, since float64) bool {
	st, err := os.Stat(path)
	if err != nil {
		return false
	}
	for _, want := range chunks {
		lines, err := tailLines(path, st.Size(), want)
		if err != nil {
			return false
		}
		for i := len(lines) - 1; i >= 0; i-- {
			var d struct {
				Type      string `json:"type"`
				Sidechain bool   `json:"isSidechain"`
				Timestamp any    `json:"timestamp"`
				Message   struct {
					Content json.RawMessage `json:"content"`
				} `json:"message"`
			}
			if strings.TrimSpace(lines[i]) == "" || json.Unmarshal([]byte(lines[i]), &d) != nil {
				continue
			}
			tool := d.Type == "assistant" && !d.Sidechain && hasToolUse(d.Message.Content)
			at, ok := when(d.Timestamp)
			if !ok {
				if tool {
					return false // a tool call of no known time may be this session's
				}
				continue
			}
			if at < since-1 { // the conversation before this session's start (a resume)
				return true
			}
			if tool {
				return false
			}
		}
		if want >= st.Size() {
			return true // the whole file was read: a fresh session's transcript begins at its start
		}
	}
	return false
}

func hasToolUse(content json.RawMessage) bool {
	var parts []struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(content, &parts) != nil {
		return false
	}
	for _, p := range parts {
		if p.Type == "tool_use" {
			return true
		}
	}
	return false
}
