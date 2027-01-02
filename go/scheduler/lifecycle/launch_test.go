package lifecycle

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	cli "github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/github"
	"github.com/handline/handline/go/data/lessons"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/peer"
	"github.com/handline/handline/go/kit/testfiles"
	"github.com/handline/handline/go/kit/yamlcompat"
	"github.com/handline/handline/go/protocol/sessiontoken"
	"github.com/handline/handline/go/scheduler/access"
)

// fakeDriver has no account facts of its own: the launch tests never ask.
type fakeDriver struct {
	vendor string
	resume string // the resume's spelling, --resume when ""
	cli.Account
}

func (d fakeDriver) Name() string { return d.vendor }
func (d fakeDriver) IsResume(extra []string) bool {
	return len(extra) > 0 && extra[0] == d.ResumeArgv("")[0]
}
func (d fakeDriver) ResumeArgv(s string) []string {
	if d.resume == "" {
		return []string{"--resume", s}
	}
	return []string{d.resume, s}
}
func (fakeDriver) ResumeFile(config, s string) string   { return claudeFile(config, s) }
func (fakeDriver) Screen() term.Driver                  { return term.Blind{} }
func (fakeDriver) Binary() string                       { return "/bin/vendor" }
func (fakeDriver) Hooks() cli.Hooks                     { return nil }
func (fakeDriver) Deliver(cli.DeliverEnv) cli.Port      { return nil }
func (fakeDriver) AutoModeArgv() []string               { return []string{"--permission-mode", "auto"} }
func (fakeDriver) PermissionModeArgv(m string) []string { return []string{"--permission-mode", m} }
func (fakeDriver) LaunchArgv(exe string, o cli.LaunchArgs) []string {
	argv := []string{exe, "--effort", o.Effort, "--disallowed", o.Disallowed}
	if o.LeanPrompt {
		argv = append(argv, "--lean")
	}
	return argv
}
func (fakeDriver) LaunchEnv(o cli.LaunchEnvArgs) map[string]string {
	if o.NoSilenceReminder {
		return map[string]string{"QUIET_TURNS": "1"}
	}
	return nil
}
func (fakeDriver) PromptArgv(p string) []string                { return []string{"--", p} }
func (fakeDriver) TranscriptDir(string, string) (string, bool) { return "", false }

type fakeVendors struct{ account string }

func (fakeVendors) ForAgent(string) (cli.Agent, error) { return fakeDriver{vendor: "claude"}, nil }
func (fakeVendors) AgentVendor(string) string          { return "claude" }
func (v fakeVendors) AccountVendor(string) string      { return v.account }
func (fakeVendors) ConfigDir(string) string            { return "" }

type fakeUsage struct {
	st      AccountStatus
	by      map[string]AccountStatus
	pick    string
	others  int
	midTurn []string // the agents MidTurn names
	head    map[string]float64
	stand   map[string]usage.Standing // Standing by account; unlisted has no gap
	reasons []usage.Reason            // PickReasons
	manual  bool                      // account_split manual
	unfit   map[string]bool           // StartFit: the accounts that do not fit
	asked   *[]string                 // the candidates PickAccount was given
	names   map[string]string         // Label by account; unlisted is its key
	refuse  map[string]bool           // accounts the pick refuses whatever their wall (a stale or unknown reading)
	over    map[string]bool           // the accounts over their pace
}

func (u fakeUsage) ManualSplit(string) bool { return u.manual }

func (u fakeUsage) Standing(acct, _ string) usage.Standing { return u.stand[acct] }
func (u fakeUsage) Headroom(acct string) (float64, bool) {
	h, ok := u.head[acct]
	return h, ok
}
func (u fakeUsage) MidTurn(_ db.Q, agent string) []string {
	return slices.DeleteFunc(slices.Clone(u.midTurn), func(a string) bool { return a == agent })
}

// StartFit: an account listed in unfit does not fit; any other fits.
func (u fakeUsage) StartFit(acct, _ string) string {
	if u.unfit[acct] {
		return "unfit"
	}
	return ""
}

func (u fakeUsage) Read(acct string) AccountStatus {
	if st, ok := u.by[acct]; ok {
		return st
	}
	return u.st
}
func (u fakeUsage) ReadAs(acct, _ string) AccountStatus { return u.Read(acct) }
func (fakeUsage) ShortBlock() int                       { return 95 }
func (u fakeUsage) Label(acct string) string {
	if n, ok := u.names[acct]; ok {
		return n
	}
	return acct
}
func (fakeUsage) LongBlock() int { return 98 }

// Wall: a trusted fill at the block is the wall, the shortest window first.
func (u fakeUsage) Wall(acct, _ string) *usage.Wall {
	st := u.Read(acct)
	if st.ShortTrusted != nil && *st.ShortTrusted >= u.ShortBlock() {
		return &usage.Wall{Pct: *st.ShortTrusted, Label: st.ShortLabel, Reset: st.ShortReset}
	}
	if st.LongTrusted != nil && *st.LongTrusted >= u.LongBlock() {
		return &usage.Wall{Pct: *st.LongTrusted, Label: st.LongLabel, Reset: st.LongReset, Long: true}
	}
	return nil
}

// PickAccount takes pick when it is a candidate, else the first candidate under its wall that fits a start.
func (u fakeUsage) PickAccount(c []string, a string) string {
	if u.asked != nil {
		*u.asked = c
	}
	c = slices.DeleteFunc(slices.Clone(c), func(acct string) bool { return u.refuse[acct] })
	if slices.Contains(c, u.pick) {
		return u.pick
	}
	for _, acct := range c {
		if u.StartFit(acct, a) == "" && u.Admit(acct, a, "", "").Fits {
			return acct
		}
	}
	return ""
}
func (u fakeUsage) PickBeside(c []string, a string) string      { return u.PickAccount(c, a) }
func (u fakeUsage) PickReasons([]string, string) []usage.Reason { return u.reasons }
func (fakeUsage) NotFor(string, string) bool                    { return false }
func (u fakeUsage) OverPace(accts []string) string {
	for _, a := range accts {
		if !u.over[a] {
			return ""
		}
	}
	return "over its pace"
}

// Admit hands verdict.Admit the facts the fixtures stand for: a trusted fill at the block is the wall.
func (u fakeUsage) Admit(acct, _, _, _ string) verdict.Admission {
	in := verdict.Account{Assignable: true}
	if st := u.Read(acct); st.ShortTrusted != nil && *st.ShortTrusted >= u.ShortBlock() {
		in.Wall = fmt.Sprintf("5h usage at the wall (%d%%)", *st.ShortTrusted)
	}
	return verdict.Admit(in)
}

type fakeAccounts struct{ loggedIn bool }

func (a fakeAccounts) MayStart(string) bool                   { return a.loggedIn }
func (fakeAccounts) LoginCommand(acct string) (string, error) { return "login " + acct, nil }
func (fakeAccounts) EnvFrom(base map[string]string, acct, agent string) map[string]string {
	env := maps.Clone(base)
	if env == nil {
		env = map[string]string{}
	}
	env["HANDLINE_ACCOUNT"], env["HANDLINE_AGENT"] = acct, agent
	return env
}

type launchRig struct {
	l     *Launcher
	warns []string
	execd []string
	argv  []string
}

func newLaunchRig(t *testing.T) *launchRig {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HANDLINE_AGENT", "")
	t.Setenv("HANDLINE_HOME", home)
	r := &launchRig{}
	teamtest.Set(t, home, "ann", "vendor", "claude", "model", "m1", "effort", "high")
	teamtest.Account(t, home, "main") // the account the tests launch on
	roster := team.NewRoster(home)
	r.l = &Launcher{Q: teamtest.DB(t, home), Home: home, Roster: roster, Tokens: sessiontoken.New(home), Ports: LaunchPorts{
		Usage:          fakeUsage{st: AccountStatus{Exists: true}},
		Accounts:       fakeAccounts{true},
		Vendors:        fakeVendors{"claude"},
		CurrentAccount: func(db.Q, string) string { return "" },
		TeamRules:      func(string) []string { return nil },
		Routing:        func() *team.Team { return nil },
	}}
	return r
}

// site is the caller the rig launches for: this process's folder, in a terminal.
func (r *launchRig) site() *Site {
	cwd, _ := os.Getwd()
	return &Site{Cwd: cwd, Env: map[string]string{}, Handle: "term_1", WorktreeID: "wt_1", PID: os.Getpid(), HlExe: "hl"}
}

func (r *launchRig) build(agent string, extra []string, force bool, account string) ([]string, map[string]string, error) {
	return r.l.Build(r.site(), agent, extra, force, account)
}

// prepare is a launch to its end; what a caller would exec is kept in execd (the command, then its environment) and argv.
func (r *launchRig) prepare(agent string, extra []string, force bool, promptFile, account, why, by string) error {
	site := r.site()
	site.Warn = func(s string) { r.warns = append(r.warns, s) }
	got, err := r.l.Prepare(site, agent, extra, force, promptFile, account, why, by)
	if err != nil {
		return err
	}
	r.execd = append([]string{got.Argv[0]}, got.Env...)
	r.argv = got.Argv
	return nil
}

func TestBuildRefusesWhatMustNotGoAhead(t *testing.T) {
	r := newLaunchRig(t)
	cases := []struct {
		name string
		set  func()
		want string
	}{
		{"account of another vendor", func() { r.l.Ports.Vendors = fakeVendors{"codex"} }, "is a codex account, but it runs claude"},
		{"account not logged in", func() { r.l.Ports.Accounts = fakeAccounts{false} }, "is not logged in.\nA human has to do this once"},
		{"short window at the wall", func() {
			pct := 96
			r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true, ShortTrusted: &pct, ShortLabel: "5h", ShortReset: 1700000000}}
		}, "is at 96% of the 5h limit - refusing to start.\nresets at 1700000000; use --force to override"},
	}
	for _, c := range cases {
		r.l.Ports.Vendors, r.l.Ports.Accounts = fakeVendors{"claude"}, fakeAccounts{true}
		r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true}}
		c.set()
		_, _, err := r.build("ann", nil, false, "main")
		ref, ok := err.(*Refusal)
		if !ok || !strings.Contains(ref.Msg, c.want) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	// --force passes the wall.
	pct := 96
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true, ShortTrusted: &pct}}
	if _, _, err := r.build("ann", nil, true, "main"); err != nil {
		t.Fatalf("force: %v", err)
	}
}

