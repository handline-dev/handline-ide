package lifecycle

import (
	"strings"
	"testing"

	_ "github.com/handline/handline/go/agentctl/agent/codex"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
)

// manualLaunch is moveLaunch with account_split manual for agent a alone, so a caller that asks of another agent is caught; byVendor holds
// it by its vendor's terms instead.
type manualLaunch struct {
	*moveLaunch
	byVendor bool
}

func (manualLaunch) ManualSplit(agent string) bool    { return agent == "a" }
func (l manualLaunch) HeldByVendor(agent string) bool { return l.byVendor && agent == "a" }

// codexVendors is pinVendors with ann a codex agent and a and b codex accounts.
type codexVendors struct{ pinVendors }

func (codexVendors) AgentVendor(string) string { return "codex" }

// A codex agent is held to the account it is on as account_split manual holds one, whatever the setting says: OpenAI's terms forbid
// rotating accounts past a limit. A new one is placed by the pick, a person may still move it, and at its wall it waits.
func TestACodexAgentStaysOnItsAccountAtALimit(t *testing.T) {
	r := pinRig(t, "")
	r.l.Ports.Vendors = codexVendors{pinVendors{of: map[string]string{"a": "codex", "b": "codex"}}}
	teamtest.Set(t, r.l.Home, "ann", "account_split", "auto")
	if !r.l.ManualSplit("ann") || !r.l.HeldByVendor("ann") {
		t.Fatal("a codex agent is not held")
	}
	if got := r.l.placed("ann"); got != "b" {
		t.Fatalf("a new codex agent is placed by the pick: %q", got)
	}
	r.l.Ports.CurrentAccount = func(db.Q, string) string { return "a" }
	walled := 100
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true, ShortTrusted: &walled}, pick: "b"}
	if got, why := r.l.Place("ann", nil, ForTheDaemon); got != "" || !strings.Contains(why, "kept on a by its vendor's terms") {
		t.Fatalf("at its wall it moved, or said why wrong: %q %q", got, why)
	}
	if got := r.l.placedOff(ForAPerson); got != "b" {
		t.Fatalf("a person's move still goes: %q", got)
	}
}

// With account_split manual an agent starts on the account it is on, not where the pick says, and the daemon moves it nowhere; a new
// agent, on none yet, is placed as in auto.
func TestManualSplitKeepsAnAgentOnItsAccount(t *testing.T) {
	r := pinRig(t, "")
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true}, pick: "b", manual: true}
	if got := r.l.placed("ann"); got != "b" {
		t.Fatalf("a new agent is placed by the pick: %q", got)
	}
	r.l.Ports.CurrentAccount = func(db.Q, string) string { return "a" }
	if got := r.l.placed("ann"); got != "a" {
		t.Fatalf("its own account, not the pick: %q", got)
	}
	if got := r.l.placedOff(ForTheDaemon); got != "" {
		t.Fatalf("a full account sends it elsewhere: %q", got)
	}
	if got, _ := r.l.placedOff(ForAPerson), ""; got != "b" {
		t.Fatalf("a person's start off its account still goes: %q", got)
	}
	r.l.Ports.CurrentAccount = func(db.Q, string) string { return "gone" }
	if got := r.l.placed("ann"); got != "b" {
		t.Fatalf("an account it cannot use (logged out) is not kept: %q", got)
	}
	r.l.Ports.CurrentAccount = func(db.Q, string) string { return "a" }
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true}, by: map[string]AccountStatus{"a": {Exists: true, Paused: true}}, pick: "b", manual: true}
	if got := r.l.placed("ann"); got != "b" {
		t.Fatalf("a paused account is not kept: %q", got)
	}
	if got := r.l.placedOff(ForTheDaemon); got != "b" {
		t.Fatalf("a full paused account still sends it elsewhere: %q", got)
	}
	walled := 100
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true, ShortTrusted: &walled}, pick: "b", manual: true}
	if got := r.l.placed("ann"); got != "" {
		t.Fatalf("at its wall it waits, not moves: %q", got)
	}
}

// A codex agent at a wall plans no move either, and says it is its vendor's terms that keep it.
func TestACodexAgentPlansNoMoveAtAWall(t *testing.T) {
	g := newTermMoveRig(t)
	g.m.Launch = manualLaunch{moveLaunch: g.l, byVendor: true}
	const starting = true // a wake asks, so the work waiting counts
	if dest, why, _ := g.v.MovePlan("a", "usage", starting); dest != "" || !strings.HasPrefix(why, "its vendor's terms keep it on") {
		t.Fatalf("%q %q", dest, why)
	}
}

