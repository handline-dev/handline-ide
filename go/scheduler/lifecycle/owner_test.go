package lifecycle

import (
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/scheduler/pause"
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
	for _, q := range []string{"INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)",
		"UPDATE accounts SET owner = 'p2' WHERE name IN ('a', 'c')", "UPDATE agents SET owner = 'p2' WHERE name = 'lead' AND workspace = (SELECT id FROM workspaces WHERE name = 'lab')"} {
		if _, err := r.l.Q.Exec(q); err != nil {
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
	for _, q := range []string{"INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)",
		"UPDATE accounts SET owner = 'p2' WHERE name IN ('a', 'c')"} {
		if _, err := r.l.Q.Exec(q); err != nil {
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
	if got := r.l.SeatWait(seat, ""); got != "" {
		t.Fatalf("Kim's seat can start, yet waits for %q", got)
	}
	if got := r.l.SeatWait(seat, pause.MachineHeld("Mac mini is offline")); got != SeatMachineOff {
		t.Fatalf("on an offline machine: %q", got)
	}
	set("shop", team.RuleAccounts, []string{"b"})
	if got, wait := r.l.placed(seat), r.l.SeatWait(seat, ""); got != "" || wait != SeatNotAllowed {
		t.Fatalf("with the rule naming only the owner's account Kim's seat went on %q and waits for %q", got, wait)
	}
	if got := r.l.SeatWait(seat, pause.MachineHeld("Mac mini is offline")); got != SeatMachineOff {
		t.Fatalf("an offline machine is told first: %q", got)
	}
	if _, err := r.l.Q.Exec("UPDATE accounts SET owner = 'p1'"); err != nil {
		t.Fatal(err)
	}
	if got, wait := r.l.placed(seat), r.l.SeatWait(seat, ""); got != "" || wait != SeatNoAccount {
		t.Fatalf("with no account of Kim's her seat went on %q and waits for %q", got, wait)
	}
	if got := r.l.SeatWait(shop, ""); got != "" {
		t.Fatalf("the agent's own row is no seat: %q", got)
	}
}
