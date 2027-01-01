package compose

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/hooks"
)

// Whether an agent is busy is one answer: the view, the tick's restart check, the lifecycle's session and the reconciler's probe all
// read the one state, for a session file in each status with and without the hooks' word on the turn.
func TestBusyIsAnsweredTheSameEverywhere(t *testing.T) {
	p, ft, wt := termTickRig(t)
	rule := strings.Repeat("─", 40)
	ft.screen = []string{rule, "│ > │", rule, "  ? for shortcuts"}
	bob := teamtest.Key(t, p.home, "bob")
	for _, c := range []struct {
		status, hook string
		want         verdict.State
	}{
		{"idle", "", verdict.Idle},
		{"busy", "", verdict.Working},
		{"waiting", "", verdict.Dialog},
		{"busy", "UserPromptSubmit", verdict.Working},
		{"busy", "Stop", verdict.Idle},
		{"idle", "UserPromptSubmit", verdict.Working},
	} {
		writeSession(t, p, "a1", os.Getpid(), `{"cwd":"`+wt+`","sessionId":"s1","status":"`+c.status+`"}`)
		p.turns = &turns.Tracker{}
		if c.hook != "" {
			p.turns.Hook(bob, c.hook, map[string]any{}, 100)
		}
		st := p.agentState(bob)
		if st != c.want {
			t.Fatalf("%s/%s: %v, want %v", c.status, c.hook, st, c.want)
		}
		rows, host := rowSessions{p, true}, tickHost{p: p, terminals: true}
		if rows.Busy(bob) != st.Busy() || host.SessionIdle(bob) != st.Typeable() || (termRun{p}).State(bob) != st ||
			(reconcileTerm{p: p, on: true}).IdleNow("%1") != st.Typeable() {
			t.Fatalf("%s/%s: the readers disagree with %v", c.status, c.hook, st)
		}
	}
}

// A turn the hooks hold open on a terminal that is gone is no session: its process went without its end being seen.
func TestAWorkingTurnWithNoSessionIsClosed(t *testing.T) {
	p, ft, _ := termTickRig(t)
	bob := teamtest.Key(t, p.home, "bob")
	p.turns = &turns.Tracker{}
	p.turns.Hook(bob, "UserPromptSubmit", map[string]any{}, 100)
	delete(ft.live, "%1")
	if st := p.agentState(bob); st != verdict.Closed {
		t.Fatalf("%v", st)
	}
}

// A Stop with subagents still running, then their tool calls: the turn stays over, so a restart a person asks for is taken, and new work
// waits for them until each has ended.
func TestAfterItsStopAnAgentWaitsForItsSubagentsAndIsNotMidTurn(t *testing.T) {
	p, _, wt := termTickRig(t)
	bob := teamtest.Key(t, p.home, "bob")
	writeSession(t, p, "a1", os.Getpid(), `{"cwd":"`+wt+`","sessionId":"s1","status":"busy"}`)
	p.turns = &turns.Tracker{}
	now := time.Now().Unix()
	hook := func(event string, raw map[string]any) {
		t.Helper()
		if err := hooks.Apply(p.db, p.home, bob, event, raw, fmt.Sprint(event, raw["agent_id"], raw["n"]), now); err != nil {
			t.Fatal(err)
		}
		p.turns.Hook(bob, event, raw, now)
	}
	hook("UserPromptSubmit", map[string]any{})
	if !p.LC.Env.MidTurn(bob) {
		t.Fatal("a turn running is not mid-turn")
	}
	hook("Stop", map[string]any{"background_tasks": []any{
		map[string]any{"id": "s1", "type": "subagent", "status": "running", "description": "review"},
		map[string]any{"id": "s2", "type": "subagent", "status": "running", "description": "probe"},
	}})
	hook("PostToolUse", map[string]any{"agent_id": "s1", "tool_name": "Bash"})
	if row, err := db.GetAgentState(p.db, bob); err != nil || row.State != states.Idle || p.LC.Env.MidTurn(bob) {
		t.Fatalf("a subagent's call reads as the agent's turn: %+v %v", row, err)
	}
	if why := p.LC.Env.SubagentWait(bob, now); !strings.HasSuffix(why, "waits for its 2 subagents") {
		t.Fatalf("%q", why)
	}
	hook("SubagentStop", map[string]any{"agent_id": "s1"})
	hook("SubagentStop", map[string]any{"agent_id": "s2"})
	if why := p.LC.Env.SubagentWait(bob, now); why != "" {
		t.Fatalf("held once they ended: %q", why)
	}
}

