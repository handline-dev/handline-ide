package tick

import (
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/kit/actor"
)

func TestAMovedCurrentTaskStartsAFreshSessionEvenWhenAlreadyInHand(t *testing.T) {
	const told, cacheGone = true, false
	tk, world := freshWorld(t)
	task := taskOf(t, tk, "a", 0, 0)
	current(t, tk, "a", task, told)
	if _, err := tk.Q.Exec("UPDATE tasks SET claim = 1 WHERE id = ?", task); err != nil {
		t.Fatal(err)
	}
	row, err := db.GetAgentState(tk.Q, "a")
	if err != nil {
		t.Fatal(err)
	}
	if !FreshDue(tk.Q, "a", row, nil) {
		t.Fatal("an open session was kept for an unstarted moved task")
	}
	if owed, err := FreshOwed(tk.Q, "a", cacheGone, nil); err != nil || !owed {
		t.Fatalf("fresh start: %v %v", owed, err)
	}
	if actions := supervise(tk, "a"); !world.did("handoff a task_done") {
		t.Fatalf("the prior session did not end: %v", actions)
	}
	if err := workrefs.Start(tk.Q, task, 1, "a", 100); err != nil {
		t.Fatal(err)
	}
	if FreshDue(tk.Q, "a", row, nil) {
		t.Fatal("the claim started but still needs a fresh session")
	}
}

