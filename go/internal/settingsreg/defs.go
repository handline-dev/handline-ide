// Package settingsreg is the one list of every setting: its key, scopes, default, kind, label and group, and which change of it widens
// what an agent may do. The screens, hl, the search and Changed/Reset all read it (settings.list); setting.set writes by it.
package settingsreg

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/housekeeping"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/placement"
	"github.com/handline/handline/go/internal/screen"
	"github.com/handline/handline/go/internal/temps"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/keepawake"
	"github.com/handline/handline/go/scheduler/leases"
	"github.com/handline/handline/go/scheduler/loadgate"
	"github.com/handline/handline/go/scheduler/settings"
	"github.com/handline/handline/go/scheduler/worktreepool"
	"github.com/handline/handline/go/taskboard/handoff"
)

// The scopes a value is kept at. A cluster value is every agent's default; an agent's or a workspace's own beats it.
const (
	Cluster   = "cluster"
	Workspace = "workspace"
	Agent     = "agent"
	Device    = "device"
	Account   = "account"
)

// Where a value is kept.
const (
	storeConfig = "config"    // config.yaml, and the agent's row under the same key
	storeField  = "field"     // an agent's own field (team.Editable), the cluster's in config.yaml under ClusterKey
	storeRule   = "rule"      // workspace_settings: a workspace's, or the machine default as the cluster's
	storeMeta   = "meta"      // the board's meta (cluster_name)
	storeApp    = "app"       // the device's Mac app, as it reports itself (no copy in the daemon)
	storeWS     = "workspace" // the workspace's own row (workspaces)
	storeNode   = "node"      // the machine's node row (nodes)
	storeAcct   = "account"   // the account's row (accounts)
	storeReview = "review"    // the agent's review level at one kind of work (review_levels)
)

// Kinds of value. Int has Min and Max; Choice has Choices, weakest first where Widens is Raise.
const (
	Bool   = "bool"
	Int    = "int"
	Choice = "choice"
	Text   = "text"
	List   = "list"
	Number = "number" // Int's bounds, with a fraction
)

// Widening changes: the one direction of a change that widens an agent's own power, which only the founder's OK lets an agent make.
const (
	Off    = "off"    // true to false
	On     = "on"     // false to true
	Raise  = "raise"  // up Choices or to a higher number, or to no value (no cap)
	Add    = "add"    // a list entry that was not there
	Remove = "remove" // a list entry taken out
	Any    = "any"    // any change
)

// Def is one setting.
type Def struct {
	Key     string
	Label   string
	Group   string
	Scopes  []string
	Kind    string
	Choices []string
	Min     int64
	Max     int64 // 0 is no upper bound
	// Default is the built-in value; nil when it follows another setting or is no value.
	Default any
	Widens  string
	// Surface is whether the owner's screens show it; the rest stay reachable through hl and an agent.
	Surface bool
	// Check is the value check adminwrites applies to a config value of this kind (adminwrites.settingValue); "" checks by Kind.
	Check      string
	store      string
	clusterKey string
}

// Has is whether d is kept at scope.
func (d Def) Has(scope string) bool { return slices.Contains(d.Scopes, scope) }

// ClusterKey is the config.yaml key of d's cluster value.
func (d Def) ClusterKey() string {
	if d.clusterKey != "" {
		return d.clusterKey
	}
	return d.Key
}

// Store is where d is kept: config, field, rule, meta, app, workspace, node, account or review.
func (d Def) Store() string { return d.store }

// StoreAt is where d's value at scope is kept: a workspace's value of an agent field is on the workspace's row.
func (d Def) StoreAt(scope string) string {
	if scope == Workspace && d.store == storeField {
		return storeWS
	}
	return d.store
}

var (
	both  = []string{Cluster, Agent}
	only  = []string{Cluster}
	own   = []string{Agent}
	rules = []string{Cluster, Workspace}
	mac   = []string{Device}
	ws    = []string{Workspace}
	acct  = []string{Account}
)

func account(key, label, kind string, def any) Def {
	return Def{Key: key, Label: label, Group: "Account", Scopes: acct, Kind: kind, Default: def, store: storeAcct}
}

// review is the level at which the founder looks at an agent's finished work of one kind: a level that sends fewer widens.
func review(work, label string) Def {
	return widens(Def{Key: ReviewPrefix + work, Label: label, Group: "Review", Scopes: own, Kind: Choice, Choices: db.Levels,
		Default: db.LevelEvery, store: storeReview}, Raise)
}

