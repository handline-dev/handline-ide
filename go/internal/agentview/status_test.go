package agentview

import (
	"reflect"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/internal/prompts"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/timefmt"
	"github.com/handline/handline/go/scheduler/pause"
)

func TestEachAgentIsServedWithItsStateAndReason(t *testing.T) {
	r := newRig(t, "run", "ask", "crash", "idle", "gone", "work", "nap", "move", "walled", "full", "held", "bg", "bgowed", "loaded")
	r.state(t, "run", states.Running, "")
	r.sess.alive["run"], r.sess.busy["run"] = true, true
	r.state(t, "ask", states.Idle, "")
	r.pr.open["ask"] = &prompts.Block{Kind: "permission", Detail: map[string]any{"tool": "Bash", "command": "ls"}}
	r.state(t, "crash", states.Stalled, "the session exited")
	r.state(t, "idle", states.Idle, "")
	r.sess.alive["idle"] = true
	r.state(t, "gone", states.Idle, "")
	r.state(t, "work", states.Queued, "")
	if err := sessiontest.Park(r.env.Q, "nap", states.Parked, 9000, string(verdict.ParkByHand), states.ByHandMark); err != nil {
		t.Fatal(err)
	}
	r.moving(t, "move")
	r.state(t, "walled", states.Queued, "")
	r.state(t, "full", states.Queued, "")
	r.state(t, "held", states.Idle, "")
	r.sess.alive["held"] = true
	r.state(t, "bg", states.Idle, "")
	r.sess.alive["bg"], r.bg.work["bg"] = true, true
	r.state(t, "bgowed", states.Idle, "")
	r.sess.alive["bgowed"], r.bg.work["bgowed"], r.bg.owes["bgowed"] = true, true, true
	r.state(t, "loaded", states.Queued, "")
	r.load = func(agent string) hold.List {
		if agent == "loaded" {
			return busy("9% of memory free, limit 10%")
		}
		return nil
	}
	for _, s := range []sqltext.SQL{
		"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'mine', 'held', 'm', 1), (2, 'theirs', 'other', 'm', 1)",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 2, 1)",
		"UPDATE agent_state SET current_task = 1 WHERE agent = 'held'",
	} {
		if _, err := r.env.Q.Exec(string(s)); err != nil {
			t.Fatal(err)
		}
	}
	r.wall = func(agent string) *Wall {
		switch agent {
		case "walled":
			return &Wall{Text: "waiting for a's 5h window (100%, rolls over 04:00)", Reset: 7200}
		case "full":
			return &Wall{Text: "waiting for a: it is paused; resume it in the app's settings", Slot: true}
		}
		return nil
	}

	for _, c := range []struct {
		agent, state, reason, text string
		until                      any
		tasks                      []any
	}{
		{"run", "running", "turn", "working", nil, nil},
		{"ask", "waiting", "you", "needs you: Bash: ls", nil, nil},
		{"crash", "stopped", "stalled", "stalled until someone unstalls it: the session exited", nil, nil},
		{"idle", "idle", "none", "idle", nil, nil},
		{"gone", "off", "none", "no terminal", nil, nil},
		{"work", "preparing", "work", "Starting in a moment", nil, nil},
		{"nap", "waiting", "clock", "wakes at " + timefmt.Stamp(9000, timefmt.Clock), "1970-01-01T02:30:00Z", nil},
		{"move", "waiting", "move", "moving to another account", nil, nil},
		{"walled", "stopped", "wall", "waiting for a's 5h window (100%, rolls over 04:00)", "1970-01-01T02:00:00Z", nil},
		{"full", "stopped", "full", "waiting for a: it is paused; resume it in the app's settings", nil, nil},
		{"held", "waiting", "task", "blocked by T2 (other)", nil, []any{float64(2)}},
		{"bg", "idle", "background", "background work", nil, nil},
		{"bgowed", "running", "background", "waiting for background work", nil, nil}, // backgroundDetail with no clock read
		{"loaded", "waiting", "load", "Waiting: 9% of memory free, limit 10%. It starts by itself when it calms down.", nil, nil},
	} {
		r.env.RefreshOne(c.agent)
		s, _ := r.stored(t, c.agent)["status"].(map[string]any)
		tasks := c.tasks
		if tasks == nil {
			tasks = []any{}
		}
		if s["state"] != c.state || s["reason"] != c.reason || s["text"] != c.text || s["until"] != c.until || !reflect.DeepEqual(s["tasks"], tasks) {
			t.Errorf("%s: %v; want %s/%s %q until %v tasks %v", c.agent, s, c.state, c.reason, c.text, c.until, tasks)
		}
	}
}