func TestBuildPutsTheModeAfterTheVendorsLineAndTheCallersArgsLast(t *testing.T) {
	r := newLaunchRig(t)
	r.l.Ports.CurrentAccount = func(db.Q, string) string { return "main" } // a resume goes back to its recorded account
	argv, env, err := r.build("ann", []string{"--resume", "s1"}, false, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(argv, " "); !strings.HasPrefix(got, "/bin/vendor --effort high --disallowed "+DisallowedTools+" --lean --permission-mode auto") || !strings.HasSuffix(got, "--resume s1") {
		t.Fatalf("%s", got)
	}
	if env["HANDLINE_ACCOUNT"] != "main" {
		t.Fatalf("%v", env)
	}
	// A mode of the caller's own wins and is not doubled.
	argv, _, _ = r.build("ann", []string{"--permission-mode=plan"}, false, "main")
	if strings.Count(strings.Join(argv, " "), "permission-mode") != 1 {
		t.Fatalf("%v", argv)
	}
}

func TestALaunchFromAPaneStampedForAnotherAgentIsRefused(t *testing.T) {
	r := newLaunchRig(t)
	stamp := "bob"
	r.l.Ports.PaneAgent = func(string) string { return stamp }
	if err := r.prepare("ann", nil, false, "", "main", "", ""); err == nil || !strings.Contains(err.Error(), "opened for bob") || r.execd != nil {
		t.Fatalf("refused: %v, exec %v", err, r.execd)
	}
	for _, own := range []string{"ann", ""} { // her own pane, or one the daemon did not stamp
		stamp = own
		if err := r.prepare("ann", nil, false, "", "main", "", ""); err != nil || r.execd == nil {
			t.Fatalf("stamp %q: %v", own, err)
		}
	}
}

// The pane the daemon opened for ann runs process 100; hl launch typed there is 200 under it. Only a process in that tree, asking for
// ann and naming that pane, is in her own pane.
func TestOnlyAProcessUnderThePaneOpenedForTheAgentIsInItsOwnPane(t *testing.T) {
	r := newLaunchRig(t)
	parent := map[int]int{100: 50, 200: 100, 300: 200, 400: 1, 500: 60, 600: 50, 700: 700}
	r.l.Tokens = &sessiontoken.Tokens{Lookup: func(pid int) (peer.Proc, bool) {
		pp, ok := parent[pid]
		return peer.Proc{PPid: pp}, ok
	}}
	stamps := map[string]string{"%1": "ann", "%2": "bob", "%3": "", "%4": "ann"}
	pids := map[string]int{"%1": 100, "%2": 600, "%3": 100} // %4: the host cannot say what it runs
	r.l.Ports.PaneAgent = func(h string) string { return stamps[h] }
	r.l.Ports.PanePid = func(h string) int { return pids[h] }
	for _, c := range []struct {
		why, agent, handle string
		pid                int
		want               bool
	}{
		{"hl launch typed in her pane", "ann", "%1", 200, true},
		{"a process further down that tree", "ann", "%1", 300, true},
		{"the pane's own process", "ann", "%1", 100, true},
		{"no pane named", "ann", "", 200, false},
		{"another agent's pane", "ann", "%2", 600, false},
		{"her pane named for another agent", "bob", "%1", 200, false},
		{"a pane stamped for no agent", "ann", "%3", 200, false},
		{"a pane no process is known for", "ann", "%4", 200, false},
		{"a process whose parent is gone", "ann", "%1", 400, false},
		{"a process under another tree", "ann", "%1", 500, false},
		{"a process the kernel does not know", "ann", "%1", 999, false},
		{"a process that is its own parent", "ann", "%1", 700, false},
		{"no agent named", "", "%3", 200, false},
	} {
		if got := r.l.InOwnPane(c.agent, c.handle, c.pid); got != c.want {
			t.Errorf("%s: %v", c.why, got)
		}
	}
	r.l.Ports.PanePid = nil
	if r.l.InOwnPane("ann", "%1", 200) {
		t.Error("in her pane though no pane's process is known")
	}
	r.l.Ports.PaneAgent, r.l.Ports.PanePid = nil, func(h string) int { return pids[h] }
	if r.l.InOwnPane("ann", "%1", 200) {
		t.Error("in her pane though no pane is stamped")
	}
}

func TestExecAgentKeepsHowItStartedAndWhereItRunsThenExecs(t *testing.T) {
	r := newLaunchRig(t)
	if err := db.SetHandoff(r.l.Q, "ann", "left off here"); err != nil {
		t.Fatal(err)
	}
	if err := r.prepare("ann", nil, false, "", "main", "wake", "handline"); err != nil {
		t.Fatal(err)
	}
	if len(r.execd) == 0 || r.execd[0] != "/bin/vendor" {
		t.Fatalf("not exec'd: %v", r.execd)
	}
	if h, _ := db.GetHandoff(r.l.Q, "ann"); h != "" {
		t.Fatalf("a launch nobody waited on leaves no handoff behind: %q", h)
	}
	row, err := db.GetAgentState(r.l.Q, "ann")
	if err != nil || row == nil {
		t.Fatalf("%v %v", row, err)
	}
	if row.Terminal.String != "term_1" || row.Worktree.String != "wt_1" || row.Account.String != "main" || row.LaunchParts.String == "" {
		t.Fatalf("%+v", row)
	}
	// With a prompt file the handoff is left for the daemon, and the file is taken.
	_ = db.SetHandoff(r.l.Q, "ann", "again")
	pf := filepath.Join(t.TempDir(), "p")
	_ = os.WriteFile(pf, []byte("hello"), 0o644)
	if err := r.prepare("ann", nil, false, pf, "main", "", ""); err != nil {
		t.Fatal(err)
	}
	if h, _ := db.GetHandoff(r.l.Q, "ann"); h != "again" {
		t.Fatalf("%q", h)
	}
	if _, err := os.Stat(pf); err == nil {
		t.Fatal("prompt file kept")
	}
}

func TestAHandLaunchStartsTheFirstTurnWhenThereIsWorkToPickUp(t *testing.T) {
	r := newLaunchRig(t)
	last := func() string { return r.argv[len(r.argv)-1] }
	_ = db.SetHandoff(r.l.Q, "ann", "h")
	if err := r.prepare("ann", nil, false, "", "main", "", ""); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(last(), "handoff is in your system prompt") {
		t.Fatalf("with a handoff: %v", r.argv)
	}
	tid, _ := db.NewTask(r.l.Q, "held", "ann", "boss", 0, 2, "", 0, "")
	if err := db.SetCurrentTask(r.l.Q, "ann", tid, true); err != nil {
		t.Fatal(err)
	}
	if err := r.prepare("ann", nil, false, "", "main", "", ""); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(last(), fmt.Sprintf("hl task show T%d", tid)) {
		t.Fatalf("holding a task: %v", r.argv)
	}
	_ = db.SetCurrentTask(r.l.Q, "ann", 0, false)
	if err := r.prepare("ann", nil, false, "", "main", "", ""); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(r.argv, "--") {
		t.Fatalf("nothing to pick up, no prompt: %v", r.argv)
	}
}

func TestARefusedLaunchLeavesThePromptFileAndExecsNothing(t *testing.T) {
	r := newLaunchRig(t)
	r.l.Ports.Accounts = fakeAccounts{false}
	pf := filepath.Join(t.TempDir(), "p")
	_ = os.WriteFile(pf, []byte("hello"), 0o644)
	if err := r.prepare("ann", nil, false, pf, "main", "", ""); err == nil {
		t.Fatal("expected refusal")
	}
	if _, err := os.Stat(pf); err != nil || r.execd != nil {
		t.Fatalf("%v %v", err, r.execd)
	}
}

func addAccounts(t *testing.T, r *launchRig, names ...string) {
	t.Helper()
	for _, n := range names {
		if err := os.MkdirAll(teamtest.AccountDir(t, r.l.Home, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRoomIsTheLoggedInAccountNothingSaysIsBad(t *testing.T) {
	r := newLaunchRig(t)
	if got := r.l.NoRoom("ann"); got != "no account is registered - add one in the app's AI accounts page first" {
		t.Fatal(got)
	}
	addAccounts(t, r, "a", "b")
	r.l.Ports.Accounts = fakeAccounts{false}
	if got := r.l.NoRoom("ann"); !strings.Contains(got, "no account is logged in") || !strings.Contains(got, "login a") {
		t.Fatal(got)
	}
	r.l.Ports.Accounts = fakeAccounts{true}
	if got := r.l.placed("ann"); got != "a" {
		t.Fatalf("first fit: %q", got)
	}
	r.l.Ports.Usage = fakeUsage{pick: "b"}
	if got := r.l.ChooseAccount("ann", false, ""); got != "b" {
		t.Fatalf("picked: %q", got)
	}
	if got := r.l.ChooseAccount("ann", false, "a"); got != "a" {
		t.Fatalf("a move's destination stands: %q", got)
	}
	r.l.Ports.CurrentAccount = func(db.Q, string) string { return "b" }
	if got := r.l.ChooseAccount("ann", true, ""); got != "b" {
		t.Fatalf("a resume goes back: %q", got)
	}
	if got := r.l.ChooseAccount("ann", true, "a"); got != "a" {
		t.Fatalf("a moved resume goes where it was moved: %q", got)
	}
}

func TestAWalledWakeNamesTheAccountThatFreesFirst(t *testing.T) {
	r := newLaunchRig(t)
	addAccounts(t, r, "a", "b")
	walled := func(pct int, reset int64) AccountStatus {
		return AccountStatus{Exists: true, ShortTrusted: &pct, ShortLabel: "5h", ShortReset: reset}
	}
	r.l.Ports.Usage = fakeUsage{by: map[string]AccountStatus{"a": walled(97, 2000), "b": walled(99, 1000)}}
	if r.l.placed("ann") != "" {
		t.Fatal("a full account has no room")
	}
	row := &db.AgentState{Agent: "ann", ClosedAt: sql.NullInt64{Int64: 5, Valid: true}}
	w := r.l.WakeWait(r.l.Q, "ann", row)
	if w == nil || w.Account != "b" || w.Pct != 99 || w.Assumed {
		t.Fatalf("%+v", w)
	}
	if got := DescribeWakeWait(w); !strings.HasPrefix(got, "waiting for b's 5h window (99%, rolls over ") {
		t.Fatal(got)
	}
	if got := r.l.NoRoom("ann"); !strings.HasPrefix(got, "no account can take one more agent - waiting for b's") {
		t.Fatal(got)
	}
	// Each account's reason from the pick is named, by its label, before the account that frees first.
	r.l.Ports.Usage = fakeUsage{by: map[string]AccountStatus{"a": walled(97, 2000), "b": walled(99, 1000)}, names: map[string]string{"a": "Work"},
		reasons: []usage.Reason{{Account: "a", Why: "5h usage at the wall (97%)"}, {Account: "b", Why: "5h usage at the wall (99%)"}}}
	if got := r.l.NoRoom("ann"); !strings.HasPrefix(got, "no account can take one more agent (Work: 5h usage at the wall (97%); b: 5h usage at the wall (99%)) - waiting for b's") {
		t.Fatal(got)
	}
	// One person-chosen account says what stands against it.
	if got := r.l.mayTake("ann", "a", ForAPerson).Why; got != "cannot take it: 5h usage at the wall (97%)" {
		t.Fatal(got)
	}
	// A start with every account paused waits on one, as at a wall, rather than being refused at the launch.
	r.l.Ports.Usage = fakeUsage{by: map[string]AccountStatus{"a": {Exists: true, Paused: true}, "b": {Exists: true, Paused: true}}}
	if pw := r.l.WakeWait(r.l.Q, "ann", row); pw == nil || !pw.Paused {
		t.Fatalf("every account paused: %+v", pw)
	}
	r.l.Ports.Usage = fakeUsage{by: map[string]AccountStatus{"a": walled(97, 2000), "b": walled(99, 1000)}}
	if got := r.l.WakeWaitReason(r.l.Q, "ann", row); got != DescribeWakeWait(w) {
		t.Fatal(got)
	}
	// A resume is pinned to the account it is tied to, and a guess says so.
	row.ResumeSession = sql.NullString{String: "s1", Valid: true}
	r.l.Ports.AccountReading = func(db.Q, string) (string, string, bool) { return "a", "assumed", true }
	if w := r.l.WakeWait(r.l.Q, "ann", row); w == nil || w.Account != "a" || !w.Assumed ||
		!strings.Contains(DescribeWakeWait(w), "assumed account a") {
		t.Fatalf("%+v", w)
	}
	// Open and live agents are never walled; a longest-window wall reads as a date.
	if r.l.WakeWait(r.l.Q, "ann", &db.AgentState{}) != nil {
		t.Fatal("an open agent was walled")
	}
	if got := WaitClock(&WakeWait{}, "?"); got != "?" {
		t.Fatal(got)
	}
	if got := WaitClock(&WakeWait{Reset: 86400 * 3, IsLong: true}, "?"); len(got) != len("01-02 15:04") {
		t.Fatal(got)
	}
}

func TestCommandForNamesTheLaunchAndQuotesWhatIsGiven(t *testing.T) {
	t.Setenv("HANDLINE_BIN", "/x/hl")
	if got := CommandFor("", "", "", "ann"); got != "/x/hl launch ann" {
		t.Fatal(got)
	}
	if got := CommandFor("acct 2", "wake up", "boss", "ann"); got != "/x/hl launch ann --account 'acct 2' --why 'wake up' --by boss" {
		t.Fatal(got)
	}
}

// partsJSON is FingerprintParts as one comparable string.
func partsJSON(l *Launcher, agent string) (string, error) {
	p, err := l.FingerprintParts(agent)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(p)
	return string(b), err
}

func TestLaunchPortAnswersForTheLauncher(t *testing.T) {
	r := newLaunchRig(t)
	p := LaunchPort{r.l}
	if p.ChooseAccount(r.l.Q, "ann") {
		t.Fatal("no account registered")
	}
	addAccounts(t, r, "a")
	if !p.ChooseAccount(r.l.Q, "ann") || p.NoRoom("ann") == "" {
		t.Fatal("room expected")
	}
	if cmd, err := p.CommandFor("ann", "a", "why", ""); err != nil || !strings.Contains(cmd, "launch ann --account a --why why") {
		t.Fatal(cmd, err)
	}
	if p.WakeWait(r.l.Q, "ann", &db.AgentState{}) != nil {
		t.Fatal("walled")
	}
	if p.DescribeWakeWait(&WakeWait{Account: "a", Window: "5h", Pct: 99}) == "" {
		t.Fatal("empty")
	}
}

func TestALaunchWithoutTheTokenStoreIsRefusedNotRunBare(t *testing.T) {
	r := newLaunchRig(t)
	r.l.Tokens = nil
	if _, _, err := r.build("ann", nil, false, "main"); err == nil || !strings.Contains(err.Error(), "token store") {
		t.Fatalf("%v", err)
	}
	if err := r.prepare("ann", nil, false, "", "main", "", ""); err == nil || r.execd != nil {
		t.Fatalf("%v %v", err, r.execd)
	}
}

func TestTheFounderKeyFolderIsHiddenFromTheSession(t *testing.T) {
	r := newLaunchRig(t)
	hide := ""
	r.l.Ports.Vendors = hidingVendors{&hide}
	if err := r.prepare("ann", nil, false, "", "main", "", ""); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(hide, r.l.Tokens.HiddenFolders()[0]) {
		t.Fatalf("hidden %q", hide)
	}
}

func TestCodexRolloutPoolsAreOnTheMachineWhereTheSessionRuns(t *testing.T) {
	const sandboxEnabled = true
	const force = false
	const resuming = false
	rig := newLaunchRig(t)
	local := filepath.Join(rig.l.Home, "codex-local")
	runner := filepath.Join(rig.l.Home, "codex-runner")
	if err := os.MkdirAll(teamtest.AccountDir(t, rig.l.Home, "main"), 0o755); err != nil {
		t.Fatal(err)
	}
	teamtest.Set(t, rig.l.Home, "ann", "vendor", codex.Vendor, "sandbox", sandboxEnabled)
	rig.l.Ports.Vendors = rolloutVendors{fakeVendors{account: "codex"}, local}
	rig.l.Ports.Held = func(string) team.Held { return team.Held{Deny: []string{"Bash"}} }
	_, env, err := rig.build("ann", nil, force, "main")
	if err != nil || !codex.DeniedTool("Bash", env[codex.DeniedToolsEnv]) {
		t.Fatalf("launch denied tools: %q, %v", env[codex.DeniedToolsEnv], err)
	}
	for _, launch := range []struct {
		machine machine
		dir     string
	}{{machine{}, local}, {machine{node: "runner", dirs: map[string]string{"runner-only": runner}}, runner}} {
		_, confined, err := rig.l.launchArgs(rig.site(), launch.machine, rolloutDriver{}, "ann", nil, resuming)
		if err != nil || !slices.Contains(confined.Hide, filepath.Join(launch.dir, "sessions")) ||
			!slices.Contains(confined.Hide, filepath.Join(launch.dir, "archived_sessions")) {
			t.Fatalf("rollout folders for %s: %q, %v", launch.dir, confined.Hide, err)
		}
	}
}

type rolloutVendors struct {
	fakeVendors
	configDir string
}

func (v rolloutVendors) ConfigDir(string) string            { return v.configDir }
func (v rolloutVendors) ForAgent(string) (cli.Agent, error) { return rolloutDriver{}, nil }

func (rolloutVendors) AgentVendor(string) string { return codex.Vendor }

type rolloutDriver struct{ codex.Driver }

func (rolloutDriver) Binary() string   { return "/bin/vendor" }
func (rolloutDriver) Hooks() cli.Hooks { return nil }

// SandboxRefusal takes this machine's stand-in binary as a codex new enough; a runner's reported version is still read.
func (d rolloutDriver) SandboxRefusal(exe string, reported *string) string {
	if reported == nil {
		return ""
	}
	return d.Driver.SandboxRefusal(exe, reported)
}

type hidingVendors struct{ hide *string }

func (v hidingVendors) ForAgent(string) (cli.Agent, error) {
	return hidingDriver{fakeDriver{vendor: "claude"}, v.hide}, nil
}
func (hidingVendors) AgentVendor(string) string   { return "claude" }
func (hidingVendors) AccountVendor(string) string { return "claude" }
func (hidingVendors) ConfigDir(string) string     { return "" }

type hidingDriver struct {
	fakeDriver
	hide *string
}

func (d hidingDriver) LaunchArgv(exe string, o cli.LaunchArgs) []string {
	*d.hide = strings.Join(o.Hide, "\n")
	return d.fakeDriver.LaunchArgv(exe, o)
}

// No cap: however many are on its own account, a resume waits there only while it is paused.
func TestAResumeWaitsOnItsOwnAccountOnlyWhileItIsPaused(t *testing.T) {
	r := newLaunchRig(t)
	r.l.Ports.AccountReading = func(db.Q, string) (string, string, bool) { return "a", "recorded", true }
	q := r.l.Q
	_ = sessiontest.Set(q, "ann", states.Idle, 0, "")
	sessiontest.Close(q, "ann", "s-ann")
	row, _ := db.GetAgentState(q, "ann")
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true}, others: 9}
	if w := r.l.WakeWait(q, "ann", row); w != nil {
		t.Fatalf("nine agents on it held the resume: %+v", w)
	}
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true, Paused: true}}
	if w := r.l.WakeWait(q, "ann", row); w == nil || !w.Paused {
		t.Fatalf("a paused account held nothing: %+v", w)
	}
}

// Place hands the pick every account the agent may use, less a paused one and those this attempt left out, and goes where it says; a
// walled account is the pick's to refuse.
func TestPlaceGoesWhereThePickSaysOverTheAccountsItMayUse(t *testing.T) {
	r := newLaunchRig(t)
	pct := 10
	ok := AccountStatus{Exists: true, ShortTrusted: &pct}
	var asked []string
	r.l.Ports.CurrentAccount = func(db.Q, string) string { return "a" }
	r.l.Ports.Usage = fakeUsage{st: ok, by: map[string]AccountStatus{"paused": {Exists: true, ShortTrusted: &pct, Paused: true}}, pick: "b",
		asked: &asked}
	home, q := r.l.Home, r.l.Q
	for _, a := range []string{"a", "b", "c", "paused"} {
		os.MkdirAll(teamtest.AccountDir(t, home, a), 0o755)
	}
	_ = sessiontest.Set(q, "ann", states.Idle, 0, "")
	if got, why := r.l.Place("ann", map[string]string{"c": "did not start"}, ForTheDaemon); got != "b" || !slices.Equal(asked, []string{"a", "b"}) {
		t.Fatalf("%q %q, the pick asked over %v", got, why, asked)
	}
	if why := r.l.mayTake("ann", "paused", ForAPerson).Why; why != "is paused" {
		t.Fatalf("a move onto a paused account: %q", why)
	}
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true, ShortTrusted: func() *int { n := 99; return &n }()},
		by: map[string]AccountStatus{"paused": {Exists: true, Paused: true}}}
	if got, why := r.l.Place("ann", nil, ForTheDaemon); got != "" || !strings.HasPrefix(why, "no account can take one more agent") {
		t.Fatalf("only walled and paused left: %q %s", got, why)
	}
}

