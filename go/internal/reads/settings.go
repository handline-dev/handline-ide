package reads

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/handline/handline/go/scheduler/worktreepaths"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/handoff"
)

// hooksWanted is the events our hook is installed for: claudecode.Wanted, which a test keeps equal.
var hooksWanted = []string{"SessionStart", "SessionEnd", "Stop", "StopFailure", "SubagentStop", "PostCompact", "UserPromptSubmit",
	"PermissionRequest", "TeammateIdle", "Notification", "PostToolUse", "PostToolUseFailure", "PreToolUse"}

// isOurHook is whether command is `<exe> hook <event>`, the exe being one of ours at any path.
func isOurHook(command any, event string) bool {
	s, ok := command.(string)
	if !ok {
		return false
	}
	parts := strings.Fields(s)
	return len(parts) >= 3 && parts[len(parts)-2] == "hook" && parts[len(parts)-1] == event && slices.Contains(paths.Commands, filepath.Base(parts[0]))
}

// hooksInstalled is whether every event wanted has an entry of ours in the shared settings. A settings file that
// cannot be read is "not installed", not a failed call.
func (e *Env) hooksInstalled() bool {
	b, err := os.ReadFile(filepath.Join(e.Home, "shared", ".claude", "settings.json"))
	var data map[string]any
	if err != nil || json.Unmarshal(b, &data) != nil || data == nil {
		data = map[string]any{}
	}
	hooks, _ := data["hooks"].(map[string]any)
	have := map[string]bool{}
	for event, groups := range hooks {
		list, ok := groups.([]any)
		if !ok {
			continue
		}
	groups:
		for _, g := range list {
			gm, ok := g.(map[string]any)
			if !ok {
				continue
			}
			inner, _ := gm["hooks"].([]any)
			for _, h := range inner {
				if hm, ok := h.(map[string]any); ok && isOurHook(hm["command"], event) {
					have[event] = true
					break groups
				}
			}
		}
	}
	for _, w := range hooksWanted {
		if !have[w] {
			return false
		}
	}
	return true
}

// declaredWorktrees is the declared half of the worktrees eligible for trust: every registered agent's worktrees inside a root the founder declared.
func (e *Env) declaredWorktrees() ([][2]string, error) {
	trust := team.NewTrust(e.Home)
	var out [][2]string
	for _, name := range paths.ListAgents(e.Home) {
		row, err := db.GetAgentState(e.DB, name)
		if err != nil {
			return nil, err
		}
		if row == nil {
			continue
		}
		if wt := worktreepaths.WorktreePath(row.Worktree.String); wt != "" && trust.IsDeclared(wt) {
			out = append(out, [2]string{name, wt})
		}
	}
	return out, nil
}

// DevMode is whether config turns dev mode on (dev_mode in config.yaml): the daemon restarts itself when its own code changed.
func DevMode(cfg usage.Config) bool { return truthy(cfg["dev_mode"]) }

// settingsGet is settings.get: timings, terminal host, listener, trust folders, hooks and every value.
func (e *Env) settingsGet(_ *rpc.Conn, params map[string]any) (any, error) {
	agent, err := e.chatAgent(params, false)
	if err != nil {
		return nil, err
	}
	values := settingsreg.ClusterValues(e.Home, e.DB)
	values["token_prices"] = tokenPrices(usage.LoadConfig(e.Home))
	declared, err := e.declaredWorktrees()
	if err != nil {
		return nil, err
	}
	installed := e.hooksInstalled()
	names := paths.ListAccounts(e.Home)
	timings := map[string]any{}
	for k, v := range values {
		if strings.HasSuffix(k, "_s") {
			timings[k] = v
		}
	}
	folders := []any{}
	accounts := []any{}
	for _, a := range names {
		for _, d := range declared {
			folders = append(folders, map[string]any{"account": a, "agent": d[0], "path": d[1]})
		}
		accounts = append(accounts, map[string]any{"account": a, "installed": installed})
	}
	out := map[string]any{
		"timings": timings,
		// This daemon drives no terminal host yet, as daemon.status says.
		"terminal_host": map[string]any{"choice": "none", "available": []any{}, "health": "down"},
		"listener":      map[string]any{"enabled": false, "bind": "loopback", "encryption": "none", "fingerprint": nil},
		"trust_folders": folders,
		"hooks":         map[string]any{"installed": installed, "accounts": accounts},
		"values":        values,
	}
	if agent != "" {
		cfg, _ := team.NewRoster(e.Home).Read(agent)
		over := map[string]any{}
		for _, k := range settingsreg.AgentConfigKeys() {
			if v, ok := cfg[k]; ok {
				over[k] = v
			}
		}
		out["overrides"] = over
	} else {
		out["handoff_prompt_default"] = handoff.AskTemplate
		out["handoff_prompt_own"] = handoff.OwnPrompts(e.Home)
	}
	return out, nil
}

// tokenPrices is config.yaml's token_prices, the prices a model is costed at where the built-in ones do not say.
func tokenPrices(cfg usage.Config) map[string]any {
	out := map[string]any{}
	if m, ok := cfg["token_prices"].(map[string]any); ok {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}
