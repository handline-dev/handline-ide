package lifecycle

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	cli "github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/agentctl/agentstart"
	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/lessons"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/version"
	"github.com/handline/handline/go/protocol/sessiontoken"
	"github.com/handline/handline/go/scheduler/sysres"
	"github.com/handline/handline/go/scheduler/worktreepaths"
	"github.com/handline/handline/go/taskboard/handoff"
)

// DisallowedTools is the tools a session may not use. Work for another agent goes through `hl task new`, where the bridge can see it:
// SendMessage reaches another agent's own session directly, bypassing the bridge. A subagent (Agent) is allowed for research or review
// inside the session's own task; the PreToolUse guard records it and refuses it as the usage policy says (usage.Env.StartSubagent). ScheduleWakeup and CronCreate: a self-scheduled wakeup survives the park's /clear and fires into a session at the usage
// wall, and Handline types the answer into the session when it comes, so nothing an agent schedules is needed. Build and the launch record name
// the same tools, or a change to one reads as a launch that never drifted to the other.
const DisallowedTools = "SendMessage,ScheduleWakeup,CronCreate"

// AccountStatus is the usage status of one account, as launch uses it. A nil trusted figure is one nothing can name.
type AccountStatus struct {
	Exists, Stale             bool
	AgeS                      *float64
	ShortTrusted, LongTrusted *int
	ShortLabel, LongLabel     string
	ShortReset, LongReset     int64 // 0: none
	// Unmetered: its vendor reports no usage, so no room can be read; it takes only the agents pinned to it.
	Unmetered bool
	// Paused: the founder paused it; it takes no agent, pinned or not.
	Paused bool
	// WeekLine is the percent of its week at which agents move off it (states.WeekLine).
	WeekLine int
}

// UsagePort is the accounts' usage status and load as launch reads them.
type UsagePort interface {
	Read(acct string) AccountStatus
	// ReadAs is Read as it applies to agent: a weekly window the account keeps for agent's model family, when fuller, as its longest.
	ReadAs(acct, agent string) AccountStatus
	// Wall is the window the account is at its limit in for agent (usage.AccountStatus.AtWall), nil when it is not.
	Wall(acct, agent string) *usage.Wall
	// PickAccount is the best of the candidates for agent (bootstrap: a never-run account is a real place to go; live refresh: this is
	// the one caller about to place an agent, so a carried or idle-floored candidate is asked fresh); "" when none.
	PickAccount(candidates []string, agent string) string
	// PickBeside is PickAccount for one more session like agent's beside the one it has: agent's own load counts.
	PickBeside(candidates []string, agent string) string
	// OverPace is why the usage policy starts no extra hands on any of the accounts (usage.Env.OverPace), "" when it does.
	OverPace(accts []string) string
	// PickReasons is each candidate's line in the same pick, asked without a live refresh: why it was refused, or where it ranks.
	PickReasons(candidates []string, agent string) []usage.Reason
	// NotFor is whether the account is another vendor's than vendor.
	NotFor(acct, vendor string) bool
	// Admit is verdict.Admit's Fits tier for the account: nothing known says it is a bad place to start. A stale or missing reading
	// is the account nobody has run on lately, and the session about to start is the only thing that writes a fresh one.
	Admit(acct, agent, vendor, model string) verdict.Admission
	// Standing is where the account stands for agent's start (usage.Standing): its week gap and its runway.
	Standing(acct, agent string) usage.Standing
	// ManualSplit is whether the person whose accounts agent runs on keeps their agents where they are (account_split manual, or none
	// of their own): the daemon places and moves none of them; each stays on its account and waits at its wall.
	ManualSplit(agent string) bool
	// Label is the account's name as a person sees it, the key when it has none.
	Label(acct string) string
	// Headroom is what the account's weekly bucket still holds as a share of the week's quota, ok false when the pace cannot be read. The
	// larger, the slower-paced.
	Headroom(acct string) (float64, bool)
	// StartFit is the pick's test of the account for agent's start: why it is not a first choice, "" when it is.
	StartFit(acct, agent string) (unfit string)
	// MidTurn is every agent mid-turn on any account, agent left out: one counts from its wake_reserved event until its Stop; nil when it cannot be read.
	MidTurn(q db.Q, agent string) []string
}

// AccountsPort is the team's accounts as launch uses them.
type AccountsPort interface {
	MayStart(acct string) bool
	LoginCommand(acct string) (string, error)
	// EnvFrom is the environment of a session of agent on acct, starting from base: the caller's.
	EnvFrom(base map[string]string, acct, agent string) map[string]string
}

// VendorsPort is vendors/ as launch uses it.
type VendorsPort interface {
	ForAgent(agent string) (cli.Agent, error)
	AgentVendor(agent string) string
	AccountVendor(acct string) string
	ConfigDir(acct string) string
}

// LaunchPorts are the other groups' calls launch makes.
type LaunchPorts struct {
	Usage    UsagePort
	Accounts AccountsPort
	Vendors  VendorsPort
	// AccountStalled is whether the board has an account-wide stall, also enforced for runner starts.
	AccountStalled func(acct string) bool
	// AccountReading is which account an agent's usage is landing on, and whether that is recorded, reported or assumed.
	AccountReading func(q db.Q, agent string) (account, source string, ok bool)
	// CurrentAccount is the account recorded for the agent.
	CurrentAccount func(q db.Q, agent string) string
	// WaitingFor is whether anything is waiting to be told to the agent.
	WaitingFor func(q db.Q, agent string) bool
	// TeamRules is the rules of each team the agent is in (team.Rules): its rules text and its kept rules.
	TeamRules func(agent string) []string
	// Held is the agent's workspace's tools_deny and mode_max; nil: none.
	Held func(agent string) team.Held
	// Routing is the roster; nil when there is none.
	Routing func() *team.Team
	// PaneAgent is the agent the daemon stamped the pane with ("" for a pane it did not open for an agent); nil: no pane is stamped.
	PaneAgent func(handle string) string
	// PanePid is the pid of the process the pane runs, 0 when that cannot be told; nil: no pane's process is known.
	PanePid func(handle string) int
	// Warn is told why something about the agent's launch could not be read or made; nil drops it.
	Warn func(agent, why string)
	// OwnLogins is whether each account may start on this machine by its login, as last looked at: StartsOn is asked of every agent at
	// once, and a login is a program run to read. nil, or a nil answer, asks each now, as a launch does.
	OwnLogins func() map[string]bool
	// FolderMissing is whether folder, one of agent's workspace, is not on the machine of agent's project (worktreepool.Pool.Missing);
	// nil leaves every folder in the session.
	FolderMissing func(agent, folder string) bool
	// Devices is the runners agents run on; nil is this machine alone.
	Devices DevicesPort
}

// DevicesPort is the runners as launch sees them (go/internal/nodes): an agent on one starts on the board's accounts logged in there.
type DevicesPort interface {
	// DeviceOf is the runner agent's session runs on, or opens on next, "" for this machine.
	DeviceOf(agent string) string
	// Accounts is, by board account, the config dir of each logged in on node, in this machine's home's terms; nil while that
	// is not known, node not heard from since this daemon started.
	Accounts(node string) map[string]string
	// Models is, by board account, every model that account can run on node; one whose list is not known there is left out.
	Models(node string) map[string][]string
	// GitHub is each person connected to GitHub on node, as its heartbeat names them.
}

// Refusal is a launch that must not go ahead, in words for the person at the terminal.
type Refusal struct {
	Msg       string
	noAccount bool
}

func (r *Refusal) Error() string { return r.Msg }

func refuse(format string, a ...any) *Refusal { return &Refusal{Msg: fmt.Sprintf(format, a...)} }

// Launcher is hl launch, the execution layer. The launcher wrapper sets the account's config directory in the
// environment before the vendor's binary starts, which the host preserves across hibernation and restore.
type Launcher struct {
	Q      db.Q
	Home   string
	Roster *team.Roster
	Ports  LaunchPorts
	Now    func() time.Time
	// Tokens is the session proof and key store; Build refuses without it.
	Tokens *sessiontoken.Tokens
	// FounderTyped says the founder's words are typed at agent (supervisor.Env.FounderTyped); nil is never.
	FounderTyped func(agent string) bool
	// HookWorktree, when set, gives the worktree a session on this machine opens in the hooks that tell the daemon of each commit
	// (hl is the executable they call); a worktree whose commits could not be told of is not opened.
	HookWorktree func(cwd, hl string) error

	// placeMu makes choosing an account and holding its slot (wake_reserved) one step: a launch's choice (Build), a wake's fresh or
	// cold choice, and the slot of a move or a warm resume, asked again under it (wake.go). Taken after the agent's lock and the terminal lock, never before them; nothing under it makes a
	// network call or waits, and the only locks it takes are the runners' (DevicesPort: placement's, then the registry's), which take none of the lifecycle's.
	placeMu sync.Mutex
	logouts logoutHolds
}

// Reading is the launcher for a read that asks about many agents in a row (agents.list): the same answers, the usage loads read once for
// all of them. It holds no placement lock and is not for starting anything.
func (l *Launcher) Reading() *Launcher {
	u, ok := l.Ports.Usage.(*UsageAdapter)
	if !ok {
		return l
	}
	r := &Launcher{Q: l.Q, Home: l.Home, Roster: l.Roster, Ports: l.Ports, Now: l.Now, Tokens: l.Tokens, FounderTyped: l.FounderTyped, HookWorktree: l.HookWorktree}
	r.Ports.Usage = u.Scoped()
	return r
}

// machine is the machine an account is chosen on: a runner (node) with the config dir of each board account logged in there, or this
// machine (node ""). logins, when set, is which accounts may start on this machine, read before; else each is asked now.
type machine struct {
	node   string
	dirs   map[string]string
	logins map[string]bool
	models map[string][]string
}

// machineOf is the machine agent's session runs on or opens on next.
func (l *Launcher) machineOf(agent string) machine {
	if l.Ports.Devices == nil {
		return machine{}
	}
	return l.machineAt(l.Ports.Devices.DeviceOf(agent))
}

// machineAt is node, "" for this machine.
func (l *Launcher) machineAt(node string) machine {
	if node == "" || l.Ports.Devices == nil {
		return machine{node: node}
	}
	return machine{node: node, dirs: l.Ports.Devices.Accounts(node), models: l.Ports.Devices.Models(node)}
}

// Placing takes placeMu; the returned func lets it go.
func (l *Launcher) Placing() func() {
	l.placeMu.Lock()
	return l.placeMu.Unlock
}

func (l *Launcher) warn(agent, format string, a ...any) {
	if l.Ports.Warn != nil {
		l.Ports.Warn(agent, fmt.Sprintf(format, a...))
	}
}

func (l *Launcher) now() time.Time {
	if l.Now != nil {
		return l.Now()
	}
	return time.Now()
}

// StartsOn is whether the launch could choose an account for agent on node ("" is this machine), room aside: its pin or held account
// when it has one, else any it may start on there (its vendor's, allowed, logged in there, not paused). A runner's starts and what
// node.status says stops agents on a machine read it. With none, off is what keeps the account nearest to starting there from it, the zero
// one when no account of its vendor is logged in there.
func (l *Launcher) StartsOn(agent, node string) (ok bool, off team.AccountOff) {
	if node != "" && l.Ports.Devices == nil {
		return false, team.AccountOff{}
	}
	m := l.machineAt(node)
	if node == "" && l.Ports.OwnLogins != nil {
		m.logins = l.Ports.OwnLogins()
	}
	if pin := l.heldTo(m, agent, ForTheDaemon); pin != "" {
		if out := l.usableWhy(m, agent, pin); out != "" {
			cause := l.pinCause(m, agent, pin)
			off := team.AccountOff{Cause: cause, Why: l.heldWhy(agent, pin, out), Account: pin}
			if cause == team.OffNoModel {
				off.Model = l.missingModel(m, agent, "", pin)
			}
			return false, off
		}
		return true, team.AccountOff{}
	}
	vendor := l.Ports.Vendors.AgentVendor(agent)
	for _, a := range l.mayStartOn(m, agent) { // usableWhy of each would ask mayStartOn again
		if l.Ports.Vendors.AccountVendor(a) == vendor && !l.Ports.Usage.Read(a).Paused {
			return true, team.AccountOff{}
		}
	}
	return false, l.nearest(m, agent, vendor)
}

