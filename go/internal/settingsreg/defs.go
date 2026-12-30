// Package settingsreg is the one list of every setting: its key, scopes, default, kind, label and group. The screens, hl, the search and Changed/Reset all read it (settings.list); setting.set writes by it.
package settingsreg

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/placement"
	"github.com/handline/handline/go/kit/textsafe"
)

// The scopes a value is kept at. A cluster value is every agent's default; an agent's or a workspace's own beats it.
const (
	Cluster   = "cluster"
	Workspace = "workspace"
	Agent     = "agent"
	Device    = "device"
	Account   = "account"
	Person    = "person"
)

// Where a value is kept.
const (
	storeConfig = "config"    // config.yaml, and the agent's row under the same key
	storeField  = "field"     // an agent's own field (team.Editable), the cluster's in config.yaml under ClusterKey
	storeRule   = "rule"      // workspace_settings: a workspace's, or the machine default as the cluster's
	storeMeta   = "meta"      // the board's meta (cluster_name, update_channel)
	storeWS     = "workspace" // the workspace's own row (workspaces)
	storeNode   = "node"      // the machine's node row (nodes)
	storeAcct   = "account"   // the account's row (accounts)
	storePerson = "person"    // the person's row (people)
)

// Kinds of value. Int has Min and Max; Choice has Choices.
const (
	Bool   = config.Bool
	Int    = "int"
	Choice = config.Choice
	Text   = config.Text
	List   = config.List
	Number = "number" // Int's bounds, with a fraction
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
	// Allowed are the only whole numbers an Int takes, none for any in Min..Max.
	Allowed []int64
	// Default is the built-in value; nil when it follows another setting or is no value.
	Default any
	// Surface is whether the owner's screens show it; the rest stay reachable through hl and an agent.
	Surface bool
	// valueCheck is the check a config value of this kind gets (configValue); "" checks by Kind.
	valueCheck string
	store      string
	conf       config.Key // the config.yaml setting its cluster value is, none for one kept elsewhere
}

// Has is whether d is kept at scope.
func (d Def) Has(scope string) bool { return slices.Contains(d.Scopes, scope) }

// ClusterKey is the config.yaml key of d's cluster value.
func (d Def) ClusterKey() string {
	if d.conf.Name != "" {
		return d.conf.Name
	}
	return d.Key
}

// Store is where d is kept: config, field, rule, meta, app, workspace, node, account or person.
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

// An account's defaults: usage recovery on, not paused, no month cycle.
const recoverOn, pausedOff, cycleOff = true, false, false

// cfg is the setting config.yaml keeps as k.
func cfg(k config.Key, label, group string, scopes []string) Def {
	return Def{Key: k.Name, Label: label, Group: group, Scopes: scopes, Kind: k.Kind, Choices: k.Choices, Default: k.Default, valueCheck: k.Check,
		store: storeConfig, conf: k}
}