// harbor closed its session at 23:07 and a message came at 23:11; every minute the wake was held by the machine's load, while beta's
// slots were full too. It is not off with no terminal: its start is queued, held by the load, which the wake asks first. Without the
// load it waits for the slot; with nothing waiting it is off.
func TestAClosedAgentWithWorkWaitingIsQueuedAndSaysTheLoadHoldsIt(t *testing.T) {
	r := newRig(t, "harbor", "quiet")
	for _, a := range []string{"harbor", "quiet"} {
		r.state(t, a, states.Idle, "")
		if _, err := r.env.Q.Exec("UPDATE agent_state SET closed_at = 4000 WHERE agent = ?", a); err != nil {
			t.Fatal(err)
		}
	}
	r.wake.would["harbor"] = true
	load := busy("load 5.40 per core, limit 1.50")
	r.load = func(string) hold.List { return load }
	r.wall = func(agent string) *Wall {
		if agent == "harbor" {
			return &Wall{Text: "waiting for a slot on beta (3 of 3 mid-turn)", Slot: true}
		}
		return nil
	}
	check := func(agent, state, st, reason, text string) {
		t.Helper()
		r.env.RefreshOne(agent)
		v := r.stored(t, agent)
		s, _ := v["status"].(map[string]any)
		if v["state"] != state || s["state"] != st || s["reason"] != reason || s["text"] != text {
			t.Errorf("%s: %v %v; want %s, %s/%s %q", agent, v["state"], s, state, st, reason, text)
		}
	}
	check("harbor", "queued", "waiting", "load", load.Text())
	check("quiet", "no_terminal", "off", "none", "no terminal")
	load = nil
	check("harbor", "queued", "stopped", "full", "waiting for a slot on beta (3 of 3 mid-turn)")
	r.wall = func(string) *Wall { return nil }
	check("harbor", "queued", "preparing", "work", "Starting in a moment")
}

// The chat showed "handline is at its usage limit" while its row said it was moving to another account. The banner names the wait the
// wake is in, never "every account": a wake may stay on its own account while another has room. Moving, or a limit nothing has acted
// on yet, shows none.
func TestTheLimitBannerNamesTheWaitAndNoneWhileMoving(t *testing.T) {
	r := newRig(t, "move", "walled", "nap", "napper", "sleeper", "fresh", "free")
	for a, why := range map[string]string{"move": "move is at its usage limit", "walled": "walled is at its usage limit",
		"fresh": "fresh is at its usage limit"} {
		r.bg.wall[a] = why
	}
	r.moving(t, "move")
	r.state(t, "walled", states.Queued, "")
	for _, a := range []string{"nap", "napper"} { // parked for the window; a message waits for napper only
		r.bg.wall[a] = a + " is parked until its usage window rolls over"
		if err := sessiontest.Set(r.env.Q, a, states.Parked, 9000, "5h limit; wakes at "+timefmt.Stamp(9000, timefmt.Clock)); err != nil {
			t.Fatal(err)
		}
	}
	// sleeper is parked with a message waiting too, but by no limit: the supervisor finds no wall
	if err := sessiontest.Set(r.env.Q, "sleeper", states.Parked, 9000, "wakes at "+timefmt.Stamp(9000, timefmt.Clock)); err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{"napper", "sleeper"} {
		if _, err := db.AddRequest(r.env.Q, db.NewRequest{Requester: "human", Target: a, Body: "hi", Kind: "say"}); err != nil {
			t.Fatal(err)
		}
	}
	r.state(t, "fresh", states.Idle, "")
	r.sess.alive["fresh"] = true
	r.state(t, "free", states.Idle, "")
	r.wall = func(agent string) *Wall {
		if agent == "walled" {
			// its own account a is walled; b may be free, but the wake stays on a (the move was declined)
			return &Wall{Text: "waiting for a's 5h window (100%, rolls over 02:00)", Reset: 7200}
		}
		return nil
	}
	for agent, want := range map[string]any{
		"move":    nil,
		"walled":  "waiting for a's 5h window (100%, rolls over 02:00)",
		"nap":     nil, // nothing waits for it: idle, nothing held
		"napper":  "waits for its account's usage window, back at " + timefmt.Stamp(9000, timefmt.Clock),
		"sleeper": nil,
		"fresh":   nil,
		"free":    nil,
	} {
		r.env.RefreshOne(agent)
		if got := r.stored(t, agent)["wall_reason"]; got != want {
			t.Errorf("%s: banner %v, want %v", agent, got, want)
		}
	}
}