// pinCause is the cause of usableWhy's answer for pin, the account agent is pinned to and cannot run on, judged in the same order; "" for
// another tool's account and one not logged in on m.
func (l *Launcher) pinCause(m machine, agent, pin string) string {
	allowed, _ := l.accountsRule(agent)
	refused := l.modelRefused(agent)
	switch {
	case l.Ports.Vendors.AccountVendor(pin) != l.Ports.Vendors.AgentVendor(agent):
		return ""
	case l.othersAccounts(agent)[pin]:
		return team.OffOtherPerson
	case isRefused(refused, pin):
		return team.OffNoCredits
	case allowed != nil && !slices.Contains(allowed, pin):
		return team.OffRule
	case l.missingModel(m, agent, "", pin) != "":
		return team.OffNoModel
	case !slices.Contains(l.mayStartOn(m, agent), pin):
		return ""
	}
	return team.OffPinnedPaused
}

// nearest is, of vendor's accounts logged in on m when agent may start on none, the one a person frees with the least, and what keeps agent
// off it: paused, then its model's credits, then the workspace's rule, then being another person's.
func (l *Launcher) nearest(m machine, agent, vendor string) (off team.AccountOff) {
	allowed, _ := l.accountsRule(agent)
	refused := l.modelRefused(agent)
	others := l.othersAccounts(agent)
	best := math.MaxInt
	for _, a := range paths.ListAccounts(l.Home) {
		if l.Ports.Vendors.AccountVendor(a) != vendor || !l.loggedInOn(m, a) {
			continue
		}
		rank, cause, out, model := 0, team.OffPaused, "Paused", ""
		switch {
		case others[a]:
			rank, cause, out = 3, team.OffOtherPerson, "Another person's account"
		case allowed != nil && !slices.Contains(allowed, a):
			rank, cause, out = 2, team.OffRule, "Not in the workspace's accounts rule"
		case isRefused(refused, a):
			rank, cause, out = 1, team.OffNoCredits, "No usage credits for the model"
		case l.missingModel(m, agent, "", a) != "":
			model = l.missingModel(m, agent, "", a)
			rank, cause, out = 1, team.OffNoModel, model+" is not available there"
		}
		if rank < best {
			best, off = rank, team.AccountOff{Cause: cause, Why: out + ": " + l.Ports.Usage.Label(a), Account: a, Model: model}
		}
	}
	return off
}

// loggedInOn is whether acct is logged in on m, the one machine of team.Logins a start asks: on a runner, its heartbeat names the login
// good; here, nothing says it is not (Accounts.MayStart). An account added since this machine was last looked at is read now.
func (l *Launcher) loggedInOn(m machine, acct string) bool {
	if l.loggingOut(m.node, acct) {
		return false
	}
	if m.node != "" {
		return m.dirs[acct] != "" && (l.Ports.AccountStalled == nil || !l.Ports.AccountStalled(acct))
	}
	if in, looked := m.logins[acct]; looked {
		return in
	}
	return l.Ports.Accounts.MayStart(acct)
}

// SignedOut is the sign-in a launch of agent on acct waits for, "" when acct is not known to be logged out where the agent runs.
func (l *Launcher) SignedOut(agent, acct string) string {
	m := l.machineOf(agent)
	if acct == "" || l.loggedInOn(m, acct) {
		return ""
	}
	return fmt.Sprintf("%s is not logged in%s - sign in to it on the AI accounts page", l.Ports.Usage.Label(acct), l.onRunner(m.node))
}

func (l *Launcher) mayStartOn(m machine, agent string) []string { return l.mayStartOnAs(m, agent, "") }

// mayStartOnAs is mayStartOn of agent running model, "" for its own.
func (l *Launcher) mayStartOnAs(m machine, agent, model string, was ...*RunsAs) []string {
	allowed, _ := l.accountsRule(agent)
	refused := l.modelRefusedAs(agent, model)
	others := l.othersAccounts(agent)
	var out []string
	for _, a := range paths.ListAccounts(l.Home) {
		if l.loggedInOn(m, a) && (allowed == nil || slices.Contains(allowed, a)) && !isRefused(refused, a) && !others[a] &&
			l.missingModel(m, agent, model, a, was...) == "" {
			out = append(out, a)
		}
	}
	return out
}

// ModelRefusal is why no account agent may use here can run its configured model, "" when one can or the model is not what stops it (a
// login or a limit is not).
func (l *Launcher) ModelRefusal(agent string) string {
	m := l.machineOf(agent)
	tool := l.Ports.Vendors.AgentVendor(agent)
	pin := l.PinOf(agent)
	ours := func(a string) bool { return l.Ports.Vendors.AccountVendor(a) == tool && (pin == "" || a == pin) }
	if slices.ContainsFunc(l.mayStartOn(m, agent), ours) {
		return ""
	}
	refused := l.modelRefused(agent)
	others := l.othersAccounts(agent)
	allowed, _ := l.accountsRule(agent)
	for _, a := range paths.ListAccounts(l.Home) {
		if !ours(a) || others[a] || allowed != nil && !slices.Contains(allowed, a) || !l.loggedInOn(m, a) {
			continue
		}
		if missing := l.missingModel(m, agent, "", a); missing != "" {
			return l.Ports.Usage.Label(a) + " does not have " + missing + l.onRunner(m.node)
		}
		if why, out := refused[a]; out {
			return l.Ports.Usage.Label(a) + " " + why.Words()
		}
	}
	return ""
}

// missingModel is agent's model (model, "" for its own) when m's list of account acct is known and does not hold it, "" otherwise: a
// list not read says nothing. Only an account of the model's own tool is judged.
func (l *Launcher) missingModel(m machine, agent, model, acct string, was ...*RunsAs) string {
	held := m.models[acct]
	if m.node == "" {
		held = team.HeldModels(l.Home, acct)
	}
	if len(held) == 0 || l.Ports.Vendors.AccountVendor(acct) != l.vendorAs(agent, model, was...) {
		return ""
	}
	if model == "" {
		if len(was) != 0 && was[0] != nil {
			model = was[0].Model
		} else {
			var err error
			if model, err = l.Roster.Model(agent); err != nil {
				l.warn(agent, "its model was not read: %v", err)
			}
		}
	}
	id, _, _ := strings.Cut(strings.TrimSpace(model), "[")
	if id == "" || slices.Contains(held, id) {
		return ""
	}
	return id
}

// UsableTools is the tools (vendors) agent may move to: each with an account it could run on whatever its tool and model, logged in and
// allowed to start on its machine, added by its owner, named by its workspace's accounts rule when one is on, and not paused. Its own
// tool comes first.
func (l *Launcher) UsableTools(agent string) []string {
	m := l.machineOf(agent)
	allowed, _ := l.accountsRule(agent)
	others := l.othersAccounts(agent)
	own := l.Ports.Vendors.AgentVendor(agent)
	out := []string{}
	for _, a := range paths.ListAccounts(l.Home) {
		v := l.Ports.Vendors.AccountVendor(a)
		if !l.loggedInOn(m, a) || others[a] || allowed != nil && !slices.Contains(allowed, a) || l.Ports.Usage.Read(a).Paused || slices.Contains(out, v) {
			continue
		}
		out = append(out, v)
	}
	slices.SortStableFunc(out, func(a, b string) int {
		switch {
		case a == own:
			return -1
		case b == own:
			return 1
		}
		return 0
	})
	return out
}

// accountsRule is the accounts agent's workspace lets it run on and the rule that says so, nil when no accounts rule is on.
func (l *Launcher) accountsRule(agent string) ([]string, *team.KeptRule) {
	r, _ := l.rule(l.Q, agent, team.RuleAccounts)
	if r == nil {
		return nil, nil
	}
	return r.Value.([]string), r
}

// modelRefused is the accounts that cannot run agent's model without usage credits, and why each. One that cannot be read is none.
func (l *Launcher) modelRefused(agent string) map[string]team.Refusal {
	accts, err := team.RefusedAccounts(l.Q, l.Roster, agent)
	if err != nil {
		l.warn(agent, "model refusals not read: %v", err)
	}
	return accts
}

// modelRefusedAs is modelRefused of agent running model, "" for its own.
func (l *Launcher) modelRefusedAs(agent, model string) map[string]team.Refusal {
	if model == "" {
		return l.modelRefused(agent)
	}
	accts, err := team.RefusedAccountsFor(l.Q, l.Home, model)
	if err != nil {
		l.warn(agent, "model refusals of %s not read: %v", model, err)
	}
	return accts
}

// vendorAs is the tool agent runs on model, its own for "".
func (l *Launcher) vendorAs(agent, model string, was ...*RunsAs) string {
	own := l.Ports.Vendors.AgentVendor(agent)
	if len(was) != 0 && was[0] != nil {
		own = was[0].Vendor
	}
	if model == "" {
		return own
	}
	vendor, _, _ := team.ModelTool(team.ToolModels(l.Home), own, model)
	return vendor
}

func isRefused(refused map[string]team.Refusal, acct string) bool {
	_, ok := refused[acct]
	return ok
}

// othersAccounts is the accounts another person added, which agent never runs on. When whose they are cannot be read, every account
// counts as another's: an account is never spent for someone it is not known to belong to.
func (l *Launcher) othersAccounts(agent string) map[string]bool {
	accts, err := team.OthersAccounts(l.Q, agent)
	if err != nil {
		l.warn(agent, "account owners not read, so it starts on none: %v", err)
		accts = map[string]bool{}
		for _, a := range paths.ListAccounts(l.Home) {
			accts[a] = true
		}
	}
	return accts
}

// leftOut is how acct is another tool's, another person's, how agent's workspace's accounts rule leaves it out, or that it cannot run
// agent's model; "" when none or acct is "". Another tool's account is left out so no session is resumed across tools: after a tool
// change the session on the old tool's account is not followed.
func (l *Launcher) leftOut(agent, acct string) string { return l.leftOutAs(agent, "", acct) }

// leftOutAs is leftOut of agent running model, "" for its own.
func (l *Launcher) leftOutAs(agent, model, acct string, was ...*RunsAs) string {
	if acct == "" {
		return ""
	}
	return l.leftOutAsFor(agent, model, acct, l.othersAccounts(agent)[acct], was...)
}

func (l *Launcher) leftOutAsFor(agent, model, acct string, otherPerson bool, was ...*RunsAs) string {
	if acct == "" {
		return ""
	}
	if vendor, theirs := l.vendorAs(agent, model, was...), l.Ports.Vendors.AccountVendor(acct); theirs != vendor {
		return fmt.Sprintf("is a %s account, but it runs %s", theirs, vendor)
	}
	if otherPerson {
		return "is another person's account"
	}
	if why, refused := l.modelRefusedAs(agent, model)[acct]; refused {
		return why.Words()
	}
	allowed, rule := l.accountsRule(agent)
	if allowed == nil || slices.Contains(allowed, acct) {
		return ""
	}
	return "is left out by its workspace's rule " + rule.Words()
}

// rule is the kept rule key in force for agent's workspace and that workspace's name, nil when none is on. One that cannot be read is
// none: a rule never stalls work.
func (l *Launcher) rule(q db.Q, agent, key string) (*team.KeptRule, string) {
	rules, ws, err := team.AgentRules(q, agent)
	if err != nil {
		l.warn(agent, "kept rules not read: %v", err)
		return nil, ""
	}
	for _, r := range rules {
		if r.Key == key && team.RuleOn(r.Value) {
			return &r, ws
		}
	}
	return nil, ws
}

// PinOf is the account its row pins the agent to, "" for none. A pinned agent runs only there: nothing that picks or moves
// accounts puts it elsewhere, and while the account cannot take it, it waits with that account's reason.
func (l *Launcher) PinOf(agent string) string {
	cfg, err := l.Roster.Read(agent)
	if err != nil {
		return ""
	}
	pin, _ := cfg["account"].(string)
	return strings.TrimSpace(pin)
}

