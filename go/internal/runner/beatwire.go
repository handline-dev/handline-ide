package runner

import (
	"github.com/handline/handline/go/internal/housekeeping"
	"time"

	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/scheduler/procload"
)

// BeatEvery is how long a runner waits after the master answered its heartbeat before it sends the next: one is in flight at a time.
const BeatEvery = 15 * time.Second

// Beat is what a runner's heartbeat says of it.
type Beat struct {
	Version string `json:"version"`
	// Wire and MinWire are this build's (wire.go): the master gives work to a runner Compatible with it, whatever its Version.
	Wire     int    `json:"wire"`
	MinWire  int    `json:"min_wire"`
	Platform string `json:"platform"` // GOOS/GOARCH: a master hands its build only to a runner of its own
	// Schema is the latest board step this build knows: a board needing a later one is not for this machine to take over.
	Schema int `json:"schema,omitempty"`
	// BuildRefused is why this runner refused the master's build (a sha256 that did not match), "" when it did not.
	BuildRefused string        `json:"build_refused,omitempty"`
	Boot         string        `json:"boot"` // the machine's boot: another one means it restarted, and what ran there is gone
	Load         Load          `json:"load"`
	Sessions     []BeatSession `json:"sessions"`
	// Rescued is the work of sessions taken back that this machine still holds only on a local branch, until the main computer says it holds it.
	Rescued  []BeatRescue  `json:"rescued,omitempty"`
	Accounts []BeatAccount `json:"accounts"`
	Has      Has           `json:"has"`
	Battery  bool          `json:"battery"` // the machine runs on its battery now
	// Metered is that the network is cellular data or in Low Data Mode; LowData that it is only the latter. Mark reads both.
	Metered bool `json:"metered,omitempty"`
	LowData bool `json:"low_data,omitempty"`
	// Door is where this machine would serve as master (its -listen and certificate), nil when it has no network door.
	Door *Door `json:"door,omitempty"`
	// SetAside is the board this machine set aside when a newer master outranked it as master, nil when it set none aside so.
	SetAside *joined.SetAside `json:"set_aside,omitempty"`
	// TakeOverFailed is a take over of this machine's that did not finish, until the main computer has it.
	TakeOverFailed *joined.Failure `json:"take_over_failed,omitempty"`
	// App is the Mac app around this runner (a cluster engine's), nil for none.
	App *App `json:"app,omitempty"`
	// Origins is what each folder of the workspaces on this machine is cloned from, by folder ("" for none another machine can
	// reach), nil when the master named no folders.
	Origins map[string]string `json:"origins,omitempty"`
	// Unpushed is how many branches of each of those folders are only on this machine (projectdir.Unpushed), by folder.
	Unpushed map[string]int `json:"unpushed,omitempty"`
	// Jobs is each agent with detached jobs recorded here: the answer names those that are no longer agents, whose jobs are forgotten.
	Jobs []string `json:"jobs,omitempty"`
	// GitHub is each person connected to GitHub on this machine, whose seats here commit and push as it.
	GitHub       []BeatGitHub `json:"github,omitempty"`
	GitHubUnread []string     `json:"github_unread,omitempty"`
	// Author is the commit author of the Handline account this machine's app is signed in to (its person's typed one, else the default
	// of their sign-in), nil when it has none: the master keeps it for the person's seats on any machine.
	Author *BeatAuthor `json:"author,omitempty"`
	// Running is what its agents started that still runs, as its cleaner's last sweep saw it.
	Running []housekeeping.Row `json:"running,omitempty"`
}

// HeldRescue identifies a rescue the main computer has copied.
type HeldRescue struct {
	Session string `json:"session"`
	SHA     string `json:"sha"`
}

// The marks a machine's network may carry (Beat.Mark).
const (
	MarkCellular = "cellular" // a phone's hotspot or tether
	MarkLowData  = "low_data" // Low Data Mode, on a network not marked as cellular
)

// Mark is the mark on the machine's network, "" for none.
func (b Beat) Mark() string {
	switch {
	case !b.Metered:
		return ""
	case b.LowData:
		return MarkLowData
	}
	return MarkCellular
}

// Where is Mark in a person's words, to follow "it is" or "not sent".
func (b Beat) Where() string {
	if b.Mark() == MarkLowData {
		return "in Low Data Mode"
	}
	return "on cellular data"
}

// BeatAuthor is a commit author: the name and email its commits carry.
type BeatAuthor struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// Door is an address a master serves (host:port), its certificate's fingerprint ("" for a plain door) and the fingerprint of the ML-DSA-65
// key the door signs each connection with ("" for a plain door, or from a machine older than the key), so a runner that moves to this
// machine as master pins the key as well as the certificate.
type Door struct {
	Addr   string `json:"addr"`
	FP     string `json:"fp"`
	Signer string `json:"sg,omitempty"`
}

// NodeDoor is one of the shared devices and its door, as a heartbeat's answer lists them: where a runner looks for the master.
type NodeDoor struct {
	Node string `json:"node"`
	Door
}