// An account's defaults: usage recovery on, not paused, no month cycle.
const recoverOn, pausedOff, cycleOff = true, false, false

// ReviewPrefix starts each review level's key: review.<work>.
const ReviewPrefix = "review."

func cfg(key, label, group string, scopes []string, kind string, def any) Def {
	return Def{Key: key, Label: label, Group: group, Scopes: scopes, Kind: kind, Default: def, store: storeConfig}
}

func num(key, label, group string, scopes []string, min int64, def any) Def {
	d := cfg(key, label, group, scopes, Int, def)
	d.Min = min
	return d
}

func choice(d Def, choices ...string) Def {
	d.Kind, d.Choices = Choice, choices
	return d
}

func ranged(d Def, min, max int64) Def {
	d.Min, d.Max = min, max
	return d
}

func widens(d Def, how string) Def {
	d.Widens = how
	return d
}

// defaultOff is a switch's default when it ships off.
const defaultOff = false

func surface(d Def) Def {
	d.Surface = true
	return d
}

func checked(d Def, check string) Def {
	d.Check = check
	return d
}

// The phone notifications are the founder's own: any change of one takes their OK.
const notifyOn, notifyOff = true, false

func push(key, label string, def bool) Def {
	return widens(cfg(key, label, "Notifications", only, Bool, def), Any)
}

func field(key, label, group string, kind string, def any) Def {
	return Def{Key: key, Label: label, Group: group, Scopes: own, Kind: kind, Default: def, store: storeField}
}

func rule(key, label, group, kind string) Def {
	return Def{Key: key, Label: label, Group: group, Scopes: rules, Kind: kind, store: storeRule}
}