// ManualSplit is whether account_split is manual for agent: always for a CLI whose vendor's terms keep a session on its account at a limit,
// else as the person whose accounts it runs on chose.
func (l *Launcher) ManualSplit(agent string) bool {
	return l.HeldByVendor(agent) || l.Ports.Usage.ManualSplit(agent)
}

// HeldByVendor is whether agent's vendor's terms keep its session on the account it is on at a limit (OpenAI's forbid rotating accounts
// to get past one): the daemon holds it there as account_split manual does.
func (l *Launcher) HeldByVendor(agent string) bool {
	return team.OneAccountPerSeat(l.Ports.Vendors.AgentVendor(agent))
}

// Asker is who a placement is for: a person's own choice passes account_split manual's hold, never a pin.
type Asker int

const (
	ForTheDaemon Asker = iota
	ForAPerson
)

// heldTo is the one account the agent may start on, "" for any: its pin, else with account_split manual the account it is on, unless a
// person asks. An agent on no account yet, or on one it cannot use at all (another vendor's, left out, logged out or paused), is placed as
// in auto.
func (l *Launcher) heldTo(m machine, agent string, by Asker) string {
	if pin := l.PinOf(agent); pin != "" || by == ForAPerson || !l.ManualSplit(agent) {
		return pin
	}
	own := l.Ports.CurrentAccount(l.Q, agent)
	if own == "" || l.usableWhy(m, agent, own) != "" {
		return ""
	}
	return own
}

// Verdict is canTake's answer: OK, or Why not, said of the account ("is paused"); HeldTo is the one account the agent may go on, "" for any.
type Verdict struct {
	OK     bool
	Why    string
	HeldTo string
	AtWall bool
}

// admission is how much of the usage test an account must pass beyond being usable at all.
type admission int

const (
	pickAdmits admission = iota // usage.Pick takes it: walled, stale or unknown use refused as the pick refuses them
	notWalled                   // only no wall: what a person may choose past the pick
)

func (l *Launcher) canTake(m machine, agent, acct string, adm admission, by Asker) Verdict {
	return l.canTakeAs(m, agent, "", acct, adm, by)
}

// canTakeAs is canTake of agent running model, "" for its own. The account it is held to is judged as it runs now (was, when given): a
// person's ask (the one that names a model) is held to its pin, so a pinned agent is moved to no other account; with a model of another
// tool, to the pin it has once it runs that model (PinOnTool).
func (l *Launcher) canTakeAs(m machine, agent, model, acct string, adm admission, by Asker, was ...*RunsAs) Verdict {
	held, own := "", l.vendorAs(agent, "", was...)
	if len(was) != 0 && was[0] != nil {
		held = was[0].Pin
	} else {
		held = l.heldTo(m, agent, by)
	}
	if tool := l.vendorAs(agent, model, was...); tool != own && (held == "" || l.Ports.Vendors.AccountVendor(held) != tool) {
		if pin, _, err := l.Roster.PinOnTool(agent, tool); err != nil {
			l.warn(agent, "its pin on %s was not read: %v", tool, err)
		} else {
			held = pin
		}
	}
	no := func(why string) Verdict { return Verdict{Why: why, HeldTo: held} }
	if held != "" && acct != held {
		word := l.heldWord(agent)
		if len(was) != 0 && was[0] != nil && was[0].Pin != "" {
			word = "pinned to"
		}
		return no("is not " + l.Ports.Usage.Label(held) + ", the account it is " + word)
	}
	if why := l.usableWhyAs(m, agent, model, acct, was...); why != "" {
		return no(why)
	}
	if l.Ports.Usage.Read(acct).Unmetered {
		return Verdict{OK: true, HeldTo: held}
	}
	if a := l.Ports.Usage.Admit(acct, agent, l.vendorAs(agent, model, was...), model); !a.Fits {
		return no("cannot take it: " + strings.Join(a.Reasons, ", "))
	}
	if adm == pickAdmits && l.Ports.Usage.PickAccount([]string{acct}, agent) != acct {
		return no("cannot take it: " + l.pickWhy(agent, acct))
	}
	return Verdict{OK: true, HeldTo: held}
}

// heldWord is how the account an agent is held to holds it: its pin, or account_split manual.
func (l *Launcher) heldWord(agent string) string {
	switch {
	case l.PinOf(agent) != "":
		return "pinned to"
	case l.HeldByVendor(agent):
		return "kept on by its vendor's terms"
	}
	return "kept on by account_split manual"
}

// usableWhy is why agent cannot run on acct whatever its room, "" when it can: another vendor's, left out by its workspace, logged out
// or not allowed to start on the agent's machine, or paused.
func (l *Launcher) usableWhy(m machine, agent, acct string) string {
	return l.usableWhyAs(m, agent, "", acct)
}

// usableWhyAs is usableWhy of agent running model, "" for its own.
func (l *Launcher) usableWhyAs(m machine, agent, model, acct string, was ...*RunsAs) string {
	switch out := l.leftOutAs(agent, model, acct, was...); {
	case out != "":
		return out
	case l.loggedInOn(m, acct) && l.missingModel(m, agent, model, acct, was...) != "":
		return "does not have " + l.missingModel(m, agent, model, acct, was...)
	case !slices.Contains(l.mayStartOnAs(m, agent, model, was...), acct):
		return "is not logged in or may not start"
	case l.Ports.Usage.Read(acct).Paused:
		return "is paused"
	}
	return ""
}

// pickWhy is the pick's own line for acct, the reason it refused it.
func (l *Launcher) pickWhy(agent, acct string) string {
	for _, r := range l.Ports.Usage.PickReasons([]string{acct}, agent) {
		if r.Account == acct && r.Why != "" {
			return r.Why
		}
	}
	return "the usage pick refuses it"
}

// Place is the account agent goes on, the one ranking: its held-to account when canTake takes it there, else usage.Pick over the accounts
// it may use, less exclude (account -> why: one this attempt found failing). "" and why when none can.
func (l *Launcher) Place(agent string, exclude map[string]string, by Asker) (acct, why string) {
	return l.placeOn(l.machineOf(agent), agent, exclude, by)
}

func (l *Launcher) placeOn(m machine, agent string, exclude map[string]string, by Asker) (string, string) {
	if held := l.heldTo(m, agent, by); held != "" {
		if why, out := exclude[held]; out {
			return "", l.heldWhy(agent, held, why)
		}
		if v := l.canTake(m, agent, held, pickAdmits, by); !v.OK {
			return "", l.heldWhy(agent, held, v.Why)
		}
		return held, ""
	}
	var candidates []string
	for _, a := range l.mayStartOn(m, agent) {
		if _, out := exclude[a]; !out && l.usableWhy(m, agent, a) == "" && !l.Ports.Usage.Read(a).Unmetered {
			candidates = append(candidates, a)
		}
	}
	if picked := l.Ports.Usage.PickAccount(candidates, agent); picked != "" {
		return picked, ""
	}
	return "", l.noRoom(m, agent)
}

// heldWhy is why the account agent is held to cannot take it, said of the agent.
func (l *Launcher) heldWhy(agent, held, why string) string {
	if l.PinOf(agent) != "" {
		return fmt.Sprintf("it is pinned to %s, which %s", l.Ports.Usage.Label(held), why)
	}
	label := l.Ports.Usage.Label(held)
	by := "account_split manual"
	if l.HeldByVendor(agent) {
		by = "its vendor's terms"
	}
	return fmt.Sprintf("it is kept on %s by %s, and %s %s", label, by, label, why)
}

// PlaceFit is Place held to an account a new start fits on: none when the pick would only go where the most is left under a wall.
func (l *Launcher) PlaceFit(agent string, exclude map[string]string) (string, string) {
	acct, why := l.Place(agent, exclude, ForTheDaemon)
	if acct == "" {
		return "", why
	}
	if unfit := l.Ports.Usage.StartFit(acct, agent); unfit != "" {
		return "", noRoomMessage + " (" + l.Ports.Usage.Label(acct) + ": " + unfit + ")"
	}
	return acct, ""
}

// Closest is what a person may still switch to when no account has room: Place's ranking over the accounts canTake passes with only the wall
// tested, the most weekly headroom where the pick takes none of them. "" for a held agent, or when a wall or a pause rules them all out.
func (l *Launcher) Closest(agent string, exclude map[string]string) string {
	m := l.machineOf(agent)
	if l.heldTo(m, agent, ForAPerson) != "" {
		return ""
	}
	var candidates []string
	for _, a := range l.mayStartOn(m, agent) {
		if _, out := exclude[a]; !out && l.canTake(m, agent, a, notWalled, ForAPerson).OK {
			candidates = append(candidates, a)
		}
	}
	if picked := l.Ports.Usage.PickAccount(candidates, agent); picked != "" {
		return picked
	}
	best, most := "", math.Inf(-1)
	for _, a := range candidates {
		h, ok := l.Ports.Usage.Headroom(a)
		if !ok {
			h = 0
		}
		if h > most {
			best, most = a, h
		}
	}
	return best
}

// CanChoose is canTake for an account a person chose past the pick: only its wall is tested.
func (l *Launcher) CanChoose(agent, acct string) Verdict {
	return l.canTake(l.machineOf(agent), agent, acct, notWalled, ForAPerson)
}

// CanChooseForPersonOn checks a person's account on a selected machine before a helper exists.
func (l *Launcher) CanChooseForPersonOn(agent, person, node, acct string) Verdict {
	no := func(why string) Verdict { return Verdict{Why: why} }
	if pin := l.PinOf(agent); pin != "" && pin != acct {
		return no("Pinned to another account")
	}
	accounts, err := team.AccountsOf(l.Q, person)
	if err != nil || !accounts[acct] {
		return no("Not allowed")
	}
	const otherPerson = false
	if l.leftOutAsFor(agent, "", acct, otherPerson) != "" {
		return no("Not allowed")
	}
	if !l.loggedInOn(l.machineAt(node), acct) {
		return no("Not logged in")
	}
	if l.Ports.Usage.Read(acct).Paused {
		return no("Account paused")
	}
	if !l.Ports.Usage.Admit(acct, agent, l.Ports.Vendors.AgentVendor(agent), "").Fits {
		if l.Ports.Usage.Wall(acct, agent) != nil {
			return Verdict{Why: "At its usage limit", AtWall: true}
		}
		return no("Not allowed")
	}
	return Verdict{OK: true}
}

// CanChooseModel is CanChoose of agent once it runs model, a model of acct's tool, judged with nothing written: a person's move to
// another tool's account names the model it runs there. "" is CanChoose, but an account of another tool asks for the model.
type RunsAs struct{ Vendor, Model, Pin string }

func (l *Launcher) CanChooseModel(agent, acct, model string, was *RunsAs) Verdict {
	theirs := l.Ports.Vendors.AccountVendor(acct)
	if model == "" {
		own := l.Ports.Vendors.AgentVendor(agent)
		if was != nil {
			own, model = was.Vendor, was.Model
		}
		if theirs != own {
			return Verdict{Why: fmt.Sprintf("is a %s account: a move to %s names the model to run there", team.ToolTitle(theirs), team.ToolTitle(theirs))}
		}
		if was == nil {
			return l.CanChoose(agent, acct)
		}
		return l.canTakeAs(l.machineOf(agent), agent, model, acct, notWalled, ForAPerson, was)
	}
	if vendor := l.vendorAs(agent, model, was); vendor != theirs {
		return Verdict{Why: fmt.Sprintf("is a %s account, which does not run %s", team.ToolTitle(theirs), model)}
	}
	return l.canTakeAs(l.machineOf(agent), agent, model, acct, notWalled, ForAPerson, was)
}

