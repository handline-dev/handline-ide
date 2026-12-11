package prompts

import (
	"regexp"
	"strings"
)

// toolVerbs is what an agent asks to do when it asks to use a tool, in a person's words. The app says the same
// (apps/web/src/chat/tool-words.ts); keep the two in step.
var toolVerbs = map[string]string{
	"Agent":        "start a helper",
	"Bash":         "run a command",
	"Edit":         "change a file",
	"Glob":         "find files",
	"Grep":         "search files",
	"MultiEdit":    "change a file",
	"NotebookEdit": "change a notebook",
	"Read":         "read a file",
	"Skill":        "use a skill",
	"Task":         "start a helper",
	"WebFetch":     "open a web page",
	"WebSearch":    "search the web",
	"Write":        "write a file",
}

var mcpServer = regexp.MustCompile(`^mcp__([^_]+(?:_[^_]+)*?)__`)

// ToolTitle is a permission prompt's title: "Run a command" for Bash, "Use github" for a connected server's tool, "Use <tool>" for a
// tool with no verb of its own.
func ToolTitle(tool string) string {
	verb, ok := toolVerbs[tool]
	switch {
	case ok:
	case tool == "":
		verb = "use a tool"
	default:
		if m := mcpServer.FindStringSubmatch(tool); m != nil {
			verb = "use " + strings.ReplaceAll(strings.TrimPrefix(m[1], "claude_ai_"), "_", " ")
		} else {
			verb = "use " + tool
		}
	}
	return strings.ToUpper(verb[:1]) + verb[1:]
}