// The founder's pause shows as its own reason, with the time it ends by itself.
func TestAWakeThePauseHoldsShowsReasonPausedAndItsUntil(t *testing.T) {
	r := newRig(t, "harbor")
	r.state(t, "harbor", states.Idle, "")
	if _, err := r.env.Q.Exec("UPDATE agent_state SET closed_at = 4000 WHERE agent = 'harbor'"); err != nil {
		t.Fatal(err)
	}
	r.wake.would["harbor"] = true
	until := int64(1) << 40
	st, err := pause.Set(r.env.Q, time.Unix(1, 0), until)
	if err != nil {
		t.Fatal(err)
	}
	r.load = func(string) hold.List { return hold.List{pause.Reason(st)} }
	r.env.RefreshOne("harbor")
	s, _ := r.stored(t, "harbor")["status"].(map[string]any)
	if s["state"] != "waiting" || s["reason"] != "paused" || s["text"] != pause.Reason(st).Text() || s["until"] == nil {
		t.Fatalf("%v", s)
	}
	r.load = func(string) hold.List { return busy("the computer is busy right now") }
	r.env.RefreshOne("harbor")
	if s, _ := r.stored(t, "harbor")["status"].(map[string]any); s["reason"] != "load" || s["until"] != nil {
		t.Fatalf("the load reads as a pause: %v", s)
	}
}

// An agent at its prompt whose task the pause holds is waiting on the pause, and names that task; one waking for it names it too.
func TestAnAgentWhoseTaskThePauseHoldsSaysSoAndNamesIt(t *testing.T) {
	r := newRig(t, "bob", "harbor", "quiet")
	r.state(t, "bob", states.Idle, "")
	r.sess.alive["bob"] = true
	r.state(t, "quiet", states.Idle, "")
	r.sess.alive["quiet"] = true
	r.state(t, "harbor", states.Idle, "")
	if _, err := r.env.Q.Exec("UPDATE agent_state SET closed_at = 4000 WHERE agent = 'harbor'"); err != nil {
		t.Fatal(err)
	}
	r.wake.would["harbor"] = true
	queued := func(owner string) int64 {
		t.Helper()
		tid, err := db.NewTask(r.env.Q, "job", owner, "alice", 0, db.DefaultPriority, "", 0, "")
		if err != nil {
			t.Fatal(err)
		}
		db.SetTaskQueued(r.env.Q, tid, "alice")
		rid, err := db.AddRequest(r.env.Q, db.NewRequest{Requester: "alice", Target: owner, Body: "job", Kind: "task"})
		if err != nil {
			t.Fatal(err)
		}
		db.LinkRequest(r.env.Q, tid, rid)
		return tid
	}
	bobs, harbors := queued("bob"), queued("harbor")
	status := func(agent string) map[string]any {
		r.env.RefreshOne(agent)
		s, _ := r.stored(t, agent)["status"].(map[string]any)
		return s
	}
	if s := status("bob"); s["reason"] != "none" {
		t.Fatalf("not paused: %v", s)
	}
	st, err := pause.Set(r.env.Q, time.Unix(1, 0), 0)
	if err != nil {
		t.Fatal(err)
	}
	r.load = func(string) hold.List { return hold.List{pause.Reason(st)} }
	if s := status("bob"); s["state"] != "waiting" || s["reason"] != "paused" || s["text"] != pause.Reason(st).Text() ||
		!reflect.DeepEqual(s["tasks"], []any{float64(bobs)}) {
		t.Fatalf("at its prompt: %v", s)
	}
	if s := status("harbor"); s["reason"] != "paused" || !reflect.DeepEqual(s["tasks"], []any{float64(harbors)}) {
		t.Fatalf("waking: %v", s)
	}
	if s := status("quiet"); s["reason"] != "none" {
		t.Fatalf("paused with nothing held is idle: %v", s)
	}
}

