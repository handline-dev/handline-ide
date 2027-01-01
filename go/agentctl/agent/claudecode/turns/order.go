package turns

import "encoding/json"

func hookUS(raw map[string]any) int64 {
	if n, ok := raw["hook_us"].(json.Number); ok {
		value, _ := n.Int64()
		return value
	}
	return 0
}

func turnBoundary(event string) bool {
	return event == "UserPromptSubmit" || event == "Stop" || event == "StopFailure" || event == "SessionStart" || event == "SessionEnd"
}