func TestAnAgentIsToldItsTeamFromTheRoster(t *testing.T) {
	r := newLaunchRig(t)
	home := r.l.Home
	for _, n := range []string{"manager", "manager/marina", "manager/keeper", "lone"} {
		teamtest.Set(t, home, n, "vendor", "claude")
	}
	k := func(n string) string { return teamtest.Key(t, home, n) }
	mgrK, devK, keeperK, loneK := k("manager"), k("manager/marina"), k("manager/keeper"), k("lone")
	tempK, err := team.NewSeat(r.l.Q, devK, 1) // a temp is no one's peer, and sees the agent it was hired from among its own
	if err != nil {
		t.Fatal(err)
	}
	tm, err := team.LoadTeam(home)
	if err != nil {
		t.Fatal(err)
	}
	r.l.Ports.Routing = func() *team.Team { return tm }
	r.l.Ports.TeamRules = func(agent string) []string {
		if err := team.SeedRules(r.l.Q, tm, 1); err != nil {
			t.Fatal(err)
		}
		return team.Rules(r.l.Q, agent, tm, func(string) string { return "" })
	}
	context := func(agent string) string {
		text, err := r.l.ContextFor(agent)
		if err != nil {
			t.Fatal(err)
		}
		return text
	}
	culture := []string{"Keep messages short", "no progress or FYI messages", "Never schedule your own wakeup", "Working with peers",
		"Check main before you open work", "founder's own words"}
	// A team that empties its rules file is not seeded again: it gets only the facts.
	context(loneK)
	lone, _ := paths.WorkspaceKeyIn(r.l.Q, "lone")
	if _, err := db.SetInstruction(r.l.Q, lone, db.PartRules, "", "p1", "", 2); err != nil {
		t.Fatal(err)
	}
	mgr, dev, scout := context(mgrK), context(devK), context(loneK)
	rules := "# Rules for team manager\n" + strings.TrimSpace(team.DefaultRules)
	for who, text := range map[string]string{"manager": mgr, "manager/marina": dev} {
		if !strings.Contains(text, rules) {
			t.Errorf("%s: the seeded team file is not in the prompt:\n%s", who, text)
		}
	}
	for _, w := range culture {
		if strings.Contains(r.l.yourTeam(mgrK), w) || strings.Contains(scout, w) {
			t.Errorf("%q is written by code, not read from the team file:\n%s", w, scout)
		}
	}
	// No one reports to anyone: the lead and a member are told the same, bar who the contact is and the lead's rules for a story and
	// for proposing its team.
	contact := "The workspace's contact is `lead`: work from another workspace comes to it, and it passes that work to the peer it fits."
	lead := "You are the workspace's contact: work from another workspace comes to you. Pass it to the peer it fits, and do your own work too.\n" +
		team.Protocol("story") + "\n" + team.Protocol("propose-agents") + "\n"
	want := map[string]string{
		mgrK:  "# Your team\nYour peers in workspace `manager`: `marina`, `keeper`.\n" + lead,
		devK:  "# Your team\nYour peers in workspace `manager`: `lead`, `keeper`.\n" + contact + "\n",
		tempK: "# Your team\nYour peers in workspace `manager`: `lead`, `marina`, `keeper`.\n" + contact + "\n",
		loneK: "# Your team\n" + lead,
	}
	// The prompt names agents by name: no agent's key (aN) is in it.
	keyRe := regexp.MustCompile(`\ba[0-9]+\b`)
	for _, k := range []string{mgrK, devK, keeperK, loneK} {
		if got := context(k); keyRe.MatchString(got) {
			t.Errorf("%s: an agent's key in its prompt: %q", k, keyRe.FindAllString(got, -1))
		}
	}
	if got := context(devK); !strings.Contains(got, "You are `marina`, one agent in a Handline team.") {
		t.Errorf("marina is not told its name:\n%s", got)
	}
	for k, head := range want {
		got := r.l.yourTeam(k)
		if !strings.HasPrefix(got, head+team.Protocol("ends")+"\nGive anyone work with `hl task new --assign <name>") {
			t.Errorf("%s: the team text does not open with its peers and contact:\n%s", k, got)
		}
		if strings.Contains(got, "report to") || strings.Contains(got, "Your reports") || !strings.Contains(got, "--blocked-by T<n>") ||
			!strings.Contains(got, "hl task discard T<n>") || !strings.Contains(got, "its done goes back to whoever opened the task") {
			t.Errorf("%s: a reporting line is left, or the work commands are missing:\n%s", k, got)
		}
		if strings.Contains(got, "or for the contact when you do not know who") != (k == devK || k == tempK) {
			t.Errorf("%s: only an agent that is not the contact is pointed at the contact when blocked:\n%s", k, got)
		}
		for _, p := range []string{"founder", "land", "progress", "terminal", "scope", "claims"} {
			if !strings.Contains(got, team.Protocol(p)) {
				t.Errorf("%s: the %s line is missing:\n%s", k, p, got)
			}
		}
	}
	for who, text := range map[string]string{"manager": mgr, "manager/marina": dev, "lone": scout} {
		if strings.Contains(text, team.Protocol("propose-agents")) != (who != "manager/marina") {
			t.Errorf("%s: only a workspace's lead is told to propose its team:\n%s", who, text)
		}
		if !strings.Contains(text, r.l.yourTeam(map[string]string{"manager": mgrK, "manager/marina": devK, "lone": loneK}[who])) {
			t.Errorf("%s: the team text is not in the prompt:\n%s", who, text)
		}
	}
	// The founder's words typed at an agent: it is told to answer them with hl say, and the others are not told of typing.
	r.l.FounderTyped = func(a string) bool { return a == devK }
	if typed, other := r.l.yourTeam(devK), r.l.yourTeam(mgrK); !strings.Contains(typed, "answer with `hl say` too; your own text is not shown") ||
		!strings.Contains(typed, "Write no text outside tool calls") ||
		!strings.Contains(typed, "delivery of a task comment is not typing: answer it on that task") || strings.Contains(other, "type straight into your terminal") {
		t.Errorf("typed:\n%s\n---\nnot typed:\n%s", typed, other)
	}
}

