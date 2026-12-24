package session

import "testing"

func TestPushResultReadsTheCallsOwnOutput(t *testing.T) {
	denied := "remote: Permission to acme/widgets.git denied to someone.\nfatal: unable to access 'https://github.com/acme/widgets.git/': The requested URL returned error: 403"
	for _, c := range []struct {
		name, event, command string
		raw                  map[string]any
		outcome, repo        string
	}{
		{"refused for permission", "PostToolUseFailure", "git push origin HEAD", map[string]any{"error": "Exit code 128\n" + denied}, PushRefused, "acme/widgets"},
		{"refused with no login", "PostToolUseFailure", "cd x && git push", map[string]any{"error": "fatal: could not read Username for 'https://github.com/acme/widgets.git': terminal prompts disabled"}, PushRefused, "acme/widgets"},
		{"refused but the command exited 0", "PostToolUse", "git push 2>&1 | tail", map[string]any{"tool_response": denied}, PushRefused, "acme/widgets"},
		{"accepted", "PostToolUse", "git push origin HEAD:main", map[string]any{"tool_response": map[string]any{"stderr": "To https://github.com/acme/widgets.git\n   a1..b2  HEAD -> main"}}, PushDone, "acme/widgets"},
		{"failed for another reason", "PostToolUseFailure", "git push", map[string]any{"error": "! [rejected] main -> main (non-fast-forward)\nTo https://github.com/acme/widgets.git"}, "", ""},
		{"no push", "PostToolUseFailure", "git status", map[string]any{"error": denied}, "", ""},
	} {
		if outcome, repo := PushResult(c.event, c.command, "", c.raw, func(string, ...string) string { return "https://github.com/acme/widgets.git\n" }); outcome != c.outcome || repo != c.repo {
			t.Errorf("%s: got %q %q, want %q %q", c.name, outcome, repo, c.outcome, c.repo)
		}
	}
}
