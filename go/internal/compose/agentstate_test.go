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
	p, _, wt := termTickRig(t)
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

// A session on a runner cannot be read from here, so the board reads it as Unknown and a move of it would wait for ever. What the runner's
// hooks recorded (the row's IDLE for a minute) and what its screen shows let a move go: idle when nothing runs behind the prompt, idle with
// background work when something does, and nothing moves when the screen cannot be read.
func TestAnIdleSessionOnARunnerCanBeMoved(t *testing.T) {
	p, ft, _ := termTickRig(t)
	bob := teamtest.Key(t, p.home, "bob")
	p.turns = &turns.Tracker{}
	rule := strings.Repeat("─", 40)
	empty := []string{rule, "│ > │", rule, "  ? for shortcuts"}
	working := []string{rule, "│ > │", rule, "  1 shell · ↓ to manage"}
	for _, c := range []struct {
		terminal, row string
		since         int64 // when the row last changed
		screen        []string
		want          verdict.State
	}{
		{"runner1:%0", states.Idle, 0, empty, verdict.Idle},
		{"runner1:%0", states.Idle, 0, working, verdict.IdleWithBackground},
		{"runner1:%0", states.Idle, 0, nil, verdict.Unknown},                   // its screen cannot be read
		{"runner1:%0", states.Idle, time.Now().Unix(), empty, verdict.Unknown}, // said so a moment ago: a turn may have begun since
		{"runner1:%0", states.Running, 0, empty, verdict.Working},
		{"%1", states.Idle, 0, empty, verdict.Closed}, // this machine's own session is read from its file, not from the row
	} {
		if err := sessiontest.Set(p.db, bob, c.row, 0, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := p.db.Exec("UPDATE agent_state SET terminal = ?, updated = ? WHERE agent = ?", c.terminal, c.since, bob); err != nil {
			t.Fatal(err)
		}
		ft.screen = c.screen
		if st := (termRun{p}).State(bob); st != c.want {
			t.Fatalf("%s with the row %s and screen %q: %v, want %v", c.terminal, c.row, c.screen, st, c.want)
		}
	}
}
