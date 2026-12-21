package usage

import (
	"bytes"
	"encoding/json"
)

// RolloutContext is the size of the most recent call in a Codex rollout and its model window.
type RolloutContext struct {
	Used, Window int64
	Model        string
}

// ReadRolloutContext reads the last call's total, which already includes cached input and reasoning.
// The session's cumulative total measures spend and says nothing about how full the window is.
func ReadRolloutContext(path string) RolloutContext {
	for size := int64(pullTail); ; size *= 2 {
		blob, whole, err := tailOf(path, size)
		if err != nil {
			return RolloutContext{}
		}
		records := lines(blob)
		if !whole {
			records = records[1:]
		}
		context := rolloutContext(records)
		if context.Model != "" || whole || size >= pullTailMax {
			return context
		}
	}
}

func rolloutContext(records [][]byte) RolloutContext {
	var context RolloutContext
	for index := len(records) - 1; index >= 0; index-- {
		line := records[index]
		if !bytes.Contains(line, []byte(`"token_count"`)) && !bytes.Contains(line, []byte(`"turn_context"`)) {
			continue
		}
		var record struct {
			Type    string `json:"type"`
			Payload struct {
				Type  string `json:"type"`
				Model string `json:"model"`
				Info  *struct {
					Last struct {
						Total int64 `json:"total_tokens"`
					} `json:"last_token_usage"`
					Window int64 `json:"model_context_window"`
				} `json:"info"`
			} `json:"payload"`
		}
		if json.Unmarshal(line, &record) != nil {
			continue
		}
		payload := record.Payload
		if context.Used > 0 {
			if record.Type == "turn_context" && payload.Model != "" {
				context.Model = payload.Model
				return context
			}
		} else if record.Type == "event_msg" && payload.Type == "token_count" && payload.Info != nil && payload.Info.Last.Total > 0 {
			context.Used = payload.Info.Last.Total
			context.Window = max(0, payload.Info.Window)
		}
	}
	return context
}