// At a wall a manual agent stays; a move off an account it cannot use at all (a login gone) still goes.
func TestManualSplitPlansNoMoveAtAWall(t *testing.T) {
	g := newTermMoveRig(t)
	g.m.Launch = manualLaunch{moveLaunch: g.l}
	for _, kind := range []string{"usage", "usage_7d", "usage_early"} {
		if dest, why, _ := g.v.MovePlan("a", kind, true); dest != "" || !strings.HasPrefix(why, "account_split is manual") {
			t.Fatalf("%s: %q %q", kind, dest, why)
		}
	}
	if dest, _, _ := g.v.MovePlan("a", LoginTrigger, true); dest != "beta" {
		t.Fatalf("a login gone: %q", dest)
	}
}

// An agent's own account_split manual keeps it on its account while the config says auto, and its own auto lets the daemon move it while the
// config says manual.
func TestAnAgentsOwnManualSplitKeepsItOnItsAccountNearItsWall(t *testing.T) {
	r := pinRig(t, "")
	r.l.Ports.CurrentAccount = func(db.Q, string) string { return "a" }
	near := 95
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true}, by: map[string]AccountStatus{"a": {Exists: true, ShortTrusted: &near}}, pick: "b"}
	if r.l.ManualSplit("ann") || r.l.placedOff(ForTheDaemon) != "b" {
		t.Fatal("unset, the config's auto moves it")
	}
	teamtest.Set(t, r.l.Home, "ann", "account_split", "manual")
	if !r.l.ManualSplit("ann") || r.l.ManualSplit("bob") || !(LaunchPort{L: r.l}).ManualSplit("ann") {
		t.Fatal("manual is ann's alone")
	}
	if got := r.l.placedOff(ForTheDaemon); got != "" {
		t.Fatalf("near its wall it is not moved: %q", got)
	}
	if got := r.l.placed("ann"); got != "" {
		t.Fatalf("its start waits for its own account, not another: %q", got)
	}
	if got, _ := r.l.placedOff(ForAPerson), ""; got != "b" {
		t.Fatalf("a person's start off its account still goes: %q", got)
	}
	teamtest.Set(t, r.l.Home, "ann", "account_split", "auto")
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true}, by: map[string]AccountStatus{"a": {Exists: true, ShortTrusted: &near}}, pick: "b", manual: true}
	if r.l.ManualSplit("ann") || !r.l.ManualSplit("bob") || !(LaunchPort{L: r.l}).ManualSplit("bob") {
		t.Fatal("ann's own auto is over the config's manual")
	}
	if got := r.l.placedOff(ForTheDaemon); got != "b" {
		t.Fatalf("with its own auto it moves: %q", got)
	}
}

// manualHeadroom is headroomLaunch with account_split manual for agent a alone: Place keeps it on its own account.
type manualHeadroom struct{ headroomLaunch }

func (manualHeadroom) ManualSplit(agent string) bool { return agent == "a" }
func (l manualHeadroom) Place(agent string, ex map[string]string, by Asker) (string, string) {
	if agent == "a" {
		return "own", ""
	}
	return l.headroomLaunch.Place(agent, ex, by)
}

// A cold wake past its cache's life is not re-homed with account_split manual: Place names its own account, and it starts there.
func TestManualSplitKeepsAColdWakeOnItsAccount(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	asked := 0
	m.Launch = manualHeadroom{headroomLaunch{asked: &asked}}
	db.SetTerminal(m.Q, "a", "t1", "/wt")
	db.SetAccount(m.Q, "a", "own", "recorded")
	db.SetClosed(m.Q, "a", "sess-1")
	if ok, said, err := m.WakeAgentLocked("a", WakeOpts{Force: true}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if _, p, moved, _ := db.LastEvent(m.Q, "a", "moved_account"); moved {
		t.Fatalf("not moved: %v %v", moved, p)
	}
}

// account_split manual holds the daemon to the agent's account, and a person's choice past it.
func TestManualSplitHoldsTheDaemonNotAPerson(t *testing.T) {
	r := pinRig(t, "")
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true}, manual: true}
	r.l.Ports.CurrentAccount = func(db.Q, string) string { return "a" }
	if v := r.l.CanTake("ann", "b", ForTheDaemon); v.OK || v.HeldTo != "a" || !strings.Contains(v.Why, "account_split manual") {
		t.Fatalf("the daemon: %+v", v)
	}
	if v := r.l.CanTake("ann", "b", ForAPerson); !v.OK {
		t.Fatalf("a person: %+v", v)
	}
}