// argsDriver keeps what Build hands the driver.
type argsDriver struct {
	fakeDriver
	got *cli.LaunchArgs
}

func (d argsDriver) LaunchArgv(exe string, o cli.LaunchArgs) []string {
	*d.got = o
	return d.fakeDriver.LaunchArgv(exe, o)
}

type argsVendors struct {
	fakeVendors
	d cli.Agent
}

type alwaysSandboxedDriver struct{ argsDriver }

func (alwaysSandboxedDriver) AlwaysSandboxed() bool { return true }

func TestBuildKeepsRequiredSandboxWhenSettingIsOff(t *testing.T) {
	r := newLaunchRig(t)
	var got cli.LaunchArgs
	r.l.Ports.Vendors = argsVendors{fakeVendors{"claude"}, alwaysSandboxedDriver{argsDriver{fakeDriver{vendor: "claude"}, &got}}}
	if err := r.l.Roster.SetKeys("ann", []yamlcompat.Pair{{Key: "sandbox", Val: false}}); err != nil {
		t.Fatal(err)
	}
	const force = false
	if _, _, err := r.build("ann", nil, force, "main"); err != nil {
		t.Fatal(err)
	}
	if got.SandboxOff || got.CacheDir == "" || len(got.AllowDomains) == 0 {
		t.Fatalf("required sandbox missing: %+v", got)
	}
}

func (v argsVendors) ForAgent(string) (cli.Agent, error) { return v.d, nil }

// A launch hands the driver the agent's own sandbox_allow, each kind where Claude Code takes it, and only while its sandbox is on;
// the package registries are open with no setting.
func TestBuildHandsTheDriverTheAgentsSandboxAllowancesOnlyWhenSandboxed(t *testing.T) {
	r := newLaunchRig(t)
	const force = false
	var got cli.LaunchArgs
	r.l.Ports.Vendors = argsVendors{fakeVendors{"claude"}, argsDriver{fakeDriver{vendor: "claude"}, &got}}
	for _, c := range []struct {
		sandbox bool
		allow   any
		check   func() bool
	}{
		{true, nil, func() bool {
			return !got.WeakerNetwork && got.Excluded == nil && slices.Equal(got.AllowDomains, team.SandboxRegistries) && !slices.Contains(got.AllowWrite, "/opt/cache")
		}},
		{true, "2026-11-26 host expo.dev", func() bool { return got.AllowDomains[len(got.AllowDomains)-1] == "expo.dev" }},
		{true, "2026-11-26 command pnpm install", func() bool { return slices.Equal(got.Excluded, []string{"pnpm install"}) }},
		{true, "2026-11-26 write /opt/cache", func() bool { return slices.Contains(got.AllowWrite, "/opt/cache") }},
		{true, "2026-11-26 cert", func() bool { return got.WeakerNetwork && got.Excluded == nil }},
		{false, "2026-11-26 cert\n2026-11-26 command pnpm install\n2026-11-26 host expo.dev\n2026-11-26 write /opt/cache", func() bool {
			return !got.WeakerNetwork && got.Excluded == nil && got.AllowDomains == nil && got.AllowWrite == nil
		}},
		{false, nil, func() bool { return got.AllowDomains == nil }},
	} {
		if err := r.l.Roster.SetKeys("ann", []yamlcompat.Pair{{Key: "sandbox", Val: c.sandbox}, {Key: "sandbox_allow", Val: c.allow}}); err != nil {
			t.Fatal(err)
		}
		got = cli.LaunchArgs{}
		site := r.site()
		site.Cwd = gitRepo(t, "")
		if _, _, err := r.l.Build(site, "ann", nil, force, "main"); err != nil {
			t.Fatal(err)
		}
		if !c.check() || got.SandboxOff == c.sandbox {
			t.Errorf("sandbox %v, allow %v: %+v", c.sandbox, c.allow, got)
		}
	}
}

const notForced = false

// A sandbox entry allowed once goes into the next fresh session, and the resumes of it, and into no session after that.
func TestBuildHandsTheDriverASandboxEntryAllowedOnceToOneSession(t *testing.T) {
	r := newLaunchRig(t)
	var got cli.LaunchArgs
	r.l.Ports.Vendors = argsVendors{fakeVendors{"claude"}, argsDriver{fakeDriver{vendor: "claude"}, &got}}
	if err := r.l.Roster.SetKeys("ann", []yamlcompat.Pair{{Key: "sandbox", Val: true}}); err != nil {
		t.Fatal(err)
	}
	if err := access.PutSandboxOnce(r.l.Q, "ann", "host", "expo.dev", time.Unix(1, 0)); err != nil {
		t.Fatal(err)
	}
	reaches := func(resuming bool) bool {
		t.Helper()
		var extra []string
		if resuming {
			extra = []string{"--resume", "s1"}
		}
		if _, _, err := r.build("ann", extra, notForced, "main"); err != nil {
			t.Fatal(err)
		}
		return slices.Contains(got.AllowDomains, "expo.dev")
	}
	if !reaches(false) {
		t.Fatal("the next fresh session did not take it")
	}
	if _, err := r.l.Q.Exec("INSERT INTO p_7031.session_starts(agent, ts, cause, resumed, text, prompt) VALUES('ann', 1, 'wake', 0, '', '')"); err != nil {
		t.Fatal(err)
	}
	if !reaches(true) {
		t.Fatal("a resume of the session that took it lost it")
	}
	if reaches(false) {
		t.Fatal("a later fresh session still has it")
	}
}

