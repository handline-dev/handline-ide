package nodes

import (
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/procload"
)

func registry(t *testing.T) *Registry {
	t.Helper()
	d, err := store.Open(filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	for _, q := range []sqltext.SQL{
		"INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_n1', 'p1', 'box', 'h1', 1)",
		"INSERT INTO nodes(id, joined_at, working, device) VALUES('n1', 1, 1, 'dev_n1')",
		"INSERT INTO node_sessions(agent, node, handle, opened_at) VALUES('bob', 'n1', '%1', 1)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, sent_at) VALUES(1, 'one', 'bob', 'p1', 1, 'p1', 1)",
		"INSERT INTO agent_state(agent, state, updated, current_task) VALUES('bob', 'RUNNING', 1, 1)",
	} {
		if _, err := d.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	r := New(d, t.TempDir())
	r.Version = "v1"
	return r
}

// A revoked device's sessions are taken back at once, before its node row and node_sessions go.
func TestARevokedRunnersSessionsAreTakenBackAtOnce(t *testing.T) {
	r := registry(t)
	now := time.Now()
	r.SetClock(func() time.Time { return now })
	r.beats["n1"] = heard{at: now, beat: runner.Beat{Version: "v1", Sessions: []runner.BeatSession{{Agent: "bob", Handle: "%1"}}}}
	r.links["n1"] = nil
	if why := r.Takes("n1"); !why.None() {
		t.Fatalf("a runner heard now on the master's version on run: %q", why)
	}
	got, err := r.Reclaim("n1", "its device was revoked")
	if err != nil || len(got) != 1 || got[0].Agent != "bob" || got[0].Task != 1 {
		t.Fatalf("taken back %+v (%v)", got, err)
	}
	if got[0].Comment != "Taken back from box (its device was revoked); it starts again there when box is back." {
		t.Fatalf("comment %q", got[0].Comment)
	}
	if again, _ := r.Reclaim("n1", "again"); len(again) != 0 {
		t.Fatalf("taken back twice: %+v", again)
	}
}

// A workspace moved off an offline machine takes back only its own agents' sessions there, each task in progress commented.
func TestReclaimOfTakesBackOnlyTheAgentsNamed(t *testing.T) {
	r := registry(t)
	storetest.Exec(t, r.DB, "INSERT INTO node_sessions(agent, node, handle, opened_at) VALUES('ann', 'n1', '%2', 1)")
	pushed := func(task int64) string { return fmt.Sprintf("Task %d's work was pushed.", task) }
	got, err := r.ReclaimOf("n1", "shop moved to Mac mini while it was offline", []string{"bob"}, pushed)
	if err != nil || len(got) != 1 || got[0].Agent != "bob" || got[0].Task != 1 || !strings.Contains(got[0].Comment, "shop moved") ||
		!strings.HasSuffix(got[0].Comment, " Task 1's work was pushed.") {
		t.Fatalf("taken back %+v (%v)", got, err)
	}
	if left, err := r.agentsOn("n1"); err != nil || !slices.Equal(left, []string{"ann"}) {
		t.Fatalf("left on n1: %v", left)
	}
	if none, _ := r.ReclaimOf("n1", "nothing named", nil, pushed); len(none) != 0 {
		t.Fatalf("no agent named took back %+v", none)
	}
}

// A call that needs a wire is refused, by the machine's name, to a runner whose heartbeat names an older one, and goes to one that
// speaks it and to the master's own.
func TestWireWhyRefusesOnlyAnOlderWire(t *testing.T) {
	r := registry(t)
	r.beats["n1"] = heard{beat: runner.Beat{Version: "v0", Wire: 2}}
	if why := r.WireWhy("n1", 3, "do it"); why != "box runs a Handline too old to do it: update it first" {
		t.Fatalf("older: %q", why)
	}
	if why := r.WireWhy("n1", 2, "do it"); why != "" {
		t.Fatalf("speaks it: %q", why)
	}
	r.Self = "m0"
	if why := r.WireWhy("m0", 3, "do it"); why != "" {
		t.Fatalf("the master's own: %q", why)
	}
}

// What a runner says decides whether it takes a new session: heard within 60 s, on a version whose wire meets the master's, and On. The master's own
// machine takes one while it is On.
func TestTakesNeedsAHeartbeatTheVersionAndOn(t *testing.T) {
	r := registry(t)
	now := time.Now()
	r.SetClock(func() time.Time { return now })
	if why := r.Takes("n1"); !strings.Contains(why.Cause, "offline") {
		t.Fatalf("never heard: %q", why)
	}
	r.links["n1"] = nil
	r.beats["n1"] = heard{at: now}
	if why := r.Takes("n1"); !strings.Contains(why.Cause, "heartbeat") {
		t.Fatalf("linked, no heartbeat yet: %q", why)
	}
	r.beats["n1"] = heard{at: now, beat: runner.Beat{Version: "v0"}}
	if why := r.Takes("n1"); why.Cause != "it runs Handline v0, too old for this main computer: update it to take work" {
		t.Fatalf("another version too old to say its wire: %q", why)
	}
	r.beats["n1"] = heard{at: now, beat: runner.Beat{Version: "v0", Wire: runner.MinWire, MinWire: runner.MinWire}}
	if why := r.Takes("n1"); !why.None() {
		t.Fatalf("another version, its wire meeting the master's: %q", why)
	}
	r.beats["n1"] = heard{at: now, beat: runner.Beat{Version: "v2", Wire: runner.Wire + 1, MinWire: runner.Wire + 1}}
	if why := r.Takes("n1"); !strings.Contains(why.Cause, "too new for this main computer: update the main computer") {
		t.Fatalf("a newer version that serves no master of this wire: %q", why)
	}
	r.beats["n1"] = heard{at: now, beat: runner.Beat{Version: "v1"}}
	if why := r.Takes("n1"); !why.None() {
		t.Fatalf("heard, on the master's version, On: %q", why)
	}
	storetest.Exec(t, r.DB, "UPDATE nodes SET working = 0 WHERE id = 'n1'")
	if why := r.Takes("n1"); why.Cause != SetOff {
		t.Fatalf("off: %q", why)
	}
	r.Self = "m0"
	if why := r.Takes("m0"); !why.None() {
		t.Fatalf("the master's own, no row yet: %q", why)
	}
	storetest.Exec(t, r.DB, "INSERT INTO nodes(id, joined_at, working) VALUES('m0', 1, 0)")
	if why := r.Takes("m0"); why.Cause != SetOff {
		t.Fatalf("the master's own, off: %q", why)
	}
	r.DB.Close()
	if why := r.Takes("m0"); !why.None() {
		t.Fatalf("the master's own, unread: %q", why)
	}
	if why := r.Takes("n1"); why.None() {
		t.Fatal("a runner, unread, takes work")
	}
}

// An email is one board account on every runner: the account an agent there starts on and its usage counts under. Two runners that
// each call a folder alpha, logged in as two emails, hold two accounts; one email in two folders on one runner is one account.
func TestARunnersAccountsAreTheBoardsByEmail(t *testing.T) {
	r := registry(t)
	r.Self = "n0"
	board, owner := map[string]string{"a@x": "main"}, map[string]string{"main": "p1"}
	r.AccountFor = func(f team.MachineFolder) (string, error) {
		email, name, person := f.Email, f.Folder, f.Person
		if b := board[email]; b != "" || person == "" {
			return b, nil
		}
		b := name
		for n := 2; slices.Contains(slices.Collect(maps.Values(board)), b); n++ {
			b = fmt.Sprintf("%s-%d", name, n)
		}
		board[email], owner[b] = b, person
		return b, nil
	}
	for _, q := range []sqltext.SQL{"INSERT OR IGNORE INTO people(id, display_name, role, created_at) VALUES(1, 'Ann', 'owner', 0), (2, 'Kim', 'member', 0)",
		"UPDATE nodes SET person = 1 WHERE id = 'n1'", "INSERT INTO nodes(id, joined_at, working, person) VALUES('n2', 1, 1, 1), ('n3', 1, 1, 2)"} {
		if _, err := r.DB.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	r.Hear("n1", runner.Beat{Accounts: []runner.BeatAccount{{Name: "alpha", Email: "b@x", Dir: "accounts/k1/.claude"},
		{Name: "mine", Email: "a@x", Dir: "accounts/.unregistered/mine/.claude"}, {Name: "again", Email: "a@x", Dir: "accounts/k2/.claude"}}}, now)
	r.Hear("n2", runner.Beat{Accounts: []runner.BeatAccount{{Name: "alpha", Email: "c@x", Dir: "accounts/k1/.claude"},
		{Name: "out", Email: "d@x", Dir: "../elsewhere"}}}, now)
	want1 := map[string]string{"alpha": filepath.Join(r.Home, "accounts/k1/.claude"), "main": filepath.Join(r.Home, "accounts/.unregistered/mine/.claude")}
	if got := r.Accounts("n1"); !maps.Equal(got, want1) {
		t.Fatalf("n1: %v", got)
	}
	if got := r.Accounts("n2"); !maps.Equal(got, map[string]string{"alpha-2": filepath.Join(r.Home, "accounts/k1/.claude")}) {
		t.Fatalf("n2, a folder outside its home left out: %v", got)
	}
	// Another person's runner makes their new emails accounts of their own; an email the board has is that account there.
	r.Hear("n3", runner.Beat{Accounts: []runner.BeatAccount{{Name: "x", Email: "a@x", Dir: "accounts/k1/.claude"}, {Name: "y", Email: "k@x", Dir: "accounts/k2/.claude"}}}, now)
	want3 := map[string]string{"main": filepath.Join(r.Home, "accounts/k1/.claude"), "y": filepath.Join(r.Home, "accounts/k2/.claude")}
	if got := r.Accounts("n3"); !maps.Equal(got, want3) || owner["y"] != "p2" || owner["alpha"] != "p1" {
		t.Fatalf("n3: %v, owners %v", got, owner)
	}
	// A machine whose person cannot be found makes no account.
	if _, err := r.DB.Exec("INSERT INTO nodes(id, joined_at, working) VALUES('n4', 1, 1)"); err != nil {
		t.Fatal(err)
	}
	r.Hear("n4", runner.Beat{Accounts: []runner.BeatAccount{{Name: "z", Email: "z@x", Dir: "accounts/k1/.claude"}}}, now)
	if got := r.Accounts("n4"); len(got) != 0 || board["z@x"] != "" {
		t.Fatalf("n4: %v", got)
	}
	// A folder heard again with its email keeps its account, asked no more.
	r.AccountFor = func(team.MachineFolder) (string, error) { t.Fatal("asked again"); return "", nil }
	r.Hear("n2", runner.Beat{Accounts: []runner.BeatAccount{{Name: "alpha", Email: "c@x", Dir: "accounts/k1/.claude"}}}, now)
	here := func(node, folder string) string {
		board, named := r.accountHere(node, folder)
		return fmt.Sprintf("%s %v", board, named)
	}
	if here("n2", "alpha") != "alpha-2 true" || here("n1", "mine") != "main true" || here("n9", "z") != " false" || here("n3", "y") != "y true" {
		t.Fatal("a runner's usage counts under its folder's board account")
	}
	r.Placer = nextOn{"bob": "n2", "cat": "n2", "dan": "n0"}
	for agent, want := range map[string]string{"bob": "n1", "cat": "n2", "dan": "", "eve": ""} {
		if got := r.DeviceOf(agent); got != want {
			t.Errorf("%s is on %q, want %q: its session's runner, else where it would open, the master as none", agent, got, want)
		}
	}
}

// nextOn places each agent on its machine.
type nextOn map[string]string

func (n nextOn) Where(agent string) (string, hold.Reason) { return n[agent], hold.Reason{} }
func (nextOn) Held(string) hold.List                      { return nil }
func (nextOn) Placed(string, bool)                        {}
func (n nextOn) Next(agent string) string                 { return n[agent] }

// A wake waits for a runner switched Off, offline, or where none of the agent's accounts can start (no login there at all said so),
// never for this machine.
func TestAWakeWaitsForARunnerThatCannotStartTheAgentNow(t *testing.T) {
	r := registry(t)
	r.Self = "m0"
	now := time.Now()
	r.SetClock(func() time.Time { return now })
	r.Hear("n1", runner.Beat{Version: "v1"}, now)
	delete(r.links, "n1")
	if why := r.WaitFor("bob", "m0"); why != "" {
		t.Fatalf("this machine: %q", why)
	}
	if why := r.WaitFor("bob", "n1"); why != NotAnswering {
		t.Fatalf("heard but no link: %q", why)
	}
	storetest.Exec(t, r.DB, "UPDATE nodes SET working = 0 WHERE id = 'n1'")
	if why := r.WaitFor("bob", "n1"); why != SetOff || r.IsOff("bob", "n1") {
		t.Fatalf("switched off with nowhere else to go is waited for: %q", why)
	}
	if why := r.WaitFor("bob", "n9"); why != "it is not a machine of this main computer" {
		t.Fatalf("unknown: %q", why)
	}
	storetest.Exec(t, r.DB, "UPDATE nodes SET working = 1 WHERE id = 'n1'")
	r.mu.Lock()
	r.links = map[string]*rpc.Conn{"n1": nil}
	r.mu.Unlock()
	r.StartsOn = func(agent, node string) (bool, team.AccountOff) { return false, team.AccountOff{} }
	if why := r.WaitFor("bob", "n1"); why != "no Claude login" {
		t.Fatalf("no login there at all: %q", why)
	}
	r.Hear("n1", runner.Beat{Version: "v1", Accounts: []runner.BeatAccount{{Name: "k1", Email: "a@x", Dir: "accounts/k1"}}}, now)
	if why := r.WaitFor("bob", "n1"); why != "none of its accounts can start there" {
		t.Fatalf("no account of bob's there: %q", why)
	}
	r.StartsOn = func(agent, node string) (bool, team.AccountOff) { return true, team.AccountOff{} }
	if why := r.WaitFor("bob", "n1"); why != "" {
		t.Fatalf("linked, with its account: %q", why)
	}
	if r.NodeName("n1") != "box" {
		t.Fatal(r.NodeName("n1"))
	}
}

// A machine is up while it was heard within OfflineAfter: its heartbeat, or its link's end, which gives a runner restarting as long to come
// back as a missed heartbeat. Down, it says since when it was last heard and whether its link is gone. This machine is always up.
func TestAMachineIsUpWhileHeardWithinOfflineAfter(t *testing.T) {
	r := registry(t)
	r.Self = "m0"
	now := time.Now()
	r.SetClock(func() time.Time { return now })
	r.Hear("n1", runner.Beat{Version: "v1"}, now)
	r.links["n1"] = nil
	if st := r.State("m0"); !st.Up {
		t.Fatal("this machine is always up")
	}
	if st := r.State("n1"); !st.Up {
		t.Fatalf("heard now: %+v", st)
	}
	r.SetClock(func() time.Time { return now.Add(OfflineAfter + time.Second) })
	if st := r.State("n1"); st.Up || !st.Since.Equal(now) || st.Why != DownOffline || st.DownFor(r.Now()) != OfflineAfter+time.Second {
		t.Fatalf("linked, no heartbeat past the limit: %+v", st)
	}
	lost := now.Add(30 * time.Second)
	r.SetClock(func() time.Time { return lost })
	r.mu.Lock()
	delete(r.links, "n1")
	r.lost["n1"] = lost
	r.mu.Unlock()
	r.SetClock(func() time.Time { return lost.Add(OfflineAfter) })
	if st := r.State("n1"); !st.Up {
		t.Fatalf("its link ended a moment ago: %+v", st)
	}
	r.SetClock(func() time.Time { return lost.Add(OfflineAfter + time.Second) })
	if st := r.State("n1"); st.Up || !st.Since.Equal(lost) || st.Why != DownNotLinked {
		t.Fatalf("its link ended past the limit: %+v", st)
	}
	r.SetClock(func() time.Time { return r.started.Add(time.Second) })
	if st := r.State("n2"); st.Up || !st.Since.Equal(r.started) || st.DownFor(r.Now()) != time.Second {
		t.Fatalf("a machine this master has not heard since it started is down from its start: %+v", st)
	}
	if st := r.State("n2"); st.Why != DownNotHeard || st.Away(r.Now()) {
		t.Fatalf("not heard a second after this master started: not away yet: %+v", st)
	}
	if st := r.State("n2"); !st.Away(r.started.Add(OfflineAfter + time.Second)) {
		t.Fatalf("not heard a minute after this master started: away: %+v", st)
	}
	r.SetClock(func() time.Time { return lost.Add(OfflineAfter + time.Second) })
	if st := r.State("n1"); st.Up || !st.Away(r.Now()) {
		t.Fatalf("heard, then down: away at once: %+v", st)
	}
}

// The master asks for terminals of the runners holding its sessions and of the ones linked now, which may hold a person's shell, and never
// waits on one that stopped sending heartbeats while its link stays up (a sleeping Mac): its sessions read as running from the board.
func TestTerminalsAskRunnersHoldingSessionsOrLinkedAndNeverAnOfflineOne(t *testing.T) {
	r := registry(t)
	now := time.Now()
	r.SetClock(func() time.Time { return now })
	if _, err := r.DB.Exec("INSERT INTO nodes(id, joined_at, working) VALUES('n2', 1, 0)"); err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	r.links = map[string]*rpc.Conn{"n1": {}, "n2": {}} // links with nothing behind them: a call on either fails
	r.mu.Unlock()
	r.Hear("n1", runner.Beat{Version: "v1"}, now.Add(-OfflineAfter-time.Second))
	r.Hear("n2", runner.Beat{Version: "v1"}, now)
	if _, err := r.RunnerTerminals("n1"); err == nil || err.Error() != "the terminal runner is offline" {
		t.Fatalf("an offline runner must not be asked even when its link is present: %v", err)
	}
	rem := r.Terminals()
	r.mu.Lock()
	delete(r.links, "n1")
	r.mu.Unlock()
	if got := rem.Nodes(); !slices.Equal(slices.Sorted(slices.Values(got)), []string{"n1", "n2"}) {
		t.Fatalf("asked %v: n1 holds a session and n2 is linked", got)
	}
	if hs, err := rem.Terminals("n1"); err != nil || !slices.Equal(hs, []string{"%1"}) {
		t.Fatalf("an offline runner's terminals %v %v: its held session, unasked", hs, err)
	}
	if hs, err := r.RunnerTerminals("n1"); err == nil {
		t.Fatalf("an offline runner cannot confirm its windows, got %v", hs)
	}
}

// A runner that leaves its terminals unanswered is not asked again until its next heartbeat: its sessions read from the board meanwhile,
// so each check does not wait out ReadWait.
func TestARunnerThatDidNotAnswerIsNotAskedUntilItsNextHeartbeat(t *testing.T) {
	r := registry(t)
	now := time.Now()
	r.Hear("n1", runner.Beat{Version: "v1"}, now)
	asks, fail := 0, true
	ask := func() ([]string, error) {
		asks++
		if fail {
			return nil, errors.New("runner.terminals: no answer in 5s")
		}
		return []string{"%1", "%2"}, nil
	}
	for i := 0; i < 3; i++ {
		if hs, err := r.terminals("n1", ask); err != nil || !slices.Equal(hs, []string{"%1"}) {
			t.Fatalf("unanswered: %v %v, want the held session", hs, err)
		}
	}
	if asks != 1 {
		t.Fatalf("asked %d times before its next heartbeat, want 1", asks)
	}
	fail = false
	r.Hear("n1", runner.Beat{Version: "v1"}, now.Add(15*time.Second))
	if hs, err := r.terminals("n1", ask); err != nil || !slices.Equal(hs, []string{"%1", "%2"}) || asks != 2 {
		t.Fatalf("after a heartbeat: %v %v asked %d, want its own list asked again", hs, err, asks)
	}
}

// A session Open is opening on a runner is on it before node_sessions says so: its hl launch calls in as soon as its terminal runs.
func TestASessionBeingOpenedIsOnItsRunnerAlready(t *testing.T) {
	r := registry(t)
	if err := r.onNode("ann", "n1"); err == nil {
		t.Fatal("ann was on n1 with no session there")
	}
	link := &rpc.Conn{}
	r.links["n1"] = link
	if _, err := r.linkNode(link, "ann"); err == nil {
		t.Fatal("n1's link was let in for ann with no session there")
	}
	r.opening["n1"] = map[string]openClaim{"ann": {}}
	if err := r.onNode("ann", "n1"); err != nil {
		t.Fatalf("ann's session being opened on n1: %v", err)
	}
	if node, err := r.linkNode(link, "ann"); err != nil || node != "n1" {
		t.Fatalf("n1's link for ann's session being opened there: %q, %v", node, err)
	}
	if err := r.onNode("ann", "n2"); err == nil {
		t.Fatal("ann's session being opened on n1 was on n2")
	}
	if err := r.onNode("bob", "n1"); err != nil {
		t.Fatalf("bob's kept session: %v", err)
	}
}

// A runner's busy share is the mean of its minutes over the last hour, each minute the mean of its beats: a gap while it was offline
// counts for nothing, and a minute over an hour old drops out.
func TestARunnersBusyShareIsItsHourOfBeats(t *testing.T) {
	r := registry(t)
	t0 := time.Unix(1_000_020, 0)
	if _, ok := r.BusyHour("n1", t0); ok {
		t.Fatal("a share before any beat")
	}
	beat := func(at time.Time, pct float64) { r.Hear("n1", runner.Beat{Load: runner.Load{CPU: new(pct)}}, at) }
	beat(t0, 10)
	beat(t0.Add(10*time.Second), 30) // same minute: 20
	beat(t0.Add(40*time.Minute), 80) // offline in between
	if got, _ := r.BusyHour("n1", t0.Add(40*time.Minute)); got != 50 {
		t.Fatalf("share = %v, want 50", got)
	}
	if got, _ := r.BusyHour("n1", t0.Add(70*time.Minute)); got != 80 {
		t.Fatalf("an hour on: share = %v, want 80", got)
	}
	if _, ok := r.BusyHour("n1", t0.Add(101*time.Minute)); ok {
		t.Fatal("a share with no beat in the hour")
	}
}

// A heartbeat with no CPU reading (a runner that has none yet, or one older than the field) adds nothing to the hour, where it once
// counted as idle; a node with only such beats has no share at all.
func TestABeatWithNoCPUReadingLeavesTheHourAsItWas(t *testing.T) {
	r := registry(t)
	t0 := time.Unix(1_000_020, 0)
	r.Hear("n2", runner.Beat{}, t0)
	if _, ok := r.BusyHour("n2", t0); ok {
		t.Fatal("a share from beats with no reading")
	}
	r.Hear("n1", runner.Beat{Load: runner.Load{CPU: new(80.0)}}, t0)
	r.Hear("n1", runner.Beat{}, t0.Add(10*time.Second))
	r.Hear("n1", runner.Beat{}, t0.Add(time.Minute))
	now := t0.Add(2 * time.Minute)
	if got, ok := r.BusyHour("n1", now); !ok || got != 80 {
		t.Fatalf("share = %v %v, want 80", got, ok)
	}
}

// A runner's heartbeat over its link feeds its hour of CPU, as a test's Hear does.
func TestARunnersHeartbeatFeedsItsHourOfCPU(t *testing.T) {
	r := registry(t)
	t0 := time.Unix(1_000_020, 0)
	r.SetClock(func() time.Time { return t0 })
	link := &rpc.Conn{}
	r.links["n1"] = link
	if _, err := r.heartbeat(link, map[string]any{"version": "v1", "platform": runner.Platform(), "load": map[string]any{"cpu_pct": 40}}); err != nil {
		t.Fatal(err)
	}
	if got, ok := r.BusyHour("n1", t0); !ok || got != 40 {
		t.Fatalf("share = %v %v, want 40", got, ok)
	}
}

// A runner's heartbeats become its device's minutes, which answer how long it sat On and idle while the master was full.
func TestARunnersHeartbeatsAreKeptPerMinute(t *testing.T) {
	r := registry(t)
	r.Devices = &procload.Devices{DB: r.DB}
	link := &rpc.Conn{}
	r.links["n1"] = link
	base := int64(1_000_020)
	for i, pct := range []float64{10, 30, 90} { // three minutes of the runner, the last one busy
		t0 := time.Unix(base+int64(i)*60, 0)
		r.SetClock(func() time.Time { return t0 })
		beat := map[string]any{"version": "v1", "platform": runner.Platform(), "load": map[string]any{"cpu_pct": pct, "cores": 8}}
		if _, err := r.heartbeat(link, beat); err != nil {
			t.Fatal(err)
		}
		r.Devices.Add("master", base+int64(i)*60, 90, 12) // the master at 10.8 of its 12 cores
	}
	r.Devices.Flush(base + 180 + 30)
	var idle int
	err := r.DB.QueryRow(`SELECT COUNT(*) FROM device_minutes air JOIN device_minutes mini ON mini.minute = air.minute
		WHERE air.node = 'n1' AND air.working = 1 AND air.cpu_avg < 25 AND mini.node = 'master' AND mini.cpu_avg * mini.cores / 100 >= 10`).Scan(&idle)
	if err != nil || idle != 1 {
		t.Fatalf("idle minutes = %d %v, want 1", idle, err)
	}
}

// An agent's servers on a runner are those its session's runner's newest heartbeat names for it: not another agent's on that runner,
// nor any while that runner is offline or for an agent whose session is not there.
func TestServersOfAreTheAgentsFromItsRunnersNewestHeartbeat(t *testing.T) {
	r := registry(t)
	r.Self = "m0"
	srv := procload.Server{PID: 40, Port: 5173, Addr: "127.0.0.1", Command: "node vite", Since: 100}
	r.Hear("n1", runner.Beat{Sessions: []runner.BeatSession{
		{Agent: "bob", Handle: "%1", Servers: []procload.Server{{PID: 30, Port: 3000, Addr: "::1", Command: "old", Since: 90}}},
	}}, time.Now())
	r.Hear("n1", runner.Beat{Sessions: []runner.BeatSession{
		{Agent: "bob", Handle: "%1", Servers: []procload.Server{srv}},
		{Agent: "carl", Handle: "%2", Servers: []procload.Server{{PID: 41, Port: 8080}}},
	}}, time.Now())
	if got := r.ServersOf("bob"); !slices.Equal(got, []procload.Server{srv}) {
		t.Fatalf("bob: %+v", got)
	}
	if got := r.ServersOf("carl"); len(got) != 0 {
		t.Fatalf("carl has no session on n1: %+v", got)
	}
	r.Hear("n1", runner.Beat{Sessions: []runner.BeatSession{{Agent: "bob", Handle: "%1", Servers: []procload.Server{srv}}}},
		time.Now().Add(-OfflineAfter-time.Second))
	if got := r.ServersOf("bob"); len(got) != 0 {
		t.Fatalf("n1 is offline: %+v", got)
	}
	storetest.Exec(t, r.DB, "DELETE FROM node_sessions WHERE agent = 'bob'")
	if got := r.ServersOf("bob"); len(got) != 0 {
		t.Fatalf("bob's session is no longer on n1: %+v", got)
	}
}

// The agents a runner's newest heartbeat lists a server on a port for are each named, since the runner picks among them; a port it
// lists for none, and a runner not heard, name none.
func TestServerAgentsAreEachAgentTheHeartbeatListsOnThePort(t *testing.T) {
	r := registry(t)
	r.Self = "m0"
	r.Hear("n1", runner.Beat{Sessions: []runner.BeatSession{
		{Agent: "bob", Handle: "%1", Servers: []procload.Server{{PID: 30, Port: 3000}, {PID: 31, Port: 5173, Addr: "::1"}}},
		{Agent: "carl", Handle: "%2", Servers: []procload.Server{{PID: 41, Port: 5173, Addr: "127.0.0.1"}}},
	}}, time.Now())
	for port, want := range map[int][]string{3000: {"bob"}, 5173: {"bob", "carl"}, 8080: nil} {
		if got := r.ServerAgents("n1", port); !slices.Equal(got, want) {
			t.Errorf("port %d: %v, want %v", port, got, want)
		}
	}
	if got := r.ServerAgents("n2", 3000); len(got) != 0 {
		t.Errorf("a runner not heard: %v", got)
	}
}

// An agent's session is away while its runner is down, since its last heartbeat; up, or with no session on a
// runner, it is not.
func TestAnAgentIsAwayWhileItsSessionsMachineIsOffline(t *testing.T) {
	r := registry(t)
	now := time.Now()
	r.SetClock(func() time.Time { return now })
	r.Hear("n1", runner.Beat{Version: "v1"}, now)
	if m, _ := r.Away("bob"); m != "" {
		t.Fatalf("online: away on %q", m)
	}
	r.SetClock(func() time.Time { return now.Add(OfflineAfter + time.Minute) })
	if m, since := r.Away("bob"); m != "box" || !since.Equal(now) {
		t.Fatalf("offline: %q %v", m, since)
	}
	if m, _ := r.Away("ann"); m != "" {
		t.Fatalf("no session: away on %q", m)
	}
}

// The comment of a session taken back says where it starts again: there once its machine is back, or on the machine its workspace
// is on now.
func TestTheReclaimCommentSaysWhereItStartsAgain(t *testing.T) {
	for _, c := range []struct{ on, pushed, want string }{
		{"", "Pushed.", "Taken back from MacBook Air (offline since 00:54); it starts again there when MacBook Air is back. Pushed."},
		{"Mac mini", "", "Taken back from MacBook Air (offline since 00:54); it starts again on Mac mini when that machine can take it."},
	} {
		if got := reclaimComment("MacBook Air", "offline since 00:54", c.on, c.pushed); got != c.want {
			t.Errorf("on %q: %q", c.on, got)
		}
	}
}

// A master that just started has heard no runner yet: none of their agents is away until a heartbeat is overdue.
func TestNoAgentIsAwayBeforeAMasterThatJustStartedCouldHearItsRunner(t *testing.T) {
	r := registry(t)
	r.SetClock(func() time.Time { return r.started.Add(time.Second) })
	if m, _ := r.Away("bob"); m != "" {
		t.Fatalf("just started: away on %q", m)
	}
	r.SetClock(func() time.Time { return r.started.Add(OfflineAfter + time.Second) })
	if m, since := r.Away("bob"); m != "box" || !since.Equal(r.started) {
		t.Fatalf("never heard: %q %v", m, since)
	}
}

// A heartbeat's answer lists the folders of the workspaces on that machine, and what the next one says they are cloned from is kept.
func TestAHeartbeatAsksForItsWorkspacesFoldersAndKeepsTheirOrigins(t *testing.T) {
	r := registry(t)
	storetest.Exec(t, r.DB, "INSERT INTO workspaces(id, name, folder, created_at, machine) VALUES(1, 'shop', '/w/shop', 1, 'n1'), (2, 'blog', '/w/blog', 1, 'n2')")
	link := &rpc.Conn{}
	r.links["n1"] = link
	reply, err := r.heartbeat(link, map[string]any{"version": "v1", "platform": runner.Platform()})
	if folders, _ := reply.(map[string]any)["folders"].([]string); err != nil || !slices.Equal(folders, []string{"/w/shop"}) {
		t.Fatalf("the answer %v %v", reply, err)
	}
	if _, err := r.heartbeat(link, map[string]any{"version": "v1", "platform": runner.Platform(),
		"origins": map[string]any{"/w/shop": "git@example.com:o/shop.git"}}); err != nil {
		t.Fatal(err)
	}
	var kept string
	if err := r.DB.QueryRow("SELECT origins FROM workspaces WHERE id = 1").Scan(&kept); err != nil || kept != `{"/w/shop":"git@example.com:o/shop.git"}` {
		t.Fatalf("kept %q %v", kept, err)
	}
}

func TestReplacedLinkCannotOverwriteHeartbeat(t *testing.T) {
	r := registry(t)
	storetest.Exec(t, r.DB, "INSERT INTO workspaces(id, name, folder, created_at, machine) VALUES(1, 'shop', '/w/shop', 1, 'n1')")
	old, current := &rpc.Conn{}, &rpc.Conn{}
	r.links["n1"] = old
	held, release := make(chan struct{}), make(chan struct{})
	r.afterBeatKeep = func(link *rpc.Conn) {
		if link == old {
			close(held)
			<-release
		}
	}
	beat := func(door, origin string, count int) map[string]any {
		return map[string]any{"version": "v1", "platform": runner.Platform(), "door": map[string]any{"addr": door, "fp": "cert", "sg": "key"}, "origins": map[string]any{"/w/shop": origin}, "unpushed": map[string]any{"/w/shop": count}}
	}
	done := make(chan error, 1)
	go func() { _, err := r.heartbeat(old, beat("old", "old", 1)); done <- err }()
	<-held
	r.mu.Lock()
	r.links["n1"] = current
	r.mu.Unlock()
	if _, err := r.heartbeat(current, beat("new", "new", 2)); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-done; err == nil {
		t.Fatal("the replaced link was not refused")
	}
	if err := r.keepFolderReads(old, "n1", runner.Beat{Origins: map[string]string{"/w/shop": "old"}, Unpushed: map[string]int{"/w/shop": 1}}); err == nil {
		t.Fatal("a replaced link kept folder readings")
	}
	var door, origins string
	if err := r.DB.QueryRow("SELECT door FROM nodes WHERE id = 'n1'").Scan(&door); err != nil {
		t.Fatal(err)
	}
	if err := r.DB.QueryRow("SELECT origins FROM workspaces WHERE id = 1").Scan(&origins); err != nil {
		t.Fatal(err)
	}
	unpushed, err := team.UnpushedOf(r.DB, 1)
	if err != nil || door != "new" || origins != `{"/w/shop":"new"}` || unpushed["/w/shop"] != 2 {
		t.Fatalf("door %q origins %q unpushed %v: %v", door, origins, unpushed, err)
	}
}

func TestHeartbeatReadingUsesArrivalTimeAfterAStall(t *testing.T) {
	r := registry(t)
	storetest.Exec(t, r.DB, "INSERT INTO accounts(name, owner, created_at, folder) VALUES('cx', 'p1', 0, 'f1')")
	link := &rpc.Conn{}
	r.links["n1"] = link
	arrived := time.Unix(1000, 0)
	r.SetClock(func() time.Time { return arrived })
	held, release := make(chan struct{}), make(chan struct{})
	r.afterBeatKeep = func(*rpc.Conn) { close(held); <-release }
	var got time.Time
	r.Reading = func(_ string, _ runner.BeatReading, at time.Time) { got = at }
	done := make(chan error, 1)
	go func() {
		_, err := r.heartbeat(link, map[string]any{"version": "v1", "platform": runner.Platform(), "accounts": []any{map[string]any{"name": "cx", "reading": map[string]any{}}}})
		done <- err
	}()
	<-held
	r.SetClock(func() time.Time { return time.Unix(2000, 0) })
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !got.Equal(arrived) {
		t.Fatalf("reading at %v, want %v", got, arrived)
	}
}

// A runner's report of the branches only on its machine is kept per folder, and a count that falls to 0 is dropped.
func TestAHeartbeatKeepsHowManyBranchesAreOnlyOnItsMachine(t *testing.T) {
	r := registry(t)
	storetest.Exec(t, r.DB, "INSERT INTO workspaces(id, name, folder, created_at, machine) VALUES(1, 'shop', '/w/shop', 1, 'n1')")
	link := &rpc.Conn{}
	r.links["n1"] = link
	beat := func(n int) {
		if _, err := r.heartbeat(link, map[string]any{"version": "v1", "platform": runner.Platform(), "unpushed": map[string]any{"/w/shop": n, "/w/gone": 9}}); err != nil {
			t.Fatal(err)
		}
	}
	beat(3)
	if got, err := team.UnpushedOf(r.DB, 1); err != nil || len(got) != 1 || got["/w/shop"] != 3 {
		t.Fatalf("kept %v %v", got, err)
	}
	beat(0)
	if got, err := team.UnpushedOf(r.DB, 1); err != nil || len(got) != 0 {
		t.Fatalf("kept %v %v", got, err)
	}
}

// A runner's link is direct unless it came over the relay; a runner with no link is neither.
func TestARunnersLinkIsDirectUnlessOverTheRelay(t *testing.T) {
	r := registry(t)
	r.mu.Lock()
	r.links = map[string]*rpc.Conn{"n1": {Door: "10.0.0.2"}, "n2": {Door: rpc.RelayDoor}, "n3": nil}
	r.mu.Unlock()
	for node, want := range map[string]bool{"n1": true, "n2": false, "n3": false, "n4": false} {
		if got := r.Direct(node); got != want {
			t.Errorf("%s: %v", node, got)
		}
	}
}

// A heartbeat's answer names the cluster, so a runner removed later can say from which.
func TestAHeartbeatNamesTheCluster(t *testing.T) {
	r := registry(t)
	storetest.Exec(t, r.DB, "INSERT INTO meta(name, value, updated) VALUES('cluster_name', 'Blue Harbor', 0)")
	link := &rpc.Conn{}
	r.links["n1"] = link
	reply, err := r.heartbeat(link, map[string]any{"version": "v1", "platform": runner.Platform()})
	if name, _ := reply.(map[string]any)["cluster"].(string); err != nil || name != "Blue Harbor" {
		t.Fatalf("the answer %v %v", reply, err)
	}
}

func TestHeartbeatGivesRelayKeysToAMembersMachine(t *testing.T) {
	r := registry(t)
	storetest.Exec(t, r.DB, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Ben', 'member', 0)")
	storetest.Exec(t, r.DB, "UPDATE nodes SET person = 2 WHERE id = 'n1'")
	r.RelayKeys = func() []string { return []string{"first", "second"} }
	link := &rpc.Conn{}
	r.links["n1"] = link
	reply, err := r.heartbeat(link, map[string]any{"version": "v1", "platform": runner.Platform()})
	if err != nil {
		t.Fatal(err)
	}
	answer := reply.(map[string]any)
	if keys, _ := answer["relay_keys"].([]string); !slices.Equal(keys, []string{"first", "second"}) {
		t.Fatalf("relay keys: %v", answer["relay_keys"])
	}
	if _, ok := answer["doors"]; ok {
		t.Fatal("a member was sent owner-only doors")
	}
	r.RelayKeys = func() []string { return nil }
	reply, err = r.heartbeat(link, map[string]any{"version": "v1", "platform": runner.Platform()})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reply.(map[string]any)["relay_keys"]; ok {
		t.Fatal("an empty list must not replace the runner's keys")
	}
}

// A heartbeat's answer names, of the agents it said have jobs there, those that are no longer agents on the board.
func TestAHeartbeatNamesTheAgentsWithJobsThatAreGone(t *testing.T) {
	r := registry(t)
	storetest.Exec(t, r.DB, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'shop', '/w/shop', 1)")
	storetest.Exec(t, r.DB, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(7, 1, 'ann', 'p1', 0)")
	link := &rpc.Conn{}
	r.links["n1"] = link
	reply, err := r.heartbeat(link, map[string]any{"version": "v1", "platform": runner.Platform(), "jobs": []any{"a7", "a9"}})
	if gone, _ := reply.(map[string]any)["forget_jobs"].([]string); err != nil || !slices.Equal(gone, []string{"a9"}) {
		t.Fatalf("the answer %v %v", reply, err)
	}
	reply, _ = r.heartbeat(link, map[string]any{"version": "v1", "platform": runner.Platform(), "jobs": []any{"a7"}})
	if _, ok := reply.(map[string]any)["forget_jobs"]; ok {
		t.Fatalf("an answer with none gone: %v", reply)
	}
}

// Where a session runs is answered, or its read is refused: a failing query never reads as "here".
func TestElsewhereIsAnErrorWhenTheSessionsCannotBeRead(t *testing.T) {
	r := registry(t)
	if elsewhere, err := r.Elsewhere("bob"); err != nil || !elsewhere {
		t.Fatalf("bob is on n1: %v (%v)", elsewhere, err)
	}
	storetest.Exec(t, r.DB, "DROP TABLE node_sessions")
	if elsewhere, err := r.Elsewhere("bob"); err == nil || elsewhere {
		t.Fatalf("an unreadable board answered %v (%v)", elsewhere, err)
	}
}

// A heartbeat that names the door its machine would serve as master keeps the certificate's fingerprint and the identity key's, so a
// runner that adopts that machine as master pins both; a heartbeat with no door clears them.
func TestAHeartbeatKeepsTheDoorsIdentityKeyBesideItsCertificate(t *testing.T) {
	r := registry(t)
	link := &rpc.Conn{}
	r.links["n1"] = link
	door := func() (addr, fp, signer string) {
		var a, f, s sql.NullString
		if err := r.DB.QueryRow("SELECT door, door_fp, door_signer FROM nodes WHERE id = 'n1'").Scan(&a, &f, &s); err != nil {
			t.Fatal(err)
		}
		return a.String, f.String, s.String
	}
	if _, err := r.heartbeat(link, map[string]any{"version": "v1", "platform": runner.Platform(),
		"door": map[string]any{"addr": "10.0.0.2:7443", "fp": "cert", "sg": "key"}}); err != nil {
		t.Fatal(err)
	}
	if a, f, s := door(); a != "10.0.0.2:7443" || f != "cert" || s != "key" {
		t.Fatalf("kept %q %q %q", a, f, s)
	}
	if _, err := r.heartbeat(link, map[string]any{"version": "v1", "platform": runner.Platform()}); err != nil {
		t.Fatal(err)
	}
	if a, f, s := door(); a != "" || f != "" || s != "" {
		t.Fatalf("kept %q %q %q", a, f, s)
	}
}

// A session taken back from a runner lets go of its runner terminal handle, so nothing keeps the agent held by a terminal no link can
// ask about; another terminal handle is left alone.
func TestReclaimClearsTheRunnerTerminalHandle(t *testing.T) {
	r := registry(t)
	storetest.Exec(t, r.DB, "UPDATE agent_state SET terminal = ? WHERE agent = 'bob'", term.RunnerHandle("n1", "%1"))
	storetest.Exec(t, r.DB, "INSERT INTO agent_state(agent, state, updated, terminal) VALUES('cat', 'RUNNING', 1, ?)", term.RunnerHandle("n2", "%1"))
	storetest.Exec(t, r.DB, "INSERT INTO node_sessions(agent, node, handle, opened_at) VALUES('cat', 'n1', '%2', 1)")
	if _, err := r.Reclaim("n1", "revoked"); err != nil {
		t.Fatal(err)
	}
	for agent, want := range map[string]string{"bob": "", "cat": term.RunnerHandle("n2", "%1")} {
		var got sql.NullString
		if err := r.DB.QueryRow("SELECT terminal FROM agent_state WHERE agent = ?", agent).Scan(&got); err != nil || got.String != want {
			t.Fatalf("%s terminal %q (%v), want %q", agent, got.String, err, want)
		}
	}
}

func TestDropTaskSessionClearsTheRunnerTerminalInTheTransaction(t *testing.T) {
	r := registry(t)
	storetest.Exec(t, r.DB, "UPDATE agent_state SET terminal = ? WHERE agent = 'bob'", term.RunnerHandle("n1", "%1"))
	tx, err := r.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := DropTaskSession(tx, "bob", "n1"); err != nil {
		t.Fatal(err)
	}
	if handle, err := db.Terminal(tx, "bob"); err != nil || handle != "" {
		t.Fatalf("terminal in move: %q %v", handle, err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if handle, err := db.Terminal(r.DB, "bob"); err != nil || handle != term.RunnerHandle("n1", "%1") {
		t.Fatalf("terminal after rollback: %q %v", handle, err)
	}
}
