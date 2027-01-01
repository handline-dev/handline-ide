package lifecycle

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/paths"
)

// keptRig is the launch rig with agents in two workspaces, shop (its lead and bob) and lab, and accounts a, b and c; keys by teamtest name.
func keptRig(t *testing.T) (*launchRig, map[string]string, func(ws, key string, v any)) {
	t.Helper()
	r := newLaunchRig(t)
	teamtest.Seed(t, r.l.Home, "shop", "shop/bob", "lab")
	addAccounts(t, r, "a", "b", "c")
	keys := map[string]string{}
	for _, n := range []string{"shop", "shop/bob", "lab"} {
		keys[n] = teamtest.Key(t, r.l.Home, n)
	}
	set := func(ws, key string, v any) {
		t.Helper()
		id := int64(team.MachineRules)
		if ws != "" {
			var ok bool
			if id, ok, _ = team.WorkspaceID(r.l.Q, ws); !ok {
				t.Fatalf("no workspace %s", ws)
			}
		}
		if err := team.SetRule(r.l.Q, id, key, v, "p1", 1); err != nil {
			t.Fatal(err)
		}
	}
	return r, keys, set
}

func TestTheAccountsRuleLeavesItsWorkspacesAgentsOnlyTheAccountsItNames(t *testing.T) {
	r, keys, set := keptRig(t)
	shop, lab := keys["shop"], keys["lab"]
	if got := r.l.placed(shop); got != "a" {
		t.Fatalf("no rule, the first fit: %q", got)
	}
	set("", team.RuleAccounts, []string{"c"})
	if got := r.l.placed(shop); got != "c" {
		t.Fatalf("the machine's rule holds: %q", got)
	}
	set("shop", team.RuleAccounts, []string{"b"})
	if got := r.l.placed(shop); got != "b" {
		t.Fatalf("the workspace's beats it: %q", got)
	}
	if got := r.l.placed(lab); got != "c" {
		t.Fatalf("another workspace keeps the machine's: %q", got)
	}
	if got := r.l.ChooseAccount(shop, false, "a"); got != "" {
		t.Fatalf("a destination the rule leaves out is refused: %q", got)
	}
	r.l.Ports.CurrentAccount = func(db.Q, string) string { return "a" }
	if got := r.l.ChooseAccount(shop, true, ""); got != "b" {
		t.Fatalf("a session on an account the rule leaves out starts on one it names: %q", got)
	}
	const why = "is left out by its workspace's rule accounts b (set by "
	for name, got := range map[string]string{"CanTake": r.l.mayTake(shop, "a", ForAPerson).Why, "CanChoose": r.l.CanChoose(shop, "a").Why} {
		if !strings.HasPrefix(got, why) {
			t.Errorf("%s: %q", name, got)
		}
	}
	// A resume of a session on an account the rule leaves out waits on none of that account's walls: it is carried to one it names.
	pct := 99
	r.l.Ports.Usage = fakeUsage{by: map[string]AccountStatus{"a": {Exists: true, ShortTrusted: &pct, ShortLabel: "5h", ShortReset: 1000}, "b": {Exists: true}}}
	r.l.Ports.AccountReading = func(db.Q, string) (string, string, bool) { return "a", "recorded", true }
	resume := &db.AgentState{Agent: shop, ClosedAt: sql.NullInt64{Int64: 5, Valid: true}, ResumeSession: sql.NullString{String: "s1", Valid: true}}
	if w := r.l.WakeWait(r.l.Q, shop, resume); w != nil {
		t.Fatalf("%+v", w)
	}
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true}}
	teamtest.Set(t, r.l.Home, "shop", "account", "a")
	if got := r.l.placed(shop); got != "" {
		t.Fatalf("a pin the rule leaves out takes it nowhere: %q", got)
	}
	if got := r.l.NoRoom(shop); !strings.HasPrefix(got, "it is pinned to a, which "+why) {
		t.Fatal(got)
	}
	if got := r.l.ChooseAccount(shop, true, ""); got != "" {
		t.Fatalf("nor does a resume: %q", got)
	}
	r.l.Ports.CurrentAccount = func(db.Q, string) string { return "b" }
	if _, _, err := r.build(shop, []string{"--resume", "s1"}, false, ""); err == nil || !strings.Contains(err.Error(), "it is pinned to a, which "+why) {
		t.Fatalf("a resume's launch says why: %v", err)
	}
	teamtest.Set(t, r.l.Home, "shop", "account", "")
	if _, _, err := r.build(shop, nil, false, "a"); err == nil || !strings.Contains(err.Error(), "account 'a' "+why) {
		t.Fatalf("a launch onto it names the rule: %v", err)
	}
	set("shop", team.RuleAccounts, []string{"zz"})
	if got := r.l.NoRoom(shop); !strings.HasPrefix(got, "no account its workspace's rule accounts zz (set by ") {
		t.Fatal(got)
	}
	set("shop", team.RuleAccounts, []string{})
	if got := r.l.placed(shop); got != "a" {
		t.Fatalf("an empty list on the workspace is no rule, over the machine's: %q", got)
	}
}

