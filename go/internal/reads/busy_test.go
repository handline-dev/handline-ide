package reads

import (
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
)

func TestAnAgentIsBusyWhileItWorksOrIsAboutTo(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		view map[string]any
		want bool
	}{
		"a turn runs":                {map[string]any{"status": map[string]any{"state": "running"}}, true},
		"its session starts":         {map[string]any{"status": map[string]any{"state": "starting"}}, true},
		"it restarts in a moment":    {map[string]any{"status": map[string]any{"state": "preparing"}}, true},
		"it is ready for a task":     {map[string]any{"status": map[string]any{"state": "idle"}, "ready": true}, true},
		"a request has not reached":  {map[string]any{"status": map[string]any{"state": "idle"}, "unreached": 1}, true},
		"idle":                       {map[string]any{"status": map[string]any{"state": "idle"}, "ready": false, "unreached": 0}, false},
		"waits on a person":          {map[string]any{"status": map[string]any{"state": "waiting", "reason": "you"}}, false},
		"paused on a usage limit":    {map[string]any{"status": map[string]any{"state": "stopped", "reason": "wall"}}, false},
		"waits for a clock":          {map[string]any{"status": map[string]any{"state": "waiting", "reason": "clock"}}, false},
		"off":                        {map[string]any{"status": map[string]any{"state": "off"}}, false},
		"no status from an old view": {map[string]any{}, false},
	} {
		if got := busyView(tc.view); got != tc.want {
			t.Errorf("%s: busy %v, want %v", name, got, tc.want)
		}
	}
}

func TestBusyReadsEveryAgentAndTheNewestWrite(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "ann", "")
	addAgent(t, e, "bob", "")
	ann, bob := teamtest.Key(t, e.Home, "ann"), teamtest.Key(t, e.Home, "bob")
	run(t, e, "INSERT INTO agent_state(agent, state, updated, terminal) VALUES(?, 'IDLE', 100, 'h1'), (?, 'IDLE', 300, 'h2')", ann, bob)
	run(t, e, `INSERT INTO agent_view(agent, view, updated) VALUES(?, '{"state":"idle","status":{"state":"idle","reason":"none"}}', 0), (?, '{"state":"idle","status":{"state":"idle","reason":"none"}}', 0)`, ann, bob)
	if busy, updated, err := e.Busy(); err != nil || busy || updated != 300 {
		t.Fatalf("still: %v %d %v", busy, updated, err)
	}
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, edge_ok) VALUES(1, 1, 'p1', ?, 'b', 'queued', 'say', 1)", bob)
	if busy, _, err := e.Busy(); err != nil || !busy {
		t.Fatalf("a message that has not reached bob: %v %v", busy, err)
	}
	run(t, e, "DELETE FROM board_requests")
	run(t, e, `UPDATE agent_view SET view = '{"state":"running","status":{"state":"running","reason":"turn"}}' WHERE agent = ?`, ann)
	if busy, _, err := e.Busy(); err != nil || !busy {
		t.Fatalf("a turn runs: %v %v", busy, err)
	}
}

func TestSettledGetAnswersWhatTheWatcherDecided(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	got, err := e.settledGet(nil, nil)
	if err != nil || got.(map[string]any)["settled"] != false || got.(map[string]any)["settled_since"] != nil {
		t.Fatalf("no watcher: %v %v", got, err)
	}
	e.Settled = func() (int64, bool) { return 500, true }
	if got, _ = e.settledGet(nil, nil); got.(map[string]any)["settled"] != true || got.(map[string]any)["settled_since"] != int64(500) {
		t.Fatalf("%v", got)
	}
}