// Load is the machine as a heartbeat measured it; a figure it could not read is 0, a CPU figure nil.
type Load struct {
	Cores int `json:"cores"`
	// CPU is what every process used, AgentsCPU its sessions' process trees' part, in percent of the whole machine (procload.Busy);
	// nil when the runner has no reading yet, or is older than the field.
	CPU       *float64 `json:"cpu_pct,omitempty"`
	AgentsCPU *float64 `json:"agents_cpu_pct,omitempty"`
	RAMTotal  int64    `json:"ram_total"`
	RAMFree   int64    `json:"ram_free"`
	// AgentsRSS is the memory its sessions' process trees use.
	AgentsRSS int64 `json:"agents_rss"`
	// Pressure is sysres.Machine.Pressure; 0 from a runner that is older than the field or not on macOS.
	Pressure int `json:"mem_pressure,omitempty"`
}

// BeatSession is a session the runner holds: its agent, terminal, and the servers its agent's processes listen on, lowest port first.
type BeatSession struct {
	Agent   string            `json:"agent"`
	Handle  string            `json:"handle"`
	Session string            `json:"session,omitempty"`
	Servers []procload.Server `json:"servers,omitempty"`
	// Work is the commit its worktree last made and the repository folder as this machine has it: the main computer copies it.
	Work *BeatWork `json:"work,omitempty"`
	// Ended is that nothing has run in the session's pane for a minute: its CLI and its Chat holder are gone, and what is left is a shell.
	Ended bool `json:"ended,omitempty"`
}

// BeatRescue is the work of a taken-back session kept on a branch of the repository folder Repo: the commit the main computer copies.
type BeatRescue struct {
	Agent   string `json:"agent"`
	Session string `json:"session,omitempty"`
	Repo    string `json:"repo"`
	SHA     string `json:"sha"`
}

// BeatWork is the work a session has committed.
type BeatWork struct {
	Repo string `json:"repo"`
	SHA  string `json:"sha"`
}

// BeatAccount is a logged-in account folder on the runner, with its vendor ("" for Claude), the email it is logged in as (Claude's only:
// another vendor's is not read), its config dir (relative to the home whose logins it uses, Config.AccountsHome), its newest usage
// reading, and whether its login was refused even after a real turn.
type BeatAccount struct {
	Name        string       `json:"name"`
	Vendor      string       `json:"vendor,omitempty"`
	Email       string       `json:"email"`
	Dir         string       `json:"dir"`
	Reading     *BeatReading `json:"reading,omitempty"`
	LoginFailed bool         `json:"login_failed,omitempty"`
	// MasterLogin is whether a login the master started made the folder (team.MasterLoginMark), for the account it is named after.
	MasterLogin bool `json:"master_login,omitempty"`
	// Models is every model the account can run there (team.HeldModels), left out when not read or by an older runner.
	Models []string `json:"models,omitempty"`
}

// BeatReading is a usage reading (usage.Reading): how long ago it was read and, where the vendor's CLI keeps its figures in its own
// files, how long ago the vendor gave them (nil for another), by this machine's clock (the master's may differ), each window's percent
// used and reset, and its extra usage; Extra nil is unknown.
type BeatReading struct {
	AgeS     int64        `json:"age_s"`
	SaidAgeS *int64       `json:"said_age_s,omitempty"`
	Windows  []BeatWindow `json:"windows"`
	Extra    *BeatExtra   `json:"extra,omitempty"`
	// Plan is the plan the vendor named with the figures (codex's plan_type), "" none; an older runner sends none.
	Plan string `json:"plan,omitempty"`
}

// BeatExtra is a reading's extra usage (usage.Extra); Cap or Spent nil is not named, Currency "" none named.
type BeatExtra struct {
	On       bool     `json:"on"`
	Cap      *float64 `json:"cap"`
	Spent    *float64 `json:"spent"`
	Currency string   `json:"currency,omitempty"`
}

// BeatWindow is one window of a BeatReading; Pct nil is not read, Reset 0 unknown.
type BeatWindow struct {
	Minutes int   `json:"minutes"`
	Pct     *int  `json:"pct"`
	Reset   int64 `json:"reset,omitempty"`
}

// Has is what the runner has for an agent's work.
type Has struct {
	CLIs        []string          `json:"clis"`                   // the agent CLIs on its PATH
	CLIVersions map[string]string `json:"cli_versions,omitempty"` // the version of each, by vendor
	CLIUpdates  map[string]bool   `json:"cli_updates,omitempty"`  // whether each installed CLI can be updated here
	CLIInstalls map[string]bool   `json:"cli_installs,omitempty"` // whether each vendor's missing CLI can be installed here
	MCP         []string          `json:"mcp"`                    // the MCP servers its accounts set up whose program is there
	Xcode       bool              `json:"xcode"`                  // Xcode is installed
	Simulators  []string          `json:"simulators"`             // the iOS simulators it has
}