func TestPersonChoosingADeviceUsesTheLaunchAccountRules(t *testing.T) {
	r, keys, set := keptRig(t)
	agent := keys["shop"]
	if got := r.l.CanChooseForPersonOn(agent, "p1", "", "a"); !got.OK {
		t.Fatalf("available account: %+v", got)
	}
	set("shop", team.RuleAccounts, []string{"b"})
	if got := r.l.CanChooseForPersonOn(agent, "p1", "", "a"); got.OK {
		t.Fatal("an account excluded by the workspace was accepted")
	}
	teamtest.Set(t, r.l.Home, "shop", "account", "a")
	if got := r.l.CanChooseForPersonOn(agent, "p1", "", "b"); got.OK {
		t.Fatal("an account other than the pin was accepted")
	}
}

func TestAgentCapHoldsAWakeWhileThatManyOfItsWorkspaceAreMidTurn(t *testing.T) {
	r, keys, set := keptRig(t)
	shop, bob, lab := keys["shop"], keys["shop/bob"], keys["lab"]
	row := &db.AgentState{Agent: shop, ClosedAt: sql.NullInt64{Int64: 5, Valid: true}}
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true}, midTurn: []string{bob, lab}}
	if w := r.l.WakeWait(r.l.Q, shop, row); w != nil {
		t.Fatalf("no rule: %+v", w)
	}
	set("shop", team.RuleAgentCap, int64(2))
	if w := r.l.WakeWait(r.l.Q, shop, row); w != nil {
		t.Fatalf("one of two mid-turn, another workspace's not counted: %+v", w)
	}
	set("shop", team.RuleAgentCap, int64(1))
	w := r.l.WakeWait(r.l.Q, shop, row)
	if w == nil || w.Workspace != "shop" {
		t.Fatalf("%+v", w)
	}
	if got := DescribeWakeWait(w); !strings.HasPrefix(got, "waiting for a slot in workspace shop (1 of 1 of its agents mid-turn; its rule agent_cap 1 (set by ") {
		t.Fatal(got)
	}
	if got := r.l.WakeWaitReason(r.l.Q, shop, row); got != DescribeWakeWait(w) {
		t.Fatal(got)
	}
	labRow := &db.AgentState{Agent: lab, ClosedAt: sql.NullInt64{Int64: 5, Valid: true}}
	if w := r.l.WakeWait(r.l.Q, lab, labRow); w != nil {
		t.Fatalf("another workspace is not held: %+v", w)
	}
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true}, midTurn: []string{shop}}
	if w := r.l.WakeWait(r.l.Q, shop, row); w != nil {
		t.Fatalf("the agent itself is not counted against its own wake: %+v", w)
	}
	set("shop", team.RuleAgentCap, int64(0))
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true}, midTurn: []string{bob}}
	if w := r.l.WakeWait(r.l.Q, shop, row); w != nil {
		t.Fatalf("0 is no rule: %+v", w)
	}
}

// capLaunch: the agent's workspace has its agent_cap mid-turn, and another account has room.
type capLaunch struct{ slowLaunch }

func (capLaunch) WorkspaceWait(db.Q, string) *WakeWait {
	return &WakeWait{Slot: true, Workspace: "shop", Full: 1, Busy: 1, Rule: &team.KeptRule{Key: team.RuleAgentCap, Value: int64(1), SetBy: "p1"}}
}