// Defs is every setting, in the order the screens list them.
var Defs = []Def{
	// Cost
	{Key: "model", Label: "Model", Group: "Cost", Scopes: both, Kind: Text, Default: team.DefaultModel, Check: "model", store: storeField, clusterKey: team.DefaultModelKey("claude"), Surface: true},
	{Key: "effort", Label: "Effort", Group: "Cost", Scopes: both, Kind: Choice, Choices: team.ValidEffort, Default: team.DefaultEffort, Check: "effort", store: storeField, clusterKey: team.DefaultEffortKey("claude"), Surface: true},
	ranged(field("context_k", "Context limit", "Cost", Int, int64(team.ContextTokens/1000)), 1, 0),
	checked(cfg(team.DefaultModelKey("codex"), "Codex model", "Cost", only, Text, ""), "model"),
	checked(choice(cfg(team.DefaultEffortKey("codex"), "Codex effort", "Cost", only, Choice, team.DefaultEffort), team.ValidEffort...), "effort"),
	// Review
	surface(widens(cfg(settings.ReviewFlowKey, "Founder reviews finished work", "Review", only, Bool, defaultOff), Off)),
	surface(widens(rule(team.RuleReviewRequired, "Review needed", "Review", Bool), Off)),
	surface(widens(rule(team.RuleSummaryRequired, "Summary needed", "Review", Bool), Off)),
	num(team.ScreenFixLinesKey, "Lines a screen fix may change", "Review", both, 0, int64(team.ScreenFixLines)),
	rule(team.RuleLandBy, "Land by", "Review", Text),
	widens(rule(team.RuleLandCheck, "Land check", "Review", Text), Any),
	// No office_arrange is the narrowest (only the founder), so any change of either widens.
	widens(choice(rule(team.RuleOfficeArrange, "Who else arranges the office", "Town", Choice), team.OfficeArrangers...), Any),
	widens(rule(team.RuleOfficeHang, "Team hangs things in the office", "Town", Bool), Any),
	num(team.LandedDeadlineKey, "Watch a pull request for", "Review", only, 1, int64(team.LandedDeadlineS)),
	review(db.WorkContract, "Contract and data work looked at"),
	review(db.WorkScreen, "Screen work looked at"),
	review(db.WorkDaemon, "Daemon work looked at"),
	review(db.WorkDocs, "Docs work looked at"),
	// Screen capture
	surface(widens(cfg(screen.BlockKey, "Block captures", "Screen capture", both, Bool, defaultOff), Off)),
	surface(cfg(screen.ViaKey, "Captures go through Handline", "Screen capture", only, Bool, defaultOff)),
	// Claude Code
	widens(choice(field("mode", "Permission mode", "Claude Code", Choice, team.DefaultMode), team.ModeOrder...), Raise),
	widens(choice(rule(team.RuleModeMax, "Highest permission mode", "Claude Code", Choice), team.ModeOrder...), Raise),
	widens(rule(team.RuleToolsDeny, "Denied tools", "Claude Code", List), Remove),
	widens(choice(field("browser", "Browser", "Claude Code", Choice, "off"), team.BrowserModes...), Raise),
	cfg(settings.NoSilenceReminderKey, "No reminder to speak", "Claude Code", both, Bool, false),
	cfg(settings.LeanPromptKey, "Lean prompt", "Claude Code", both, Bool, false),
	// Sandbox
	widens(field("sandbox", "Sandbox", "Sandbox", Bool, nil), Off),
	widens(field("sandbox_allow", "Sandbox allows", "Sandbox", Text, ""), Add),
	// Compaction
	surface(cfg(settings.CompactAtTaskEndKey, "Compact at task end", "Compaction", both, Bool, defaultOff)),
	cfg(settings.CompactNowStopsKey, "Compact now stops the turn", "Compaction", both, Bool, false),
	cfg(settings.FreshAfterTaskKey, "Fresh session after a task", "Compaction", both, Bool, false),
	cfg(settings.ClearPastBackgroundKey, "Clear past background work", "Compaction", only, Bool, false),
	{Key: "handoff_note", Label: "Handoff note", Group: "Compaction", Scopes: both, Kind: Bool, Default: true, store: storeField, clusterKey: "handoff_note"},
	checked(cfg(handoff.PromptKey, "Handoff prompt", "Compaction", both, Text, handoff.AskTemplate), "line"),
	// Sessions
	num("park_timeout_s", "Idle close", "Sessions", both, 0, int64(states.IdleCloseS)),
	cfg("ignore_cache_expiry", "Resume past cache expiry", "Sessions", both, Bool, false),
	num("bg_notice_s", "Background work notice", "Sessions", both, 1, nil),
	num("bg_grace_s", "Background work grace", "Sessions", both, 1, int64(settings.BgGraceS)),
	num("bg_check_s", "Background work check", "Sessions", both, 1, int64(settings.BgCheckS)),
	num("notice_digest_s", "Notice digest", "Sessions", both, 1, int64(settings.NoticeDigestS)),
	num(settings.MoveBackgroundWaitKey, "Move waits on background work", "Sessions", both, 0, int64(0)),
	{Key: "session_mode", Label: "Session mode", Group: "Sessions", Scopes: []string{Workspace, Agent}, Kind: Choice, Choices: team.SessionModes,
		Default: "", store: storeField},
	choice(field("weight", "Weight", "Sessions", Choice, "light"), team.Weights...),
	widens(field("repo", "Repository", "Sessions", Text, nil), Any),
	// Accounts
	choice(cfg(usage.SplitKey, "Account split", "Accounts", both, Choice, usage.SplitAuto), usage.SplitAuto, usage.SplitManual),
	ranged(cfg(usage.MoveBeforeKey, "Move before", "Accounts", only, Int, int64(usage.MoveBeforeDefault)), 0, 100),
	ranged(cfg(usage.PaceTargetKey, "Pace target", "Accounts", only, Int, int64(usage.DefaultPaceTarget)), 50, 100),
	ranged(cfg(usage.PaceBurstKey, "Pace burst", "Accounts", only, Int, int64(usage.DefaultPaceBurst)), 0, 50),
	cfg(usage.SubagentGuardKey, "Subagent pace guard", "Accounts", only, Bool, false),
	widens(rule(team.RuleAccounts, "Accounts", "Accounts", List), Add),
	// Load
	num(loadgate.AgentCapKey, "Agents at once", "Load", only, 0, int64(0)),
	num(loadgate.LoadPctKey, "Load per core", "Load", only, 0, int64(0)),
	ranged(cfg(loadgate.RAMFreePctKey, "Least free memory", "Load", only, Int, int64(0)), 0, 100),
	num(loadgate.DiskFreeGBKey, "Least free disk", "Load", only, 0, int64(0)),
	num(worktreepool.AgentsMemoryMaxKey, "Agents' memory", "Load", only, 0, int64(0)),
	rule(team.RuleAgentCap, "Agents at once in the workspace", "Load", Int),
	choice(cfg(temps.Key, "Seats", "Load", only, Choice, temps.Auto), temps.Auto, temps.Manual),
	// Cluster
	{Key: settings.ClusterNameKey, Label: "Name", Group: "Cluster", Scopes: only, Kind: Text, Check: "cluster name", store: storeMeta},
	cfg(nodes.BuildAutoKey, "Update lent machines", "Cluster", only, Bool, true),
	cfg(nodes.BatteryKey, "Battery switch", "Cluster", only, Bool, false),
	num(nodes.ReclaimKey, "Take back sessions after", "Cluster", only, 1, int64(nodes.ReclaimS)),
	checked(cfg(usage.NetworkAddressesKey, "Network addresses", "Cluster", only, List, nil), "hosts"),
	checked(cfg(leases.PortRangeKey, "Port range", "Cluster", only, Text, nil), "lo-hi"),
	choice(cfg(keepawake.Key, "Keep awake", "Cluster", only, Choice, keepawake.Off), keepawake.Off, keepawake.On, keepawake.Working),
	choice(cfg(housekeeping.OrphansKey, "Reap orphans", "Cluster", only, Choice, housekeeping.OrphansDry), housekeeping.OrphansDry, housekeeping.OrphansOn, housekeeping.OrphansOff),
	cfg(worktreepool.RemoveOnSleepKey, "Remove worktree on sleep", "Cluster", only, Bool, false),
	cfg("dev_mode", "Dev mode", "Cluster", only, Bool, false),
	// Tasks
	cfg(settings.BlockerAlarmKey, "Blocker alarm", "Tasks", only, Bool, false),
	num(settings.BlockerAlarmHoldKey, "Tell the holder after", "Tasks", only, 1, int64(settings.BlockerAlarmHoldS)),
	num(settings.BlockerAlarmOpenerKey, "Tell the opener after", "Tasks", only, 1, int64(settings.BlockerAlarmOpenerS)),
	num(settings.CostAskTimesKey, "Ask why past times usual cost", "Tasks", both, 0, int64(0)),
	// Chat
	cfg(settings.TranscriptRowsKey, "Keep transcript rows", "Chat", only, Bool, false),
	widens(cfg(settings.RefsNeedGrantKey, "Refs need access", "Chat", only, Bool, false), Off),
	num("input_hold_idle_s", "Input hold", "Chat", only, 1, int64(600)),
	// Notifications: one switch per notice kind (reads.NoticeKinds)
	push("push_allow", "Allow", notifyOn),
	push("push_decide", "Decide", notifyOn),
	push("push_review", "Review", notifyOn),
	push("push_done", "Done", notifyOn),
	push("push_by_hand", "Do by hand", notifyOn),
	push("push_prompt_asked", "Agent asks", notifyOn),
	push("push_task_done", "Task done", notifyOn),
	push("push_stall", "Agent stalls", notifyOn),
	push("push_account_out", "Account out", notifyOn),
	push("push_only_away", "Only when away", notifyOff),
	push("push_sound", "Sound", notifyOn),
	// Workspace: how it is drawn
	{Key: "icon", Label: "Icon", Group: "Workspace", Scopes: ws, Kind: Text, Default: "", store: storeWS},
	{Key: "tint", Label: "Tint", Group: "Workspace", Scopes: ws, Kind: Int, Max: team.WorkspaceTints - 1, store: storeWS},
	// Devices: a machine's node row
	widens(Def{Key: "on", Label: "On", Group: "Devices", Scopes: mac, Kind: Bool, Default: true, store: storeNode}, On),
	widens(Def{Key: "cpu_limit_pct", Label: "CPU limit", Group: "Devices", Scopes: mac, Kind: Int, store: storeNode}, Raise),
	// Account: one account's row
	account("label", "Alias", Text, ""),
	account("recover", "Usage recovery", Bool, recoverOn),
	widens(account("paused", "Paused", Bool, pausedOff), Off),
	account("cycle", "Month cycle", Bool, cycleOff),
	account("cycle_end", "Last day of the cycle", Text, nil),
	ranged(account("plan_fee", "Plan fee", Number, nil), 0, usage.MaxFee),
	// General
	ranged(field("look", "Look", "General", Int, nil), 0, rpc.Looks-1),
	ranged(cfg(UndoKey, "Undo", "General", only, Int, int64(UndoS)), 0, UndoMax),
	checked(cfg(team.ProjectsKey, "New project folder", "General", only, Text, nil), "folder"),
	{Key: UpdateChannelKey, Label: "Update channel", Group: "General", Scopes: mac, Kind: Choice, Choices: UpdateChannels, store: storeApp},
}