// The founder's always-allowed rules go to the driver with every launch.
func TestBuildHandsTheDriverTheAlwaysAllowedRules(t *testing.T) {
	r := newLaunchRig(t)
	var got cli.LaunchArgs
	r.l.Ports.Vendors = argsVendors{fakeVendors{"claude"}, argsDriver{fakeDriver{vendor: "claude"}, &got}}
	t.Setenv("HANDLINE_AGENT", "") // the founder keeps the rule: the protected store refuses an agent's session
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	if err := access.AddRule(r.l.Home, "ann", "Bash(npm test)", time.Unix(1, 0)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.build("ann", nil, false, "main"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.AlwaysAllow, []string{"Bash(npm test)"}) {
		t.Fatalf("%v", got.AlwaysAllow)
	}
}

// A resume Build puts on an account that does not hold the session finds it there all the same: carried over from the old account.
func TestAResumeBuildCarriesTheSessionToItsAccount(t *testing.T) {
	r := newLaunchRig(t)
	r.l.Ports.CurrentAccount = func(db.Q, string) string { return "main" }
	main, _ := team.AccountConfigDir(r.l.Home, teamtest.Account(t, r.l.Home, "main"))
	old, _ := team.AccountConfigDir(r.l.Home, teamtest.Account(t, r.l.Home, "old"))
	os.MkdirAll(filepath.Join(old, "projects", "-wt"), 0o755)
	os.WriteFile(filepath.Join(old, "projects", "-wt", "s1.jsonl"), []byte("{}\n"), 0o600)
	if _, _, err := r.build("ann", []string{"--resume", "s1"}, false, ""); err != nil {
		t.Fatal(err)
	}
	if claudeFile(main, "s1") == "" {
		t.Fatal("the session was not carried to the account the resume runs on")
	}
}

// A vendor that spells the resume its own way gets it on the line so, and its session is carried all the same.
func TestAResumeBuildSpellsTheResumeTheVendorsWay(t *testing.T) {
	r := newLaunchRig(t)
	r.l.Ports.CurrentAccount = func(db.Q, string) string { return "main" }
	r.l.Ports.Vendors = argsVendors{fakeVendors{"claude"}, fakeDriver{vendor: "claude", resume: "resume"}}
	main, _ := team.AccountConfigDir(r.l.Home, teamtest.Account(t, r.l.Home, "main"))
	old, _ := team.AccountConfigDir(r.l.Home, teamtest.Account(t, r.l.Home, "old"))
	testfiles.Write(t, old, map[string]string{"projects/-wt/s1.jsonl": "{}\n"})
	const force = false
	argv, _, err := r.build("ann", []string{"--resume", "s1"}, force, "")
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.Index(argv, "resume"); i < 0 || i+1 >= len(argv) || argv[i+1] != "s1" || slices.Contains(argv, "--resume") {
		t.Fatalf("%q", argv)
	}
	if claudeFile(main, "s1") == "" {
		t.Fatal("the session was not carried to the account the resume runs on")
	}
}

// A fresh start is given the daemon's own record of where it was, with a handoff or without one.
func TestAFreshStartIsToldWhereItWas(t *testing.T) {
	r := newLaunchRig(t)
	tid, _ := db.NewTask(r.l.Q, "the held task", "ann", "boss", 0, 2, "", 0, "")
	if _, err := db.SetTaskQueued(r.l.Q, tid, "boss"); err != nil {
		t.Fatal(err)
	}
	for _, record := range []string{"", "left off here"} {
		_ = db.SetHandoff(r.l.Q, "ann", record)
		text, err := r.l.ContextFor("ann")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(text, "# Where you were (the daemon's record)") || !strings.Contains(text, "- the held task") {
			t.Errorf("record %q:\n%s", record, text)
		}
	}
}

// The handoff lists messages with the agent that opened the task it holds, not with a boss.
func TestAFreshStartListsMessagesWithItsTasksOpener(t *testing.T) {
	r := newLaunchRig(t)
	tid, _ := db.NewTask(r.l.Q, "the held task", "ann", "cleo", 0, 2, "", 0, "")
	if _, err := db.SetTaskQueued(r.l.Q, tid, "cleo"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddRequest(r.l.Q, db.NewRequest{Requester: "cleo", Target: "ann", Body: "take this"}); err != nil {
		t.Fatal(err)
	}
	text, err := r.l.ContextFor("ann")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "last messages with the owner and cleo") || !strings.Contains(text, "take this") {
		t.Fatalf("%s", text)
	}
}

func TestAUsageMoveGoesOnlyWhereANewStartFitsAndAColdRepickNeedsAClearGain(t *testing.T) {
	r := newLaunchRig(t)
	for _, a := range []string{"a", "b"} {
		if err := os.MkdirAll(teamtest.AccountDir(t, r.l.Home, a), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := sessiontest.Set(r.l.Q, "ann", states.Idle, 0, ""); err != nil {
		t.Fatal(err)
	}
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true}, pick: "a", unfit: map[string]bool{"a": true}}
	if got, _ := r.l.Place("ann", nil, ForTheDaemon); got != "a" {
		t.Errorf("a start goes where the pick says: %q", got)
	}
	if got, why := r.l.PlaceFit("ann", nil); got != "" || !strings.Contains(why, "a: unfit") {
		t.Errorf("a usage move with none that fits goes nowhere: %q %q", got, why)
	}
	// A cold wake on the Ultra, whose week still needs 2 points an hour: another is worth it only RepickGain points an hour ahead.
	gap := func(usd float64) usage.Standing { return usage.Standing{Gap: usd, Known: true} }
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true}, stand: map[string]usage.Standing{
		"eha": gap(2), "near": gap(2 + usage.RepickGain - 0.1), "ahead": gap(2 + usage.RepickGain), "bare": {}}}
	for to, want := range map[string]bool{"near": false, "ahead": true, "bare": false} {
		if got := r.l.WorthRepick("ann", "eha", to); got != want {
			t.Errorf("a cold wake on eha, offered %s: %v, want %v", to, got, want)
		}
	}
	if !r.l.WorthRepick("ann", "bare", "eha") {
		t.Error("a wake on an account with no gap goes where the pick says")
	}
	// The floor: an agent holding the only agent's place on its account stays; one account with no agent takes a wake with no gain.
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true}, stand: map[string]usage.Standing{
		"own": {Gap: 1, Known: true, Starved: true}, "ahead": gap(50), "empty": {Gap: 1, Known: true, Starved: true}, "near": gap(1)}}
	if r.l.WorthRepick("ann", "own", "ahead") {
		t.Error("the agent whose account would be starved without it stays, whatever another gap")
	}
	if !r.l.WorthRepick("ann", "near", "empty") {
		t.Error("an account with no agent and a week to lapse takes the wake with no gain")
	}
}

func TestALaunchAllowsSubagentsAndKeepsTheOtherToolsDisallowed(t *testing.T) {
	got := strings.Split(DisallowedTools, ",")
	if slices.Contains(got, "Agent") {
		t.Fatalf("Agent is disallowed: %v", got)
	}
	for _, tool := range []string{"SendMessage", "ScheduleWakeup", "CronCreate"} {
		if !slices.Contains(got, tool) {
			t.Errorf("%s is allowed: %v", tool, got)
		}
	}
}

// A start says what its settings changed from the session recorded before it: a value a person can read as old -> new, the rest by name.
func TestWhatChangedSaysOldAndNewValues(t *testing.T) {
	r := newLaunchRig(t)
	if got, _, err := r.l.whatChanged("ann"); got != "" || err != nil {
		t.Fatalf("no record yet: %q %v", got, err)
	}
	record := func(parts string) {
		t.Helper()
		if err := db.SetLaunchParts(r.l.Q, "ann", parts); err != nil {
			t.Fatal(err)
		}
	}
	rec, err := r.l.LaunchRecord("ann")
	if err != nil {
		t.Fatal(err)
	}
	record(rec)
	if got, _, err := r.l.whatChanged("ann"); got != "" || err != nil {
		t.Fatalf("nothing changed: %q %v", got, err)
	}
	set := func(model, effort string) {
		t.Helper()
		if err := r.l.Roster.SetKeys("ann", []yamlcompat.Pair{{Key: "model", Val: model}, {Key: "effort", Val: effort}}); err != nil {
			t.Fatal(err)
		}
	}
	set("claude-sonnet-5-5", "low")
	r.setPart(t, db.PartRole, "a new role")
	if got, _, err := r.l.whatChanged("ann"); got != "model changed on disk (m1 -> sonnet-5-5), effort changed on disk (high -> low), role changed by the owner" || err != nil {
		t.Fatalf("%q %v", got, err)
	}
	// A session recorded before values were kept: the hash says it changed, not from what.
	var old map[string]any
	if err := json.Unmarshal([]byte(rec), &old); err != nil {
		t.Fatal(err)
	}
	delete(old, LaunchedValues)
	b, _ := json.Marshal(old)
	record(string(b))
	set("m1", "high")
	if got, _, _ := r.l.whatChanged("ann"); got != "role changed by the owner" {
		t.Fatalf("back to the old model and effort, only the role differs: %q", got)
	}
	set("m2", "high")
	if got, _, _ := r.l.whatChanged("ann"); got != "model changed on disk, role changed by the owner" {
		t.Fatalf("%q", got)
	}
}

// The team's rules and its instructions are named apart, the rules by the files a person edits.
func TestWhatChangedNamesTheTeamRulesFile(t *testing.T) {
	r := newLaunchRig(t)
	rules := "old rules"
	r.l.Ports.TeamRules = func(string) []string { return []string{rules} }
	r.l.Ports.Routing = func() *team.Team { return &team.Team{Teams: map[string][]string{"core": {"ann"}, "other": {"bob"}}} }
	r.rulesOf(t, "rules", "core", "other")
	core := "core"
	rec, err := r.l.LaunchRecord("ann")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetLaunchParts(r.l.Q, "ann", rec); err != nil {
		t.Fatal(err)
	}
	rules = "new rules"
	if got, _, _ := r.l.whatChanged("ann"); got != "team rules changed ("+core+")" {
		t.Fatalf("%q", got)
	}
	// A session launched when both were one "team" part: its record has neither name, so nothing reads as changed and no one restarts.
	var old map[string]any
	if err := json.Unmarshal([]byte(rec), &old); err != nil {
		t.Fatal(err)
	}
	delete(old, "team instructions")
	delete(old, "team rules")
	old["team"] = "0badc0de"
	b, _ := json.Marshal(old)
	if err := db.SetLaunchParts(r.l.Q, "ann", string(b)); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := r.l.whatChanged("ann"); got != "" {
		t.Fatalf("an old record's team part: %q", got)
	}
}

// A changed text part is said line by line, from the text the earlier launch kept; a record that kept none names the part alone.
func TestWhatChangedSaysTheLinesOfTheTextParts(t *testing.T) {
	r := newLaunchRig(t)
	rules := "# Rules\n- keep it short\n- reply in English"
	r.l.Ports.TeamRules = func(string) []string { return []string{rules} }
	r.setPart(t, db.PartRole, "builds\nreviews")
	rec, err := r.l.LaunchRecord("ann")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetLaunchParts(r.l.Q, "ann", rec); err != nil {
		t.Fatal(err)
	}
	rules = "# Rules\n- keep it short\n- reply in Korean"
	r.setPart(t, db.PartRole, "builds\nreviews\ntests")
	_, lines, err := r.l.whatChanged("ann")
	want := []LineChange{
		{Part: "role", Added: []string{"tests"}, Removed: []string{}, Text: "builds\nreviews\ntests"},
		{Part: "team rules", Added: []string{"- reply in Korean"}, Removed: []string{"- reply in English"}, Text: rules},
	}
	if err != nil || !reflect.DeepEqual(lines, want) {
		t.Fatalf("%+v %v", lines, err)
	}
	// Lines are kept in order up to changedBytesMax over the whole start (the role's 5 bytes first) and every line after counted;
	// a whole text past textBytesMax is not kept, and the parts after it still are.
	line := strings.Repeat("x", 1000)
	n := textBytesMax/1000 + 1
	r.setPart(t, db.PartBase, strings.Repeat(line+"\n", n))
	_, lines, _ = r.l.whatChanged("ann")
	if len(lines) != 3 || lines[1].Part != "standing context" || len(lines[1].Added) != changedBytesMax/1000 || lines[1].More != n-changedBytesMax/1000 ||
		len(lines[2].Added)+len(lines[2].Removed) != 0 || lines[2].More != 2 {
		t.Fatalf("%d %d %+v", len(lines[1].Added), lines[1].More, lines[2])
	}
	if lines[0].Text != "builds\nreviews\ntests" || lines[1].Text != "" || lines[2].Text != rules {
		t.Fatalf("texts kept: %q %d %q", lines[0].Text, len(lines[1].Text), lines[2].Text)
	}
	// Texts that fill textBytesMax exactly are all kept.
	r.setPart(t, db.PartBase, strings.Repeat("y", textBytesMax-len(lines[0].Text)-len(rules)))
	if _, lines, _ = r.l.whatChanged("ann"); lines[1].Text == "" || lines[2].Text != rules {
		t.Fatalf("an exact fit: %d %q", len(lines[1].Text), lines[2].Text)
	}
	var old map[string]any
	if err := json.Unmarshal([]byte(rec), &old); err != nil {
		t.Fatal(err)
	}
	delete(old, LaunchedTexts)
	delete(old, LaunchedRules)
	b, _ := json.Marshal(old)
	if err := db.SetLaunchParts(r.l.Q, "ann", string(b)); err != nil {
		t.Fatal(err)
	}
	if got, lines, _ := r.l.whatChanged("ann"); got != "role changed by the owner, standing context changed by the owner, team rules changed" || lines != nil {
		t.Fatalf("no texts kept: %q %+v", got, lines)
	}
}