// taskOf writes a task of owner's under parent (0: none), done at doneAt (0: open), and answers its id.
func taskOf(t *testing.T, tk *Tick, owner string, doneAt, parent int64) int64 {
	t.Helper()
	var p any
	if parent != 0 {
		p = parent
	}
	var res interface{ LastInsertId() (int64, error) }
	var err error
	if doneAt > 0 {
		res, err = tk.Q.Exec("INSERT INTO tasks(title, owner, opened_by, created_at, done_evidence, done_at, parent_task) VALUES('t', ?, 'lead', 1, 'ok', ?, ?)", owner, doneAt, p)
	} else {
		res, err = tk.Q.Exec("INSERT INTO tasks(title, owner, opened_by, created_at, parent_task) VALUES('t', ?, 'lead', 1, ?)", owner, p)
	}
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

// queued puts a delivery of task tid in owner's queue.
func queued(t *testing.T, tk *Tick, owner string, tid int64) {
	t.Helper()
	rid, err := db.AddRequest(tk.Q, db.NewRequest{Requester: "lead", Target: owner, Body: "do it", Kind: "task"})
	if err == nil {
		err = db.LinkRequest(tk.Q, tid, rid)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// current makes tid owner's current task and, when told, delivers a request of it to owner: the task the agent has in hand.
func current(t *testing.T, tk *Tick, owner string, tid int64, told bool) {
	t.Helper()
	if err := db.SetCurrentTask(tk.Q, owner, tid, true); err != nil {
		t.Fatal(err)
	}
	if !told {
		return
	}
	rid, err := db.AddRequest(tk.Q, db.NewRequest{Requester: "lead", Target: owner, Body: "do it", Kind: "task"})
	if err == nil {
		err = db.LinkRequest(tk.Q, tid, rid)
	}
	if err == nil {
		_, err = tk.Q.Exec("UPDATE board_requests SET delivered_at = 1 WHERE id = ?", rid)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func agentRow(t *testing.T, tk *Tick, agent string) {
	t.Helper()
	if err := sessiontest.Set(tk.Q, agent, "IDLE", 0, ""); err != nil {
		t.Fatal(err)
	}
}

// freshHeld is whether the delivery holds a's latest request not yet delivered.
func freshHeld(tk *Tick) (bool, error) {
	return freshHeldWithContext(tk, nil)
}

func freshHeldWithContext(tk *Tick, largeContext func() bool) (bool, error) {
	var rid int64
	_ = tk.Q.QueryRow("SELECT COALESCE(MAX(id), 0) FROM requests WHERE target = 'a' AND delivered_at IS NULL").Scan(&rid)
	return FreshHeld(tk.Q, "a", rid, tk.Lifecycle.TriggersApply, largeContext)
}

// said records from's chat message to a at at, delivered then.
func said(t *testing.T, tk *Tick, from string, at int64) {
	t.Helper()
	if _, err := tk.Q.Exec("INSERT INTO board_requests(ts, requester, target, body, kind, delivered_at) VALUES(?, ?, 'a', 'hi', 'say', ?)", at, from, at); err != nil {
		t.Fatal(err)
	}
}

// commented records author's comment on a task of a's at at, told to a.
func commented(t *testing.T, tk *Tick, author string, at int64) {
	t.Helper()
	res, err := tk.Q.Exec("INSERT INTO task_comments(task_id, author, body, created_at) VALUES(?, ?, 'see', ?)", taskOf(t, tk, "a", 0, 0), author, at)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	if res, err = tk.Q.Exec("INSERT INTO board_requests(ts, requester, target, body, kind, state, delivered_at, landed_at) VALUES(?, 'sys', 'a', 'see', 'task', 'landed', ?, ?)", at, at, at); err != nil {
		t.Fatal(err)
	}
	rid, _ := res.LastInsertId()
	if _, err := tk.Q.Exec("INSERT INTO comment_tells(comment_id, reader, request_id) VALUES(?, 'a', ?)", id, rid); err != nil {
		t.Fatal(err)
	}
}

func freshWorld(t *testing.T) (*Tick, *world) {
	tk, w := newWorld(t)
	w.performOK = true
	agentRow(t, tk, "a")
	return tk, w
}

func TestADoneWithAnUnrelatedTaskQueuedStartsFreshAndTheTaskWaitsForTheNewSession(t *testing.T) {
	tk, w := freshWorld(t)
	taskOf(t, tk, "a", 9_000, 0)
	queued(t, tk, "a", taskOf(t, tk, "a", 0, 0))
	if held, err := freshHeld(tk); err != nil || !held {
		t.Fatalf("the delivery is not held for the fresh session: %v %v", held, err)
	}
	if actions := supervise(tk, "a"); !w.did("handoff a task_done") || !has(actions, "a: handoff (task_done)") {
		t.Fatalf("%v %v", w.calls, actions)
	}
	// The new session began after the done: the task is no longer held, so it goes to that session.
	if _, err := tk.Q.Exec("INSERT INTO events(ts, agent, kind) VALUES(9500, 'a', 'SessionStart')"); err != nil {
		t.Fatal(err)
	}
	if held, _ := freshHeld(tk); held {
		t.Fatal("still held once the new session began")
	}
}

func TestACompactionAfterADoneIsNotANewSessionButAResumeIs(t *testing.T) {
	for source, want := range map[string]bool{"compact": true, "resume": false} {
		tk, _ := freshWorld(t)
		taskOf(t, tk, "a", 9_000, 0)
		queued(t, tk, "a", taskOf(t, tk, "a", 0, 0))
		if _, err := tk.Q.Exec("INSERT INTO events(ts, agent, kind, payload) VALUES(9500, 'a', 'SessionStart', json_object('source', ?))", source); err != nil {
			t.Fatal(err)
		}
		row, err := db.GetAgentState(tk.Q, "a")
		if err != nil {
			t.Fatal(err)
		}
		if due := FreshDue(tk.Q, "a", row, nil); due != want {
			t.Errorf("%s: fresh due %v, want %v", source, due, want)
		}
	}
}

func TestAFreshStartIsOwedOnlyBetweenUnrelatedTasksWithNothingInProgress(t *testing.T) {
	cases := map[string]struct {
		set      func(tk *Tick, w *world)
		want     bool
		heldOnly bool // held for the fresh session that follows the task in progress, with no handoff yet
	}{
		"only agents gave it work": {func(tk *Tick, w *world) {}, true, false},
		"another agent's chat message": {func(tk *Tick, w *world) {
			sessionStart(t, tk, 1_000, freshStart)
			said(t, tk, "lead", 2_000)
			commented(t, tk, "lead", 2_000)
		}, true, false},
		"a person's chat message before this session's fresh start": {func(tk *Tick, w *world) {
			said(t, tk, actor.OwnerKey, 500)
			commented(t, tk, actor.OwnerKey, 500)
			sessionStart(t, tk, 1_000, freshStart)
		}, true, false},
		"a person's message not delivered, and a command run beside it": {func(tk *Tick, w *world) {
			sessionStart(t, tk, 1_000, freshStart)
			if _, err := tk.Q.Exec("INSERT INTO board_requests(ts, requester, target, body, kind, state, landed_at) VALUES(2000, ?, 'a', 'hi', 'say', 'done', 2000), "+
				"(2000, ?, 'a', 'hi', 'say', 'cancelled', NULL)", actor.OwnerKey, actor.OwnerKey); err != nil {
				t.Fatal(err)
			}
		}, true, false},
		"a person's chat message in this session": {func(tk *Tick, w *world) {
			sessionStart(t, tk, 1_000, freshStart)
			said(t, tk, actor.OwnerKey, 2_000)
		}, false, false},
		"a person's comment told to it in this session": {func(tk *Tick, w *world) {
			sessionStart(t, tk, 1_000, freshStart)
			commented(t, tk, actor.OwnerKey, 2_000)
		}, false, false},
		"a person's chat message, then a resume": {func(tk *Tick, w *world) {
			sessionStart(t, tk, 1_000, freshStart)
			said(t, tk, actor.OwnerKey, 2_000)
			sessionStart(t, tk, 3_000, resumedStart)
		}, false, false},
		"nothing queued": {func(tk *Tick, w *world) {
			if _, err := tk.Q.Exec("DELETE FROM board_requests"); err != nil {
				t.Fatal(err)
			}
		}, false, false},
		"a task in progress": {func(tk *Tick, w *world) { current(t, tk, "a", taskOf(t, tk, "a", 0, 0), true) }, false, true},
		"a task it started itself": {func(tk *Tick, w *world) {
			tid := taskOf(t, tk, "a", 0, 0)
			current(t, tk, "a", tid, false)
			if _, err := db.AddEvent(tk.Q, "a", "task_start", db.KV{K: "task_id", V: tid}); err != nil {
				t.Fatal(err)
			}
		}, false, true},
		// A done or a new task makes the next one current before anything tells it: it is the task the fresh session is for.
		"the next task made current, not yet told": {func(tk *Tick, w *world) {
			var next int64
			if err := tk.Q.QueryRow("SELECT MAX(id) FROM tasks WHERE owner = 'a' AND done_at IS NULL").Scan(&next); err != nil {
				t.Fatal(err)
			}
			current(t, tk, "a", next, false)
		}, true, false},
		"a current task that only waits on a blocker": {func(tk *Tick, w *world) {
			cur, blocker := taskOf(t, tk, "a", 0, 0), taskOf(t, tk, "b", 0, 0)
			if _, err := tk.Q.Exec("INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(?, ?, 1)", cur, blocker); err != nil {
				t.Fatal(err)
			}
			if err := db.SetCurrentTask(tk.Q, "a", cur, true); err != nil {
				t.Fatal(err)
			}
		}, true, false},
		"a session began after the done": {func(tk *Tick, w *world) {
			if _, err := tk.Q.Exec("INSERT INTO events(ts, agent, kind) VALUES(9500, 'a', 'SessionStart')"); err != nil {
				t.Fatal(err)
			}
		}, false, false},
		"a handoff followed the done": {func(tk *Tick, w *world) {
			if err := startedHandoff(tk, "a", 9_500); err != nil {
				t.Fatal(err)
			}
		}, false, false},
		"another agent's task is in progress": {func(tk *Tick, w *world) {
			if err := db.SetCurrentTask(tk.Q, "b", taskOf(t, tk, "b", 0, 0), true); err != nil {
				t.Fatal(err)
			}
		}, true, false},
	}
	for name, c := range cases {
		tk, w := freshWorld(t)
		taskOf(t, tk, "a", 9_000, 0)
		queued(t, tk, "a", taskOf(t, tk, "a", 0, 0))
		c.set(tk, w)
		held, err := freshHeld(tk)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		supervise(tk, "a")
		if fired := w.did("handoff a task_done"); fired != c.want || held != (c.want || c.heldOnly) {
			t.Errorf("%s: handed off %v, held %v, want %v", name, fired, held, c.want)
		}
	}
}

func TestANextTaskRelatedToTheOneClosedGoesOnInTheSameSession(t *testing.T) {
	cases := map[string]func(tk *Tick) (done, next int64){
		"same parent": func(tk *Tick) (int64, int64) {
			story := taskOf(t, tk, "lead", 0, 0)
			return taskOf(t, tk, "a", 9_000, story), taskOf(t, tk, "a", 0, story)
		},
		"the next is the parent": func(tk *Tick) (int64, int64) {
			parent := taskOf(t, tk, "a", 0, 0)
			return taskOf(t, tk, "a", 9_000, parent), parent
		},
		"the next is a child": func(tk *Tick) (int64, int64) {
			done := taskOf(t, tk, "a", 9_000, 0)
			return done, taskOf(t, tk, "a", 0, done)
		},
		"it waited on the closed one": func(tk *Tick) (int64, int64) {
			done, next := taskOf(t, tk, "a", 9_000, 0), taskOf(t, tk, "a", 0, 0)
			if _, err := tk.Q.Exec("INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(?, ?, 1)", next, done); err != nil {
				t.Fatal(err)
			}
			return done, next
		},
		"begun in this session": func(tk *Tick) (int64, int64) {
			next := taskOf(t, tk, "a", 0, 0)
			sessionStart(t, tk, 7_000, freshStart)
			workedOn(t, tk, "a", "task_begin", next, 8_000)
			return taskOf(t, tk, "a", 9_000, 0), next
		},
	}
	for name, mk := range cases {
		tk, w := freshWorld(t)
		_, next := mk(tk)
		queued(t, tk, "a", next)
		if held, _ := freshHeld(tk); held {
			t.Errorf("%s: held", name)
		}
		if supervise(tk, "a"); w.did("handoff a task_done") {
			t.Errorf("%s: handed off", name)
		}
	}
}

func startedHandoff(tk *Tick, agent string, at int64) error {
	_, err := tk.Q.Exec("INSERT INTO handoff(id, agent, session_id, step, state, trigger_kind, updated, deadline) VALUES('h1', ?, 's', 'released', 'done', 'context', ?, ?)", agent, at, at+300)
	return err
}

func handedOn(t *testing.T, tk *Tick, from string, tid, at int64) {
	t.Helper()
	if _, err := tk.Q.Exec("INSERT INTO events(ts, agent, kind, payload) VALUES(?, ?, 'task_handoff', json_object('task_id', ?, 'from', ?, 'to', 'someone.else'))", at, from, tid, from); err != nil {
		t.Fatal(err)
	}
}

func TestATaskHandedOnCountsAsClosedButAnotherAgentsHandoffDoesNot(t *testing.T) {
	tk, w := freshWorld(t)
	handedOn(t, tk, "a", taskOf(t, tk, "someone.else", 0, 0), 9_000)
	queued(t, tk, "a", taskOf(t, tk, "a", 0, 0))
	if supervise(tk, "a"); !w.did("handoff a task_done") {
		t.Fatalf("a task ended by a handoff is a closed task: %v", w.calls)
	}

	tk, w = freshWorld(t)
	handedOn(t, tk, "b", taskOf(t, tk, "someone.else", 0, 0), 9_000)
	queued(t, tk, "a", taskOf(t, tk, "a", 0, 0))
	if supervise(tk, "a"); w.did("handoff a task_done") {
		t.Fatal("handed off for another agent's task")
	}
}

func TestTheHoldLiftsWhileTheTickCannotHandTheAgentOffAndABadHandoffRowFailsNothing(t *testing.T) {
	cases := map[string]func(tk *Tick, w *world){
		"no trigger applies (degraded, parked, no terminal)": func(tk *Tick, w *world) { w.triggers = false },
		"stalled": func(tk *Tick, w *world) {
			if err := sessiontest.Set(tk.Q, "a", "STALLED", 0, ""); err != nil {
				t.Fatal(err)
			}
		},
		"a context compact is due": func(tk *Tick, w *world) {
			if err := db.MarkCompactDue(tk.Q, "a", 9_600, false); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, set := range cases {
		tk, w := freshWorld(t)
		taskOf(t, tk, "a", 9_000, 0)
		queued(t, tk, "a", taskOf(t, tk, "a", 0, 0))
		set(tk, w)
		if held, err := freshHeld(tk); held || err != nil {
			t.Errorf("%s: held %v, %v", name, held, err)
		}
	}
	tk, _ := freshWorld(t)
	queued(t, tk, "a", taskOf(t, tk, "a", 0, 0))
	if _, err := tk.Q.Exec("INSERT INTO events(ts, agent, kind, payload) VALUES(9000, 'a', 'task_handoff', json_object('from', 'a')), " +
		"(9100, 'a', 'task_handoff', 'not json')"); err != nil {
		t.Fatal(err)
	}
	if held, err := freshHeld(tk); !held || err != nil {
		t.Fatalf("a handoff row with no task id is a closed task of no parent: %v %v", held, err)
	}
}

// The real order: a task is handed to the agent while it works another, it closes that one inside its turn, then the turn ends.
func TestATaskHandedOnMidTaskWaitsForTheFreshSessionThatFollowsTheDone(t *testing.T) {
	for _, relatedNext := range []bool{false, true} {
		tk, w := freshWorld(t)
		story := taskOf(t, tk, "lead", 0, 0)
		cur := taskOf(t, tk, "a", 0, story)
		current(t, tk, "a", cur, true)
		var nextParent int64
		if relatedNext {
			nextParent = story
		}
		queued(t, tk, "a", taskOf(t, tk, "a", 0, nextParent))
		if held, err := freshHeld(tk); err != nil || held == relatedNext {
			t.Fatalf("related %v: held %v while the other task is in progress (%v)", relatedNext, held, err)
		}
		if supervise(tk, "a"); w.did("handoff a task_done") {
			t.Fatalf("related %v: handed off mid-task", relatedNext)
		}
		if _, err := tk.Q.Exec("UPDATE tasks SET done_evidence = 'ok', done_at = 9000 WHERE id = ?", cur); err != nil {
			t.Fatal(err)
		}
		held, _ := freshHeld(tk)
		if supervise(tk, "a"); w.did("handoff a task_done") != !relatedNext || held == relatedNext {
			t.Fatalf("related %v: after the done held %v, calls %v", relatedNext, held, w.calls)
		}
	}
}

// The founder's answer on a task the agent put on their turn is told at once, though the agent works another task now.
func TestTheFoundersAnswerIsNotHeldBehindTheTaskInProgress(t *testing.T) {
	tk, _ := freshWorld(t)
	if err := db.SetCurrentTask(tk.Q, "a", taskOf(t, tk, "a", 0, 0), true); err != nil {
		t.Fatal(err)
	}
	rid, err := db.AddRequest(tk.Q, db.NewRequest{Requester: actor.OwnerKey, Target: "a", Body: "yes", Kind: "task"})
	if err == nil {
		err = db.LinkRequest(tk.Q, taskOf(t, tk, "a", 0, 0), rid)
	}
	if err != nil {
		t.Fatal(err)
	}
	if held, err := freshHeld(tk); err != nil || held {
		t.Fatalf("the founder's answer is held: %v %v", held, err)
	}
}

// A closed agent is owed the fresh start its wake makes; the tick's own trigger is for an open session only.
func TestAClosedAgentIsOwedAFreshStartUntilASessionBegins(t *testing.T) {
	tk, _ := freshWorld(t)
	taskOf(t, tk, "a", 9_000, 0)
	queued(t, tk, "a", taskOf(t, tk, "a", 0, 0))
	if _, err := tk.Q.Exec("UPDATE agent_state SET closed_at = 9100, resume_session = 's1' WHERE agent = 'a'"); err != nil {
		t.Fatal(err)
	}
	row, err := db.GetAgentState(tk.Q, "a")
	if err != nil {
		t.Fatal(err)
	}
	if FreshDue(tk.Q, "a", row, nil) {
		t.Fatal("due for a closed session")
	}
	if owed, err := FreshOwed(tk.Q, "a", cacheLive, nil); err != nil || !owed {
		t.Fatalf("not owed to the wake: %v %v", owed, err)
	}
	if _, err := tk.Q.Exec("INSERT INTO events(ts, agent, kind) VALUES(9500, 'a', 'SessionStart')"); err != nil {
		t.Fatal(err)
	}
	if owed, _ := FreshOwed(tk.Q, "a", cacheRunOut, nil); owed {
		t.Fatal("still owed once a session began")
	}
}

func TestOnlyTaskClosesAfterTheSessionBeganOweAFreshStart(t *testing.T) {
	tk, _ := freshWorld(t)
	sessionStart(t, tk, 9_000, freshStart)
	queued(t, tk, "a", taskOf(t, tk, "a", 0, 0))
	taskOf(t, tk, "a", 8_000, 0)
	handedOn(t, tk, "a", taskOf(t, tk, "lead", 0, 0), 9_000)
	if owed, err := FreshOwed(tk.Q, "a", cacheLive, nil); err != nil || owed {
		t.Fatalf("owed with closes at or before the session start: %v %v", owed, err)
	}
	handedOn(t, tk, "a", taskOf(t, tk, "lead", 0, 0), 9_001)
	if owed, err := FreshOwed(tk.Q, "a", cacheLive, nil); err != nil || !owed {
		t.Fatalf("owed after a new handoff: %v %v", owed, err)
	}
}

func TestSameSecondHandoffsKeepTheirExistingOrder(t *testing.T) {
	tk, _ := freshWorld(t)
	sessionStart(t, tk, 8_000, freshStart)
	unrelated := taskOf(t, tk, "lead", 0, 0)
	related := taskOf(t, tk, "lead", 0, 0)
	queued(t, tk, "a", taskOf(t, tk, "a", 0, related))
	if _, err := tk.Q.Exec("INSERT INTO events(ts, agent, kind, payload) VALUES(9000, 'a', 'task_handoff', "+
		"json_object('from', 'a', 'task_id', ?, 'request_id', 1))", unrelated); err != nil {
		t.Fatal(err)
	}
	handedOn(t, tk, "a", related, 9_000)
	if owed, err := FreshOwed(tk.Q, "a", cacheLive, nil); err != nil || owed {
		t.Fatalf("owed when the handoff without a request took precedence: %v %v", owed, err)
	}
}

const (
	freshStart   = false
	resumedStart = true
	toldIt       = true
	cacheRunOut  = true
)

// A closed agent a person talked with resumes for an unrelated task while its prompt cache serves the resume, and starts fresh once
// it has run out.
func TestAClosedSessionAPersonTalkedWithStartsFreshOnlyOnceItsCacheRanOut(t *testing.T) {
	tk, _ := freshWorld(t)
	sessionStart(t, tk, 1_000, freshStart)
	said(t, tk, actor.OwnerKey, 2_000)
	taskOf(t, tk, "a", 9_000, 0)
	queued(t, tk, "a", taskOf(t, tk, "a", 0, 0))
	if _, err := tk.Q.Exec("UPDATE agent_state SET closed_at = 9100, resume_session = 's1' WHERE agent = 'a'"); err != nil {
		t.Fatal(err)
	}
	if owed, err := FreshOwed(tk.Q, "a", cacheLive, nil); err != nil || owed {
		t.Fatalf("owed with a live cache: %v %v", owed, err)
	}
	if owed, err := FreshOwed(tk.Q, "a", cacheRunOut, nil); err != nil || !owed {
		t.Fatalf("not owed with a run-out cache: %v %v", owed, err)
	}
}

// sessionStart records a's session start at at; resumed is freshStart or resumedStart.
func sessionStart(t *testing.T, tk *Tick, at int64, resumed bool) {
	t.Helper()
	_, err := tk.Q.Exec("INSERT INTO p_7031.session_starts(agent, ts, cause, resumed, text, prompt) VALUES('a', ?, 'wake', ?, '', '')", at, resumed)
	if err == nil {
		_, err = tk.Q.Exec("INSERT INTO events(ts, agent, kind) VALUES(?, 'a', 'SessionStart')", at)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func workedOn(t *testing.T, tk *Tick, agent, kind string, tid, at int64) {
	t.Helper()
	if _, err := tk.Q.Exec("INSERT INTO events(ts, agent, kind, payload) VALUES(?, ?, ?, json_object('task_id', ?))", at, agent, kind, tid); err != nil {
		t.Fatal(err)
	}
}

// answered queues requester's answer on task tid to a.
func answered(t *testing.T, tk *Tick, requester string, tid int64) {
	t.Helper()
	rid, err := db.AddRequest(tk.Q, db.NewRequest{Requester: requester, Target: "a", Body: "yes", Kind: "task"})
	if err == nil {
		err = db.LinkRequest(tk.Q, tid, rid)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// The session filed a task from a message and asked on it, closed another, and the founder answers: the answer reaches that session.
func TestAnAnswerOnATaskTheSessionWorkedGoesToThatSession(t *testing.T) {
	cases := map[string]struct {
		set  func(tk *Tick, next int64)
		want bool
	}{
		"filed and asked on": {func(tk *Tick, next int64) {
			workedOn(t, tk, "a", "task_request", next, 2_000)
			workedOn(t, tk, "a", "task_turn_push", next, 2_100)
		}, false},
		"filed, then a resume": {func(tk *Tick, next int64) {
			workedOn(t, tk, "a", "task_request", next, 2_000)
			sessionStart(t, tk, 5_000, resumedStart)
		}, false},
		"opened by it":    {func(tk *Tick, next int64) { workedOn(t, tk, "a", "task_new", next, 2_000) }, false},
		"started by it":   {func(tk *Tick, next int64) { workedOn(t, tk, "a", "task_start", next, 2_000) }, false},
		"handed on by it": {func(tk *Tick, next int64) { handedOn(t, tk, "a", next, 2_000) }, false},
		"never touched":   {func(tk *Tick, next int64) {}, true},
		"worked before this session's fresh start": {func(tk *Tick, next int64) {
			workedOn(t, tk, "a", "comment_add", next, 500)
		}, true},
		"named only by the daemon or another agent": {func(tk *Tick, next int64) {
			workedOn(t, tk, "a", "task_unblocked", next, 2_000)
			workedOn(t, tk, "b", "comment_add", next, 2_000)
		}, true},
	}
	for name, c := range cases {
		tk, w := freshWorld(t)
		sessionStart(t, tk, 1_000, freshStart)
		next := taskOf(t, tk, "a", 0, 0)
		c.set(tk, next)
		taskOf(t, tk, "a", 9_000, 0)
		answered(t, tk, actor.OwnerKey, next)
		row, err := db.GetAgentState(tk.Q, "a")
		if err != nil {
			t.Fatal(err)
		}
		due := FreshDue(tk.Q, "a", row, nil)
		held, err := freshHeld(tk)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if supervise(tk, "a"); due != c.want || held != c.want || w.did("handoff a task_done") != c.want {
			t.Errorf("%s: due %v, held %v, calls %v, want %v", name, due, held, w.calls, c.want)
		}
	}
}

// An agent's request on a task the session worked is told at once, though the agent works another task now.
func TestARequestOnATaskTheSessionWorkedIsNotHeldBehindTheTaskInProgress(t *testing.T) {
	for _, worked := range []bool{true, false} {
		tk, _ := freshWorld(t)
		sessionStart(t, tk, 1_000, freshStart)
		current(t, tk, "a", taskOf(t, tk, "a", 0, 0), toldIt)
		other := taskOf(t, tk, "a", 0, 0)
		if worked {
			workedOn(t, tk, "a", "comment_add", other, 2_000)
		}
		answered(t, tk, "lead", other)
		if held, err := freshHeld(tk); err != nil || held == worked {
			t.Errorf("worked %v: held %v (%v)", worked, held, err)
		}
	}
}

// A person who spoke during the task keeps the session up to its context limit.
func TestASessionAPersonTalkedWithCarriesOnToItsContextLimit(t *testing.T) {
	for _, ctx := range []int{0, 100_000, 199_999} {
		tk, w := freshWorld(t)
		sessionStart(t, tk, 1_000, freshStart)
		said(t, tk, actor.OwnerKey, 2_000)
		cur := taskOf(t, tk, "a", 0, 0)
		current(t, tk, "a", cur, toldIt)
		queued(t, tk, "a", taskOf(t, tk, "a", 0, 0))
		if held, err := freshHeld(tk); err != nil || held {
			t.Fatalf("ctx %d: an unrelated task handed on mid-task is held: %v %v", ctx, held, err)
		}
		if _, err := tk.Q.Exec("UPDATE tasks SET done_evidence = 'ok', done_at = 9000 WHERE id = ?", cur); err != nil {
			t.Fatal(err)
		}
		used := ctx
		w.status = Status{TrustedCtxUsed: &used}
		row, _ := db.GetAgentState(tk.Q, "a")
		held, err := freshHeld(tk)
		if supervise(tk, "a"); FreshDue(tk.Q, "a", row, nil) || held || err != nil || w.did("handoff") {
			t.Fatalf("ctx %d: started fresh after the done: held %v (%v), calls %v", ctx, held, err, w.calls)
		}
	}
	tk, w := freshWorld(t)
	sessionStart(t, tk, 1_000, freshStart)
	commented(t, tk, actor.OwnerKey, 2_000)
	taskOf(t, tk, "a", 9_000, 0)
	queued(t, tk, "a", taskOf(t, tk, "a", 0, 0))
	over := 250_000
	w.status = Status{TrustedCtxUsed: &over}
	if supervise(tk, "a"); !w.did("handoff a context") || w.did("handoff a task_done") {
		t.Fatalf("at the limit: %v", w.calls)
	}
}

func TestFreshAfterATaskInALongSessionAPersonTalkedWith(t *testing.T) {
	for _, scenario := range []struct {
		name       string
		used       int
		taken      bool
		onlyAgents bool
		retaken    bool
		speak      func(*testing.T, *Tick)
		want       bool
	}{
		{name: "agent work only", taken: true, onlyAgents: true, want: true},
		{name: "earlier chat below threshold", used: states.CarryMaxContext - 1, taken: true},
		{name: "earlier chat at threshold", used: states.CarryMaxContext, taken: true, want: true},
		{name: "unknown context", taken: true},
		{name: "unknown task start", used: states.CarryMaxContext},
		{name: "chat while working", used: states.CarryMaxContext, taken: true, speak: func(t *testing.T, tk *Tick) {
			said(t, tk, actor.OwnerKey, 4_000)
		}},
		{name: "comment while working", used: states.CarryMaxContext, taken: true, speak: func(t *testing.T, tk *Tick) {
			commented(t, tk, actor.OwnerKey, 4_000)
		}},
		{name: "chat before retaking the task", used: states.CarryMaxContext, taken: true, retaken: true, want: true, speak: func(t *testing.T, tk *Tick) {
			said(t, tk, actor.OwnerKey, 4_000)
		}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			tk, world := freshWorld(t)
			sessionStart(t, tk, 1_000, freshStart)
			previous := taskOf(t, tk, "a", 9_000, 0)
			if scenario.taken {
				workedOn(t, tk, "a", "task_begin", previous, 3_000)
			}
			if !scenario.onlyAgents {
				said(t, tk, actor.OwnerKey, 2_000)
			}
			if scenario.speak != nil {
				scenario.speak(t, tk)
			}
			if scenario.retaken {
				other := taskOf(t, tk, "a", 0, 0)
				if _, err := tk.Q.Exec(`INSERT INTO events(ts, agent, kind, payload)
					VALUES (5000, 'a', 'task_start', json_object('task_id', ?, 'was_current', ?))`, previous, other); err != nil {
					t.Fatal(err)
				}
			}
			if scenario.used != 0 {
				world.status.TrustedCtxUsed = &scenario.used
			}
			queued(t, tk, "a", taskOf(t, tk, "a", 0, 0))
			largeContext := func() bool { return scenario.used >= states.CarryMaxContext }
			if held, err := freshHeldWithContext(tk, largeContext); err != nil || held != scenario.want {
				t.Fatalf("delivery held %v (%v), want %v", held, err, scenario.want)
			}
			if owed, err := FreshOwed(tk.Q, "a", cacheLive, largeContext); err != nil || owed != scenario.want {
				t.Fatalf("wake owed %v (%v), want %v", owed, err, scenario.want)
			}
			if supervise(tk, "a"); world.did("handoff a task_done") != scenario.want {
				t.Fatalf("tick calls %v, want handoff %v", world.calls, scenario.want)
			}
		})
	}
}

func TestHumanChatReleasesATaskHeldBehindWorkInALongSession(t *testing.T) {
	tk, world := freshWorld(t)
	sessionStart(t, tk, 1_000, freshStart)
	said(t, tk, actor.OwnerKey, 2_000)
	previous := taskOf(t, tk, "a", 0, 0)
	current(t, tk, "a", previous, toldIt)
	if _, err := tk.Q.Exec("UPDATE board_requests SET delivered_at = 3000 WHERE kind = 'task'"); err != nil {
		t.Fatal(err)
	}
	queued(t, tk, "a", taskOf(t, tk, "a", 0, 0))
	largeContext := func() bool { return true }
	if held, err := freshHeldWithContext(tk, largeContext); err != nil || !held {
		t.Fatalf("delivery held %v (%v) before chat, want held", held, err)
	}
	said(t, tk, actor.OwnerKey, 4_000)
	if held, err := freshHeldWithContext(tk, largeContext); err != nil || held {
		t.Fatalf("delivery held %v (%v) after chat, want released", held, err)
	}
	if _, err := tk.Q.Exec("UPDATE tasks SET done_evidence = 'ok', done_at = 9000 WHERE id = ?", previous); err != nil {
		t.Fatal(err)
	}
	used := states.CarryMaxContext
	world.status.TrustedCtxUsed = &used
	if supervise(tk, "a"); world.did("handoff a task_done") {
		t.Fatalf("the tick still handed off after the chat: %v", world.calls)
	}
}

// A task another person took over runs on their account, which a session cannot change to: it starts a new session even when it would
// otherwise go on in the one that closed the task before it.
func TestATaskRunAsAnotherPersonStartsFreshThoughRelated(t *testing.T) {
	for _, runAs := range []string{"", "p2"} {
		tk, _ := freshWorld(t)
		if _, err := tk.Q.Exec("INSERT INTO accounts(name, owner, created_at) VALUES('ours', 'p1', 0)"); err != nil {
			t.Fatal(err)
		}
		if err := db.SetAccount(tk.Q, "a", "ours", "recorded"); err != nil {
			t.Fatal(err)
		}
		story := taskOf(t, tk, "lead", 0, 0)
		taskOf(t, tk, "a", 9_000, story)
		next := taskOf(t, tk, "a", 0, story)
		if runAs != "" {
			if _, err := tk.Q.Exec("UPDATE tasks SET run_as = ? WHERE id = ?", runAs, next); err != nil {
				t.Fatal(err)
			}
		}
		queued(t, tk, "a", next)
		if held, err := freshHeld(tk); err != nil || held != (runAs != "") {
			t.Errorf("run as %q: held %v %v", runAs, held, err)
		}
	}
}

// An idle session whose next task starts on another machine ends with a handoff and the task waits for the new session; one with a task
// in progress, or whose task may start where it runs, is left be.
func TestAnIdleSessionThatMustMoveToTheMachineOfItsNextTaskEndsWithAHandoff(t *testing.T) {
	for _, scenario := range []struct {
		name               string
		relocates, working bool
		want               bool
	}{{"moves", true, false, true}, {"stays", false, false, false}, {"other task while working", true, true, false}} {
		tk, w := freshWorld(t)
		w.relocates = scenario.relocates
		w.status = Status{}
		if scenario.working {
			current(t, tk, "a", taskOf(t, tk, "a", 0, 0), toldIt)
			if _, err := tk.Q.Exec("UPDATE board_requests SET state = 'withdrawn' WHERE target = 'a'"); err != nil {
				t.Fatal(err)
			}
			queued(t, tk, "a", taskOf(t, tk, "a", 0, 0))
		} else {
			queued(t, tk, "a", taskOf(t, tk, "a", 0, 0))
		}
		row, _ := db.GetAgentState(tk.Q, "a")
		if due := PlaceDue(tk.Q, "a", row, w.relocatesFn); due != scenario.want {
			t.Errorf("%s: due %v", scenario.name, due)
		}
		if supervise(tk, "a"); w.did("handoff a task_done") != scenario.want {
			t.Errorf("%s: calls %v", scenario.name, w.calls)
		}
	}
}

func TestPlaceDueFollowsRelocationForTheCurrentHead(t *testing.T) {
	for _, relocates := range []bool{false, true} {
		tk, _ := freshWorld(t)
		current(t, tk, "a", taskOf(t, tk, "a", 0, 0), toldIt)
		row, err := db.GetAgentState(tk.Q, "a")
		if err != nil {
			t.Fatal(err)
		}
		if got := PlaceDue(tk.Q, "a", row, func(string) bool { return relocates }); got != relocates {
			t.Fatalf("relocates %v: due %v", relocates, got)
		}
	}
}

func TestStartingSessionHoldsItsTaskForPlacement(t *testing.T) {
	for _, scenario := range []struct {
		name, terminal, state string
		want                  bool
	}{{"starting", "pane", "IDLE", true}, {"no pane", "", "IDLE", false}, {"stalled", "pane", "STALLED", false}} {
		t.Run(scenario.name, func(t *testing.T) {
			tk, _ := freshWorld(t)
			queued(t, tk, "a", taskOf(t, tk, "a", 0, 0))
			if _, err := tk.Q.Exec("UPDATE agent_state SET terminal = ?, closed_at = 1, state = ? WHERE agent = 'a'", scenario.terminal, scenario.state); err != nil {
				t.Fatal(err)
			}
			held, err := PlaceHeld(tk.Q, "a", func(*db.AgentState) bool { return false }, func(string) bool { return true })
			if err != nil || held != scenario.want {
				t.Fatalf("held %v, error %v", held, err)
			}
			row, err := db.GetAgentState(tk.Q, "a")
			if err != nil || PlaceDue(tk.Q, "a", row, func(string) bool { return true }) {
				t.Fatalf("closed session is due: %v", err)
			}
		})
	}
}

func TestWaitingTaskOnAnotherDeviceIsHeldBeforeDelivery(t *testing.T) {
	tk, _ := freshWorld(t)
	task := taskOf(t, tk, "a", 0, 0)
	current(t, tk, "a", task, toldIt)
	const clearCurrent = false
	if err := db.SetCurrentTask(tk.Q, "a", 0, clearCurrent); err != nil {
		t.Fatal(err)
	}
	if _, err := tk.Q.Exec("UPDATE board_requests SET state = 'withdrawn' WHERE target = 'a'"); err != nil {
		t.Fatal(err)
	}
	queued(t, tk, "a", task)
	if err := db.HoldHead(tk.Q, "a"); err != nil {
		t.Fatal(err)
	}
	row, err := db.GetAgentState(tk.Q, "a")
	if err != nil {
		t.Fatal(err)
	}
	if !PlaceDue(tk.Q, "a", row, func(string) bool { return true }) {
		t.Fatal("the waiting task must be held for its device before delivery")
	}
}