// UndoKey is how long a press can be taken back before it is sent, in seconds (0 sends at once), UndoS by default, at most UndoMax.
const (
	UndoKey = "undo_s"
	UndoS   = 5
	UndoMax = 30
)

// UpdateChannelKey is the release channel the master's Mac app updates from, as that app keeps and reports it; its default is the
// build's own. Every other Mac's app runs the master's release, so has none.
const UpdateChannelKey = "update_channel"

// UpdateChannels are the Mac app's release channels.
var UpdateChannels = []string{"stable", "nightly", "canary"}

// Lookup is the setting key names: one of Defs, or an environment variable (env.<NAME>).
func Lookup(key string) (Def, bool) {
	for _, d := range Defs {
		if d.Key == key {
			return d, true
		}
	}
	return envDef(key)
}

// AgentConfigKeys are the config settings an agent's row may override, by key.
func AgentConfigKeys() []string {
	var out []string
	for _, d := range Defs {
		if d.store == storeConfig && d.Has(Agent) {
			out = append(out, d.Key)
		}
	}
	return out
}

// ConfigKeys are the settings config.yaml keeps globally, by their config.yaml key, the cluster's name with them (SettingsSet writes
// it to the board).
func ConfigKeys() []Def {
	var out []Def
	for _, d := range Defs {
		if d.store == storeConfig || d.store == storeMeta || d.store == storeField && d.clusterKey != "" {
			out = append(out, d)
		}
	}
	return out
}

