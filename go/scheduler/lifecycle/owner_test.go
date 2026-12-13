package lifecycle

import (
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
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
