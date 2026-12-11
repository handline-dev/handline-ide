package prompts

import "testing"

func TestToolTitle(t *testing.T) {
	want := map[string]string{
		"Bash":                              "Run a command",
		"WebFetch":                          "Open a web page",
		"mcp__github__create_issue":         "Use github",
		"mcp__claude_ai_Google_Drive__read": "Use Google Drive",
		"Zap":                               "Use Zap",
		"":                                  "Use a tool",
	}
	for tool, title := range want {
		if got := ToolTitle(tool); got != title {
			t.Errorf("ToolTitle(%q) = %q, want %q", tool, got, title)
		}
	}
}