// KindOK is whether v is a value of d's kind as JSON carries it: a bool, a whole number, a string (text or choice) or a list of strings.
func (d Def) KindOK(v any) bool {
	switch d.Kind {
	case Bool:
		_, ok := v.(bool)
		return ok
	case Int:
		_, ok := asInt(v)
		return ok
	case Number:
		_, ok := asFloat(v)
		return ok
	case List:
		_, ok := asList(v)
		return ok
	}
	_, ok := v.(string)
	return ok
}

// Bad is why v is no value of d where its writer does not check it (a workspace's, a machine's or an account's row, a review level), ""
// when it is one.
func (d Def) Bad(v any) string {
	switch d.Key {
	case "icon":
		if s, _ := v.(string); !team.ValidWorkspaceIcon(s) {
			return fmt.Sprintf("icon is a name of lowercase letters, digits and -, up to 32, a png, jpeg or webp data URL up to %d bytes, or \"\" for its letter", team.WorkspaceImageMax)
		}
	case "tint":
		if n, _ := asInt(v); n < d.Min || n > d.Max {
			return fmt.Sprintf("tint is a whole number from %d to %d", d.Min, d.Max)
		}
	case "session_mode":
		if s, _ := v.(string); !slices.Contains(d.Choices, s) {
			return "session_mode is one of " + strings.Join(d.Choices, ", ")
		}
	case "cpu_limit_pct":
		if n, _ := asInt(v); !slices.Contains(placement.CPULimits, n) {
			return "cpu_limit_pct is 25, 50 or 75; reset it for no limit"
		}
	case "label":
		if s, _ := v.(string); textsafe.HasUnsafe(strings.TrimSpace(s)) || len([]rune(strings.TrimSpace(s))) > LabelMax {
			return fmt.Sprintf("label is one plain line of at most %d characters", LabelMax)
		}
	case "cycle_end":
		if s, _ := v.(string); !validDay(s) {
			return "cycle_end is a date as YYYY-MM-DD; reset it for none"
		}
	case "plan_fee":
		if f, _ := asFloat(v); !(f >= 0 && f <= float64(usage.MaxFee)) {
			return fmt.Sprintf("plan_fee is a monthly fee in US dollars from 0 to %d; reset it for the plan's own", usage.MaxFee)
		}
	case ReviewPrefix + db.WorkContract:
		if v != db.LevelEvery {
			return "contract and data work is always looked at: its level stays every"
		}
	}
	if strings.HasPrefix(d.Key, ReviewPrefix) {
		if s, _ := v.(string); !slices.Contains(d.Choices, s) {
			return d.Key + " is one of " + strings.Join(d.Choices, ", ")
		}
	}
	return ""
}

// LabelMax is the most characters an account's alias has.
const LabelMax = 40

func validDay(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

// asFloat is a number as JSON carries it.
func asFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case float64:
		return n, true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}
