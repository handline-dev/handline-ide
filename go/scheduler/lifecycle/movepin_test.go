package lifecycle

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
)

// A person's move to another tool's account is judged with the pin the agent has once it runs the model named, as the model's write
// leaves it.

// realChoices is moveLaunch with the move's room test asked of a real Launcher, as the daemon asks it.
type realChoices struct {
	*moveLaunch
	real *Launcher
}

func (c realChoices) CanChooseModel(agent, acct, model string) Verdict {
	return c.real.CanChooseModel(agent, acct, model)
}

// diskVendors reads each agent's and account's tool from the roster and the account folders.
type diskVendors struct {
	fakeVendors
	roster *team.Roster
}

func (v diskVendors) AgentVendor(agent string) string {
	cfg, _ := v.roster.Read(agent)
	vendor, _, _ := team.Parts(cfg)
	return vendor
}

func (v diskVendors) AccountVendor(acct string) string {
	return team.AccountVendor(v.roster.Home, acct)
}

// pinMoveRig is newTermMoveRig with "a" running vendor's model on the account on, pinned to pin ("" for none), beside the claude
// accounts acct and beta and the codex accounts codex, which run gpt-5. The model a move names is written by Roster.SetField.
func pinMoveRig(t *testing.T, vendor, model, on, pin string, codex ...string) (*termMoveRig, *Launcher) {
	t.Helper()
	t.Setenv("HANDLINE_AGENT", "")
	g := newTermMoveRig(t)
	home := g.m.Home
	t.Setenv("HANDLINE_HOME", home)
	const loggedIn = true
	g.account(t, "acct", loggedIn)
	g.account(t, "beta", loggedIn)
	for _, name := range codex {
		dir := teamtest.AccountDir(t, home, name)
		if err := os.MkdirAll(filepath.Join(dir, ".codex"), 0o755); err != nil {
			t.Fatal(err)
		}
		for file, text := range map[string]string{"vendor": "codex", ".codex/models_cache.json": `{"fetched_at":"2026-12-20T00:00:00Z",` +
			`"models":[{"slug":"gpt-5","visibility":"list","priority":1}]}`} {
			if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	teamtest.Set(t, home, "a", "vendor", vendor, "model", model)
	if pin != "" {
		teamtest.Set(t, home, "a", "account", pin)
	}
	if _, err := g.m.Q.Exec("UPDATE agent_state SET account = ? WHERE agent = 'a'", on); err != nil {
		t.Fatal(err)
	}
	g.m.Agents = movedAgents{}
	roster := team.NewRoster(home)
	real := &Launcher{Q: teamtest.DB(t, home), Home: home, Roster: roster, Ports: LaunchPorts{
		Usage:    fakeUsage{st: AccountStatus{Exists: true}},
		Accounts: fakeAccounts{true},
		Vendors:  diskVendors{roster: roster},
		CurrentAccount: func(q db.Q, agent string) string {
			return movedAgents{}.CurrentAccount(g.m.Q, agent)
		},
	}}
	g.m.Launch = realChoices{g.l, real}
	g.v.E.WriteModel = func(_ db.Q, agent, model, _ string) (func() error, string, error) {
		why, err := roster.SetField(agent, "model", model)
		return func() error { t.Error("the move did not land"); return nil }, why, err
	}
	return g, real
}

// A Claude agent moves to the one Codex account, which pins it there, and back again: the pin to the Codex account goes with the tool.
func TestAMoveToAnotherToolAndBackIsNotHeldByTheOldToolsPin(t *testing.T) {
	g, real := pinMoveRig(t, "claude", "sonnet", "acct", "", "codex1")
	for _, move := range []struct{ to, model, pin string }{{"codex1", "gpt-5", "codex1"}, {"acct", "sonnet", ""}} {
		// the session the last move started is up, in its terminal
		g.run.status = "idle"
		if err := errors.Join(db.ClearSwitch(g.m.Q, "a"), sessionstate.Terminal(g.m.Q, "a", "t1", "/wt")); err != nil {
			t.Fatal(err)
		}
		if why, err := g.v.MoveRefusal("a", move.to, move.model); why != "" || err != nil {
			t.Fatalf("%s refused: %q %v", move.to, why, err)
		}
		if ok, said, err := g.v.ForceMove("a", move.to, move.model, "human"); !ok || err != nil {
			t.Fatalf("%s: %v %q %v", move.to, ok, said, err)
		}
		if on, pin := g.row(t).Account.String, real.PinOf("a"); on != move.to || pin != move.pin {
			t.Fatalf("on %q pinned to %q, want %q and %q", on, pin, move.to, move.pin)
		}
		const fresh = false // not a resume
		if got := real.ChooseAccount("a", fresh, move.to); got != move.to {
			t.Fatalf("the launch does not take %s: %q", move.to, got)
		}
	}
}

// The ask, move_now and the account's room test give the same answer for a move off a pinned tool.
func TestTheAskAndMoveNowTakeAMoveOffThePinnedTool(t *testing.T) {
	g, real := pinMoveRig(t, "codex", "gpt-5", "codex1", "codex1", "codex1")
	if can := real.CanChooseModel("a", "acct", "sonnet"); !can.OK {
		t.Fatalf("room test: %q", can.Why)
	}
	if why, err := g.v.MoveRefusal("a", "acct", "sonnet"); why != "" || err != nil {
		t.Fatalf("ask: %q %v", why, err)
	}
	if ok, said, err := g.v.MoveNow("a", "acct", "sonnet", "human", noStop(t)); !ok || err != nil {
		t.Fatalf("move_now: %v %q %v", ok, said, err)
	}
	if !runPending(t, g) || g.row(t).Account.String != "acct" || real.PinOf("a") != "" {
		t.Fatalf("the kept move: on %q pinned to %q", g.row(t).Account.String, real.PinOf("a"))
	}
}

// A pin to an account of the tool the move goes to holds, and so does any pin when the tool does not change.
func TestAMoveIsStillHeldByAPinOfItsOwnTool(t *testing.T) {
	for name, c := range map[string]struct{ pin, to, model string }{
		"the new tool's pin": {"codex1", "codex2", "gpt-5"},
		"the same tool":      {"acct", "beta", "sonnet"},
	} {
		t.Run(name, func(t *testing.T) {
			g, real := pinMoveRig(t, "claude", "sonnet", "acct", c.pin, "codex1", "codex2")
			if can := real.CanChooseModel("a", c.to, c.model); can.OK || !strings.Contains(can.Why, "pinned to") {
				t.Fatalf("room test: %+v", can)
			}
			if why, err := g.v.MoveRefusal("a", c.to, c.model); !strings.Contains(why, "pinned to") || err != nil {
				t.Fatalf("ask: %q %v", why, err)
			}
			if ok, said, _ := g.v.ForceMove("a", c.to, c.model, "human"); ok || !strings.Contains(said, "pinned to") {
				t.Fatalf("move: %v %q", ok, said)
			}
			if can := real.CanChooseModel("a", c.pin, c.model); !can.OK {
				t.Fatalf("the pin itself: %q", can.Why)
			}
		})
	}
}