// newAgents is the agent field key whose cluster value is k, what a new agent starts with.
func newAgents(key string, k config.Key, label, group string) Def {
	d := cfg(k, label, group, both)
	d.Key, d.store = key, storeField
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

func surface(d Def) Def {
	d.Surface = true
	return d
}

// The phone notifications are the founder's own.
func push(f config.Flag, label string) Def {
	return cfg(f.Key, label, "Notifications", only)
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
	surface(newAgents("model", config.NewModel["claude"].Key, "Model", "Runs on")),
	surface(newAgents("effort", config.NewEffort["claude"].Key, "Effort", "Runs on")),
	ranged(field("context_k", "Context limit", "Cost", Int, int64(team.ContextTokens/1000)), ContextKMin, ContextKMax),
	cfg(config.NewModel["codex"].Key, "Codex model", "Cost", only),
	cfg(config.NewEffort["codex"].Key, "Codex effort", "Cost", only),
	// Review
	surface(rule(team.RuleReviewRequired, "Review needed", "Review", Bool)),
	surface(rule(team.RuleSummaryRequired, "Summary needed", "Review", Bool)),
	rule(team.RuleFoldRequired, "Fold redone commits", "Review", Bool),
	rule(team.RuleLandBy, "Merged by", "Review", Text),
	rule(team.RuleLandCheck, "Merge check", "Review", Text),
	rule(team.RuleScreenCheckBy, "Screen checked by", "Review", Text),
	choice(rule(team.RuleOfficeArrange, "Who else arranges the office", "Town", Choice), team.OfficeArrangers...),
	rule(team.RuleOfficeHang, "Team hangs things in the office", "Town", Bool),
	// Claude Code
	choice(field("mode", "Permission mode", "Claude Code", Choice, team.DefaultMode), team.ModeOrder...),
	choice(rule(team.RuleModeMax, "Highest permission mode", "Claude Code", Choice), team.ModeOrder...),
	rule(team.RuleToolsDeny, "Denied tools", "Claude Code", List),
	choice(field("browser", "Browser", "Claude Code", Choice, "off"), team.BrowserModes...),
	// Sandbox
	field("sandbox", "Sandbox", "Sandbox", Bool, nil),
	field("sandbox_allow", "Sandbox allows", "Sandbox", Text, ""),
	// Compaction
	surface(cfg(config.CompactAtTaskEnd.Key, "Compact at task end", "Compaction", both)),
	// Sessions
	{Key: "session_mode", Label: "Session mode", Group: "Sessions", Scopes: []string{Workspace, Agent}, Kind: Choice, Choices: team.SessionModes,
		Default: "", store: storeField},
	field("repo", "Repository", "Sessions", Text, nil),
	// Accounts
	{Key: AccountSplitKey, Label: "Place agents on the account with room", Group: "Accounts", Scopes: []string{Person}, Kind: Choice,
		Choices: team.AccountSplits, Default: config.SplitManual, store: storePerson},
	cfg(config.UsagePolicy.Key, "Use accounts", "Accounts", only),
	cfg(config.PaceAheadPts.Key, "Weekly run-ahead", "Accounts", only),
	rule(team.RuleAccounts, "Accounts", "Accounts", List),
	// Load
	rule(team.RuleAgentCap, "Agents at once in the workspace", "Load", Int),
	// Cluster
	{Key: db.ClusterNameKey, Label: "Name", Group: "Cluster", Scopes: only, Kind: Text, valueCheck: clusterNameCheck, store: storeMeta},
	cfg(config.NetworkAddresses.Key, "Network addresses", "Cluster", only),
	cfg(config.KeepAwake.Key, "Keep awake", "Cluster", only),
	cfg(config.DevMode.Key, "Dev mode", "Cluster", only),
	cfg(config.SlowWatch.Key, "Watch for slowness", "Cluster", only),
	cfg(config.ReadDeadline.Key, "Read deadline", "Cluster", only),
	// Notifications
	push(config.PushSound, "Sound"),
	// Workspace: how it is drawn
	{Key: "icon", Label: "Icon", Group: "Workspace", Scopes: ws, Kind: Text, Default: "", store: storeWS},
	{Key: "tint", Label: "Tint", Group: "Workspace", Scopes: ws, Kind: Int, Max: team.WorkspaceTints - 1, store: storeWS},
	// Devices: a machine's node row
	Def{Key: "on", Label: "On", Group: "Devices", Scopes: mac, Kind: Bool, Default: true, store: storeNode},
	Def{Key: "cpu_limit_pct", Label: "CPU limit", Group: "Devices", Scopes: mac, Kind: Int, Allowed: placement.CPULimits, store: storeNode},
	Def{Key: "cellular_limit", Label: "Limit on cellular data", Group: "Devices", Scopes: mac, Kind: Bool, Default: true, store: storeNode},
	// Sharing: a machine shared, and heavy runs of the main machine's on shared machines
	cfg(config.Sharing.Key, "Sharing", "Sharing", only),
	Def{Key: ShareKey, Label: "Share", Group: "Sharing", Scopes: mac, Kind: Choice, Choices: ShareChoices, store: storeNode},
	Def{Key: ShareWithKey, Label: "Share with", Group: "Sharing", Scopes: mac, Kind: List, store: storeNode},
	// Account: one account's row
	account("label", "Alias", Text, ""),
	account("recover", "Usage recovery", Bool, recoverOn),
	account("paused", "Paused", Bool, pausedOff),
	account("cycle", "Month cycle", Bool, cycleOff),
	account("cycle_end", "Last day of the cycle", Text, nil),
	ranged(account("plan_fee", "Plan fee", Number, nil), 0, usage.MaxFee),
	// General
	field("look", "Look", "General", Text, nil),
	cfg(config.ProjectsFolder.Key, "New workspace folder", "General", only),
	cfg(config.RecentAsks.Key, "Recent asks", "General", only),
	{Key: UpdateChannelKey, Label: "Update channel", Group: "General", Scopes: only, Kind: Choice, Choices: UpdateChannels, store: storeMeta},
}

// AccountSplitKey is how the agents on a person's accounts are placed (team.AccountSplitOf), kept on their people row and set by that
// person alone; with no value of their own it is manual.
const AccountSplitKey = "account_split"

// ShareKey is whether a machine takes other people's work (heavy runs of the main machine's, and a new task started
// there), kept on its node row and set by its own person; with no value of its own it is ShareOff on every machine. ShareWithKey names the people it is shared with when it is SharePeople: a list of person keys.
const (
	ShareKey     = "share"
	ShareWithKey = "share_with"
)

// The values of share: not shared, shared with the whole team, or with the people share_with names.
const (
	ShareOff    = config.ShareOff
	ShareTeam   = config.ShareTeam
	SharePeople = config.SharePeople
)

// ShareChoices are share's values.
var ShareChoices = []string{ShareOff, ShareTeam, SharePeople}

// UpdateChannelKey is the release channel the team updates from, kept on the board; the master's Mac app follows it, and every other
// Mac's app runs the master's release.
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

// byComment are the settings an owner's comment on an agent's task may approve a proposal of: what an agent's work costs and how things
// are drawn. Every other, an environment variable or a new one too, may decide what a session runs, reads or reaches or what the owner
// is asked, so the owner decides it on the proposal itself.
var byComment = []string{"model", "effort", "context_k", config.NewModel["codex"].Name, config.NewEffort["codex"].Name,
	config.CompactAtTaskEnd.Name, "look", "icon", "tint"}

// ByComment is whether an owner's comment may approve a proposal that changes d.
func (d Def) ByComment() bool { return slices.Contains(byComment, d.Key) }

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
		if d.store == storeConfig || d.store == storeMeta || d.store == storeField && d.conf.Name != "" {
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

// bad is why v is no value of d kept on a workspace's, a machine's or an account's row, "" when it is one.
func (d Def) bad(v any) string {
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
		if n, _ := asInt(v); !slices.Contains(d.Allowed, n) {
			return "cpu_limit_pct is 25, 50, 75 or 90; reset it for no limit"
		}
	case ShareKey:
		if s, _ := v.(string); !slices.Contains(d.Choices, s) {
			return "share is " + orList(d.Choices) + "; reset it for its person's default"
		}
	case ShareWithKey:
		if l, _ := asList(v); !validPersonKeys(l) {
			return "share_with is a list of person keys"
		}
	case AccountSplitKey:
		if s, _ := v.(string); !slices.Contains(d.Choices, s) {
			return "account_split is " + orList(d.Choices)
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
