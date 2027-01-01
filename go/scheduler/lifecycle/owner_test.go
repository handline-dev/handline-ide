package lifecycle

import (
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/sqltext"
)

// freshStart and resumed are ChooseAccount's resuming.
const (
	freshStart = false
	resumed    = true
)

// An agent runs only on accounts its owner added: placement, a move, a person's choice and a resume leave another person's out.
func TestAnAgentRunsOnlyOnItsOwnersAccounts(t *testing.T) {
	r, keys, _ := keptRig(t)
	shop, lab := keys["shop"], keys["lab"]
	for _, q := range []sqltext.SQL{"INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)",
		"UPDATE accounts SET owner = 'p2' WHERE name IN ('a', 'c')", "UPDATE agents SET owner = 'p2' WHERE name = 'lead' AND workspace = (SELECT id FROM workspaces WHERE name = 'lab')"} {
		if _, err := r.l.Q.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	if got := r.l.placed(shop); got != "b" {
		t.Fatalf("the owner's agent on the owner's account: %q", got)
	}
	if got := r.l.placed(lab); got != "a" {
		t.Fatalf("the member's agent on the member's account: %q", got)
	}
	if got, _ := r.l.Place(shop, map[string]string{"b": ""}, ForTheDaemon); got != "" {
		t.Fatalf("a move goes to no other person's account: %q", got)
	}
	if got := r.l.CanChoose(shop, "a").Why; got != "is another person's account" {
		t.Fatalf("a person's choice: %q", got)
	}
	if got := r.l.ChooseAccount(shop, freshStart, "c"); got != "" {
		t.Fatalf("a destination of another person's: %q", got)
	}
	r.l.Ports.CurrentAccount = func(db.Q, string) string { return "a" }
	if got := r.l.ChooseAccount(shop, resumed, ""); got != "b" {
		t.Fatalf("a resume recorded on another person's account starts on its owner's: %q", got)
	}
	teamtest.Set(t, r.l.Home, "shop", "account", "a")
	if got := r.l.placed(shop); got != "" {
		t.Fatalf("a pin to another person's account takes it nowhere: %q", got)
	}
	teamtest.Set(t, r.l.Home, "shop", "account", "")
	if _, err := r.l.Q.Exec("ALTER TABLE accounts RENAME COLUMN owner TO kept_for"); err != nil {
		t.Fatal(err)
	}
	if got := r.l.placed(shop); got != "" {
		t.Fatalf("with whose accounts are whose unread, it starts on none: %q", got)
	}
}

// A person's seat of another person's agent runs on its person's accounts, past the agent's pin to one of the agent owner's, and says why
// it cannot start: the machine off first, then no account of theirs, then none the workspace's accounts rule allows.
func TestAPersonsSeatRunsOnTheirAccountsOrSaysWhyItWaits(t *testing.T) {
	r, keys, set := keptRig(t)
	shop := keys["shop"]
	for _, q := range []sqltext.SQL{"INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)",
		"UPDATE accounts SET owner = 'p2' WHERE name IN ('a', 'c')"} {
		if _, err := r.l.Q.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	seat, err := team.SeatFor(r.l.Q, shop, "p2", 1)
	if err != nil {
		t.Fatal(err)
	}
	teamtest.Set(t, r.l.Home, "shop", "account", "b")
	if got := r.l.placed(shop); got != "b" {
		t.Fatalf("the owner's agent on its pin: %q", got)
	}
	if got := r.l.placed(seat); got != "a" {
		t.Fatalf("Kim's seat on her own account, past the agent's pin to the owner's: %q", got)
	}
	if got, _ := seatStatus(r.l, seat, hold.Reason{}); got != "" {
		t.Fatalf("Kim's seat can start, yet waits for %q", got)
	}
	if got, _ := seatStatus(r.l, seat, hold.Reason{Kind: hold.DeviceOffline, Name: "Mac mini", Cause: "it is offline"}); got != SeatMachineOff {
		t.Fatalf("on an offline machine: %q", got)
	}
	set("shop", team.RuleAccounts, []string{"b"})
	if got, wait := r.l.placed(seat), seatWord(r, seat); got != "" || wait != SeatNotAllowed {
		t.Fatalf("with the rule naming only the owner's account Kim's seat went on %q and waits for %q", got, wait)
	}
	if got, _ := seatStatus(r.l, seat, hold.Reason{Kind: hold.DeviceOffline, Name: "Mac mini", Cause: "it is offline"}); got != SeatMachineOff {
		t.Fatalf("an offline machine is told first: %q", got)
	}
	if _, err := r.l.Q.Exec("UPDATE accounts SET owner = 'p1'"); err != nil {
		t.Fatal(err)
	}
	if got, wait := r.l.placed(seat), seatWord(r, seat); got != "" || wait != SeatNotAllowed {
		t.Fatalf("with no account of Kim's her seat went on %q and waits for %q", got, wait)
	}
	if got, _ := seatStatus(r.l, shop, hold.Reason{}); got != "" {
		t.Fatalf("the agent's own row is no seat: %q", got)
	}
}

func seatStatus(l *Launcher, agent string, held hold.Reason) (string, *team.LoginNeed) {
	node := l.machineOf(agent).node
	return l.LoginStatus(agent, LoginTarget{Machine: node, Local: node == ""}, held)
}

func TestMachineHoldsAndLoginHoldsOnOwnerAndSeat(t *testing.T) {
	r, keys, _ := keptRig(t)
	if _, err := r.l.Q.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	seat, err := team.SeatFor(r.l.Q, keys["shop"], "p2", 1)
	if err != nil {
		t.Fatal(err)
	}
	r.l.Ports.Accounts = loginsOf{in: map[string]bool{}}
	r.l.Ports.Vendors = toolVendors{pinVendors{of: map[string]string{"a": "claude", "b": "codex", "c": "codex"}}, "codex"}
	for _, agent := range []string{keys["shop"], seat} {
		for _, kind := range []hold.Kind{hold.DeviceOffline, hold.DeviceUnfit, hold.WorkspaceMoving} {
			if got, need := seatStatus(r.l, agent, hold.Reason{Kind: kind}); got != SeatMachineOff || need != nil {
				t.Fatalf("%s %s: wait %q, need %+v", agent, kind, got, need)
			}
		}
		for _, held := range []hold.Reason{{Kind: hold.DeviceUnfit, OldTool: true}, {Kind: hold.DeviceUnfit, UpdatingTool: true}} {
			if got, need := seatStatus(r.l, agent, held); got != "" || need != nil {
				t.Fatalf("%s CLI hold: wait %q, need %+v", agent, got, need)
			}
		}
		got, need := seatStatus(r.l, agent, hold.Reason{Kind: hold.NotLoggedIn})
		if got == SeatMachineOff || need == nil {
			t.Fatalf("%s login: wait %q, need %+v", agent, got, need)
		}
	}
}

func seatWord(r *launchRig, seat string) string {
	why, _ := seatStatus(r.l, seat, hold.Reason{})
	return why
}

// loginsOf is fakeAccounts with only the accounts it names logged in.
type loginsOf struct {
	fakeAccounts
	in map[string]bool
}

func (l loginsOf) MayStart(acct string) bool { return l.in[acct] }

// A person's seat waits for an account until one of its tool is logged in on its machine, and names the login that ends the wait: its
// tool, and the account they added already, the one the workspace's accounts rule names before another.
func TestASeatWaitsUntilAnAccountOfItsPersonIsLoggedInOnItsMachine(t *testing.T) {
	r, keys, set := keptRig(t)
	if _, err := r.l.Q.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	seat, err := team.SeatFor(r.l.Q, keys["shop"], "p2", 1)
	if err != nil {
		t.Fatal(err)
	}
	in := map[string]bool{"b": true} // the owner's
	r.l.Ports.Accounts = loginsOf{in: in}
	r.l.Ports.Vendors = toolVendors{pinVendors{of: map[string]string{"a": "claude", "b": "codex", "c": "codex"}}, "codex"}
	waits := func(when, why, account string) {
		t.Helper()
		got, login := seatStatus(r.l, seat, hold.Reason{})
		if got != why {
			t.Fatalf("%s: waits for %q, want %q", when, got, why)
		}
		if why != SeatNoAccount {
			if login != nil {
				t.Fatalf("%s: a login to make: %+v", when, login)
			}
			return
		}
		named := ""
		if login != nil && len(login.Accounts) != 0 {
			named = login.Accounts[0]
		}
		if login == nil || login.Vendor != "codex" || named != account {
			t.Fatalf("%s: the login is %+v of %q, want codex's %q", when, login, named, account)
		}
	}
	own := func(accounts ...any) {
		t.Helper()
		if _, err := r.l.Q.Exec(string("UPDATE accounts SET owner = 'p2' WHERE name IN ("+sqltext.Marks(len(accounts))+")"), accounts...); err != nil {
			t.Fatal(err)
		}
	}
	waits("none added", SeatNoAccount, "")
	own("a")
	in["a"] = true
	waits("one of another tool", SeatNoAccount, "")
	own("c")
	waits("added, not logged in", SeatNoAccount, "c")
	usage := r.l.Ports.Usage
	atLimit := 100
	r.l.Ports.Usage = fakeUsage{by: map[string]AccountStatus{"c": {ShortTrusted: &atLimit}}}
	waits("not logged in and at the usage limit", "", "")
	r.l.Ports.Usage = usage
	in["c"] = true
	waits("logged in", "", "")
	r.l.Ports.Devices = fakeDevices{"on": {seat: "box"}, "box": {"b": "/r/b"}}
	waits("logged in, but not on its runner", SeatNoAccount, "c")
	r.l.Ports.Devices = fakeDevices{"on": {seat: "box"}, "box": {"c": "/r/c"}}
	in["c"] = false
	waits("logged in on its runner alone", "", "")
	r.l.Ports.Devices = nil

	own("b")
	in["b"] = false
	set("shop", team.RuleAccounts, []string{"c"})
	waits("two added, the rule naming the second", SeatNoAccount, "c")
	in["b"] = true
	waits("the one the rule leaves out logged in", SeatNoAccount, "c")
	set("shop", team.RuleAccounts, []string{"a"})
	in["b"] = false
	waits("the rule naming none of the tool's, neither logged in", SeatNotAllowed, "")
	set("shop", team.RuleAccounts, []string{"c"})
	r.l.Ports.Devices = fakeDevices{"on": {seat: "box"}}
	waits("its session on a runner not heard from yet", "", "")
}

// StartsOn takes this machine's logins as last looked at; a launch reads its own.
func TestStartsOnTakesThisMachinesLoginsAsLastLookedAt(t *testing.T) {
	r, keys, _ := keptRig(t)
	r.l.Ports.Accounts = loginsOf{in: map[string]bool{}}
	seen := map[string]bool{"a": true}
	r.l.Ports.OwnLogins = func() map[string]bool { return seen }
	starts := func() bool { ok, _ := r.l.StartsOn(keys["shop"], ""); return ok }
	if !starts() || len(r.l.mayStartOn(machine{}, keys["shop"])) != 0 {
		t.Fatal("an account seen logged in starts no one, or a launch took it without reading its login")
	}
	seen = nil
	if starts() {
		t.Fatal("with none looked at, the logins were not read")
	}
	seen = map[string]bool{}
	r.l.Ports.Accounts = loginsOf{in: map[string]bool{"a": true}}
	if !starts() {
		t.Fatal("an account added since the last look was taken as logged out")
	}
}

// With no account to start on, StartsOn names the one a person frees with the least and what keeps the agent off it; a pin is named alone.
func TestStartsOnSaysWhatKeepsTheAgentOffItsNearestAccount(t *testing.T) {
	r, keys, set := keptRig(t)
	shop := keys["shop"]
	here := fakeDevices{"box": {"a": "/a", "b": "/b"}}
	r.l.Ports.Devices = here
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true, Paused: true}, names: map[string]string{"a": "Work Max"}}
	says := func(what, cause, why, acct string) {
		t.Helper()
		if ok, off := r.l.StartsOn(shop, "box"); ok || off != (team.AccountOff{Cause: cause, Why: why, Account: acct}) {
			t.Fatalf("%s: %v %+v", what, ok, off)
		}
	}
	exec := func(q sqltext.SQL) {
		t.Helper()
		if _, err := r.l.Q.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	says("both paused", "paused", "Paused: Work Max", "a")
	set("shop", team.RuleAccounts, []string{"b"})
	says("the first left out by the rule", "paused", "Paused: b", "b")
	teamtest.Set(t, r.l.Home, "shop", "model", "m1")
	if err := db.RefuseModel(r.l.Q, "b", "m1", 1); err != nil {
		t.Fatal(err)
	}
	says("its model refused on the one the rule allows", "no_credits", "No usage credits for the model: b", "b")
	set("shop", team.RuleAccounts, []string{"c"})
	says("both left out by the rule", "rule", "Not in the workspace's accounts rule: Work Max", "a")
	exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)")
	exec("UPDATE accounts SET owner = 'p2' WHERE name = 'a'")
	says("one another person's, one left out", "rule", "Not in the workspace's accounts rule: b", "b")
	delete(here["box"], "b")
	says("another person's alone", "other_person", "Another person's account: Work Max", "a")
	delete(here["box"], "a")
	says("none logged in there", "", "", "")
	here["box"]["b"] = "/b"
	set("shop", team.RuleAccounts, []string{"b", "c"})
	teamtest.Set(t, r.l.Home, "shop", "account", "c")
	says("pinned to one not logged in there", "", "it is pinned to c, which is not logged in or may not start", "c")
	here["box"]["c"] = "/c"
	says("pinned to a paused one", "pinned_paused", "it is pinned to c, which is paused", "c")
	set("shop", team.RuleAccounts, []string{"b"})
	for pin, cause := range map[string]string{"a": team.OffOtherPerson, "b": team.OffNoCredits, "c": team.OffRule} {
		teamtest.Set(t, r.l.Home, "shop", "account", pin)
		if ok, off := r.l.StartsOn(shop, "box"); ok || off.Cause != cause || off.Account != pin {
			t.Errorf("pinned to %s: %v %+v, want %s", pin, ok, off, cause)
		}
	}
}

// An owner's agent on a machine without its tool keeps a login need that says the tool is missing, though it has no seat to wait on.
func TestAnOwnersAgentOnAMachineWithoutItsToolKeepsALoginNeedSayingSo(t *testing.T) {
	r, keys, _ := keptRig(t)
	shop := keys["shop"]
	why, need := seatStatus(r.l, shop, hold.Reason{Kind: hold.ToolMissing, Name: "Mac mini", Cause: "the tool is not installed"})
	if why != "" || need == nil || !need.ToolMissing || need.Vendor == "" || len(need.Accounts) != 0 {
		t.Fatalf("a missing tool: wait %q, need %+v", why, need)
	}
	if _, need := seatStatus(r.l, shop, hold.Reason{Kind: hold.DeviceOffline, Name: "Mac mini", Cause: "it is offline"}); need != nil {
		t.Fatalf("an offline machine is no login to make: %+v", need)
	}
}
