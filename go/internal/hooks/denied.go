package hooks

import "strings"

// notePermissionDenied adds to a PermissionDenied event's payload where auto mode stopped an agent: the command's first word,
// never the input itself. The tool and the classifier's reason come from the slimmed payload.
func notePermissionDenied(event string, payload, raw map[string]any) {
	if event != "PermissionDenied" {
		return
	}
	in, _ := raw["tool_input"].(map[string]any)
	if in == nil {
		return
	}
	command, _ := in["command"].(string)
	if name := commandName(command); name != "" {
		payload["command_name"] = name
	}
}

// commandName is the program a shell command starts with: leading NAME=value words are skipped (a value can be a secret) and a path
// is cut to its last element. Empty when there is none.
func commandName(command string) string {
	for _, word := range strings.Fields(command) {
		if strings.Contains(word, "=") {
			continue
		}
		return cut(word[strings.LastIndexByte(word, '/')+1:], 60)
	}
	return ""
}