// ChooseAccount is which account this launch runs on, "" when there is none. The moment a session is made is the only moment its
// account can be chosen, since after execve the config directory is fixed. A resume with no destination goes back to the account it
// was recorded on. account is a destination someone already chose (a move), a resume too: Build carries the session there
// (carrySession) and still holds the account to the vendor, login and wall checks.
func (l *Launcher) ChooseAccount(agent string, resuming bool, account string) string {
	return l.chooseOn(l.machineOf(agent), agent, resuming, account)
}

func (l *Launcher) chooseOn(m machine, agent string, resuming bool, account string) string {
	pin := l.PinOf(agent)
	outside := func(a string) bool { return l.leftOut(agent, a) != "" }
	switch {
	case pin != "" && account != "" && account != pin:
		return "" // a destination other than the pin: a pinned agent goes nowhere else
	case pin != "" && outside(pin):
		return "" // a pin its workspace's accounts rule leaves out takes it nowhere
	case account != "" && outside(account):
		return "" // a destination its workspace's accounts rule leaves out
	case account != "":
		return account
	case resuming && pin != "":
		return pin // a session recorded elsewhere, from before the pin, is not followed
	case resuming && !outside(l.Ports.CurrentAccount(l.Q, agent)):
		return l.Ports.CurrentAccount(l.Q, agent)
	}
	acct, _ := l.placeOn(m, agent, nil, ForTheDaemon) // a session on an account the rule leaves out is carried to one it names
	return acct
}

// WakeWait is a closed agent's wake walled behind an account's 5h or weekly wall, its slots, or its workspace's agent_cap.
type WakeWait struct {
	Account string
	Label   string // Account's name as a person sees it; "" says the key
	Pct     int
	Reset   int64 // when the walled window rolls over; 0 unknown
	// Assumed is true when Account is a guess (one written before a launch confirmed it) rather than the account this resume is tied to.
	Assumed bool
	Window  string // the walled window's length as a person says it
	IsLong  bool   // the longest window, not the shortest
	// Slot: no wall, but nothing may start - the account is paused (Paused) or the workspace is at its agent_cap (Workspace).
	Slot bool
	// Paused: the account is paused, so nothing starts on it until it is resumed.
	Paused bool
	// Workspace: the agent's workspace has Busy of its agent_cap (Full) mid-turn, Rule saying so; no account is in question.
	Full, Busy int
	Workspace  string
	Rule       *team.KeptRule
}

// Reason is the wait as a hold: the account's window (hold.UsageWall, until it rolls over) or a slot that is not free (hold.SlotFull).
func (w *WakeWait) Reason() hold.Reason {
	if w.Slot {
		return hold.Reason{Kind: hold.SlotFull, Account: w.Account, Cause: DescribeWakeWait(w)}
	}
	return hold.Reason{Kind: hold.UsageWall, Account: w.Account, Until: w.Reset, Cause: DescribeWakeWait(w)}
}

// wall is the window this account is walled behind for agent, the shortest first: an account walled on both reports the shortest one's
// rollover, and once that passes it is refused again on the longest still standing.
func (l *Launcher) wall(acct, agent string, assumed bool) *WakeWait {
	w := l.wallOf(acct, agent, assumed)
	if w != nil {
		w.Label = l.Ports.Usage.Label(acct)
	}
	return w
}

// measured is assumed false: a wall read from the usage as measured, with no turn assumed on top.
const measured = false

// wallOf is wall with no name looked up, for a caller that keeps only one of many.
func (l *Launcher) wallOf(acct, agent string, assumed bool) *WakeWait {
	w := l.Ports.Usage.Wall(acct, agent)
	if w == nil {
		return nil
	}
	return &WakeWait{Account: acct, Pct: w.Pct, Reset: w.Reset, Assumed: assumed, Window: w.Label, IsLong: w.Long}
}

// paused is the wait of a start on acct while it is paused, nil when it is not.
func (l *Launcher) paused(acct string, assumed bool) *WakeWait {
	w := l.pausedOf(acct, assumed)
	if w != nil {
		w.Label = l.Ports.Usage.Label(acct)
	}
	return w
}

// pausedOf is paused with no name looked up.
func (l *Launcher) pausedOf(acct string, assumed bool) *WakeWait {
	if l.Ports.Usage.Read(acct).Paused {
		return &WakeWait{Account: acct, Assumed: assumed, Window: "slot", Slot: true, Paused: true}
	}
	return nil
}

// WorthRepick is whether agent's cold wake on own is better put on to: to's week gap beats own's by usage.RepickGain points per hour.
// An account no other agent holds whose week would lapse keeps its one agent, and takes one from an account that has others, with no gain needed.
// With own's gap unreadable the pick stands; with only to's unreadable it does not, as such an account ranks after any whose gap reads.
func (l *Launcher) WorthRepick(agent, own, to string) bool {
	a, b := l.Ports.Usage.Standing(own, agent), l.Ports.Usage.Standing(to, agent)
	if a.Starved { // own's week would lapse without this agent: it keeps the floor
		return false
	}
	if b.Starved { // no agent on to and its week would lapse: the agent fills it, gain or none
		return true
	}
	return !a.Known || (b.Known && b.Gap-a.Gap >= usage.RepickGain)
}

// FreesFirst is, for an agent no account has room for, the walled account whose wall lifts first, else a paused one (when it is resumed
// cannot be told); nil when none is walled or paused.
func (l *Launcher) FreesFirst(agent string) *WakeWait { return l.freesFirst(l.machineOf(agent), agent) }

func (l *Launcher) freesFirst(m machine, agent string) *WakeWait {
	vendor := l.Ports.Vendors.AgentVendor(agent)
	var best *WakeWait
	rank := func(w *WakeWait) float64 {
		if w.Reset == 0 {
			return math.Inf(1)
		}
		return float64(w.Reset)
	}
	for _, a := range l.mayStartOn(m, agent) {
		if l.Ports.Usage.NotFor(a, vendor) {
			continue
		}
		w := l.pausedOf(a, measured)
		if w == nil {
			w = l.FullWait(agent, a) // ranked by when it is free, not by its first window to lift
		}
		if w != nil && (best == nil || rank(w) < rank(best)) {
			best = w
		}
	}
	if best != nil && best.Account != "" {
		best.Label = l.Ports.Usage.Label(best.Account)
	}
	return best
}

// NoRoom is why no account can take this agent, naming the one that frees up first; for a pinned agent, why its account cannot.
func (l *Launcher) NoRoom(agent string) string { return l.noRoom(l.machineOf(agent), agent) }

func (l *Launcher) noRoom(m machine, agent string) string {
	if held := l.heldTo(m, agent, ForTheDaemon); held != "" {
		if v := l.canTake(m, agent, held, pickAdmits, ForTheDaemon); !v.OK {
			return l.heldWhy(agent, held, v.Why)
		}
	}
	named := paths.ListAccounts(l.Home)
	if len(l.mayStartOn(m, agent)) == 0 {
		if len(named) == 0 {
			return "no account is registered - add one in the app's AI accounts page first"
		}
		if allowed, rule := l.accountsRule(agent); allowed != nil {
			return "no account its workspace's rule " + rule.Words() + " names is logged in" + l.onRunner(m.node)
		}
		if m.node != "" {
			return "no account is logged in" + l.onRunner(m.node) + ". A human logs in there once (Handline never touches credentials)"
		}
		cmd, _ := l.Ports.Accounts.LoginCommand(named[0])
		return fmt.Sprintf("no account is logged in. A human has to do this once (Handline never touches credentials):\n\n  %s\n", cmd)
	}
	why := noRoomMessage
	var each []string
	for _, r := range l.Ports.Usage.PickReasons(l.mayStartOn(m, agent), agent) {
		each = append(each, l.Ports.Usage.Label(r.Account)+": "+r.Why)
	}
	if len(each) > 0 {
		why += " (" + strings.Join(each, "; ") + ")"
	}
	if w := l.freesFirst(m, agent); w != nil {
		return why + " - " + DescribeWakeWait(w)
	}
	return why
}

// agentName is key as a person reads it, @ and its name, written out now: a refusal and a wait are stored and shown as they are, so
// a <@key> left in them would reach a screen that renders none. A word that is no key stays as it is.
func agentName(q db.Q, key string) string { return addr.Render(q, addr.Who{}, addr.Ref(key)) }

// onRunner is " on <its machine's name>" for a runner, " on node <node>" when it has none, "" for this machine.
func (l *Launcher) onRunner(node string) string {
	if node == "" {
		return ""
	}
	if name, err := db.NodeName(l.Q, node, sysres.MachineName()); err == nil && name != "" {
		return " on " + name
	}
	return " on node " + node
}

// WakeWait is whether a closed agent's wake is held by its workspace's agent_cap or walled behind its own account's 5h or weekly wall:
// the check made before anything is typed into its terminal. A resume cannot follow an account change, but the pinning rescue can start
// fresh elsewhere, so a wait is not final. It answers only "is it full", not "is anyone trying to wake this agent". A start with no
// session to resume goes wherever ChooseAccount finds room; with none it waits on the account that frees up first. The resume branch is
// pinned to the account its session is tied to. A computed condition: called again after a window rolls over, it returns nil.
func (l *Launcher) WakeWait(q db.Q, agent string, row *db.AgentState) *WakeWait {
	if !row.Closed() {
		return nil
	}
	if w := l.WorkspaceWait(q, agent); w != nil {
		return w
	}
	if row.ResumeSession.String != "" && l.leftOut(agent, l.Ports.CurrentAccount(q, agent)) == "" {
		acct, source, ok := l.Ports.AccountReading(q, agent)
		if !ok {
			return nil
		}
		if w := l.paused(acct, source == "assumed"); w != nil { // a full one that is paused too does not start at its reset
			return w
		}
		return l.wall(acct, agent, source == "assumed")
	}
	if l.ChooseAccount(agent, false, "") != "" {
		return nil
	}
	return l.FreesFirst(agent)
}

// WorkspaceWait is the wait of agent's workspace at its agent_cap: as many of its other agents mid-turn as the rule allows, nil when
// fewer are. A count that cannot be read holds nothing.
func (l *Launcher) WorkspaceWait(q db.Q, agent string) *WakeWait {
	return l.workspaceWait(q, agent, agent)
}

// RoomBeside is why one more session like agent's, beside the one it runs (a temp of it, go/internal/temps), could not start on this
// machine now: its workspace at its agent_cap with agent counted, no account with room for it with agent's own load counted, or every
// account that could take it over its pace under the usage policy (one at its wall offers no room). ""
// when it could. The machine's load is the caller's to ask (loadgate.Gate.Held).
func (l *Launcher) RoomBeside(q db.Q, agent string) string {
	return l.RoomBesideOn(q, agent, "")
}

// RoomBesideOn asks about the accounts available on the selected machine.
func (l *Launcher) RoomBesideOn(q db.Q, agent, node string) string {
	why, _ := l.HelperRoomOn(q, agent, node)
	return why
}

// HelperRoomOn also says whether a load-spreading limit is the reason.
func (l *Launcher) HelperRoomOn(q db.Q, agent, node string) (string, bool) {
	if w := l.workspaceWait(q, agent, ""); w != nil {
		return DescribeWakeWait(w), true
	}
	m := l.machineAt(node)
	candidates := l.mayStartOn(m, agent)
	if pin := l.heldTo(m, agent, ForTheDaemon); pin != "" {
		candidates = []string{pin}
	}
	if l.Ports.Usage.PickBeside(candidates, agent) == "" {
		return l.noRoom(m, agent), false
	}
	vendor := l.Ports.Vendors.AgentVendor(agent)
	candidates = slices.DeleteFunc(candidates, func(a string) bool { return !l.Ports.Usage.Admit(a, agent, vendor, "").Fits })
	why := l.Ports.Usage.OverPace(candidates)
	return why, why != ""
}

// workspaceWait is WorkspaceWait counting every agent of the workspace mid-turn but left ("" counts all).
func (l *Launcher) workspaceWait(q db.Q, agent, left string) *WakeWait {
	r, ws := l.rule(q, agent, team.RuleAgentCap)
	if r == nil {
		return nil
	}
	members, err := team.WorkspaceAgents(q, agent)
	if err != nil {
		l.warn(agent, "agent_cap: members of %s not read: %v", ws, err)
		return nil
	}
	busy := 0
	for _, a := range l.Ports.Usage.MidTurn(q, left) {
		if slices.Contains(members, a) {
			busy++
		}
	}
	if capN := int(r.Value.(int64)); busy >= capN {
		return &WakeWait{Slot: true, Workspace: ws, Full: capN, Busy: busy, Rule: r}
	}
	return nil
}