func TestAWakeAtItsWorkspacesCapWaitsEvenForAPersonAndMovesNowhere(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	m.Launch = capLaunch{}
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	ok, said, err := m.wake("a", WakeOpts{Force: true, Person: true})
	if err != nil || ok || !strings.HasPrefix(said, "waiting for a slot in workspace shop") || len(tm.relaunched) != 0 {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if _, _, moved, _ := db.LastEvent(m.Q, "a", "moved_account"); moved {
		t.Fatal("no account move frees a workspace's cap")
	}
	_ = sessionstate.Terminal(m.Q, "a", "", "")
	m.Agents = fakeAgents{repo: "/repo"}
	sayTo(t, m.Q, "a", "x")
	if said, err := m.StartForWork("a"); err != nil || !strings.HasPrefix(said, "a: not started - waiting for a slot in workspace shop") {
		t.Fatalf("nor does a start for waiting work: %q %v", said, err)
	}
}

func TestPersonSentTaskStartsPastCPUAndWorkspaceCap(t *testing.T) {
	m, _, _ := newManager(t)
	m.Launch = capLaunch{}
	m.Agents = fakeAgents{repo: "/repo"}
	sp := m.Spawn.(*fakeSpawn)
	sp.ok = true
	passed := false
	m.LoadHeld = func(string) hold.List { return hold.List{macBusy} }
	m.PassLoad = func(string) { passed = true }
	m.UnpassLoad = func(string) { passed = false }
	sp.refuse = func(string) string {
		if !passed {
			return "CPU limit"
		}
		return ""
	}
	task, err := db.NewTask(m.Q, "work", "a", "boss", 0, db.DefaultPriority, "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	const current = true
	if err := db.SetCurrentTask(m.Q, "a", task, current); err != nil {
		t.Fatal(err)
	}
	if err := db.SetTaskDeviceBy(m.Q, task, "machine", "p1"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddEvent(m.Q, "p1", "task_device_moved", db.KV{K: "task_id", V: task}, db.KV{K: "claim", V: 0}); err != nil {
		t.Fatal(err)
	}
	sayTo(t, m.Q, "a", "work")
	if said, err := m.StartForWork("a"); err != nil || !strings.Contains(said, "started for work") {
		t.Fatalf("start: %q %v", said, err)
	}
	if passed {
		t.Fatal("CPU pass outlived the start")
	}
}

// nowhereLaunch: no account takes the agent's resume (its pin is one its workspace's accounts rule leaves out).
type nowhereLaunch struct{ fakeLaunch }

func (nowhereLaunch) AccountFor(db.Q, string, bool) string { return "" }
func (nowhereLaunch) NoRoom(string) string                 { return "it is pinned to a, which is left out" }

func TestAResumeWithNowhereToGoTypesNothing(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	m.Launch = nowhereLaunch{}
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	db.AddEvent(m.Q, "a", "Stop")
	ok, said, err := m.wake("a", WakeOpts{Force: true})
	if err != nil || ok || said != "it is pinned to a, which is left out" || len(tm.relaunched) != 0 {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if row, _ := db.GetAgentState(m.Q, "a"); row.StopTries != 0 {
		t.Fatalf("not counted against it: %d", row.StopTries)
	}
}

// Room beside an agent counts the agent itself: its workspace at agent_cap with it mid-turn has no room for one more like it, and no
// account with room is no room.
func TestRoomBesideAnAgentCountsTheAgent(t *testing.T) {
	r, keys, set := keptRig(t)
	shop := keys["shop"]
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true}, midTurn: []string{shop}, pick: "a"}
	if why := r.l.RoomBeside(r.l.Q, shop); why != "" {
		t.Fatalf("no rule, an account with room: %q", why)
	}
	set("shop", team.RuleAgentCap, int64(1))
	if why := r.l.RoomBeside(r.l.Q, shop); !strings.HasPrefix(why, "waiting for a slot in workspace shop (1 of 1") {
		t.Fatalf("at its cap with itself mid-turn: %q", why)
	}
	set("shop", team.RuleAgentCap, int64(2))
	walled := 99
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true, ShortTrusted: &walled}, midTurn: []string{shop}}
	if why := r.l.RoomBeside(r.l.Q, shop); why == "" {
		t.Fatal("room with no account to start on")
	}
}

