package reads

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/handline/handline/go/scheduler/settings"
	"github.com/handline/handline/go/scheduler/worktreepaths"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/housekeeping"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/screen"
	"github.com/handline/handline/go/internal/temps"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/keepawake"
	"github.com/handline/handline/go/scheduler/leases"
	"github.com/handline/handline/go/scheduler/loadgate"
	"github.com/handline/handline/go/scheduler/worktreepool"
	"github.com/handline/handline/go/taskboard/handoff"
)

// perAgent is rpc_settings.PER_AGENT: the settings an agent's row may override.
var perAgent = []string{"park_timeout_s", "ignore_cache_expiry", "bg_notice_s", "bg_grace_s", "bg_check_s", "notice_digest_s", handoff.PromptKey, usage.SplitKey, screen.BlockKey,
	settings.MoveBackgroundWaitKey, settings.CompactAtTaskEndKey, settings.CompactNowStopsKey, settings.NoSilenceReminderKey, settings.RestartReclaimedKey, settings.FreshAfterTaskKey, settings.LeanPromptKey,
	team.ScreenFixLinesKey}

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

// settingsValues is every setting the screen shows, with what it stands at now.
func (e *Env) settingsValues() map[string]any {
	cfg := usage.LoadConfig(e.Home)
	s := &settings.Settings{Home: e.Home}
	park := s.DefaultCloseTimeoutS()
	limits := loadgate.LimitsOf(cfg)
	pace := usage.PaceSettingsOf(cfg)
	bgNotice := park
	if bgNotice == 0 {
		bgNotice = 1
	}
	prices := map[string]any{}
	if m, ok := cfg["token_prices"].(map[string]any); ok {
		for k, v := range m {
			prices[k] = v
		}
	}
	out := map[string]any{
		"park_timeout_s": park, "handoff_note": s.Flag("handoff_note", true), "ignore_cache_expiry": cfg["ignore_cache_expiry"] == true,
		"dev_mode":    DevMode(cfg),
		"bg_notice_s": s.ConfigSeconds("bg_notice_s", bgNotice), "bg_grace_s": s.ConfigSeconds("bg_grace_s", settings.BgGraceS),
		"bg_check_s": s.ConfigSeconds("bg_check_s", settings.BgCheckS), "notice_digest_s": s.ConfigSeconds("notice_digest_s", settings.NoticeDigestS),
		"token_prices":                 prices,
		settings.MoveBackgroundWaitKey: s.MoveBackgroundWaitS(""),
		"input_hold_idle_s":            s.ConfigSeconds("input_hold_idle_s", defaultHoldIdleS),
		settings.BlockerAlarmKey:       s.Flag(settings.BlockerAlarmKey, false),
		settings.BlockerAlarmHoldKey:   s.ConfigSeconds(settings.BlockerAlarmHoldKey, settings.BlockerAlarmHoldS),
		settings.BlockerAlarmOpenerKey: s.ConfigSeconds(settings.BlockerAlarmOpenerKey, settings.BlockerAlarmOpenerS),
		settings.ReviewFlowKey:         s.ReviewFlow(),
		team.LandedDeadlineKey:         team.LandedDeadline(e.Home),
		team.ScreenFixLinesKey:         team.ScreenFixLinesOf(e.Home, nil),
		handoff.PromptKey:              handoffPrompt(s.TextSetting("", handoff.PromptKey)),
		// Whether each notifications event raises a notice on the founder's devices; the event is on the topic either way.
		"push_prompt_asked": s.Flag("push_prompt_asked", true), "push_task_done": s.Flag("push_task_done", true),
		"push_stall": s.Flag("push_stall", true), "push_account_out": s.Flag("push_account_out", true),
		"push_only_away": s.Flag("push_only_away", false), "push_sound": s.Flag("push_sound", true),
		loadgate.AgentCapKey: limits.Agents, loadgate.LoadPctKey: limits.LoadPct, loadgate.RAMFreePctKey: limits.RAMFreePct, loadgate.DiskFreeGBKey: limits.DiskFreeGB,
		keepawake.Key: keepawake.ModeOf(cfg), housekeeping.OrphansKey: housekeeping.OrphansModeOf(cfg),
		usage.PaceTargetKey: pace.Target, usage.PaceBurstKey: pace.Burst,
		usage.SubagentGuardKey:          s.Flag(usage.SubagentGuardKey, false),
		usage.MoveBeforeKey:             usage.MoveBeforeOf(cfg),
		usage.SplitKey:                  usage.SplitOf(cfg),
		temps.Key:                       temps.ModeOf(cfg),
		settings.ClearPastBackgroundKey: s.Flag(settings.ClearPastBackgroundKey, false),
		settings.TranscriptRowsKey:      s.Flag(settings.TranscriptRowsKey, false),
		settings.RefsNeedGrantKey:       s.Flag(settings.RefsNeedGrantKey, false),
		screen.BlockKey:                 s.Flag(screen.BlockKey, false),
		screen.ViaKey:                   s.Flag(screen.ViaKey, false),
		settings.CompactAtTaskEndKey:    s.Flag(settings.CompactAtTaskEndKey, false),
		settings.CompactNowStopsKey:     s.Flag(settings.CompactNowStopsKey, false),
		settings.NoSilenceReminderKey:   s.Flag(settings.NoSilenceReminderKey, false),
		settings.RestartReclaimedKey:    s.Flag(settings.RestartReclaimedKey, false),
		settings.FreshAfterTaskKey:      s.Flag(settings.FreshAfterTaskKey, false),
		settings.LeanPromptKey:          s.Flag(settings.LeanPromptKey, false),
		worktreepool.AgentsMemoryMaxKey: worktreepool.GB(cfg, worktreepool.AgentsMemoryMaxKey) >> 30,
		worktreepool.RemoveOnSleepKey:   s.Flag(worktreepool.RemoveOnSleepKey, false),
		nodes.BatteryKey:                s.Flag(nodes.BatteryKey, false),
		nodes.BuildAutoKey:              s.Flag(nodes.BuildAutoKey, true),
		settings.ClusterNameKey:         ClusterName(e.DB),
		nodes.ReclaimKey:                s.ConfigSeconds(nodes.ReclaimKey, nodes.ReclaimS),
		usage.NetworkAddressesKey:       hostsSetting(cfg[usage.NetworkAddressesKey]),
		leases.PortRangeKey:             portRangeSetting(cfg),
		team.SubagentModelKey:           subagentModel(s.TextSetting("", team.SubagentModelKey)),
	}
	for _, v := range team.DefaultsVendors {
		out[team.DefaultModelKey(v)], out[team.DefaultEffortKey(v)] = team.NewAgentDefaultsOf(cfg, v)
	}
	return out
}