// WakeWaitReason is the sentence ps, triggers and the daemon's own log line print for a walled wake: one wording, so a screen can
// never say something the daemon does not act on. "" when it is not walled.
func (l *Launcher) WakeWaitReason(q db.Q, agent string, row *db.AgentState) string {
	if w := l.WakeWait(q, agent, row); w != nil {
		return DescribeWakeWait(w)
	}
	return ""
}

// WaitClock is when the walled window rolls over: a clock for the shortest one, a date and clock for the longest, which is days away.
func WaitClock(w *WakeWait, unknown string) string {
	if w.Reset == 0 {
		return unknown
	}
	layout := "15:04"
	if w.IsLong {
		layout = "01-02 15:04"
	}
	return time.Unix(w.Reset, 0).Local().Format(layout)
}

// Name is the walled account as a person sees it.
func (w *WakeWait) Name() string {
	if w.Label != "" {
		return w.Label
	}
	return w.Account
}

// DescribeWakeWait is the wording for a wait already computed, so a caller that holds one does not recompute it.
func DescribeWakeWait(w *WakeWait) string {
	if w.Workspace != "" {
		return fmt.Sprintf("waiting for a slot in workspace %s (%d of %d of its agents mid-turn; its rule %s)", w.Workspace, w.Busy, w.Full, w.Rule.Words())
	}
	if w.Paused {
		return fmt.Sprintf("waiting for %s: it is paused; resume it in the app's settings", w.Name())
	}
	who := w.Name()
	if w.Assumed {
		who = "assumed account " + who
	}
	return fmt.Sprintf("waiting for %s's %s window (%d%%, rolls over %s)", who, w.Window, w.Pct, WaitClock(w, "unknown"))
}

// mcpConfigArg is `--mcp-config <file>` for the shared mcp.json, if it exists and is a valid {"mcpServers": {...}} object. Not strict:
// passing this leaves an account's own servers loading too. A missing file changes nothing. An invalid one must not stop the launch (a
// typo in a shared file would otherwise wall off every agent), so the caller only warns.
func (l *Launcher) mcpConfigArg() (argv []string, problem string) {
	p := paths.MCPConfig(l.Home)
	b, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return nil, ""
	}
	var data map[string]any
	if err == nil {
		err = json.Unmarshal(b, &data)
	}
	if err != nil {
		return nil, fmt.Sprintf("%s is invalid (%v)", p, err)
	}
	// Well-formed JSON that is not claude's shape still makes `claude` exit before the session starts: the exact wall-off this skip
	// exists to avoid. Server entries themselves need no checking.
	if _, ok := data["mcpServers"].(map[string]any); !ok {
		return nil, fmt.Sprintf("%s is invalid (not a {\"mcpServers\": {...}} object)", p)
	}
	return []string{"--mcp-config", p}, ""
}