// What a launch finds changed is kept on its session start.
func TestAStartKeepsWhatItsSettingsChanged(t *testing.T) {
	r := newLaunchRig(t)
	rec, _ := r.l.LaunchRecord("ann")
	if err := db.SetLaunchParts(r.l.Q, "ann", rec); err != nil {
		t.Fatal(err)
	}
	if err := r.l.Roster.SetKeys("ann", []yamlcompat.Pair{{Key: "model", Val: "m2"}}); err != nil {
		t.Fatal(err)
	}
	r.setPart(t, db.PartBase, "a new line")
	if err := r.l.keepWhatItStartsWith(&Site{}, "ann", []string{"--resume", "s1"}, "", "settings_applied", "the daemon", rec); err != nil {
		t.Fatal(err)
	}
	var changed, lines string
	var resumed int
	if err := r.l.Q.QueryRow("SELECT changed, changed_lines, resumed FROM session_starts WHERE agent = 'ann'").Scan(&changed, &lines, &resumed); err != nil {
		t.Fatal(err)
	}
	if changed != "model changed on disk (m1 -> m2), standing context changed by the owner" || resumed != 1 ||
		lines != `[{"part":"standing context","added":["a new line"],"removed":[],"text":"a new line"}]` {
		t.Fatalf("%q %q %d", changed, lines, resumed)
	}
}

// A settings change written after a launch read its flags, before the launch keeps its start, keeps who made it, and the launch
// record is what the launch was built with, so the tick still sees the change and restarts for it.
func TestAChangeWrittenWhileALaunchIsBuiltKeepsItsRestart(t *testing.T) {
	r := newLaunchRig(t)
	const fresh = false
	rec, err := r.l.startRecord("ann", fresh)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.l.Roster.SetKeys("ann", []yamlcompat.Pair{{Key: "model", Val: "m2"}}); err != nil {
		t.Fatal(err)
	}
	if err := db.SetMeta(r.l.Q, db.SettingsByMeta("ann"), actor.OwnerKey); err != nil {
		t.Fatal(err)
	}
	if err := r.l.keepWhatItStartsWith(&Site{}, "ann", nil, "", "launch", "the daemon", rec); err != nil {
		t.Fatal(err)
	}
	if by, _, _ := db.Meta(r.l.Q, db.SettingsByMeta("ann")); by != actor.OwnerKey {
		t.Fatalf("who made the change was cleared by a launch built without it: %q", by)
	}
	r.l.recordTerminal(&Site{Handle: "h1"}, "ann", "", rec, nil)
	row, err := db.GetAgentState(r.l.Q, "ann")
	if err != nil || row == nil || row.LaunchParts.String != rec {
		t.Fatalf("the launch record is not what the launch was built with: %+v %v", row, err)
	}
	now, err := r.l.startRecord("ann", fresh)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.l.keepWhatItStartsWith(&Site{}, "ann", nil, "", "settings_applied", "the daemon", now); err != nil {
		t.Fatal(err)
	}
	if by, _, _ := db.Meta(r.l.Q, db.SettingsByMeta("ann")); by != "" {
		t.Fatalf("who made the change outlived the launch that applied it: %q", by)
	}
}

// pastFitRig has five accounts: c with the most headroom of those a person may choose; d with less; walled at its wall, with the most
// headroom of all; paused; own, the one left out.
func pastFitRig(t *testing.T) *launchRig {
	t.Helper()
	r := newLaunchRig(t)
	hot := AccountStatus{Exists: true, ShortTrusted: func() *int { n := 99; return &n }()}
	r.l.Ports.Accounts = fakeAccounts{true}
	r.l.Ports.CurrentAccount = func(db.Q, string) string { return "paused" }
	r.l.Ports.WaitingFor = func(db.Q, string) bool { return false }
	pct := 10
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true, ShortTrusted: &pct}, by: map[string]AccountStatus{"walled": hot,
		"paused": {Exists: true, ShortTrusted: &pct, Paused: true}}, head: map[string]float64{"c": 0.5, "d": 0.2, "walled": 0.9, "paused": 0.8, "own": 0.95}}
	for _, a := range []string{"c", "d", "walled", "paused", "own"} {
		os.MkdirAll(teamtest.AccountDir(t, r.l.Home, a), 0o755)
	}
	_ = sessiontest.Set(r.l.Q, "ann", states.Idle, 0, "")
	return r
}

func TestTheClosestAccountIsTheMostHeadroomAPersonMayChoose(t *testing.T) {
	r := pastFitRig(t)
	if got := r.l.Closest("ann", map[string]string{"own": ""}); got != "c" {
		t.Fatalf("most headroom past a wall, a paused account and the one left out: %q", got)
	}
	if got := r.l.Closest("ann", map[string]string{"own": "", "c": "", "d": ""}); got != "" {
		t.Fatalf("nothing past a wall or a paused account: %q", got)
	}
}

func TestAPinOffersNothingAndRefusesAnotherAccount(t *testing.T) {
	r := pastFitRig(t)
	teamtest.Set(t, r.l.Home, "ann", "account", "own")
	if got := r.l.Closest("ann", nil); got != "" {
		t.Fatalf("a pinned agent goes nowhere: %q", got)
	}
	if why := r.l.CanChoose("ann", "c").Why; !strings.Contains(why, "pinned") {
		t.Fatalf("%q", why)
	}
}

func TestAPersonsChoiceStillMeetsTheWallAndThePause(t *testing.T) {
	r := pastFitRig(t)
	for acct, ok := range map[string]bool{"c": true, "walled": false, "paused": false, "nowhere": false} {
		if why := r.l.CanChoose("ann", acct).Why; (why == "") != ok {
			t.Errorf("%s: %q", acct, why)
		}
	}
}

func TestAResumeOntoAPausedAccountWaitsAndSaysItIsPaused(t *testing.T) {
	r := newLaunchRig(t)
	r.l.Ports.AccountReading = func(db.Q, string) (string, string, bool) { return "a", "recorded", true }
	r.l.Ports.CurrentAccount = func(db.Q, string) string { return "a" }
	q := r.l.Q
	_ = sessiontest.Set(q, "ann", states.Idle, 0, "")
	sessiontest.Close(q, "ann", "s-ann")
	row, _ := db.GetAgentState(q, "ann")
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true, Paused: true}}
	w := r.l.WakeWait(q, "ann", row)
	if w == nil || !w.Paused || DescribeWakeWait(w) != "waiting for a: it is paused; resume it in the app's settings" {
		t.Fatalf("%+v", w)
	}
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true}}
	if w := r.l.WakeWait(q, "ann", row); w != nil {
		t.Fatalf("resumed, the account takes it: %+v", w)
	}
}

// An agent's folder is by key, so a launch for no agent row (an unknown name or key) would read a folder sessions may write.
func TestBuildRefusesAnAgentWithNoRow(t *testing.T) {
	r := newLaunchRig(t)
	for _, who := range []string{"nobody", "a99"} {
		_, _, err := r.build(who, nil, false, "main")
		if ref, ok := err.(*Refusal); !ok || !strings.Contains(ref.Msg, "no agent row has it") {
			t.Errorf("%s: %v", who, err)
		}
	}
}

// A daemon started from an agent's session is one whose store refuses the record: the launch is refused before its prompt is taken.
func TestPrepareRefusesASessionItCannotRecord(t *testing.T) {
	r := newLaunchRig(t)
	prompt := filepath.Join(t.TempDir(), "wake.txt")
	if err := os.WriteFile(prompt, []byte("wake"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HANDLINE_AGENT", "a5")
	err := r.prepare("ann", nil, false, prompt, "main", "", "")
	if _, ok := err.(*Refusal); !ok || !strings.Contains(err.Error(), "could not be recorded") {
		t.Fatalf("%v", err)
	}
	if _, err := os.Stat(prompt); err != nil {
		t.Fatal("the prompt file was used up:", err)
	}
}

// A launch on a runner is proven there: the store here, which refuses the record, does not stop it, and the terminal it records is
// the runner's handle as given.
func TestARunnersLaunchIsNotRecordedHere(t *testing.T) {
	r := newLaunchRig(t)
	t.Setenv("HANDLINE_AGENT", "a5") // the store here refuses every record
	r.l.Ports.Devices = fakeDevices{"box": {"main": "/runner/accounts/k1/.claude"}}
	site := r.site()
	site.Node, site.Handle = "box", "box:%3"
	got, err := r.l.Prepare(site, "ann", nil, false, "", "main", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if h, _ := db.Terminal(r.l.Q, "ann"); h != "box:%3" {
		t.Fatalf("recorded terminal %q", h)
	}
	if !slices.Contains(got.Env, "CLAUDE_CONFIG_DIR=/runner/accounts/k1/.claude") {
		t.Fatalf("the session runs on the runner's own folder of its account: %v", got.Env)
	}
}

// fakeDevices is the runners: the agents on each (on) and, by runner, the board accounts logged in there with their config dirs.
type fakeDevices map[string]map[string]string

func (d fakeDevices) DeviceOf(agent string) string {
	if on := d["on"]; on != nil {
		return on[agent]
	}
	return ""
}
func (d fakeDevices) Accounts(node string) map[string]string { return d[node] }

func (d fakeDevices) GitHub(string) map[string]github.Who { return nil }
func (d fakeDevices) Models(string) map[string][]string   { return nil }

// An agent on a runner starts on an account logged in there, chosen by the same pick, and waits as on one machine when none is: one
// logged in only elsewhere is never its choice.
func TestAnAgentOnARunnerIsChosenAnAccountLoggedInThere(t *testing.T) {
	r := newLaunchRig(t)
	addAccounts(t, r, "main", "spare", "far")
	var asked []string
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true}, asked: &asked}
	devices := fakeDevices{"on": {"ann": "box"}, "box": {"main": "/r/main", "far": "/r/far"}}
	r.l.Ports.Devices = devices
	r.l.placed("ann")
	if slices.Sort(asked); !slices.Equal(asked, []string{"far", "main"}) {
		t.Fatalf("on box the pick is among %v", asked)
	}
	r.l.Ports.Devices = fakeDevices{"on": {}}
	r.l.placed("ann")
	if slices.Sort(asked); !slices.Equal(asked, []string{"far", "main", "spare"}) {
		t.Fatalf("on this machine the pick is among %v", asked)
	}
	r.l.Ports.Devices = devices
	site := r.site()
	site.Node = "box"
	if _, _, err := r.l.Build(site, "ann", nil, false, "spare"); err == nil || !strings.Contains(err.Error(), "is not logged in on node box") {
		t.Fatalf("a destination not logged in on the agent's runner: %v", err)
	}
	r.l.Ports.Devices = fakeDevices{"on": {"ann": "box"}, "box": {}}
	if why := r.l.NoRoom("ann"); !strings.Contains(why, "no account is logged in on node box") {
		t.Fatalf("no account on its runner: %q", why)
	}
	// This machine's own launch picks among its accounts even when the agent's machine is a runner: it starts here.
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true}, asked: &asked, pick: "spare"}
	if _, env, err := r.build("ann", nil, false, ""); err != nil || env["HANDLINE_ACCOUNT"] != "spare" {
		t.Fatalf("a launch here: %v %v", env, err)
	}
	if slices.Sort(asked); !slices.Equal(asked, []string{"far", "main", "spare"}) {
		t.Fatalf("a launch here picks among %v", asked)
	}
}