// subagentModel is the global subagent_model as the screen shows it: inherit when unset or unreadable.
func subagentModel(v string) string {
	if !team.ValidSubagentModel(v) {
		return team.SubagentInherit
	}
	return v
}

// hostsSetting is network_addresses as written: the list of hosts, or nil when unset (the network listener serves -listen).
func hostsSetting(v any) any {
	l, ok := v.([]any)
	if !ok {
		return nil
	}
	out := []any{}
	for _, h := range l {
		if s, ok := h.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// DevMode is whether config turns dev mode on (dev_mode in config.yaml): the daemon restarts itself when its own code changed.
func DevMode(cfg usage.Config) bool { return truthy(cfg["dev_mode"]) }

// handoffPrompt is the handoff prompt as set, or the built-in one it falls back to.
func handoffPrompt(set string) string {
	if set == "" {
		return handoff.AskTemplate
	}
	return set
}

// settingsGet is settings.get: timings, terminal host, listener, trust folders, hooks and every value.
func (e *Env) settingsGet(_ *rpc.Conn, params map[string]any) (any, error) {
	agent, err := e.chatAgent(params, false)
	if err != nil {
		return nil, err
	}
	values := e.settingsValues()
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
		for _, k := range perAgent {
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

// portRangeSetting is port_range as "lo-hi", or nil when unset (a port lease is any free port).
func portRangeSetting(cfg usage.Config) any {
	if lo, hi, ok := leases.PortRange(cfg); ok {
		return fmt.Sprintf("%d-%d", lo, hi)
	}
	return nil
}