// Where neither the tracker nor the session file says the turn is over, what the hooks last recorded does: a daemon started mid-turn does not read a
// runner's agent as free.
func TestAnUnreadableSessionIsMidTurnWhenItsRowSaysSo(t *testing.T) {
	p, _, wt := termTickRig(t)
	bob := teamtest.Key(t, p.home, "bob")
	p.turns = &turns.Tracker{}
	for _, c := range []struct {
		status, row string
		want        verdict.State
	}{
		{"", states.Running, verdict.Working},
		{"", states.Idle, verdict.Unknown},
		{"waiting", states.Running, verdict.Working}, // a prompt open mid-turn
		{"waiting", states.Idle, verdict.Dialog},
	} {
		writeSession(t, p, "a1", os.Getpid(), `{"cwd":"`+wt+`","sessionId":"s1","status":"`+c.status+`"}`)
		if err := sessiontest.Set(p.db, bob, c.row, 0, ""); err != nil {
			t.Fatal(err)
		}
		if st := p.agentState(bob); st != c.want {
			t.Fatalf("%q with the row %s: %v, want %v", c.status, c.row, st, c.want)
		}
	}
}

type testRunnerTurns struct {
	view  turns.View
	known bool
}

func (source *testRunnerTurns) CurrentTurn(string, string) (turns.View, bool) {
	return source.view, source.known
}

type testIdleChat struct{}

func TestRunnerFirstPromptNeedsCurrentLaunchEvidence(t *testing.T) {
	p, _, _ := termTickRig(t)
	agent := teamtest.Key(t, p.home, "bob")
	p.turns = &turns.Tracker{}
	if _, err := p.db.Exec("UPDATE agent_state SET terminal = ? WHERE agent = ?", "runner1:%0", agent); err != nil {
		t.Fatal(err)
	}
	if _, err := p.db.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES
		(1,?,'session_prepared','{"launch":"one","prompted":false}'),
		(2,?,'SessionStart','{"handline_launch":"one"}')`, agent, agent); err != nil {
		t.Fatal(err)
	}
	view := &testRunnerTurns{known: true, view: turns.View{Launch: "one", Unprompted: true}}
	p.runnerTurns = view
	if !p.agentState(agent).Typeable() || !p.awaitsFirstPrompt(agent) {
		t.Fatal("matching unprompted launch should accept its first prompt")
	}
	view.known = false
	if p.agentState(agent).Typeable() || p.awaitsFirstPrompt(agent) {
		t.Fatal("missing current link view accepted")
	}
	if p.typeable(agent) == "" {
		t.Fatal("typing accepted without a current view")
	}
	view.known = true
	view.view.Launch = "other"
	if p.agentState(agent).Typeable() || p.awaitsFirstPrompt(agent) {
		t.Fatal("another launch accepted")
	}
	view.view.Launch, view.view.State = "one", turns.Working
	p.turns.SetView(agent, view.view)
	if p.agentState(agent).Typeable() || p.awaitsFirstPrompt(agent) {
		t.Fatal("running turn accepted")
	}
	if p.typeable(agent) == "" {
		t.Fatal("typing accepted while the first prompt is in flight")
	}
	view.view.State = turns.Unknown
	if _, err := p.db.Exec("INSERT INTO events(ts,agent,kind,payload) VALUES(3,?,'UserPromptSubmit','{}')", agent); err != nil {
		t.Fatal(err)
	}
	if p.agentState(agent).Typeable() || p.awaitsFirstPrompt(agent) {
		t.Fatal("already stored prompt accepted")
	}
}

func (testIdleChat) Headless(string) bool                         { return true }
func (testIdleChat) Interrupt(string) error                       { return nil }
func (testIdleChat) EndInput(string) error                        { return nil }
func (testIdleChat) Idle(string) (bool, bool)                     { return true, true }
func (testIdleChat) Background(string) (string, bool)             { return "", false }
func (testIdleChat) AtLimit(string) bool                          { return false }
func (testIdleChat) StopBackground(string, []string) (int, error) { return 0, nil }
func (testIdleChat) StopTask(string, string) error                { return nil }

func TestRunnerChatNeedsTheCurrentTurnAndAStopForBackground(t *testing.T) {
	p, _, _ := termTickRig(t)
	agent := teamtest.Key(t, p.home, "bob")
	p.LC.term.Chat = testIdleChat{}
	if _, err := p.db.Exec("UPDATE agent_state SET terminal = ? WHERE agent = ?", "runner1:%0", agent); err != nil {
		t.Fatal(err)
	}
	view := &testRunnerTurns{view: turns.View{State: turns.Idle}, known: false}
	p.runnerTurns = view
	if got := p.agentState(agent); got != verdict.Unknown {
		t.Fatalf("old stream without a view: %v", got)
	}
	view.known = true
	view.view.Ended = true
	if got := p.agentState(agent); got != verdict.Closed {
		t.Fatalf("runner ended with old idle stream: %v", got)
	}
	view.view.Ended = false
	view.view.State = turns.Working
	if got := p.agentState(agent); got != verdict.Working {
		t.Fatalf("runner working with old idle stream: %v", got)
	}
	view.view.State = turns.Idle
	if got := p.agentState(agent); got != verdict.IdleBackgroundUnknown {
		t.Fatalf("no background evidence: %v", got)
	}
	if _, err := p.db.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES
		(10,?,'SessionStart','{"session_id":"session"}'),
		(20,?,'Stop','{"session_id":"session","background_tasks":[]}')`, agent, agent); err != nil {
		t.Fatal(err)
	}
	if got := p.agentState(agent); got != verdict.Idle {
		t.Fatalf("Stop with no background: %v", got)
	}
	if _, err := p.db.Exec(`UPDATE events SET payload='{"session_id":"session","background_tasks":[{"id":"shell","status":"running"}]}' WHERE agent=? AND kind='Stop'`, agent); err != nil {
		t.Fatal(err)
	}
	if got := p.agentState(agent); got != verdict.IdleWithBackground {
		t.Fatalf("Stop with background: %v", got)
	}
}