func TestBuildAddsTheWorkspacesDeniedToolsAndHoldsTheModeToItsCap(t *testing.T) {
	r := newLaunchRig(t)
	r.l.Ports.CurrentAccount = func(db.Q, string) string { return "main" }
	base, _ := partsJSON(r.l, "ann")
	r.l.Ports.Held = func(string) team.Held {
		return team.Held{Deny: []string{"WebFetch", "Bash(rm:*)"}, ModeMax: "plan", ModeSetBy: "p1"}
	}
	argv, _, err := r.build("ann", nil, false, "main")
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(argv, " ")
	if !strings.Contains(got, "--disallowed "+DisallowedTools+",WebFetch,Bash(rm:*)") || !strings.Contains(got, "--permission-mode plan") || strings.Contains(got, "--permission-mode auto") {
		t.Fatalf("%s", got)
	}
	if now, _ := partsJSON(r.l, "ann"); now == base {
		t.Error("a rule that changes what a session starts with leaves its fingerprint as it was")
	}
}

// A session start keeps what the agent was given: its handoff and the daemon's record under it, so the chat's handoff shows both.
func TestAStartKeepsTheHandoffAndTheDaemonsRecord(t *testing.T) {
	r := newLaunchRig(t)
	if err := db.SetHandoff(r.l.Q, "ann", "# handoff · ann\nbranch: x"); err != nil {
		t.Fatal(err)
	}
	if err := r.l.keepWhatItStartsWith(&Site{}, "ann", nil, "", "move", "the daemon", ""); err != nil {
		t.Fatal(err)
	}
	var text string
	if err := r.l.Q.QueryRow("SELECT text FROM session_starts WHERE agent = 'ann'").Scan(&text); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(text, "# handoff · ann\nbranch: x\n\n# Where you were (the daemon's record)") {
		t.Fatalf("%q", text)
	}
}

// Another agent's memory folder is hidden, its Read tool asking the founder; the key folders are hidden and refused outright.
func TestAnotherAgentsMemoryAsksAndTheKeyFoldersAreRefused(t *testing.T) {
	r := newLaunchRig(t)
	teamtest.Set(t, r.l.Home, "bob", "vendor", "claude")
	teamtest.Set(t, r.l.Home, "cy", "vendor", "claude")
	drv := fakeDriver{vendor: "claude"}
	memories, err := r.l.HiddenMemories("ann")
	if err != nil || len(memories) != 2 {
		t.Fatalf("%v %v", memories, err)
	}
	keys := append(r.l.Tokens.HiddenFolders(), filepath.Join(r.l.Home, "network")) // the LAN door's key is hidden as they are

	c, err := r.l.Confinement("ann", "", drv)
	if err != nil || !slices.Equal(c.AskRead, memories) || !slices.Equal(c.Hide, append(slices.Clone(memories), keys...)) {
		t.Fatalf("%+v, %v", c, err)
	}
}

// An agent's live lessons ride in its next launch prompt, after the team rules and before its handoff; an add does not change the
// fingerprint, so the running session is not restarted for it.
func TestALaunchPromptCarriesTheAgentsLessons(t *testing.T) {
	r := newLaunchRig(t)
	before, err := partsJSON(r.l, "ann")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lessons.AddCitedLesson(r.l.Q, "ann", "show the screen in both themes", 0, "ann", ""); err != nil {
		t.Fatal(err)
	}
	gone, _ := lessons.AddCitedLesson(r.l.Q, "ann", "a removed one", 0, "ann", "")
	_, _ = lessons.RemoveLesson(r.l.Q, gone, "p1")
	_ = db.SetHandoff(r.l.Q, "ann", "left off here")
	text, err := r.l.ContextFor("ann")
	if err != nil {
		t.Fatal(err)
	}
	at, handoff := strings.Index(text, "# What you learned (your lessons)\n"), strings.Index(text, "# Where you left off")
	if at < 0 || handoff < at || !strings.Contains(text[at:handoff], "- show the screen in both themes") || strings.Contains(text, "a removed one") {
		t.Fatalf("%s", text)
	}
	if after, _ := partsJSON(r.l, "ann"); after != before {
		t.Error("a lesson changed the fingerprint")
	}
}