// mcpConfigMaterial is what the mcp config part hashes for the shared mcp.json: whether a launch would pass --mcp-config at all, and if so the
// file's content, so editing it in place reads as drift even though the path never changes. Missing and invalid hash the same.
func (l *Launcher) mcpConfigMaterial() string {
	if argv, _ := l.mcpConfigArg(); len(argv) == 0 {
		return "absent"
	}
	b, err := os.ReadFile(paths.MCPConfig(l.Home))
	if err != nil {
		return "absent"
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func (l *Launcher) git(worktree string, args ...string) string {
	r := gitrun.Run(worktree, args...)
	if r.RC != 0 {
		return ""
	}
	return strings.TrimSpace(r.Stdout)
}

// launchGitPaths returns the worktree's git directory, the files git rewrites to move the default branch (its ref, the packed refs,
// origin/HEAD and their locks) and, as files and dirs, what git reads later outside the session (cli.GitMetadata): of the worktree's git
// directory and the repository's, and a linked worktree's .git file. A session may not write them though the sandbox lets it write .git.
// origin/HEAD is among the refs because a session that repointed it would leave the real branch unguarded and unseen by the land guard.
// A launch names it first (gitrun.NameOriginHead) and sets followRemoteHEAD=never (leaveOriginHead) so the session's fetch need not write it.
func (l *Launcher) launchGitPaths(worktree string) (gitDir string, mainRefs, files, dirs []string) {
	if worktree == "" {
		return "", nil, nil, nil
	}
	common, gitDir, found := strings.Cut(l.git(worktree, "rev-parse", "--path-format=absolute", "--git-common-dir", "--git-dir"), "\n")
	if !found {
		return "", nil, nil, nil
	}
	ref := filepath.Join(common, "refs", "heads", filepath.FromSlash(gitrun.DefaultBranch(worktree)))
	packed := filepath.Join(common, "packed-refs")
	head := filepath.Join(common, "refs", "remotes", "origin", "HEAD")
	mainRefs = []string{ref, ref + ".lock", packed, packed + ".lock", head, head + ".lock"}
	if gitDir == common {
		files, dirs = cli.GitMetadata(gitDir)
		return gitDir, mainRefs, files, dirs
	}
	files, dirs = cli.GitMetadata(gitDir, common)
	return gitDir, mainRefs, append(files, filepath.Join(worktree, ".git")), dirs
}

// homeNoWrite are the files and folders of the home that the daemon, the app and hl trust and only they write. The home is every
// session's to write, so each is named: one a session wrote would run a program outside its sandbox or be sent a key.
func homeNoWrite(home string) (files, dirs []string) {
	return []string{
		paths.SocketFile(home), // the daemon binds it; a session only connects
		// their hooks and MCP servers run outside the sandbox
		cli.ClaudeSettings(home), codex.Hooks{Host: cli.Host{Home: home}}.Target(), paths.MCPConfig(home),
		// where a device's token is sent: runner.DoorsFile, which this package cannot import, and the ports the app keeps
		filepath.Join(home, "master-doors.json"), filepath.Join(home, "ports.json"),
	}, []string{
		agentstart.Dir(home), networkDir(home),
		// runner.BuildDir and the folder a build is fetched into: the daemon starts again on the handlined there
		filepath.Join(home, "build"), filepath.Join(home, "build.part"),
	}
}

// networkDir is the folder of the LAN door's certificate and key (daemon.ensureLANCert), which every paired device pins.
func networkDir(home string) string { return filepath.Join(home, "network") }

// learnsAs is the agent a temp was hired from, whose lessons, memory folder and record it works with; agent itself for an agent of its own
// or a person's seat (paths.LearnsAs).
func (l *Launcher) learnsAs(agent string) (string, error) {
	from, err := paths.HiredFrom(l.Q, paths.AgentKey(l.Home, agent))
	if from == "" || err != nil {
		return agent, err
	}
	return from, nil
}

// MemoryDir is the folder agent's sessions keep their memory in: its own, or for a temp the agent's it was hired from, to read and write.
func (l *Launcher) MemoryDir(agent string) (string, error) {
	learns, err := l.learnsAs(agent)
	return filepath.Join(paths.AgentDir(l.Home, learns), "memory"), err
}

// HiddenMemories are the memory folders agent may not read: every other agent's, a person's seat's agent's included.
func (l *Launcher) HiddenMemories(agent string) ([]string, error) {
	keys, err := paths.ReadAgents(l.Home)
	if err != nil {
		return nil, err
	}
	own := paths.AgentKey(l.Home, agent)
	learns, err := paths.LearnsAs(l.Q, own)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, k := range keys {
		if k != own && k != learns { // a temp's memory folder is the agent's it was hired from
			out = append(out, filepath.Join(paths.AgentsDir(l.Home), k, "memory"))
		}
	}
	sort.Strings(out)
	return out, nil
}

var githubRemote = regexp.MustCompile(`github\.com[:/]([\w.-]+/[\w.-]+?)(?:\.git)?\s`)

// TrustedEnvironment is what the permission classifier should count as the team's own, as the prose it reads: the state folder, this
// worktree and its repository, and the GitHub repos its remotes name. Anything else stays outside the boundary.
func (l *Launcher) TrustedEnvironment(worktree string) []string {
	lines := []string{fmt.Sprintf("The team's state folder %s and everything under it is the team's own: reading and writing it, and running `hl`, is routine.", l.Home)}
	if worktree == "" {
		return lines
	}
	lines = append(lines, fmt.Sprintf("This agent's own git worktree is %s: `cd`, editing files, `sed -i`, running tests and committing inside it are routine.", worktree))
	if common := l.git(worktree, "rev-parse", "--path-format=absolute", "--git-common-dir"); common != "" {
		lines = append(lines, fmt.Sprintf("Its repository is %s, and the sibling worktrees under %s are other agents of the same team.", filepath.Dir(common), filepath.Dir(worktree)))
	}
	seen := map[string]bool{}
	var repos []string
	for _, line := range strings.Split(l.git(worktree, "remote", "-v"), "\n") {
		if m := githubRemote.FindStringSubmatch(line + " "); m != nil && !seen[m[1]] {
			seen[m[1]] = true
			repos = append(repos, m[1])
		}
	}
	sort.Strings(repos)
	if len(repos) > 0 {
		var sites []string
		for _, r := range repos {
			sites = append(sites, "github.com/"+r)
		}
		lines = append(lines, "Source control: the GitHub repos "+strings.Join(sites, ", ")+" and their branches.")
	}
	return lines
}

// Transcripts is where a vendor keeps the transcripts of the sessions run in a worktree.
type Transcripts interface {
	Name() string
	TranscriptDir(configDir, worktree string) (string, bool)
}

// Confined is what a session may not read or write beyond the sandbox's own limits.
type Confined struct {
	gitDir string
	// Hide is what it may not read: other agents' transcripts and memories, the key folders, other people's GitHub folders and the LAN
	// door's key. AskRead is the part of Hide, the transcripts and memories, whose Read tool asks the founder instead of refusing.
	Hide, AskRead []string
	// NoWrite is the files it may not write: those that move the main branch (mainRefs says it has them), git's settings and the links of
	// its worktree, and the home's files that only the daemon, the app and hl write. NoWriteDirs is the folders of the last two kinds.
	NoWrite, NoWriteDirs []string
	mainRefs             bool
	// githubOverHTTPS: the session is confined and its repository has a github.com remote, whose ssh address its git reaches over https.
	githubOverHTTPS bool
	// DenyWrite is the folders its commands may not write either: other people's GitHub folders.
	DenyWrite []string
}

// Confinement is what a session of agent, running in worktree, may not read or write.
func (l *Launcher) Confinement(agent, worktree string, tr Transcripts) (Confined, error) {
	var c Confined
	hide, err := l.HiddenTranscripts(agent, tr)
	if err != nil {
		return c, err
	}
	memories, err := l.HiddenMemories(agent)
	if err != nil {
		return c, err
	}
	hide = append(hide, memories...)
	c.AskRead = hide
	others, err := l.othersGitHub(agent)
	if err != nil {
		return c, err
	}
	walled, err := l.othersPrivate(agent)
	if err != nil {
		return c, err
	}
	c.Hide = append(append(append(append([]string{}, c.AskRead...), l.Tokens.HiddenFolders()...), others...), walled...)
	c.Hide = append(c.Hide, networkDir(l.Home))
	gitDir, refs, gitFiles, gitDirs := l.launchGitPaths(worktree)
	homeFiles, homeDirs := homeNoWrite(l.Home)
	c.gitDir, c.mainRefs = gitDir, len(refs) > 0
	c.NoWrite, c.NoWriteDirs = slices.Concat(refs, gitFiles, homeFiles), slices.Concat(gitDirs, homeDirs)
	c.DenyWrite = append(append([]string{}, others...), walled...)
	return c, nil
}

// HiddenTranscripts are the transcript folders agent may not read: every other agent's, in every account of this vendor, since an agent
// moves between accounts. Only agents with a worktree on record can be named.
func (l *Launcher) HiddenTranscripts(agent string, drv Transcripts) ([]string, error) {
	rows, err := db.AllAgentStates(l.Q)
	if err != nil {
		return nil, err
	}
	var configs []string
	for _, a := range paths.ListAccounts(l.Home) {
		if l.Ports.Vendors.AccountVendor(a) == drv.Name() {
			configs = append(configs, l.Ports.Vendors.ConfigDir(a))
		}
	}
	mine := ""
	for _, r := range rows {
		if r.Agent == agent {
			mine = worktreepaths.RecordedPath(r.Worktree.String)
		}
	}
	var out []string
	for _, r := range rows {
		if r.Agent == agent || r.Worktree.String == "" {
			continue
		}
		if mine != "" && realpath(worktreepaths.RecordedPath(r.Worktree.String)) == realpath(mine) {
			continue // a desk it now holds that another agent held before: its own transcripts are kept there too
		}
		first := r.Worktree.String
		if i := strings.Index(first, "::"); i >= 0 {
			first = first[i+2:]
		}
		for _, cfg := range configs {
			if d, ok := drv.TranscriptDir(cfg, first); ok {
				out = append(out, d)
			}
		}
	}
	return out, nil
}

// youAre is the prompt's first line: the agent's name, and its name as $HANDLINE_AGENT holds it when that is qualified by its workspace.
func youAre(name, handle string) string {
	if handle == name {
		return fmt.Sprintf("You are `%s`, one agent in a Handline team. Your name is also in $HANDLINE_AGENT.", name)
	}
	return fmt.Sprintf("You are `%s`, one agent in a Handline team; outside your workspace you are `%s`, as $HANDLINE_AGENT holds it.", name, handle)
}

// staticPreamble is the part of ContextFor that a rebuild reproduces byte for byte, but for the team rules: everything except the
// handoff, which is supposed to differ every time this agent is parked. The rules follow it in ContextFor; FingerprintParts hashes the
// inputs a person changes.
func (l *Launcher) staticPreamble(agent string) (string, error) {
	parts := []string{
		youAre(addr.For(l.Q, agent, agent), paths.AgentHandle(l.Home, agent)),
		"Stay inside the folder you were started in. To read another branch's version of a file, use `git show <ref>:<path>` - it needs nothing outside the folder. Copying a file out to /tmp to read it stops you on a permission prompt only a human can answer, and you will sit there until one does.",
		"On a long request, keep `hl progress \"done: ... left: ...\"` current: your handoff carries it to the session that takes over.",
	}
	if line := l.yourTeam(agent); line != "" {
		parts = append(parts, line)
	}
	for _, f := range [][2]string{{db.PartRole, "# Your role"}, {db.PartBase, "# Your standing context"}} {
		if text := l.instruction(agent, f[0]); text != "" {
			parts = append(parts, f[1]+"\n"+text)
		}
	}
	return strings.Join(parts, "\n\n"), nil
}

// ContextFor is the role + the standing context + the team rules + its founder's preferences + the agent's lessons + the handoff waiting for it + the
// daemon's own record of where the agent was, as one system-prompt appendix.
func (l *Launcher) ContextFor(agent string) (string, error) {
	static, err := l.staticPreamble(agent)
	if err != nil {
		return "", err
	}
	parts := append([]string{static}, l.Ports.TeamRules(agent)...)
	// Lessons are not in the static preamble: an add mid-session must not read as a changed start; the next session carries it.
	key := paths.AgentKey(l.Home, agent)
	owner, err := addr.OwnerOf(l.Q, key)
	if err != nil && !errors.Is(err, actor.ErrNoOwner) {
		return "", err
	}
	learns, err := l.learnsAs(agent)
	if err != nil {
		return "", err
	}
	if owner != "" {
		rules, err := lessons.RulesForLaunch(l.Q, owner, paths.AgentKey(l.Home, learns))
		if err != nil {
			return "", err
		}
		parts = append(parts, lessons.PromptSection(owner, rules))
	}
	learned, err := lessons.LiveLessons(l.Q, learns)
	if err != nil {
		return "", err
	}
	parts = append(parts, lessons.LessonsSection(learned))
	text, err := db.GetHandoff(l.Q, agent)
	if err != nil {
		return "", err
	}
	if text != "" {
		parts = append(parts, "# Where you left off (your handoff)\nYou were interrupted and resumed. This is your own record.\n"+strings.TrimSpace(text))
	}
	where, err := l.where(agent, text)
	if err != nil {
		return "", err
	}
	parts = append(parts, where)
	if self, k := paths.AgentKey(l.Home, agent), paths.AgentKey(l.Home, learns); k != self {
		record, err := l.recordOf(self, k)
		if err != nil {
			return "", err
		}
		parts = append(parts, record)
	}
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, "\n\n"), nil
}

// recordOf is what the agent a temp was hired from gets at a fresh start (its handoff and the daemon's record under it), for the temp to
// start knowing what its agent knows.
func (l *Launcher) recordOf(temp, origin string) (string, error) {
	text, err := db.GetHandoff(l.Q, origin)
	if err != nil {
		return "", err
	}
	where, err := l.where(origin, text)
	if err != nil {
		return "", err
	}
	head := fmt.Sprintf("# Your agent's record\nYou are a temp of %s. This is its own record as it gets it at a fresh start: \"you\" in it is %s.",
		addr.Ref(origin), addr.Ref(origin))
	parts := []string{addr.RenderFor(l.Q, temp, head)}
	if text = strings.TrimSpace(text); text != "" {
		parts = append(parts, text)
	}
	return strings.Join(append(parts, where), "\n\n"), nil
}

// where is the daemon's own record of where agent was (handoff.WhereText), for a session that starts with the handoff text.
func (l *Launcher) where(agent, text string) (string, error) {
	// the agent the handoff lists messages with: the opener of the oldest task it holds, else its workspace's contact
	lead, _, err := db.AgentNoticeTo(l.Q, agent)
	if err != nil {
		return "", err
	}
	if lead == "" && l.Ports.Routing != nil {
		if t := l.Ports.Routing(); t != nil {
			if c := t.ContactOf(t.TeamOf(agent)); c != agent {
				lead = c
			}
		}
	}
	return handoff.WhereText(l.Q, agent, lead, text, l.now())
}

// yourTeam is the agent's workspace peers and its contact, read from the roster, and the hl commands that reach them. Every agent of
// a workspace is told the same: no one reports to anyone. Generated rather than written into each role: a role that named its
// colleagues by hand kept naming them after they were retired and renamed. How a team works together is its rules file (team.Rules).
func (l *Launcher) yourTeam(agent string) string {
	f, ok := l.teamFacts(agent)
	if !ok {
		return ""
	}
	lines := []string{"# Your team"}
	if len(f.peers) > 0 {
		lines = append(lines, "Your peers in workspace `"+f.ws+"`: "+strings.Join(f.peers, ", ")+".")
	}
	switch f.contact {
	case "":
	case agent:
		lines = append(lines, "You are the workspace's contact: work from another workspace comes to you. Pass it to the peer it fits, and do your own work too.",
			team.Protocol("story"), team.Protocol("propose-agents"))
	default:
		lines = append(lines, "The workspace's contact is "+f.label(f.contact)+": work from another workspace comes to it, and it passes that work to the peer it fits.")
	}
	lines = append(lines, team.Protocol("ends"),
		"Give anyone work with `hl task new --assign <name> -t <time> \"<title>\" \"<what to do, and what done looks like>\"`; its done goes back to "+
			"whoever opened the task. Write about a task with `hl task comment T<n> add \"@<name> ...\"`; correct a task the same way, throw a "+
			"stale one away with `hl task discard T<n> \"<why>\"`, and record a wait with `--blocked-by T<n>`.")
	if f.contact != "" && f.contact != agent {
		lines = append(lines, "Being blocked, or a decision someone else must make, is a task for the owner of the task you hold, or for the "+
			"contact when you do not know who: `hl task new --assign <name> -t <time> \"<title>\" \"<body>\"`.")
	} else {
		lines = append(lines, "Being blocked, or a decision someone else must make, is a task for the owner of the task you hold: "+
			"`hl task new --assign <name> -t <time> \"<title>\" \"<body>\"`.")
	}
	talk := team.Protocol("terminal")
	if f.founderTyped {
		talk = "The owner may type straight into your terminal. When the person types to you directly, answer with `hl say` too; your own " +
			"text is not shown to them. A `... waiting for you:` delivery of a task comment is not typing: answer it on that task. " + talk
	}
	lines = append(lines, talk, team.Protocol("scope"), team.Protocol("claims"), team.Protocol("land"), team.Protocol("legacy"), team.Protocol("memory"), team.Protocol("progress"),
		"`hl team` shows who you may reach and what each is doing now. "+team.Protocol("founder"), team.Protocol("command"),
		"Groups only group a workspace's agents. Rearrange them (`hl group new|move|rename|remove`) when the person asks or when a new agent "+
			"lands, not as your own idea.")
	return strings.Join(lines, "\n")
}

// teamFacts are what the team section says of agent's team, apart from Handline's own wording: its workspace, contact, standing peers by name
// and whether the founder types to it. ok is false with no team to read.
type teamFacts struct {
	ws, contact  string
	peers        []string
	founderTyped bool
	label        func(key string) string
}

func (l *Launcher) teamFacts(agent string) (f teamFacts, ok bool) {
	var t *team.Team
	if l.Ports.Routing != nil {
		t = l.Ports.Routing()
	}
	if t == nil {
		return f, false
	}
	f.ws = t.TeamOf(agent)
	f.contact = t.ContactOf(f.ws)
	f.label = func(key string) string { return "`" + addr.For(l.Q, agent, key) + "`" } // by name, as hl team shows it
	for _, n := range t.Members(f.ws) {
		if n != agent && !t.Agents[n].Seat { // as hl team: a seat is its agent's, so work goes to the agent
			f.peers = append(f.peers, f.label(n))
		}
	}
	f.founderTyped = l.FounderTyped != nil && l.FounderTyped(agent)
	return f, true
}

// teamMaterial is teamFacts as one string, "" with no team: what a launch's team section hashes, so a Handline update that only
// rewords it is no change. The peers are left out: an agent joining or leaving the team is no reason to restart every running member.
// A launch still lists the peers as they are then, and `hl team` shows who is there now.
func (l *Launcher) teamMaterial(agent string) string {
	f, ok := l.teamFacts(agent)
	if !ok {
		return ""
	}
	contact := ""
	if f.contact != "" {
		contact = f.label(f.contact)
	}
	return strings.Join([]string{f.ws, contact, strconv.FormatBool(f.founderTyped)}, "\x1f")
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func (l *Launcher) effortOf(cfg team.Config) string {
	if e, ok := cfg["effort"].(string); ok && e != "" {
		return e
	}
	return team.DefaultEffort
}

func modelOf(cfg team.Config) string {
	if m, ok := cfg["model"].(string); ok {
		return m
	}
	return ""
}

// held is the kept rules the agent's sessions start under.
func (l *Launcher) held(agent string) team.Held {
	if l.Ports.Held == nil {
		return team.Held{}
	}
	return l.Ports.Held(agent)
}

// disallowed is the global disallowed-tools list with the workspace's tools_deny added.
func (l *Launcher) disallowed(agent string) string {
	return strings.Join(append([]string{DisallowedTools}, l.held(agent).Deny...), ",")
}

// modeOf is the agent's mode, held down to its workspace's mode_max.
func (l *Launcher) modeOf(agent string, cfg team.Config) string {
	return l.held(agent).CapMode(l.Roster.ModeOf(agent, cfg))
}

func (l *Launcher) plainMode(agent string, cfg team.Config) bool {
	m := l.modeOf(agent, cfg)
	return m == team.DefaultMode
}

// SandboxOffPart is what FingerprintParts records under "sandbox" for a session launched with the sandbox off.
var SandboxOffPart = sha256Hex("off")[:8]

// LaunchedAt is beside the setting hashes in a session's recorded parts: when it was launched, which tells one session from the next
// even when both resume the same transcript.
const LaunchedAt = "launched_at"

// LaunchedBuild is beside the setting hashes too: the Handline build that launched it.
const LaunchedBuild = "build"

// LaunchedInstructions is beside the setting hashes too: the newest instruction version it launched with.
const LaunchedInstructions = "instructions"

// LaunchedValues is beside the setting hashes too: the settings whose value a person can read, for saying what a later launch changed.
const LaunchedValues = "values"

// LaunchedModel is beside the setting hashes too: the model the launch's model setting named then, as its tool's list had it (modelID).
const LaunchedModel = "model_id"

// LaunchedTexts is beside the setting hashes too: the text of the role, the standing context and the team instructions, for saying which lines a later
// launch adds and removes. The team rules text is under LaunchedRules, which RulesNote also rewrites once a session is told.
const LaunchedTexts = "texts"

// changedBytesMax is how many bytes of changed lines a start keeps, in order over all its parts; More counts the lines past it.
const changedBytesMax = 32 << 10

// textBytesMax is how many bytes of whole part texts a start keeps over all its changed parts, in order; a part that does not fit has no Text.
const textBytesMax = 256 << 10

// ToolPart is the part that names the agent's tool (its vendor's CLI): a change starts the next session fresh on the new tool.
const ToolPart = "tool"

// partOrder is the order the parts are written in.
// Renaming a part restarts no one: a name the earlier record lacks is skipped.
var partOrder = []string{ToolPart, "model", "effort", "mcp config", "browser", "permissions", "sandbox", db.LaunchedRole, db.LaunchedBase, "team instructions", rulesPart}

// FingerprintParts is what a launch reads from the settings a person edits, one short hash each, named for the person. Recorded at
// launch (LaunchRecord), and compared by the daemon to name what a running session has not picked up. Not here: what Build reads
// from the machine (the account, the handoff, hidden transcripts, the main-ref files) and the fixed text of the preamble.
func (l *Launcher) FingerprintParts(agent string) (map[string]string, error) {
	texts, rules := l.texts(agent)
	return l.partsOf(agent, texts, rules)
}

// PartsSince is FingerprintParts as the agent's running session is held to: a part whose text the launch recorded and the next launch
// gives unchanged keeps the recorded hash, since only how Handline hashes it moved (T9237 did, for team instructions), which a restart
// would not change for the session.
func (l *Launcher) PartsSince(agent string) (map[string]string, error) {
	row, err := db.GetAgentState(l.Q, agent)
	if err != nil {
		return nil, err
	}
	var old map[string]json.RawMessage
	if row != nil {
		old = db.LaunchPartsOf(row.LaunchParts.String)
	}
	texts, rules := l.texts(agent)
	return l.partsSince(agent, old, texts, rules)
}

func (l *Launcher) partsSince(agent string, old map[string]json.RawMessage, texts map[string]string, rules []string) (map[string]string, error) {
	parts, err := l.partsOf(agent, texts, rules)
	if err != nil {
		return nil, err
	}
	for k, before := range launchedTexts(old) {
		var h string
		if now, ok := texts[k]; ok && now == before && json.Unmarshal(old[k], &h) == nil {
			parts[k] = h
		}
	}
	// The menu saves a model's id where the agent started on its family (opus, claude-opus-5-5): one model by another name is no change.
	var was, h string
	if json.Unmarshal(old[LaunchedModel], &was) == nil && was != "" && json.Unmarshal(old["model"], &h) == nil && h != parts["model"] {
		if cfg, err := l.Roster.Read(agent); err == nil && l.modelID(cfg) == was {
			parts["model"] = h
		}
	}
	return parts, nil
}

// modelID is the model cfg names as its tool's list has it now, with the tool and any context suffix ("claude:claude-opus-5-5[1m]");
// "" for no model or one of no known tool. A family resolves to its short model, which a newer one in the list moves on.
func (l *Launcher) modelID(cfg team.Config) string {
	name := modelOf(cfg)
	if name == "" {
		return ""
	}
	vendor, _, _ := team.Parts(cfg)
	v, m, ok := team.ModelTool(team.ToolModels(l.Home), vendor, name)
	if !ok {
		return ""
	}
	id := v + ":" + m.ID
	if _, ctx, found := strings.Cut(strings.TrimSpace(name), "["); found {
		id += "[" + ctx
	}
	return id
}

// launchedTexts is the part texts a launch record keeps (LaunchedTexts, and the team rules under LaunchedRules), by part.
func launchedTexts(old map[string]json.RawMessage) map[string]string {
	var texts map[string]string
	if json.Unmarshal(old[LaunchedTexts], &texts) != nil || texts == nil { // "texts": null reads as a nil map
		texts = map[string]string{}
	}
	var rules string
	if json.Unmarshal(old[LaunchedRules], &rules) == nil {
		texts[rulesPart] = rules
	}
	return texts
}

// partsOf is FingerprintParts of texts and rules read once, so a record's texts are of the version its hashes are.
func (l *Launcher) partsOf(agent string, texts map[string]string, rules []string) (map[string]string, error) {
	cfg, err := l.Roster.Read(agent)
	if err != nil {
		return nil, err
	}
	h := func(s string) string { return sha256Hex(s)[:8] }
	mcp := team.MCPConfigArgs(cfg)
	mcpTail := ""
	if len(mcp) > 0 {
		mcpTail = mcp[1]
	}
	browser := ""
	if team.Chrome(cfg) {
		browser = "on"
	}
	perm := l.disallowed(agent)
	if !l.plainMode(agent, cfg) {
		perm += "\x1emode:" + l.modeOf(agent, cfg)
	}
	sandbox := h("")
	if !l.Roster.SandboxOn(agent, cfg) {
		sandbox = SandboxOffPart
	} else if granted, err := l.withSandboxGrants(agent, cfg, resumedSession); err != nil {
		return nil, err
	} else if text, own := team.SandboxText(granted), team.SandboxText(cfg); text != own {
		sandbox = h(text) // what the next fresh session may do beyond the sandbox: a change a person made restarts it to take it
	}
	vendor, _, _ := team.Parts(cfg)
	return map[string]string{
		ToolPart:            h(vendor),
		"model":             h(modelOf(cfg)),
		"effort":            h(l.effortOf(cfg)),
		"mcp config":        h(l.mcpConfigMaterial() + "\x1e" + mcpTail),
		"browser":           h(browser),
		"permissions":       h(perm),
		"sandbox":           sandbox,
		db.LaunchedRole:     h(texts[db.LaunchedRole]),
		db.LaunchedBase:     h(texts[db.LaunchedBase]),
		"team instructions": h(l.teamMaterial(agent)),
		rulesPart:           rulesHash(rules),
	}, nil
}

// texts are the role, the standing context, the team instructions and the team rules as the next launch gives them, and the rules as read.
func (l *Launcher) texts(agent string) (map[string]string, []string) {
	rules := l.Ports.TeamRules(agent)
	return map[string]string{db.LaunchedRole: l.instruction(agent, db.PartRole), db.LaunchedBase: l.instruction(agent, db.PartBase), "team instructions": l.yourTeam(agent),
		rulesPart: strings.Join(rules, "\n\n")}, rules
}

// instruction is the agent's part in force (db.PartRole, db.PartBase), "" for none or when it cannot be read.
func (l *Launcher) instruction(agent, part string) string {
	text, _ := team.AgentInstruction(l.Q, agent, part)
	return text
}

// PromptParts are the parts a launch gives in the appended system prompt. claude --resume keeps the system prompt its conversation began
// with, so a resume does not pick them up: they reach a session only at a fresh start.
var PromptParts = []string{db.LaunchedRole, db.LaunchedBase, "team instructions"}

// LaunchRecord is the parts as JSON, in order, with the launch's own stamp, as `launch_parts` keeps them.
func (l *Launcher) LaunchRecord(agent string) (string, error) { return l.launchRecord(agent, "") }

// resumeRecord is LaunchRecord for a resume of the session recorded as was: the prompt parts and the team rules stay as was has them
// (hash, text and the instruction version seen), since the resumed session still has those: a prompt part stays owed until a fresh
// start, and changed rules are still told.
func (l *Launcher) resumeRecord(agent, was string) (string, error) { return l.launchRecord(agent, was) }

func (l *Launcher) launchRecord(agent, was string) (string, error) {
	seen, err := db.LastInstructionID(l.Q, 0) // before the texts: a version written while they are read is one this launch may not have
	if err != nil {
		return "", err
	}
	texts, rules := l.texts(agent)
	parts, err := l.partsOf(agent, texts, rules)
	if err != nil {
		return "", err
	}
	if old := db.LaunchPartsOf(was); old != nil {
		oldTexts := launchedTexts(old)
		kept := false
		for _, k := range append(slices.Clone(PromptParts), rulesPart) { // the rules too: a session is told of them, by message
			var h string
			if json.Unmarshal(old[k], &h) != nil {
				continue // a record without the part: the launch's own stands
			}
			parts[k], kept = h, true
			if t, ok := oldTexts[k]; ok {
				texts[k] = t
			} else {
				delete(texts, k) // no text kept: a text beside the old hash would read as unchanged
			}
		}
		var s int64
		if kept && json.Unmarshal(old[LaunchedInstructions], &s) == nil {
			seen = s
		}
	}
	var items []string
	for _, k := range partOrder {
		v, _ := json.Marshal(parts[k])
		kk, _ := json.Marshal(k)
		items = append(items, string(kk)+": "+string(v))
	}
	values, err := l.readableValues(agent)
	if err != nil {
		return "", err
	}
	v, _ := json.Marshal(values)
	items = append(items, `"`+LaunchedValues+`": `+string(v))
	if cfg, err := l.Roster.Read(agent); err == nil {
		id, _ := json.Marshal(l.modelID(cfg))
		items = append(items, `"`+LaunchedModel+`": `+string(id))
	}
	r, _ := json.Marshal(texts[rulesPart])
	items = append(items, `"`+LaunchedRules+`": `+string(r))
	delete(texts, rulesPart)
	tx, _ := json.Marshal(texts)
	items = append(items, `"`+LaunchedTexts+`": `+string(tx))
	b, _ := json.Marshal(version.Sha)
	items = append(items, `"`+LaunchedBuild+`": `+string(b))
	items = append(items, `"`+LaunchedInstructions+`": `+strconv.FormatInt(seen, 10))
	stamp := float64(l.now().UnixNano()) / 1e9
	items = append(items, `"`+LaunchedAt+`": `+strconv.FormatFloat(stamp, 'f', -1, 64))
	return "{" + strings.Join(items, ", ") + "}", nil
}

// readableValues are the settings of the next launch whose value says something to a person.
func (l *Launcher) readableValues(agent string) (map[string]string, error) {
	cfg, err := l.Roster.Read(agent)
	if err != nil {
		return nil, err
	}
	vendor, _, _ := team.Parts(cfg)
	return map[string]string{ToolPart: vendor, "model": modelOf(cfg), "effort": l.effortOf(cfg)}, nil
}

// LineChange is the lines a launch adds to one text part, and the ones it takes out, since the session recorded before it: at most
// changedBytesMax over all of a start's parts, More the rest. Text is the part's whole text as this launch starts with it.
type LineChange struct {
	Part    string   `json:"part"`
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
	More    int      `json:"more,omitempty"`
	Text    string   `json:"text,omitempty"`
}

// whatChanged says what this launch's settings change from the session recorded before it, in launch order and in the words a person
// reads: "model changed (opus-5-5 -> sonnet-5-5), team rules changed (w1)". Nothing for no earlier record.
// A record from before the values were kept names the setting alone. lines are the changed text parts line by line, for each whose
// earlier text the record kept.
func (l *Launcher) whatChanged(agent string) (string, []LineChange, error) {
	row, err := db.GetAgentState(l.Q, agent)
	if err != nil || row == nil {
		return "", nil, err
	}
	old := db.LaunchPartsOf(row.LaunchParts.String)
	if old == nil {
		return "", nil, nil
	}
	var was map[string]string
	_ = json.Unmarshal(old[LaunchedValues], &was)
	wasText := launchedTexts(old)
	nowText, rules := l.texts(agent)
	parts, err := l.partsSince(agent, old, nowText, rules)
	if err != nil {
		return "", nil, err
	}
	now, err := l.readableValues(agent)
	if err != nil {
		return "", nil, err
	}
	var changed []string
	var lines []LineChange
	textBudget := textBytesMax
	budget := changedBytesMax // once a line does not fit, it and every line after it are counted, so what is kept has no gaps
	keep := func(side []string) (kept []string, more int) {
		kept = []string{}
		for i, ln := range side {
			if budget < len(ln) {
				budget = -1
				return kept, len(side) - i
			}
			budget -= len(ln)
			kept = append(kept, ln)
		}
		return kept, 0
	}
	for _, k := range partOrder {
		hash, ok := old[k]
		if !ok {
			continue
		}
		var h string
		if json.Unmarshal(hash, &h) == nil && h == parts[k] {
			continue
		}
		words := k + " changed"
		if by := l.changedBy(agent, k, old); by != "" {
			words += " " + by
		}
		if before, ok := was[k]; ok {
			words += " (" + readable(before) + " -> " + readable(now[k]) + ")"
		} else if where := l.sourceOf(agent, k); where != "" {
			words += " (" + where + ")"
		}
		changed = append(changed, words)
		if before, ok := wasText[k]; ok {
			if added, removed := lineChanges(before, nowText[k]); len(added)+len(removed) > 0 {
				c := LineChange{Part: k}
				var ma, mr int
				c.Added, ma = keep(added)
				c.Removed, mr = keep(removed)
				c.More = ma + mr
				if len(nowText[k]) <= textBudget {
					c.Text = nowText[k]
					textBudget -= len(c.Text)
				}
				lines = append(lines, c)
			}
		}
	}
	return strings.Join(changed, ", "), lines, nil
}

// changedBy says who changed part since the launch old records, as "by <who>": the writers of its versions since then, a Handline update
// for team instructions a newer build wrote, or who set a setting; "on disk" for model, effort or browser no one set through Handline.
func (l *Launcher) changedBy(agent, part string, old map[string]json.RawMessage) string {
	switch part {
	case db.LaunchedRole, db.LaunchedBase, rulesPart:
		return l.versionsBy(agent, part, old)
	case ToolPart, "model", "effort", "browser": // kept in agent.yaml alone
		if by, _, _ := db.Meta(l.Q, db.SettingsByMeta(agent)); by != "" {
			return "by " + l.personWords(by)
		}
		return "on disk"
	}
	return ""
}

// versionsBy is changedBy of an instruction part: who wrote each version after the launch, with the founder's OK where given. Handline's
// own seeding of the house rules is no one's change.
func (l *Launcher) versionsBy(agent, part string, old map[string]json.RawMessage) string {
	var owners []string
	if part == rulesPart {
		if l.Ports.Routing != nil {
			for _, ws := range team.RuleTeams(l.Q, agent, l.Ports.Routing()) {
				if k, err := paths.WorkspaceKeyIn(l.Q, ws); err == nil && k != "" {
					owners = append(owners, k)
				}
			}
		}
	} else if k, err := paths.AgentKeyIn(l.Q, agent); err == nil && k != "" {
		owners = append(owners, k)
	}
	seen, err := launchedInstructions(l.Q, old)
	if err != nil {
		return ""
	}
	instr := map[string]string{db.LaunchedRole: db.PartRole, db.LaunchedBase: db.PartBase, rulesPart: db.PartRules}[part]
	var who []string
	for _, o := range owners {
		vs, err := db.InstructionsAfter(l.Q, o, instr, seen)
		if err != nil {
			return ""
		}
		for _, v := range vs {
			if v.Actor == team.SeedActor {
				continue
			}
			w := l.personWords(v.Actor)
			if v.Approver != "" && v.Approver != v.Actor {
				w += " with " + l.personWords(v.Approver) + "'s OK"
			}
			if !slices.Contains(who, w) {
				who = append(who, w)
			}
		}
	}
	if len(who) == 0 {
		return ""
	}
	return "by " + strings.Join(who, " and ")
}

// launchedInstructions is the newest instruction version the launch old records had seen: as it recorded it, or for a record from before
// that was kept, the newest written before it launched.
func launchedInstructions(q db.Q, old map[string]json.RawMessage) (int64, error) {
	var seen int64
	if json.Unmarshal(old[LaunchedInstructions], &seen) == nil {
		return seen, nil
	}
	var since float64
	_ = json.Unmarshal(old[LaunchedAt], &since)
	return db.LastInstructionID(q, int64(since))
}

// personWords is who as the chat names it: an agent by its handle (paths.AgentHandle), the install's owner as the founder, another
// person by handle or display name, anything else as it is.
func (l *Launcher) personWords(who string) string {
	switch actor.KindOf(who) {
	case actor.Agent:
		if n := paths.AgentHandle(l.Home, who); n != who {
			return n
		}
	case actor.Person:
		if n := addr.For(l.Q, "", who); n != "human" {
			return n
		}
		return "the owner"
	}
	return who
}

// sourceOf names where a person edits a part that has no value to show.
func (l *Launcher) sourceOf(agent, part string) string {
	switch part {
	case "team instructions":
		return "team.yaml or the agent list"
	case rulesPart:
		if l.Ports.Routing != nil {
			if teams := team.RuleTeams(l.Q, agent, l.Ports.Routing()); len(teams) > 0 {
				return strings.Join(teams, ", ")
			}
		}
	}
	return ""
}

// WhatChanged is whatChanged for the restart notice, "" when it cannot be read.
func (l *Launcher) WhatChanged(agent string) string {
	s, _, _ := l.whatChanged(agent)
	return s
}

// ToolMoved is the tool of the account agent's last session ran on and its own tool now, when they differ (Manager.ToolMoved).
func (l *Launcher) ToolMoved(agent string) (from, to string) {
	acct := l.Ports.CurrentAccount(l.Q, agent)
	if acct == "" || !slices.Contains(paths.ListAccounts(l.Home), acct) {
		return "", "" // an account since removed says nothing of its tool
	}
	from, to = l.Ports.Vendors.AccountVendor(acct), l.Ports.Vendors.AgentVendor(agent)
	if from == to {
		return "", ""
	}
	return from, to
}

// readable is a setting's value as the line says it: a model without its vendor's prefix, no value as the default.
func readable(v string) string {
	if v == "" {
		return "default"
	}
	return strings.TrimPrefix(v, "claude-")
}

// TakePrompt reads and removes a prompt file the daemon left for this launch. Taken only after Build has let the launch go ahead: a
// launch that refuses leaves the file, which is how the daemon tells its own session from one somebody else started. Removed as it is
// read, so no later launch picks it up: a prompt belongs to one launch.
func TakePrompt(path string) (string, bool) {
	if path == "" {
		return "", false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	if os.Remove(path) != nil {
		return "", false
	}
	return string(b), true
}

// CommandFor is the --command string to hand to the host; account fixes where a move lands, why is what the session's start is
// recorded as, by who asked for it.
func CommandFor(account, why, by, agent string) string {
	exe := paths.HlExe()
	if v, ok := paths.Getenv("BIN"); ok && v != "" {
		exe = v
	}
	if exe == "" {
		exe = "hl"
	}
	cmd := shlexQuote(exe) + " launch " + agent
	if account != "" {
		cmd += " --account " + shlexQuote(account)
	}
	if why != "" {
		cmd += " --why " + shlexQuote(why)
	}
	if by != "" {
		cmd += " --by " + shlexQuote(by)
	}
	return cmd
}

// LaunchPort is a Launcher as the Launch the manager and spawn read it through.
type LaunchPort struct{ L *Launcher }

func (p LaunchPort) WakeWait(q db.Q, agent string, row *db.AgentState) *WakeWait {
	return p.L.WakeWait(q, agent, row)
}

func (p LaunchPort) WorkspaceWait(q db.Q, agent string) *WakeWait { return p.L.WorkspaceWait(q, agent) }

func (p LaunchPort) AccountFor(q db.Q, agent string, resuming bool) string {
	return p.L.ChooseAccount(agent, resuming, "")
}

func (p LaunchPort) Placing() func() { return p.L.Placing() }

func (p LaunchPort) ManualSplit(agent string) bool { return p.L.ManualSplit(agent) }

func (p LaunchPort) HeldByVendor(agent string) bool { return p.L.HeldByVendor(agent) }

func (p LaunchPort) AccountUsage(acct string) AccountStatus { return p.L.Ports.Usage.Read(acct) }

func (p LaunchPort) AccountLabel(acct string) string { return p.L.Ports.Usage.Label(acct) }

func (p LaunchPort) FullWait(agent, acct string) *WakeWait { return p.L.FullWait(agent, acct) }

func (p LaunchPort) LimitChoices(agent string, exclude map[string]string, noSwitch bool) LimitChoices {
	return p.L.LimitChoices(agent, exclude, noSwitch)
}

func (p LaunchPort) WorthRepick(agent, own, to string) bool { return p.L.WorthRepick(agent, own, to) }

func (p LaunchPort) Standing(agent, acct string) usage.Standing {
	return p.L.Ports.Usage.Standing(acct, agent)
}

func (p LaunchPort) CanChoose(agent, acct string) Verdict { return p.L.CanChoose(agent, acct) }
func (p LaunchPort) ModelRefusal(agent string) string     { return p.L.ModelRefusal(agent) }

func (p LaunchPort) CanChooseModel(agent, acct, model string, was *RunsAs) Verdict {
	return p.L.CanChooseModel(agent, acct, model, was)
}

func (p LaunchPort) Place(agent string, exclude map[string]string, by Asker) (string, string) {
	return p.L.Place(agent, exclude, by)
}

func (p LaunchPort) PlaceFit(agent string, exclude map[string]string) (string, string) {
	return p.L.PlaceFit(agent, exclude)
}

func (p LaunchPort) Closest(agent string, exclude map[string]string) string {
	return p.L.Closest(agent, exclude)
}

var _ Launch = LaunchPort{}

func (LaunchPort) DescribeWakeWait(w *WakeWait) string { return DescribeWakeWait(w) }

func (LaunchPort) CommandFor(agent, account, why, by string) (string, error) {
	return CommandFor(account, why, by, agent), nil
}

// ChooseAccount is whether this agent's next fresh launch has an account to run on.
func (p LaunchPort) ChooseAccount(_ db.Q, agent string) bool {
	return p.L.ChooseAccount(agent, false, "") != ""
}

func (p LaunchPort) NoRoom(agent string) string { return p.L.NoRoom(agent) }

func (p LaunchPort) SignedOut(agent, acct string) string { return p.L.SignedOut(agent, acct) }

// SandboxAllowWrite are the folders a sandboxed session of agent may write beyond its worktrees and its cache folder: the .git of its
// repo and of each other git folder of its workspace, where a worktree's commits and refs live (the CLI's sandbox keeps .git/hooks and
// .git/config read-only within it).
func (l *Launcher) SandboxAllowWrite(agent string) []string {
	var out []string
	for _, repo := range append([]string{l.Roster.RepoOf(agent)}, l.Roster.OtherFolders(agent)...) {
		if repo == "" {
			continue
		}
		if fi, err := os.Stat(filepath.Join(expandUser(repo), ".git")); err == nil && fi.IsDir() {
			out = append(out, filepath.Join(expandUser(repo), ".git"))
		}
	}
	return out
}

// SandboxCacheDir is agent's own build caches, made here. Any sandboxed session may write the whole home (the shared settings allow it),
// so this keeps shared caches out of its reach, not its caches from other agents.
func (l *Launcher) SandboxCacheDir(agent string) string {
	d := paths.CacheDir(l.Home, agent)
	if err := os.MkdirAll(d, 0o755); err != nil {
		l.warn(agent, "cannot make its cache folder %s: %v", d, err)
	}
	return d
}