// A runner's current-link turn and its background evidence feed every reader, never an old IDLE row.
func TestAnIdleSessionOnARunnerCanBeMoved(t *testing.T) {
	p, ft, _ := termTickRig(t)
	bob := teamtest.Key(t, p.home, "bob")
	p.turns = &turns.Tracker{}
	rule := strings.Repeat("─", 40)
	empty := []string{rule, "│ > │", rule, "  ? for shortcuts"}
	working := []string{rule, "│ > │", rule, "  1 shell · ↓ to manage"}
	for _, c := range []struct {
		row    string
		view   turns.View
		known  bool
		screen []string
		want   verdict.State
	}{
		{states.Idle, turns.View{}, false, empty, verdict.Unknown},
		{states.Running, turns.View{}, false, empty, verdict.Unknown},
		{states.Idle, turns.View{State: turns.Idle}, true, empty, verdict.Idle},
		{states.Idle, turns.View{State: turns.Idle}, true, working, verdict.IdleWithBackground},
		{states.Idle, turns.View{State: turns.Idle}, true, nil, verdict.IdleBackgroundUnknown},
		{states.Idle, turns.View{State: turns.Working}, true, empty, verdict.Working},
	} {
		if err := sessiontest.Set(p.db, bob, c.row, 0, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := p.db.Exec("UPDATE agent_state SET terminal = ? WHERE agent = ?", "runner1:%0", bob); err != nil {
			t.Fatal(err)
		}
		p.runnerTurns = &testRunnerTurns{view: c.view, known: c.known}
		ft.screen = c.screen
		if st := (termRun{p}).State(bob); st != c.want {
			t.Fatalf("row %s, view %+v, screen %q: %v, want %v", c.row, c.view, c.screen, st, c.want)
		}
		if st := p.agentState(bob); st != c.want {
			t.Fatalf("shared state for row %s, screen %q: %v, want %v", c.row, c.screen, st, c.want)
		}
		if idle := (tickHost{p: p, terminals: true}).SessionIdle(bob); idle != c.want.Typeable() {
			t.Fatalf("the move reads idle=%v, want %v", idle, c.want.Typeable())
		}
	}
}
