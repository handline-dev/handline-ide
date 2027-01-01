package compose

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/paths"
)

// A sign-in gives the account a new config directory, and a session started before it keeps writing its record in the old one: it is
// still that agent's session.
func TestASessionStartedBeforeASignInIsStillFound(t *testing.T) {
	for _, vendor := range []string{"claude", "codex"} {
		t.Run(vendor, func(t *testing.T) {
			p, _, wt := termTickRig(t)
			bob := teamtest.Key(t, p.home, "bob")
			acct := teamtest.Account(t, p.home, "a1")
			if vendor == "codex" {
				if err := os.WriteFile(filepath.Join(paths.AccountDir(p.home, acct), "vendor"), []byte("codex\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			old, err := team.AccountConfigDir(p.home, acct)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(old, 0o700); err != nil {
				t.Fatal(err)
			}
			login, err := team.NewLoginCandidate(p.home, acct, vendor, old)
			if err != nil {
				t.Fatal(err)
			}
			if err := login.Promote(); err != nil {
				t.Fatal(err)
			}
			// The running session's hooks write after the sign-in, under the directory it was started with.
			records := filepath.Join(old, team.SessionRecordsDir(vendor))
			if err := os.MkdirAll(records, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(records, strconv.Itoa(os.Getpid())+".json"),
				[]byte(`{"cwd":"`+wt+`","sessionId":"before","status":"busy"}`), 0o600); err != nil {
				t.Fatal(err)
			}
			if rec, _, found := p.terminalSession(bob, map[string]bool{"%1": true}); found != sessionFound || rec.SessionID != "before" {
				t.Fatalf("%v %+v", found, rec)
			}
			running, err := runningSessions(p.home)
			if err != nil || len(running) != 1 || running[0].SessionID != "before" {
				t.Fatalf("%v %+v", err, running)
			}
			tk := p.Tick(cfgOf(p), TickConfig{Terminals: true})
			actions := []string{}
			tk.Tick.Reconcile.Sweep(p.db, &actions)
			if row, _ := dbpkg.GetAgentState(p.db, bob); row.Closed() {
				t.Fatalf("a running session was recorded closed: %v", actions)
			}
		})
	}
}

// The screen is the second witness when no record lists the session: a drawn one is not recorded closed, so no wake is refused over it
// and no Restart is offered for it.
func TestTheTickLeavesADrawnSessionNoRecordListsAsItIs(t *testing.T) {
	p, ft, _ := termTickRig(t)
	bob := teamtest.Key(t, p.home, "bob")
	rule := strings.Repeat("─", 40)
	ft.screen = []string{rule, "❯ ", rule}
	tk := p.Tick(cfgOf(p), TickConfig{Terminals: true})
	actions := []string{}
	tk.Tick.Reconcile.Sweep(p.db, &actions)
	if row, _ := dbpkg.GetAgentState(p.db, bob); row.Closed() {
		t.Fatalf("a drawn session was recorded closed: %v", actions)
	}
}