// Every account an agent's seat may run on being over its pace is no room for it; one on pace is, unless it is at its wall.
func TestRoomBesideAnAgentIsHeldWhileItsAccountsAreOverTheirPace(t *testing.T) {
	r, keys, _ := keptRig(t)
	shop := keys["shop"]
	walled := 99
	u := fakeUsage{st: AccountStatus{Exists: true}, pick: "a", over: map[string]bool{"a": true, "b": true}}
	r.l.Ports.Usage = u
	if why := r.l.RoomBeside(r.l.Q, shop); why != "" {
		t.Fatalf("c is on pace: %q", why)
	}
	u.by = map[string]AccountStatus{"c": {Exists: true, ShortTrusted: &walled}}
	r.l.Ports.Usage = u
	if why := r.l.RoomBeside(r.l.Q, shop); why != "over its pace" {
		t.Fatalf("the only account on pace is at its wall: %q", why)
	}
	u.over["c"], u.by = true, nil
	r.l.Ports.Usage = u
	if why := r.l.RoomBeside(r.l.Q, shop); why != "over its pace" {
		t.Fatalf("all over: %q", why)
	}
}

// An account that refused the agent's model for want of usage credits is no place for it: every pick leaves it out, with that reason.
func TestAnAccountThatCannotRunTheAgentsModelIsLeftOutOfEveryPick(t *testing.T) {
	r, keys, _ := keptRig(t)
	shop, lab := keys["shop"], keys["lab"]
	teamtest.Set(t, r.l.Home, "shop", "model", "m1")
	teamtest.Set(t, r.l.Home, "lab", "model", "m2")
	if err := db.RefuseModel(r.l.Q, "a", "m1", 1); err != nil {
		t.Fatal(err)
	}
	if got := r.l.placed(shop); got != "b" {
		t.Fatalf("the refusing account was picked: %q", got)
	}
	if got := r.l.placed(lab); got != "a" {
		t.Fatalf("another model keeps it: %q", got)
	}
	if got, _ := r.l.Place(shop, map[string]string{"b": ""}, ForTheDaemon); got != "c" {
		t.Fatalf("a move: %q", got)
	}
	r.l.Ports.CurrentAccount = func(db.Q, string) string { return "a" }
	if got := r.l.ChooseAccount(shop, true, ""); got != "b" {
		t.Fatalf("a resume on it starts on one that can: %q", got)
	}
	if got := r.l.CanChoose(shop, "a").Why; got != "can't run M1 without usage credits" {
		t.Fatalf("a person's switch: %q", got)
	}
	for _, a := range []string{"b", "c"} {
		if err := db.RefuseModel(r.l.Q, a, "m1", 1); err != nil {
			t.Fatal(err)
		}
	}
	if got := r.l.placed(shop); got != "" {
		t.Fatalf("none can: %q", got)
	}
}

// An account of the plan another account showed cannot run the agent's model, with usage credits off, is left out of the pick, and a
// person's move there is refused naming the plan.
func TestAnAccountOfAPlanThatRefusedTheModelIsLeftOutAndAMoveThereSaysThePlan(t *testing.T) {
	r, keys, _ := keptRig(t)
	shop := keys["shop"]
	teamtest.Set(t, r.l.Home, "shop", "model", "claude-fable-5-2")
	for _, a := range []string{"a", "b", "c"} {
		plan := map[string]string{"a": "pro", "b": "pro", "c": "max"}[a]
		if err := db.SetMeta(r.l.Q, "plan_seen:"+a, plan); err != nil {
			t.Fatal(err)
		}
		status := fmt.Sprintf(`{"collected_at": %d, "extra": {"on": false}}`, time.Now().Unix())
		if err := os.WriteFile(filepath.Join(paths.AccountDir(r.l.Home, a), "status.json"), []byte(status), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.RefuseModel(r.l.Q, "a", "claude-fable-5-2", 1); err != nil {
		t.Fatal(err)
	}
	if got := r.l.placed(shop); got != "c" {
		t.Fatalf("an account of the refusing plan was picked: %q", got)
	}
	if got := r.l.CanChoose(shop, "b").Why; got != "is on the Pro plan, which can't run Fable without usage credits" {
		t.Fatalf("a person's move: %q", got)
	}
}