func TestLoadHoldListsQueuedTasksExceptBlocked(t *testing.T) {
	r := newRig(t, "harbor")
	r.state(t, "harbor", states.Idle, "")
	if _, err := r.env.Q.Exec("UPDATE agent_state SET closed_at = 4000 WHERE agent = 'harbor'"); err != nil {
		t.Fatal(err)
	}
	r.wake.would["harbor"] = true
	queued := func() int64 {
		t.Helper()
		id, err := db.NewTask(r.env.Q, "job", "harbor", "alice", 0, db.DefaultPriority, "", 0, "")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.SetTaskQueued(r.env.Q, id, "alice"); err != nil {
			t.Fatal(err)
		}
		request, err := db.AddRequest(r.env.Q, db.NewRequest{Requester: "alice", Target: "harbor", Body: "job", Kind: "task"})
		if err != nil {
			t.Fatal(err)
		}
		if err := db.LinkRequest(r.env.Q, id, request); err != nil {
			t.Fatal(err)
		}
		return id
	}
	first, second, blocked := queued(), queued(), queued()
	blocker, err := db.NewTask(r.env.Q, "blocker", "alice", "alice", 0, db.DefaultPriority, "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AddBlock(r.env.Q, blocked, blocker); err != nil {
		t.Fatal(err)
	}
	r.load = func(string) hold.List { return busy("the computer is busy right now") }
	r.env.RefreshOne("harbor")
	s := r.stored(t, "harbor")["status"].(map[string]any)
	if s["reason"] != "load" || !reflect.DeepEqual(s["tasks"], []any{float64(first), float64(second)}) {
		t.Fatalf("load-held tasks: %v", s)
	}
	if _, err := r.env.Q.Exec("UPDATE tasks SET delivered_at = 1, claim = 1 WHERE id = ?", first); err != nil {
		t.Fatal(err)
	}
	const setCurrent = true
	if err := db.SetCurrentTask(r.env.Q, "harbor", first, setCurrent); err != nil {
		t.Fatal(err)
	}
	r.env.RefreshOne("harbor")
	s = r.stored(t, "harbor")["status"].(map[string]any)
	if s["reason"] != "load" || !reflect.DeepEqual(s["tasks"], []any{float64(first), float64(second)}) {
		t.Fatalf("current task waiting to start: %v", s)
	}
}

