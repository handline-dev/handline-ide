package main

import (
	"fmt"
	"os"

	"github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/jsontext"
	"github.com/handline/handline/go/scheduler/session"
)

func preToolHook(c *hlclient.Client, agent, tool string, input any, raw map[string]any, callEnded bool) (int, bool) {
	why := ""
	if tool != "" && codex.DeniedTool(tool, os.Getenv(codex.DeniedToolsEnv)) {
		why = "This tool is disabled for this session."
	}
	if why == "" {
		why = session.Guard(tool, input)
	}
	if why == "" {
		why = session.PermissionGuard(tool, input)
	}
	if why == "" {
		why = session.RunGuard(tool, input, sharedRuns(c, agent, tool), func(kind string) bool { return holds(c, agent, kind) })
	}
	if why == "" && session.PushesToGit(tool, input) {
		cwd, _ := raw["cwd"].(string)
		why = landGuard(c, agent, tool, input, cwd)
	}
	if why == "" && (tool == "Agent" || tool == "collaborationspawn_agent") {
		why = subagentStart(c, agent, tool, raw)
	}
	if why == "" {
		tellUseCall(c, agent, tool, input, raw, !callEnded)
		fmt.Println("{}")
		return 0, true
	}
	const sortKeys = true
	const ensureASCII = true
	fmt.Println(jsontext.Spaced(map[string]any{"hookSpecificOutput": map[string]any{
		"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": why}}, sortKeys, ensureASCII))
	return 0, true
}