// The founder's preferences (lessons kept under their key) ride in the launch prompt of every agent they own, before its own lessons.
func TestEveryAgentsLaunchPromptCarriesItsFoundersPreferences(t *testing.T) {
	r := newLaunchRig(t)
	teamtest.Set(t, r.l.Home, "bo", "vendor", "claude", "model", "m1", "effort", "high")
	if _, err := r.l.Q.Exec("INSERT INTO people(display_name, role, created_at) SELECT 'Ron', 'owner', 0 WHERE NOT EXISTS (SELECT 1 FROM people WHERE role = 'owner')"); err != nil {
		t.Fatal(err)
	}
	founder, err := addr.OwnerOf(r.l.Q, "ann")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lessons.AddCitedLesson(r.l.Q, founder, "write to the owner in Korean (the owner, comment 7)", 0, "ann", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := lessons.AddCitedLesson(r.l.Q, "ann", "show the screen in both themes", 0, "ann", ""); err != nil {
		t.Fatal(err)
	}
	for _, agent := range []string{"ann", "bo"} {
		text, err := r.l.ContextFor(agent)
		if err != nil {
			t.Fatal(err)
		}
		at := strings.Index(text, "# The owner's preferences\n")
		if at < 0 || !strings.Contains(text[at:], "- write to the owner in Korean") || strings.Contains(text, "(the owner, comment 7)") {
			t.Fatalf("%s: no founder's preferences\n%s", agent, text)
		}
		if own := strings.Index(text, "# What you learned"); agent == "ann" && own < at {
			t.Fatalf("ann: the founder's preferences come before its own lessons\n%s", text)
		}
	}
}

func TestOwnerRulesFollowTheLaunchAgentsScope(t *testing.T) {
	r := newLaunchRig(t)
	teamtest.Set(t, r.l.Home, "bo", "vendor", "claude", "model", "m1", "effort", "high")
	ann, bo := teamtest.Key(t, r.l.Home, "ann"), teamtest.Key(t, r.l.Home, "bo")
	founder, err := addr.OwnerOf(r.l.Q, ann)
	if err != nil {
		t.Fatal(err)
	}
	if err := lessons.ReviseLessons(r.l.Q, founder, []lessons.Revision{
		{Text: "no hints under titles (said 3 times)", For: []string{bo}},
		{Text: "tests in the same commit", For: []string{"all"}},
		{Text: "an unscoped rule (the founder, msg_abcdef1)"}, // local-ref-ok
	}, founder); err != nil {
		t.Fatal(err)
	}
	if err := lessons.SetRuleRoster(r.l.Q, founder, []lessons.RuleAgent{{Key: ann}, {Key: bo}}); err != nil {
		t.Fatal(err)
	}
	temp, err := team.NewSeat(r.l.Q, ann, 0)
	if err != nil {
		t.Fatal(err)
	}
	teamtest.Set(t, r.l.Home, "newbie", "vendor", "claude", "model", "m1", "effort", "high")
	for agent, specific := range map[string]bool{"ann": false, "bo": true, temp: false, "newbie": true} {
		text, err := r.l.ContextFor(agent)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(text, "- no hints under titles\n") != specific ||
			!strings.Contains(text, "- tests in the same commit\n- an unscoped rule") ||
			strings.Contains(text, "(said ") || strings.Contains(text, "(the founder, ") {
			t.Fatalf("%s:\n%s", agent, text)
		}
	}
}

// A start names who changed each part: an agent's proposal the founder OK'd is one version with its diff, and the start says the part
// and who; team instructions a newer build wrote are a Handline update.
func TestAStartNamesWhoChangedEachPart(t *testing.T) {
	r := newLaunchRig(t)
	teamtest.Set(t, r.l.Home, "bob", "vendor", "claude")
	r.setPart(t, db.PartRole, "builds")
	rec, _ := r.l.LaunchRecord("ann")
	if err := db.SetLaunchParts(r.l.Q, "ann", rec); err != nil {
		t.Fatal(err)
	}
	ann, bob := teamtest.Key(t, r.l.Home, "ann"), teamtest.Key(t, r.l.Home, "bob")
	if _, err := db.SetInstruction(r.l.Q, ann, db.PartRole, "builds\nreviews", bob, actor.OwnerKey, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	if err := r.l.keepWhatItStartsWith(&Site{}, "ann", []string{"--resume", "s1"}, "", "settings_applied", "the daemon", rec); err != nil {
		t.Fatal(err)
	}
	var changed, lines string
	if err := r.l.Q.QueryRow("SELECT changed, changed_lines FROM session_starts WHERE agent = 'ann'").Scan(&changed, &lines); err != nil {
		t.Fatal(err)
	}
	if changed != "role changed by bob/lead with the owner's OK" || !strings.Contains(lines, `"added":["reviews"]`) {
		t.Fatalf("%q %q", changed, lines)
	}
	hist, err := db.InstructionsAfter(r.l.Q, ann, db.PartRole, 0)
	if err != nil || len(hist) != 2 || hist[1].Actor != bob || hist[1].Approver != actor.OwnerKey || hist[0].Text != "builds" || hist[1].Text != "builds\nreviews" {
		t.Fatalf("history: %+v %v", hist, err)
	}
}

// Handline's own wording is no change to a running session: the team part hashes the team's facts, never the
// sentences a build writes around them.
func TestHandlinesWordingIsNoChange(t *testing.T) {
	r := newLaunchRig(t)
	ann := teamtest.Key(t, r.l.Home, "ann")
	r.l.Ports.Routing = coreTeam(&[]string{ann})
	static, err := r.l.staticPreamble(ann)
	if err != nil || !strings.Contains(static, team.Protocol("ends")) {
		t.Fatalf("the preamble lacks the team section: %v", err)
	}
	for _, sentence := range []string{team.Protocol("ends"), "Stay inside", "# Your team"} {
		if strings.Contains(r.l.teamMaterial(ann), sentence) {
			t.Fatalf("Handline's wording %q is in what the team part hashes", sentence)
		}
	}
	rec, err := r.l.LaunchRecord(ann)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetLaunchParts(r.l.Q, ann, rec); err != nil {
		t.Fatal(err)
	}
	if r.l.WhatChanged(ann) != "" {
		t.Fatalf("drifted from itself: %q", r.l.WhatChanged(ann))
	}
}

// A roster change restarts no running member: an agent joining the team leaves every member's parts as they were, while a launch after
// it lists the new peer. A new contact still drifts the session, since it changes where the agent sends what it cannot decide.
func TestAPeerJoiningRestartsNoMemberButANewContactDoes(t *testing.T) {
	r := newLaunchRig(t)
	ann := teamtest.Key(t, r.l.Home, "ann")
	r.l.Ports.Routing = func() *team.Team {
		tm, err := team.ReadTeam(r.l.Q)
		if err != nil {
			t.Fatal(err)
		}
		return tm
	}
	rec, err := r.l.LaunchRecord(ann)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetLaunchParts(r.l.Q, ann, rec); err != nil {
		t.Fatal(err)
	}
	before, _ := r.l.PartsSince(ann)
	if static, _ := r.l.staticPreamble(ann); strings.Contains(static, "`bob`") {
		t.Fatal("bob is listed before it joined")
	}
	teamtest.Set(t, r.l.Home, "ann/bob", "vendor", "claude")
	after, _ := r.l.PartsSince(ann)
	if r.l.WhatChanged(ann) != "" || after["team instructions"] != before["team instructions"] {
		t.Fatalf("a new peer restarts the member: %q", r.l.WhatChanged(ann))
	}
	if static, _ := r.l.staticPreamble(ann); !strings.Contains(static, "`bob`") {
		t.Fatalf("a launch after the peer joined does not list it:\n%s", static)
	}
	bob := teamtest.Key(t, r.l.Home, "ann/bob")
	_, id, _ := actor.Parse(bob)
	if _, err := r.l.Q.Exec("UPDATE workspaces SET lead = ? WHERE name = 'ann'", id); err != nil {
		t.Fatal(err)
	}
	if r.l.WhatChanged(ann) != "team instructions changed (team.yaml or the agent list)" {
		t.Fatalf("a new contact is no change: %q", r.l.WhatChanged(ann))
	}
}

// A launch recorded under another way of hashing the team section (before T9237) is held to its text: the same text is no change and
// restarts nothing, while a peer joining changes the text, and the line that names the peers is what the restart shows.
func TestARehashedPartWithTheSameTextIsNoChange(t *testing.T) {
	r := newLaunchRig(t)
	ann := teamtest.Key(t, r.l.Home, "ann")
	members := []string{ann, "cat"}
	r.l.Ports.Routing = coreTeam(&members)
	rec, err := r.l.LaunchRecord(ann)
	if err != nil {
		t.Fatal(err)
	}
	var parts map[string]json.RawMessage
	json.Unmarshal([]byte(rec), &parts)
	parts["team instructions"], _ = json.Marshal("0ldsha1e") // hashed the old way: the whole section's text
	b, _ := json.Marshal(parts)
	if err := db.SetLaunchParts(r.l.Q, ann, string(b)); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.l.PartsSince(ann); got["team instructions"] != "0ldsha1e" {
		t.Fatalf("the same text reads as changed: %q", got["team instructions"])
	}
	if w := r.l.WhatChanged(ann); w != "" {
		t.Fatalf("named a change: %q", w)
	}
	members = append(members, "dan")
	got, _ := r.l.PartsSince(ann)
	words, lines, _ := r.l.whatChanged(ann)
	if got["team instructions"] == "0ldsha1e" || !strings.HasPrefix(words, "team instructions changed") || len(lines) != 1 ||
		len(lines[0].Added) != 1 || !strings.Contains(lines[0].Added[0], "`dan`") {
		t.Fatalf("a new peer: %q %+v", words, lines)
	}
}

// A record whose texts are null still reads its rules.
func TestLaunchedTextsOfANullRecord(t *testing.T) {
	old := map[string]json.RawMessage{LaunchedTexts: json.RawMessage("null"), LaunchedRules: json.RawMessage(`"r"`)}
	if got := launchedTexts(old); got[rulesPart] != "r" {
		t.Fatalf("%v", got)
	}
}

// coreTeam is a routing of one workspace, core, whose members are *members as they are when it is read.
func coreTeam(members *[]string) func() *team.Team {
	return func() *team.Team {
		tm := &team.Team{Agents: map[string]team.Member{}, Teams: map[string][]string{"core": *members}}
		for _, m := range *members {
			tm.Agents[m] = team.Member{Workspace: "core"}
		}
		return tm
	}
}

// claude --resume keeps the system prompt its conversation began with, so a resume records the prompt parts the session really has: a
// role change stays owed across it, while a flag change is recorded. A fresh launch reads the new text and owes nothing.
func TestAResumeKeepsThePromptPartsItHasAndAFreshLaunchTakesTheNewOnes(t *testing.T) {
	r := newLaunchRig(t)
	r.setPart(t, db.PartRole, "builds")
	if err := r.prepare("ann", nil, false, "", "main", "launch", ""); err != nil {
		t.Fatal(err)
	}
	r.setPart(t, db.PartRole, "builds\nreviews")
	teamtest.Set(t, r.l.Home, "ann", "effort", "low")
	if err := r.prepare("ann", []string{"-r", "s1"}, false, "", "main", "wake", ""); err != nil { // any of claude's spellings
		t.Fatal(err)
	}
	words, lines, err := r.l.whatChanged("ann")
	if err != nil || !strings.HasPrefix(words, "role changed") || strings.Contains(words, "effort") || len(lines) != 1 || lines[0].Added[0] != "reviews" {
		t.Fatalf("after a resume: %q %+v %v", words, lines, err)
	}
	if err := r.prepare("ann", nil, false, "", "main", "launch", ""); err != nil {
		t.Fatal(err)
	}
	if words := r.l.WhatChanged("ann"); words != "" {
		t.Fatalf("a fresh launch still owes: %q", words)
	}
}

func TestPreparedLaunchNamesItsEnvironmentAndRecord(t *testing.T) {
	r := newLaunchRig(t)
	last := ""
	for _, extra := range [][]string{nil, {"--resume", "session"}} {
		const force = false
		if err := r.prepare("ann", extra, force, "", "main", "launch", ""); err != nil {
			t.Fatal(err)
		}
		launch, account := "", ""
		for _, item := range r.execd {
			if value, ok := strings.CutPrefix(item, "HANDLINE_LAUNCH="); ok {
				launch = value
			}
			if value, ok := strings.CutPrefix(item, "HANDLINE_ACCOUNT="); ok {
				account = value
			}
		}
		if launch == "" || launch == last {
			t.Fatalf("launch %q after %q", launch, last)
		}
		var recorded, node, resumes, recordedAccount string
		err := r.l.Q.QueryRow("SELECT json_extract(payload,'$.launch'), json_extract(payload,'$.node'), json_extract(payload,'$.resumes'), json_extract(payload,'$.account') FROM events WHERE agent='ann' AND kind='session_prepared' ORDER BY id DESC LIMIT 1").Scan(&recorded, &node, &resumes, &recordedAccount)
		if err != nil || recorded != launch || node != "" || resumes != resumeID(extra) || account == "" || recordedAccount != account {
			t.Fatalf("recorded=%q node=%q resumes=%q account=%q want=%q err=%v", recorded, node, resumes, recordedAccount, account, err)
		}
		var count int
		if err := r.l.Q.QueryRow("SELECT COUNT(*) FROM session_starts WHERE agent='ann' AND launch=?", launch).Scan(&count); err != nil || count != 1 {
			t.Fatalf("start count=%d err=%v", count, err)
		}
		last = launch
	}
}

func TestPreparedLaunchNamesOnlyTheWakePromptItTook(t *testing.T) {
	r := newLaunchRig(t)
	wake := db.WakeLaunch{Agent: "ann", ID: "first", Notices: "[]", At: 1}
	if kept, err := db.KeepWakeLaunch(r.l.Q, wake); err != nil || !kept {
		t.Fatalf("keep wake: %v %v", kept, err)
	}
	dir := filepath.Join(r.l.Home, "wake")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "ann.first.txt")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := r.prepare("ann", nil, notForced, path, "main", "launch", ""); err != nil {
		t.Fatal(err)
	}
	var got string
	err := r.l.Q.QueryRow("SELECT COALESCE(json_extract(payload,'$.wake'),'') FROM events WHERE agent='ann' AND kind='session_prepared' ORDER BY id DESC LIMIT 1").Scan(&got)
	if err != nil || got != "first" {
		t.Fatalf("wake=%q err=%v", got, err)
	}
	if err := r.prepare("ann", nil, notForced, path, "main", "launch", ""); err == nil {
		t.Fatal("a late launch started without its prompt")
	}
}

// A launch in a terminal whose folder is no checkout of the agent's repository (a home folder) does not make that folder the agent's
// work folder; one in a checkout of it does.
func TestATerminalOutsideTheRepoIsNotRecordedAsTheWorkFolder(t *testing.T) {
	r := newLaunchRig(t)
	repo := t.TempDir()
	git := func(dir string, args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	git(repo, "init", "-q", "-b", "main")
	git(repo, "-c", "user.email=a@b", "-c", "user.name=n", "commit", "-q", "--allow-empty", "-m", "x")
	desk := filepath.Join(t.TempDir(), "desk")
	git(repo, "worktree", "add", "-q", "-b", "side", desk)
	teamtest.Set(t, r.l.Home, "ann", "repo", repo)
	if err := db.SetDesk(r.l.Q, "ann", desk, "side"); err != nil {
		t.Fatal(err)
	}
	saved := func() string {
		t.Helper()
		row, err := db.GetAgentState(r.l.Q, "ann")
		if err != nil || row == nil {
			t.Fatal(row, err)
		}
		return row.Worktree.String
	}
	home := t.TempDir()
	r.l.recordTerminal(&Site{Handle: "h1", WorktreeID: home}, "ann", "", "", nil)
	if got := saved(); got != desk {
		t.Fatalf("a folder with no git replaced the work folder: %q", got)
	}
	other := filepath.Join(t.TempDir(), "other")
	git(repo, "worktree", "add", "-q", "-b", "other", other)
	r.l.recordTerminal(&Site{Handle: "h1", WorktreeID: other}, "ann", "", "", nil)
	if got := saved(); got != other {
		t.Fatalf("another checkout of the repo is not recorded: %q", got)
	}
}