// A wait line clipped to its cap never shows half a <@key> ref: the cut one is dropped.
func TestClipDropsARefCutInTwo(t *testing.T) {
	for in, want := range map[string]string{
		"blocked by T9001 (<@a12>), T9002 (<@a13>)": "blocked by T9001 (<@a12>), T9002",
		"blocked by T9001 (<@a12>)":                 "blocked by T9001 (<@a12>)",
		"waiting for T7 and others to finish here":  "waiting for T7 and others to finish h",
	} {
		if got := clip(in, 37); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// A closed agent with a message waiting reads as waking from the moment it is queued, with its step: starting in a moment, making its
// worktree, then starting once its launch begins.
func TestAClosedAgentWithAMessageWaitingShowsEachStepOfItsWake(t *testing.T) {
	r := newRig(t, "town")
	r.state(t, "town", states.Idle, "")
	if _, err := r.env.Q.Exec("UPDATE agent_state SET closed_at = 4000 WHERE agent = 'town'"); err != nil {
		t.Fatal(err)
	}
	r.wake.would["town"] = true
	r.env.PaneRuns = func(string) bool { return false }
	check := func(state, st, text string) {
		t.Helper()
		r.env.RefreshOne("town")
		v := r.stored(t, "town")
		s, _ := v["status"].(map[string]any)
		if v["state"] != state || s["state"] != st || s["text"] != text {
			t.Errorf("%v %v; want %s, %s %q", v["state"], s, state, st, text)
		}
	}
	check("queued", "preparing", "Starting in a moment")
	db.AddEvent(r.env.Q, "town", db.MakingWorktree)
	check("starting", "starting", "Making its worktree")
	db.AddEvent(r.env.Q, "town", db.NoWorktree)
	check("queued", "preparing", "Starting in a moment")
	r.env.Q.Exec("DELETE FROM events WHERE kind = ?", db.NoWorktree)
	db.AddEvent(r.env.Q, "town", "launching")
	check("starting", "starting", "Starting")
}

// While its session's machine is offline, a running agent is waiting on it, paused since it went offline: what it last did and what ran
// behind its prompt there are not shown, as nothing of them is known now.
func TestAnAgentWhoseMachineIsOfflineWaitsOnItAndShowsNothingItRanThere(t *testing.T) {
	r := newRig(t, "run")
	r.state(t, "run", states.Running, "")
	r.sess.alive["run"], r.sess.busy["run"] = true, true
	r.env.Doing = func(string) (string, int64, bool) { return "Bash: make", 10, true }
	r.env.Jobs = func(string, int64) []Job { return []Job{{Kind: "shell", Label: "make", Since: 10}} }
	r.env.Away = func(string) (string, int64) { return "MacBook Air", 3240 }
	r.env.RefreshOne("run")
	v := r.stored(t, "run")
	s, _ := v["status"].(map[string]any)
	if s["state"] != "waiting" || s["reason"] != "paused" || s["text"] != "MacBook Air is offline since "+timefmt.Stamp(3240, timefmt.Clock) {
		t.Fatalf("status %v", s)
	}
	if bg, _ := v["background"].([]any); v["doing"] != nil || len(bg) != 0 {
		t.Fatalf("doing %v background %v", v["doing"], v["background"])
	}
}

// A person's seat that cannot start says why in its stored view (seat_wait), with the login that would let it (needs_login); any other row
// says neither.
func TestASeatThatCannotStartSaysWhyInItsView(t *testing.T) {
	r := newRig(t, "harbor", "quiet")
	for _, a := range []string{"harbor", "quiet"} {
		r.state(t, a, states.Idle, "")
	}
	r.env.LoginStatus = func(agent string, _ *db.AgentState) (string, any) {
		if agent == "harbor" {
			return "no_account", map[string]any{"vendor": "codex", "account": nil}
		}
		return "", nil
	}
	for agent, want := range map[string][2]any{"harbor": {"no_account", map[string]any{"vendor": "codex", "account": nil}}, "quiet": {}} {
		r.env.RefreshOne(agent)
		v := r.stored(t, agent)
		if got := [2]any{v["seat_wait"], v["needs_login"]}; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: seat_wait and needs_login %v, want %v", agent, got, want)
		}
	}
}

// A wake that moved a closed agent to another account and was then held at its machine's CPU limit starts nothing: the agent shows the
// hold, not the move's handoff as starting, which the app reads as waking up.
func TestAClosedAgentWhoseMovedWakeIsHeldShowsTheHold(t *testing.T) {
	r := newRig(t, "harbor")
	r.state(t, "harbor", states.Idle, "")
	if _, err := r.env.Q.Exec("UPDATE agent_state SET closed_at = 4000 WHERE agent = 'harbor'"); err != nil {
		t.Fatal(err)
	}
	r.wake.would["harbor"] = true
	load := hold.List{{Kind: hold.CPULimit, Name: "Mac mini", Cause: "it is at its CPU limit"}}
	r.load = func(string) hold.List { return load }
	if err := sessiontest.Handoff(r.env.Q, "h1", "harbor", "s1", "pinned", 5060); err != nil {
		t.Fatal(err)
	}
	if err := sessiontest.FinishHandoff(r.env.Q, "h1", "done"); err != nil {
		t.Fatal(err)
	}
	view := func() (any, map[string]any) {
		t.Helper()
		r.env.RefreshOne("harbor")
		v := r.stored(t, "harbor")
		s, _ := v["status"].(map[string]any)
		return v["handoff"], s
	}
	if h, _ := view(); h == nil {
		t.Fatal("the move's launch under way shows no handoff")
	}
	if _, err := db.AddEvent(r.env.Q, "harbor", "wake_dropped", db.KV{K: "why", V: load}); err != nil {
		t.Fatal(err)
	}
	if h, s := view(); h != nil || s["reason"] != "load" || s["text"] != load.Text() {
		t.Fatalf("held: handoff %v, status %v", h, s)
	}
}

// An agent whose push GitHub refused says on which machine and for which repository (needs_github), and says it no more once cleared.
func TestARefusedPushIsInTheAgentsView(t *testing.T) {
	r := newRig(t, "harbor")
	r.state(t, "harbor", states.Idle, "")
	if err := db.NoteGitHubRefused(r.env.Q, "harbor", "node-1", "acme/widgets", 1); err != nil {
		t.Fatal(err)
	}
	r.env.RefreshOne("harbor")
	want := map[string]any{"machine": "node-1", "machine_name": "node-1", "repo": "acme/widgets"}
	if got := r.stored(t, "harbor")["needs_github"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("needs_github %v, want %v", got, want)
	}
	if err := db.ClearGitHubRefusal(r.env.Q, "harbor"); err != nil {
		t.Fatal(err)
	}
	r.env.RefreshOne("harbor")
	if got := r.stored(t, "harbor")["needs_github"]; got != nil {
		t.Fatalf("needs_github %v after clearing", got)
	}
}

// A move that could not run is in the agent's view until a move lands or a session starts after it.
func TestAFailedMoveIsInTheAgentsViewUntilSomethingNewHappens(t *testing.T) {
	r := newRig(t, "harbor")
	r.state(t, "harbor", states.Idle, "")
	failed := func() any {
		r.env.RefreshOne("harbor")
		return r.stored(t, "harbor")["move_failed"]
	}
	if got := failed(); got != nil {
		t.Fatalf("move_failed %v before any move", got)
	}
	if _, err := db.AddEvent(r.env.Q, "harbor", db.MoveFailedKind, db.KV{K: "to", V: "gamma"}, db.KV{K: "reason", V: "gamma is full"}); err != nil {
		t.Fatal(err)
	}
	got, _ := failed().(map[string]any)
	if got["to"] != "gamma" || got["reason"] != "gamma is full" || got["at"] == nil {
		t.Fatalf("move_failed %v", got)
	}
	if _, err := db.AddEvent(r.env.Q, "harbor", "moved_account", db.KV{K: "to", V: "beta"}); err != nil {
		t.Fatal(err)
	}
	if got := failed(); got != nil {
		t.Fatalf("move_failed %v after a move landed", got)
	}
}

// busy is a hold at a machine's CPU limit saying cause.
func busy(cause string) hold.List { return hold.List{{Kind: hold.CPULimit, Cause: cause}} }

func TestDeviceHoldsNameUnstartedCurrentTask(t *testing.T) {
	r := newRig(t, "worker")
	r.state(t, "worker", states.Queued, "")
	if _, err := r.env.Q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'waiting', 'worker', 'm', 1, 'm')"); err != nil {
		t.Fatal(err)
	}
	const current = true
	if err := db.SetCurrentTask(r.env.Q, "worker", 1, current); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []hold.Kind{hold.DevicesBusy, hold.DevicesStandby, hold.DevicesClosed} {
		r.load = func(string) hold.List { return hold.List{{Kind: kind}} }
		r.env.RefreshOne("worker")
		status := r.stored(t, "worker")["status"].(map[string]any)
		if status["reason"] != string(kind) || !reflect.DeepEqual(status["tasks"], []any{float64(1)}) {
			t.Fatalf("%s: %v", kind, status)
		}
	}
}

func TestStandbyDetailsReachAgentStatus(t *testing.T) {
	r := newRig(t, "worker")
	r.state(t, "worker", states.Queued, "")
	other := "runner"
	r.load = func(string) hold.List {
		return hold.List{{Kind: hold.DeviceOffline, Cause: "offline", Standby: &hold.Standby{Device: "home", Others: "offline", Other: &other, Task: 7}}}
	}
	r.env.RefreshOne("worker")
	status := r.stored(t, "worker")["status"].(map[string]any)
	want := map[string]any{"device": "home", "others": "offline", "other": "runner", "task": float64(7)}
	if !reflect.DeepEqual(status["standby"], want) {
		t.Fatalf("standby: %v", status)
	}
}
