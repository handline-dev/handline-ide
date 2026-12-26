package main

import (
	"fmt"
	"os"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/internal/browser"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/jsontext"
)

// captured are the hook events recorded as they come (not TeammateIdle, which is no longer kept). Notification is
// installed for permission_prompt only, and the daemon raises the needs-you card from it (-notification-needs-you).
var captured = map[string]bool{"SessionStart": true, "SessionEnd": true, "Stop": true, "StopFailure": true, "SubagentStart": true, "SubagentStop": true,
	"PostCompact": true, "UserPromptSubmit": true, "PermissionRequest": true, "Notification": true, "PermissionDenied": true}

// collected are the moments the session's own status snapshot is pulled again: they fire on a turn's edges and
// carry the cwd the transcript is found under. SessionEnd is not one: a snapshot written as a session exits would call it fresh.
var collected = map[string]bool{"SessionStart": true, "UserPromptSubmit": true, "Stop": true, "StopFailure": true, "PostCompact": true}

// capture is the rest of hook: the record of an event that is kept and the status snapshot on a turn's edge. Anything else is
// answered and left alone.
func capture(c *hlclient.Client, agent, event string, raw map[string]any) {
	if !captured[event] {
		fmt.Println("{}")
		return
	}
	// The agent's browser closes at its session's end, and one a dead session left at the next start.
	if source, _ := raw["source"].(string); event == "SessionEnd" || (event == "SessionStart" && source == "startup") {
		if browser.Close(browser.AgentDir(c.Home, agent)) {
			_ = act(c, "close", nil)
		}
	}
	// Before the record: the agent's view the daemon writes for this event reads the snapshot.
	if collected[event] {
		cwd, _ := raw["cwd"].(string)
		if cwd == "" {
			cwd, _ = os.Getwd()
		}
		sid, _ := raw["session_id"].(string)
		usage.CollectSnapshot(c.Home, agent, cwd, sid, time.Now().Unix())
	}
	// Codex turn-scoped hooks carry turn_id. CODEX_HOME can also be inherited by Claude Code.
	turnID, _ := raw["turn_id"].(string)
	isCodex := turnID != ""
	if isCodex && (event == "SubagentStart" || event == "SubagentStop") {
		// The tracker needs the child identity and paths. The last assistant message must not go into the spool.
		data := map[string]any{}
		for _, key := range []string{"hook_event_name", "session_id", "turn_id", "cwd", "transcript_path", "agent_id", "agent_type", "agent_transcript_path"} {
			if value, ok := raw[key]; ok {
				data[key] = value
			}
		}
		raw = data
	}
	res := record(c, agent, event, raw)
	out := "{}"
	if nudge, _ := res["nudge"].(string); nudge != "" && event == "Stop" && raw["hook_event_name"] != "Interrupt" {
		const sortKeys = true
		const ensureASCII = true
		if isCodex {
			out = jsontext.Spaced(map[string]any{"decision": "block", "reason": nudge}, sortKeys, ensureASCII)
		} else {
			out = jsontext.Spaced(map[string]any{"hookSpecificOutput": map[string]any{"hookEventName": "Stop", "additionalContext": nudge}}, sortKeys, ensureASCII)
		}
	}
	fmt.Println(out)
}
