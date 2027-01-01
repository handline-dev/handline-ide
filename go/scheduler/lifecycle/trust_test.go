package lifecycle

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
)

// screenTerm is a terminal showing the vendor's startup screens. It has no way to press anything: nothing on these screens is answered.
type screenTerm struct {
	fakeTerm
	trust   bool
	folder  string
	blocker *term.Blocker // another screen a launch stops at
}

func (s *screenTerm) ScreenBlocker(string) *term.Blocker { return s.blocker }
func (s *screenTerm) TrustPromptShowing(string) bool     { return s.trust }
func (s *screenTerm) TrustPromptFolder(string) string    { return s.folder }

type trustAgents struct {
	fakeAgents
	decisions []string
}

func (a *trustAgents) VendorName(string) string { return "claude" }
func (a *trustAgents) RaiseDecision(_ db.Q, _, text, _ string) error {
	a.decisions = append(a.decisions, text)
	return nil
}

type trustRig struct {
	m    *Manager
	tm   *screenTerm
	ag   *trustAgents
	logs []string
}

// trustManager is an agent "a" with a recorded worktree dir, in front of a trust screen naming the same folder.
func trustManager(t *testing.T) *trustRig {
	t.Helper()
	m, _, _ := newManager(t)
	dir := t.TempDir()
	r := &trustRig{m: m, tm: &screenTerm{trust: true, folder: dir}, ag: &trustAgents{}}
	m.Term, m.Agents = r.tm, r.ag
	m.Log = func(f string, a ...any) { r.logs = append(r.logs, f) }
	if err := sessionstate.Terminal(m.Q, "a", "t1", dir); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestNothingShowingIsClear(t *testing.T) {
	r := trustManager(t)
	r.tm.trust = false
	if ok, why := r.m.startupScreens("a", "t1"); !ok || why != "clear" || len(r.ag.decisions) != 0 {
		t.Fatalf("%v %q %v", ok, why, r.ag.decisions)
	}
}

// The launch marked the worktree trusted, so a trust screen is a fault: it is logged and raised once, and nothing is pressed.
func TestATrustScreenAfterTheLaunchIsLoggedAndRaisedOnce(t *testing.T) {
	r := trustManager(t)
	ok, why := r.m.startupScreens("a", "t1")
	if ok || len(r.ag.decisions) != 1 || !strings.Contains(why, TrustStall) {
		t.Fatalf("%v %q %v", ok, why, r.ag.decisions)
	}
	if len(r.logs) == 0 || !strings.Contains(r.logs[0], "folder-trust dialog showed") {
		t.Fatalf("logs %v", r.logs)
	}
	if row, _ := db.GetAgentState(r.m.Q, "a"); row.State != states.Stalled || row.StopFactsMap()["folder"] == "" {
		t.Fatalf("state %q, the folder is kept as a fact: %v", row.State, row.StopFactsMap())
	}
	if ok, _ := r.m.startupScreens("a", "t1"); ok || len(r.ag.decisions) != 1 {
		t.Fatalf("raised again: %v", r.ag.decisions)
	}
}

// The decision names the agent by a ref, which its task's title writes out as a name, and the account by its label.
func TestATrustDecisionNamesTheAgentAndTheAccount(t *testing.T) {
	r := trustManager(t)
	r.m.Launch = usageLaunch{names: map[string]string{"acct": "Work"}}
	r.m.startupScreens("a7", "t1")
	if len(r.ag.decisions) != 1 || !strings.HasPrefix(r.ag.decisions[0], TrustDecision+" <@a7>'s terminal") || !strings.Contains(r.ag.decisions[0], "(account Work,") {
		t.Fatalf("%q", r.ag.decisions)
	}
}

// A launch that stops at a dialog the table does not give the daemon to answer presses nothing: it stalls, and no task is made for the
// founder (the agent's view carries the card), however often the dialog is met.
func TestAStartupDialogNoTableRowAnswersIsLeftToThePersonWithNoTask(t *testing.T) {
	r := trustManager(t)
	r.tm.trust = false
	r.tm.blocker = &term.Blocker{Kind: term.Modal, Title: "New MCP servers found", Detail: "Trust these servers?"}
	ok, why := r.m.startupScreens("a", "t1")
	if ok || len(r.ag.decisions) != 0 || !strings.Contains(why, DialogStall) {
		t.Fatalf("%v %q decisions=%v", ok, why, r.ag.decisions)
	}
	if row, _ := db.GetAgentState(r.m.Q, "a"); row.State != states.Stalled || !strings.Contains(row.Detail.String, DialogStall) || row.StopFactsMap()["ask"] != "Trust these servers?" {
		t.Fatalf("stalled with the dialog's words, and what it asks kept as a fact: %+v", row)
	}
	if ok, _ := r.m.startupScreens("a", "t1"); ok || len(r.ag.decisions) != 0 {
		t.Fatalf("met again, still no task: %v", r.ag.decisions)
	}
}

// Seen live: a relaunch held at the trust screen (a locked account config left the folder unmarked) failed and retried, asking nobody.
func TestALaunchThatStopsAtTheTrustScreenIsRaisedNotRetried(t *testing.T) {
	r := trustManager(t)
	sessiontest.Close(r.m.Q, "a", "sess-1")
	ok, why, err := r.m.wake("a", WakeOpts{Force: true})
	if err != nil || ok || !strings.Contains(why, TrustStall) {
		t.Fatalf("%v %q %v", ok, why, err)
	}
	if len(r.ag.decisions) != 1 || !strings.HasPrefix(r.ag.decisions[0], TrustDecision) {
		t.Fatalf("raised to the founder once: %v", r.ag.decisions)
	}
	if len(r.tm.relaunched) != 1 {
		t.Fatalf("no second launch line typed into the trust screen: %v", r.tm.relaunched)
	}
	if row, _ := db.GetAgentState(r.m.Q, "a"); row.State != states.Stalled || row.StopTries != 0 {
		t.Fatalf("stalled on the trust screen, not a failed wake: %+v", row)
	}
}
