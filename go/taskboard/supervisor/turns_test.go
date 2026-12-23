package supervisor

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

// turnCall is one method call as agent, failing the test on an error reply.
func (r *rig) turnCall(agent, method, params string) map[string]any {
	r.t.Helper()
	out := r.callAs(agent, fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":%q,"params":%s}`, method, params))
	if out["error"] != nil {
		r.t.Fatalf("%s %s by %s: %v", method, params, agent, out["error"])
	}
	return out
}

// refusedCall is one method call as agent that must be refused, with words containing want.
func (r *rig) refusedCall(agent, method, params, want string) {
	r.t.Helper()
	out := r.callAs(agent, fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":%q,"params":%s}`, method, params))
	if out["error"] == nil || !strings.Contains(fmt.Sprint(out["error"]), want) {
		r.t.Fatalf("%s %s by %s: want refused with %q, got %v", method, params, agent, want, out)
	}
}

// bigTeam is the rig's team with carol, dave and erin beside alice and bob, any of whom may ask any other.
func (r *rig) bigTeam() {
	r.t.Helper()
	r.register("carol", "dave", "erin")
}

func (r *rig) acting(tid int64) string {
	r.t.Helper()
	a, err := db.Acting(r.DB, tid)
	r.must(err)
	return a
}

// An agent that pushes the founder's turn frees its slot: its next queued task starts, the time box waits on the founder, and the
// founder's comment passes the turn back, the task returning to the agent's queue with the comment.
func TestTheFoundersTurnFreesTheAgentsSlotAndTheirCommentGivesItBack(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	held := r.beginCurrent(r.k("bob"), r.k(("alice")), "ship it")
	next := r.newTask(r.k("bob"), r.k(("alice")), "the next one")
	r.turnCall(r.k("bob"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"beta now or after the fix? I recommend now","turn":"human","request_id":"p1"}`, held))
	if r.acting(held) != actor.OwnerKey {
		t.Fatalf("acting %q", r.acting(held))
	}
	if task, _ := db.GetTask(r.DB, held); task.Owner != r.k(("bob")) {
		t.Fatalf("the task stays bob's: %+v", task)
	}
	if cur, ok, _ := db.CurrentTask(r.DB, r.k(("bob"))); !ok || cur != next {
		t.Fatalf("bob's next task starts: current %d %v", cur, ok)
	}
	turns, _ := db.Turns(r.DB, held)
	if len(turns) != 1 || turns[0].Ask != "beta now or after the fix? I recommend now" || turns[0].By != r.k(("bob")) {
		t.Fatalf("%+v", turns)
	}
	// while it waits on the founder they answer, not hand it on; nobody hands a turn to themself; the comment it hangs on stays
	r.refusedCall(r.k("human"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"over to you","turn":"alice","request_id":"p2"}`, held), "waits on you")
	r.refusedCall(r.k("human"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"mine","turn":"human","request_id":"p3"}`, held), "to yourself")
	r.refusedCall(r.k("bob"), "task.comment.delete", fmt.Sprintf(`{"task":%d,"comment":%d,"request_id":"d1"}`, held, turns[0].Comment), "what a turn")
	// the founder's comment passes it: bob acts again, told with the comment
	r.turnCall(r.k("human"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"now `+strings.Repeat("x", 500)+`","request_id":"c1"}`, held))
	if r.acting(held) != r.k(("bob")) {
		t.Fatalf("acting %q", r.acting(held))
	}
	if turns, _ := db.Turns(r.DB, held); len(turns) != 0 {
		t.Fatalf("%+v", turns)
	}
	var back string
	var rid int64
	r.must(r.DB.QueryRow(r.sql("SELECT r.id, body FROM requests r JOIN task_requests l ON l.request_id = r.id WHERE l.task_id = ? AND r.target = 'bob' ORDER BY r.id DESC LIMIT 1"), held).Scan(&rid, &back))
	// the answer names bob's question by its comment, not its text, and the comments under it leave out the answer it already carries
	if back != "<@p1> answered your question on T1 (comment 1) in comment 2: now "+strings.Repeat("x", 500) {
		t.Fatalf("%q", back)
	}
	if got := tellText(r.DB, mustReq(r, rid), 1, nil, notParked, nil, "", ""); !strings.Contains(got, back) || strings.Contains(got, "beta now") || strings.Contains(strings.Replace(got, back, "", 1), "comment 2") {
		t.Fatalf("%q", got)
	}
}

// A review turn pushed with on_pass done closes the task when the reviewer passes it; a send-back returns it with the note as a comment.
func TestAReviewTurnClosesTheTaskOnAPassAndASendBackReturnsItWithTheNote(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.agentUp(r.k("alice"))
	tid := r.beginCurrent(r.k("bob"), r.k(("alice")), "the parser")
	push := fmt.Sprintf(`{"task":%d,"text":"review the parser","turn":"alice","done":"PR #9, tests green","request_id":"%%s"}`, tid)
	r.turnCall(r.k("bob"), "task.comment.add", fmt.Sprintf(push, "p1"))
	if r.acting(tid) != r.k(("alice")) {
		t.Fatalf("acting %q", r.acting(tid))
	}
	// the turn's delivery carries the comment as its tell: alice is not told it a second time
	var delivered, told int
	r.must(r.DB.QueryRow(r.sql("SELECT COUNT(*) FROM requests WHERE target = 'alice' AND kind = 'task' AND body LIKE '%review the parser%'")).Scan(&delivered))
	r.must(r.DB.QueryRow(r.sql("SELECT COUNT(*) FROM comment_tells t JOIN requests q ON q.id = t.request_id WHERE t.reader = 'alice' AND q.kind = 'task' AND q.body LIKE '%review the parser%'")).Scan(&told))
	if turns, _ := db.Turns(r.DB, tid); delivered != 1 || told != 1 || len(turns) != 1 || turns[0].Comment == 0 || turns[0].OnPass != db.TurnOnPassDone {
		t.Fatalf("delivered %d, told %d, %+v", delivered, told, turns)
	}
	var rid int64
	r.must(r.DB.QueryRow(r.sql("SELECT id FROM requests WHERE target = 'alice' AND kind = 'task' ORDER BY id DESC LIMIT 1")).Scan(&rid))
	if got := tellText(r.DB, mustReq(r, rid), 1, nil, notParked, nil, "", ""); strings.Count(got, "review the parser") != 1 {
		t.Fatalf("the comment is not in alice's delivery once:\n%s", got)
	}
	if v, err := states.AnswerVerb(r.DB, mustReq(r, rid)); err != nil || !strings.Contains(v, "closes it as done") || !strings.Contains(v, "hl task back") {
		t.Fatalf("the review's footer is %q, %v", v, err)
	}
	r.refusedCall(r.k("bob"), "task.turn.pop", fmt.Sprintf(`{"task":%d,"outcome":"pass","request_id":"x1"}`, tid), "<@alice>'s turn")
	r.refusedCall(r.k("alice"), "task.turn.pop", fmt.Sprintf(`{"task":%d,"outcome":"send_back","request_id":"x2"}`, tid), "says why")
	r.turnCall(r.k("alice"), "task.turn.pop", fmt.Sprintf(`{"task":%d,"outcome":"send_back","note":"the empty list fails","request_id":"b1"}`, tid))
	if r.acting(tid) != r.k(("bob")) {
		t.Fatalf("acting %q", r.acting(tid))
	}
	var comment string
	r.must(r.DB.QueryRow(r.sql("SELECT body FROM task_comments WHERE task_id = ? AND author = 'alice'"), tid).Scan(&comment))
	if comment != "the empty list fails" {
		t.Fatalf("%q", comment)
	}
	r.turnCall(r.k("bob"), "task.comment.add", fmt.Sprintf(push, "p2"))
	r.turnCall(r.k("alice"), "task.turn.pop", fmt.Sprintf(`{"task":%d,"outcome":"pass","request_id":"a1"}`, tid))
	task, _ := db.GetTask(r.DB, tid)
	if task.DoneEvidence.String != "PR #9, tests green" {
		t.Fatalf("a pass closes it with the evidence: %+v", task)
	}
	if turns, _ := db.Turns(r.DB, tid); len(turns) != 0 {
		t.Fatalf("%+v", turns)
	}
	var pops int
	r.must(r.DB.QueryRow(r.sql("SELECT COUNT(*) FROM events WHERE kind = 'task_turn_pop' AND json_extract(payload, '$.outcome') = 'pass'")).Scan(&pops))
	if pops != 1 {
		t.Fatalf("the pass is in the history: %d", pops)
	}
}

// With turns open a handoff replaces the one on top, a release by it sends the task back, the owner may not release it, a draft clears the
// stack, and at most three turns stand.
func TestTurnsUnderAHandoffAReleaseADraftAndTheLimit(t *testing.T) {
	r := newRig(t)
	r.bigTeam()
	for _, a := range []string{r.k(("alice")), r.k(("bob")), r.k(("carol")), r.k(("dave")), r.k(("erin"))} {
		r.agentUp(a)
	}
	tid := r.beginCurrent(r.k("bob"), r.k(("alice")), "the job")
	r.turnCall(r.k("bob"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"over to you","turn":"alice","request_id":"p1"}`, tid))
	r.turnCall(r.k("alice"), "task.handoff", fmt.Sprintf(`{"task":%d,"to":"carol","note":"yours to review","request_id":"h1"}`, tid))
	if task, _ := db.GetTask(r.DB, tid); task.Owner != r.k(("bob")) || task.Acting != r.k(("carol")) {
		t.Fatalf("the handoff replaced the top turn: %+v", task)
	}
	r.refusedCall(r.k("carol"), "task.handoff", fmt.Sprintf(`{"task":%d,"to":"bob","request_id":"h2"}`, tid), "under its turns")
	r.refusedCall(r.k("bob"), "task.release", fmt.Sprintf(`{"task":%d,"reason":"mine","request_id":"r0"}`, tid), "carol's is on top")
	r.turnCall(r.k("carol"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"over to you","turn":"dave","request_id":"p2"}`, tid))
	r.turnCall(r.k("dave"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"over to you","turn":"erin","request_id":"p3"}`, tid))
	r.refusedCall(r.k("erin"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"over to you","turn":"human","request_id":"p4"}`, tid), "the most it may")
	r.turnCall(r.k("erin"), "task.turn.pop", fmt.Sprintf(`{"task":%d,"outcome":"pass","request_id":"o1"}`, tid))
	r.turnCall(r.k("dave"), "task.release", fmt.Sprintf(`{"task":%d,"reason":"not mine to do","request_id":"r1"}`, tid))
	if r.acting(tid) != r.k(("carol")) {
		t.Fatalf("dave's release sent it back to carol: %q", r.acting(tid))
	}
	later := r.newTask(r.k("bob"), r.k(("alice")), "later")
	r.turnCall(r.k("bob"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"over to you","turn":"erin","request_id":"p5"}`, later))
	r.turnCall(r.k("alice"), "task.draft", fmt.Sprintf(`{"tasks":[%d],"request_id":"d1"}`, later))
	if turns, _ := db.Turns(r.DB, later); len(turns) != 0 || r.acting(later) != r.k(("bob")) {
		t.Fatalf("a draft goes back to its owner with no turns: %+v %q", turns, r.acting(later))
	}
}

// A task waiting on the founder's answer can be made a draft, whether its agent was delivered it or began it: nobody holds it, and its
// opener is told.
func TestATaskOnTheFoundersTurnCanBeMadeADraft(t *testing.T) {
	for how, start := range map[string]func(*rig) int64{
		"delivered": func(r *rig) int64 {
			tid := r.newTask("bob", "alice", "ship it")
			_, _, err := r.AdvanceCurrentTask(r.DB, r.k("bob"))
			r.must(err)
			return tid
		},
		"begun": func(r *rig) int64 { return r.beginCurrent("bob", "alice", "ship it") },
	} {
		t.Run(how, func(t *testing.T) {
			r := newRig(t)
			r.agentUp("bob")
			tid := start(r)
			r.turnCall(r.k("bob"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"beta now?","turn":"human","request_id":"p1"}`, tid))
			r.turnCall(r.k("bob"), "task.draft", fmt.Sprintf(`{"tasks":[%d],"request_id":"d1"}`, tid))
			task, err := db.GetTask(r.DB, tid)
			r.must(err)
			st, err := db.TaskState(r.DB, task)
			r.must(err)
			turns, err := db.Turns(r.DB, tid)
			r.must(err)
			if st != "draft" || len(turns) != 0 || r.acting(tid) != r.k("bob") {
				t.Fatalf("state %s, turns %+v, acting %q", st, turns, r.acting(tid))
			}
			var told int
			r.must(r.DB.QueryRow("SELECT COUNT(*) FROM requests WHERE target = ? AND body LIKE '%is draft%'", r.k("alice")).Scan(&told))
			if told != 1 {
				t.Fatalf("the opener was told %d times", told)
			}
		})
	}
}

// The founder ending their own turn tells the holder the question it answers: with the pass's note as the answer, or that they passed it.
func TestTheFoundersPassTellsTheHolderTheQuestion(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	tid := r.beginCurrent(r.k("bob"), r.k(("alice")), "ship it")
	last := func() string {
		var body string
		r.must(r.DB.QueryRow(r.sql("SELECT body FROM requests r JOIN task_requests l ON l.request_id = r.id WHERE l.task_id = ? AND r.target = 'bob' ORDER BY r.id DESC LIMIT 1"), tid).Scan(&body))
		return body
	}
	r.turnCall(r.k("bob"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"beta now?","turn":"human","request_id":"p1"}`, tid))
	r.turnCall(r.k("human"), "task.turn.pop", fmt.Sprintf(`{"task":%d,"outcome":"pass","note":"go ahead","request_id":"o1"}`, tid))
	if got, want := last(), fmt.Sprintf("<@p1> answered your question on T%d (comment 1): go ahead", tid); got != want {
		t.Fatalf("%q, want %q", got, want)
	}
	r.turnCall(r.k("bob"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"and the phone?","turn":"human","request_id":"p2"}`, tid))
	r.turnCall(r.k("human"), "task.turn.pop", fmt.Sprintf(`{"task":%d,"outcome":"pass","request_id":"o2"}`, tid))
	if got, want := last(), fmt.Sprintf("<@p1> passed your question on T%d (comment 3) back with no answer", tid); got != want {
		t.Fatalf("%q, want %q", got, want)
	}
}

// The founder's answer reaches a holder idle on a task that waits on another (T9080); an agent's pass on it still waits for the blocker.
func TestTheFoundersAnswerReachesAHolderWhoseTaskWaits(t *testing.T) {
	r := newRig(t)
	r.bigTeam()
	r.agentUp(r.k("alice"))
	r.agentUp(r.k("bob"))
	tid := r.beginCurrent(r.k("bob"), r.k(("alice")), "the research")
	var rid int64
	r.must(r.DB.QueryRow("SELECT request_id FROM task_requests WHERE task_id = ?", tid).Scan(&rid))
	r.must(db.MarkLanded(r.DB, rid)) // bob's session has the task
	blocker := r.newTask(r.k("carol"), r.k(("bob")), "first this")
	r.turnCall(r.k("bob"), "task.edit", fmt.Sprintf(`{"task":%d,"blocked_by":%d,"request_id":"e1"}`, tid, blocker))
	r.turnCall(r.k("bob"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"merge the three?","turn":"human","request_id":"p1"}`, tid))
	r.term.typed = nil
	r.turnCall(r.k("human"), "task.turn.pop", fmt.Sprintf(`{"task":%d,"outcome":"pass","note":"why merge them?","request_id":"o1"}`, tid))
	_, err := r.DeliverQueued(r.DB, r.k(("bob")))
	r.must(err)
	if !strings.Contains(r.term.last(), "why merge them?") {
		t.Fatalf("the founder's answer was not typed to bob: %q", r.term.last())
	}
	r.turnCall(r.k("bob"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"check this","turn":"alice","request_id":"p2"}`, tid))
	r.term.typed = nil
	r.clock += BatchEveryS
	r.turnCall(r.k("alice"), "task.turn.pop", fmt.Sprintf(`{"task":%d,"outcome":"pass","note":"looks fine","request_id":"o2"}`, tid))
	_, err = r.DeliverQueued(r.DB, r.k(("bob")))
	r.must(err)
	if strings.Contains(r.term.last(), "looks fine") {
		t.Fatalf("an agent's pass on a waiting task was typed: %q", r.term.last())
	}
}

// The founder's answer reaches a turn holder who is not the task's owner (T9082), as it reaches the owner, blocked or not.
func TestTheFoundersAnswerReachesATurnHolderWhoIsNotTheOwner(t *testing.T) {
	for _, blocked := range []bool{false, true} {
		t.Run(fmt.Sprintf("blocked %v", blocked), func(t *testing.T) {
			r := newRig(t)
			r.bigTeam()
			for _, a := range []string{r.k("bob"), r.k("carol")} {
				r.agentUp(a)
			}
			tid := r.beginCurrent(r.k("bob"), r.k(("alice")), "the review")
			r.turnCall(r.k("bob"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"over to you","turn":"carol","request_id":"p1"}`, tid))
			if blocked {
				blocker := r.newTask(r.k("alice"), r.k(("bob")), "first this")
				r.turnCall(r.k("carol"), "task.edit", fmt.Sprintf(`{"task":%d,"blocked_by":%d,"request_id":"e1"}`, tid, blocker))
			}
			r.turnCall(r.k("carol"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"ship the beta?","turn":"human","request_id":"p2"}`, tid))
			r.term.typed = nil
			r.turnCall(r.k("human"), "task.turn.pop", fmt.Sprintf(`{"task":%d,"outcome":"pass","note":"yes, ship it","request_id":"o1"}`, tid))
			if !strings.Contains(r.term.last(), "yes, ship it") {
				t.Fatalf("the founder's answer was not typed to carol: %q", r.term.typed)
			}
		})
	}
}

// The founder's answer joins a busy holder's running turn, as their @-mention does, and heads its queue (T9083); an agent's pass waits for
// the turn to end.
func TestTheFoundersAnswerJoinsABusyHoldersTurn(t *testing.T) {
	r := newRig(t)
	r.bigTeam()
	r.agentUp(r.k("alice"))
	r.agentUp(r.k("bob"))
	tid := r.beginCurrent(r.k("bob"), r.k("alice"), "the beta")
	r.must(db.SetAgentState(r.DB, r.k("bob"), states.Running, 0, ""))
	r.task(r.k("bob"), r.k("alice"), "other work") // older, not yet told
	pop := func(by, note string) *db.Request {
		r.turnCall(r.k("bob"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"over to you","turn":%q,"request_id":"p%s"}`, tid, by, note))
		r.term.typed, r.term.modes = nil, nil
		r.turnCall(r.k(by), "task.turn.pop", fmt.Sprintf(`{"task":%d,"outcome":"pass","note":%q,"request_id":"o%s"}`, tid, note, note))
		r.clock += BatchEveryS
		_, err := r.DeliverQueued(r.DB, r.k("bob"))
		r.must(err)
		var rid int64
		r.must(r.DB.QueryRow("SELECT MAX(request_id) FROM task_requests WHERE task_id = ?", tid).Scan(&rid))
		return must(db.GetRequest(r.DB, rid))
	}
	modeOf := func(text string) delivery.Delivery {
		for i, typed := range r.term.typed {
			if strings.Contains(typed, text) {
				return r.term.modes[i]
			}
		}
		return ""
	}
	answer := pop("human", "ship it")
	if m := modeOf("ship it"); m != delivery.Now {
		t.Fatalf("the founder's answer did not join bob's turn: %q %q", m, r.term.typed)
	}
	if head, _ := db.HeadOfQueue(r.DB, r.k("bob"), 0); head == nil || head.ID != answer.ID {
		t.Fatalf("the older task, not the founder's answer, heads bob's queue: %+v", head)
	}
	pop("alice", "looks fine")
	if m := modeOf("looks fine"); m != delivery.Queue {
		t.Fatalf("an agent's pass is not held for the end of bob's turn: %q %q", m, r.term.typed)
	}
}

// Retiring an agent takes its turns off: the top one goes back to the agent below, a lower one just goes.
func TestRetiringAnAgentTakesItsTurnsOff(t *testing.T) {
	r := newRig(t)
	r.bigTeam()
	for _, a := range []string{r.k(("alice")), r.k(("bob")), r.k(("carol"))} {
		r.agentUp(a)
	}
	top := r.beginCurrent(r.k("bob"), r.k(("alice")), "on top")
	r.turnCall(r.k("bob"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"over to you","turn":"carol","request_id":"p1"}`, top))
	under := r.newTask(r.k("alice"), r.k(("bob")), "under")
	r.turnCall(r.k("alice"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"over to you","turn":"carol","request_id":"p2"}`, under))
	r.turnCall(r.k("carol"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"over to you","turn":"human","request_id":"p3"}`, under))
	tx, err := r.DB.Begin()
	r.must(err)
	if _, err := taskwrites.RetireTurns(tx, r.home, r.Env, r.k(("carol"))); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	r.must(tx.Commit())
	if r.acting(top) != r.k(("bob")) {
		t.Fatalf("top: %q", r.acting(top))
	}
	if turns, _ := db.Turns(r.DB, under); len(turns) != 1 || turns[0].Agent != actor.OwnerKey {
		t.Fatalf("under: %+v", turns)
	}
}

// A passing review closes the task as its reviewer: the reviewer is moved off it, and the builder below is told it closed.
func TestAPassingReviewMovesTheReviewerOnAndTellsTheBuilder(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.agentUp(r.k("alice"))
	tid := r.beginCurrent(r.k("bob"), r.k(("alice")), "the parser")
	r.turnCall(r.k("bob"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"over to you","turn":"alice","done":"PR #9","request_id":"p1"}`, tid))
	if cur, ok, _ := db.CurrentTask(r.DB, r.k(("alice"))); !ok || cur != tid {
		t.Fatalf("alice holds the review: %d %v", cur, ok)
	}
	r.turnCall(r.k("alice"), "task.turn.pop", fmt.Sprintf(`{"task":%d,"outcome":"pass","request_id":"a1"}`, tid))
	if cur, ok, _ := db.CurrentTask(r.DB, r.k(("alice"))); ok && cur == tid {
		t.Fatal("alice still holds the closed task")
	}
	told := false
	for _, s := range r.saysTo(r.k("bob")) {
		told = told || strings.Contains(r.named(s), fmt.Sprintf("T%d done by alice", tid))
	}
	if !told {
		t.Fatalf("bob is told it closed: %v", r.saysTo(r.k("bob")))
	}
	var outcome string
	r.must(r.DB.QueryRow(r.sql("SELECT json_extract(payload, '$.outcome') FROM events WHERE kind = 'task_turn_pop' ORDER BY id DESC LIMIT 1")).Scan(&outcome))
	if outcome != "pass" {
		t.Fatalf("the review's turn ends as a pass: %q", outcome)
	}
}

// A turn sent back goes to the front of the queue of the agent below, not typed into the work it has started since; the founder's own
// send-back note is a comment; the founder's comment while an agent is on top is a comment only.
func TestASendBackWaitsAtTheFrontAndTheFoundersNoteIsAComment(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.agentUp(r.k("alice"))
	tid := r.beginCurrent(r.k("bob"), r.k(("alice")), "the parser")
	r.turnCall(r.k("bob"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"over to you","turn":"alice","request_id":"p1"}`, tid))
	other := r.newTask(r.k("bob"), r.k(("alice")), "meanwhile")
	_, _, err := r.AdvanceCurrentTask(r.DB, r.k(("bob")))
	r.must(err)
	if cur, _, _ := db.CurrentTask(r.DB, r.k(("bob"))); cur != other {
		t.Fatalf("bob moved on: %d", cur)
	}
	r.turnCall(r.k("human"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"how is it going?","request_id":"c1"}`, tid))
	if r.acting(tid) != r.k(("alice")) {
		t.Fatal("the founder's comment under an agent's turn is a comment only")
	}
	r.turnCall(r.k("human"), "task.turn.pop", fmt.Sprintf(`{"task":%d,"outcome":"send_back","note":"take it back, bob","request_id":"b1"}`, tid))
	var comments int
	r.must(r.DB.QueryRow(r.sql("SELECT COUNT(*) FROM task_comments WHERE task_id = ? AND author = 'human' AND body = 'take it back, bob'"), tid).Scan(&comments))
	if comments != 1 {
		t.Fatal("the founder's send-back note is a comment")
	}
	var sendNow sql.NullInt64
	r.must(r.DB.QueryRow(r.sql("SELECT r.send_now FROM requests r JOIN task_requests l ON l.request_id = r.id WHERE l.task_id = ? AND r.target = 'bob' ")+
		"ORDER BY r.id DESC LIMIT 1", tid).Scan(&sendNow))
	if sendNow.Int64 != 0 {
		t.Fatal("the return waits in bob's queue")
	}
	if cur, _, _ := db.CurrentTask(r.DB, r.k(("bob"))); cur != other {
		t.Fatalf("bob keeps the task it started: %d", cur)
	}
}

// With a turn open, an owner edit replaces the agent acting, an unblock moves the agent acting on, and a done clears the stack and tells it.
func TestAnEditAnUnblockAndADoneUnderATurn(t *testing.T) {
	r := newRig(t)
	r.bigTeam()
	for _, a := range []string{r.k(("alice")), r.k(("bob")), r.k(("carol"))} {
		r.agentUp(a)
	}
	tid := r.beginCurrent(r.k("bob"), r.k(("alice")), "the job")
	r.turnCall(r.k("bob"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"over to you","turn":"alice","request_id":"p1"}`, tid))
	r.turnCall(r.k("alice"), "task.edit", fmt.Sprintf(`{"task":%d,"owner":"carol","request_id":"e1"}`, tid))
	if task, _ := db.GetTask(r.DB, tid); task.Owner != r.k(("bob")) || task.Acting != r.k(("carol")) {
		t.Fatalf("the edit moved the turn: %+v", task)
	}
	blocker := r.newTask(r.k("alice"), r.k(("carol")), "first this")
	r.turnCall(r.k("carol"), "task.edit", fmt.Sprintf(`{"task":%d,"blocked_by":%d,"request_id":"e2"}`, tid, blocker))
	if cur, ok, _ := db.CurrentTask(r.DB, r.k(("carol"))); ok && cur == tid {
		t.Fatal("the block frees carol")
	}
	r.turnCall(r.k("carol"), "task.edit", fmt.Sprintf(`{"task":%d,"unblock":%d,"request_id":"e3"}`, tid, blocker))
	if cur, ok, _ := db.CurrentTask(r.DB, r.k(("carol"))); !ok || cur != tid {
		t.Fatalf("the unblock gives it back to carol: %d %v", cur, ok)
	}
	r.turnCall(r.k("carol"), "task.done", fmt.Sprintf(`{"task":%d,"evidence":"done it","request_id":"d1"}`, tid))
	if turns, _ := db.Turns(r.DB, tid); len(turns) != 0 {
		t.Fatalf("%+v", turns)
	}
	for _, who := range []string{r.k(("bob"))} {
		told := false
		for _, s := range r.saysTo(who) {
			told = told || strings.Contains(r.named(s), "done by carol")
		}
		if !told {
			t.Fatalf("%s, below the turn, is told: %v", who, r.saysTo(who))
		}
	}
}

// The founder's comment passing a turn is told the agent below by the task's return, so the task's page and the chat show the comment and
// not that delivery again; it passes a pause as their own request, and the task still moves on a team with no edge but the founder's.
func TestTheFoundersPassIsTheirCommentsTellAndTheTaskStillMoves(t *testing.T) {
	r := newRig(t)
	r.founderOnlyTeam()
	r.agentUp("ops/bob")
	held := r.beginCurrent("ops/bob", "eng/alice", "ship it")
	r.turnCall("ops/bob", "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"now?","turn":"human","request_id":"p1"}`, held))
	r.turnCall(r.k("human"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"now `+strings.Repeat("x", 500)+`","request_id":"c1"}`, held))
	var rid, told int64
	var from string
	r.must(r.DB.QueryRow(r.sql("SELECT r.id, r.requester FROM requests r JOIN task_requests l ON l.request_id = r.id WHERE l.task_id = ? AND r.target = 'ops/bob' ORDER BY r.id DESC LIMIT 1"), held).Scan(&rid, &from))
	toldBob := func() int64 {
		r.must(r.DB.QueryRow(r.sql("SELECT COALESCE(MAX(t.request_id), 0) FROM comment_tells t JOIN task_comments m ON m.id = t.comment_id WHERE m.task_id = ? AND m.author = 'human' AND t.reader = 'ops/bob'"), held).Scan(&told))
		return told
	}
	var comments int
	r.must(r.DB.QueryRow(r.sql("SELECT COUNT(*) FROM task_comments WHERE task_id = ? AND author = 'human'"), held).Scan(&comments))
	if toldBob() != rid || from != actor.OwnerKey || comments != 1 {
		t.Fatalf("the pass #%d from %q; the comment's tell to ops/bob #%d; %d comments", rid, from, told, comments)
	}
	// an edit tells bob again, and the return stays the comment's tell
	var mid int64
	r.must(r.DB.QueryRow(r.sql("SELECT MAX(id) FROM task_comments WHERE task_id = ? AND author = 'human'"), held).Scan(&mid))
	r.turnCall(r.k("human"), "task.comment.edit", fmt.Sprintf(`{"task":%d,"comment":%d,"text":"now, please","request_id":"c2"}`, held, mid))
	if toldBob() != rid {
		t.Fatalf("an edit replaced the return #%d as the comment's tell: #%d", rid, told)
	}
	req, err := db.GetRequest(r.DB, rid)
	r.must(err)
	if passes, err := db.PassesPause(r.DB, req); err != nil || !passes {
		t.Fatalf("the founder's pass is held by a pause: %v %v", passes, err)
	}
	r.turnCall(r.k("human"), "task.edit", fmt.Sprintf(`{"task":%d,"owner":%q,"request_id":"e1"}`, held, r.k("eng/alice")))
	if task, _ := db.GetTask(r.DB, held); task.Owner != r.k("eng/alice") {
		t.Fatalf("the task did not move: %+v", task)
	}
}

// An agent's pass with a note writes the note as its comment, and the task's return is that comment's tell to the one below.
func TestAnAgentsNotedPassIsToldByTheTasksReturn(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.agentUp(r.k("alice"))
	tid := r.beginCurrent(r.k("bob"), "amy", "ship it")
	r.turnCall(r.k("bob"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"over to you","turn":"alice","request_id":"p1"}`, tid))
	r.turnCall(r.k("alice"), "task.turn.pop", fmt.Sprintf(`{"task":%d,"outcome":"send_back","note":"the test fails","request_id":"p2"}`, tid))
	var rid, told int64
	r.must(r.DB.QueryRow(r.sql("SELECT MAX(r.id) FROM requests r JOIN task_requests l ON l.request_id = r.id WHERE l.task_id = ? AND r.target = 'bob'"), tid).Scan(&rid))
	r.must(r.DB.QueryRow(r.sql("SELECT COALESCE(MAX(t.request_id), 0) FROM comment_tells t JOIN task_comments m ON m.id = t.comment_id WHERE m.task_id = ? AND m.author = 'alice' AND m.body = 'the test fails' AND t.reader = 'bob'"), tid).Scan(&told))
	if told == 0 || told != rid {
		t.Fatalf("the return #%d; alice's comment told bob by #%d", rid, told)
	}
}

// The founder's turn is the task's one question: the agent under it handing it over again with a new comment moves the turn to that comment,
// the old text kept in a task_turn_ask event; anyone else is refused. Nothing moves and nobody is typed at.
func TestANewCommentMovesTheFoundersTurnToIt(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	held := r.beginCurrent(r.k("bob"), r.k(("alice")), "ship it")
	r.turnCall(r.k("bob"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"A or B?","turn":"human","request_id":"p1"}`, held))
	typed := len(r.term.typed)
	out := r.turnCall(r.k("bob"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"A, B or C? I recommend C","turn":"human","request_id":"p2"}`, held))
	res := out["result"].(map[string]any)
	mid, _ := res["comment"].(float64)
	if said := res["said"]; said != fmt.Sprintf("comment %d added to T%d: <@human>'s turn now hangs on this comment", int64(mid), held) {
		t.Fatalf("%q", said)
	}
	turns, _ := db.Turns(r.DB, held)
	if len(turns) != 1 || turns[0].Agent != actor.OwnerKey || turns[0].Ask != "A, B or C? I recommend C" || turns[0].Comment != int64(mid) || turns[0].By != r.k(("bob")) {
		t.Fatalf("%+v", turns)
	}
	var from, stored string
	r.must(r.DB.QueryRow(r.sql("SELECT json_extract(payload, '$.from') FROM events WHERE kind = 'task_turn_ask' AND json_extract(payload, '$.task_id') = ?"), held).Scan(&from))
	r.must(r.DB.QueryRow(r.sql("SELECT ask FROM task_turns WHERE task_id = ?"), held).Scan(&stored))
	if from != "A or B?" || stored != "" {
		t.Fatalf("the old text is kept (%q) and the turn stores no ask of its own (%q)", from, stored)
	}
	if len(r.term.typed) != typed {
		t.Fatalf("nobody is typed at (%d -> %d)", typed, len(r.term.typed))
	}
	r.refusedCall(r.k("alice"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"mine?","turn":"human","request_id":"p4"}`, held), "only it, the task's person or an owner")
	var n int
	r.must(r.DB.QueryRow(r.sql("SELECT COUNT(*) FROM task_comments WHERE task_id = ? AND body = 'mine?'"), held).Scan(&n))
	if n != 0 {
		t.Fatal("a refused turn leaves no comment: the two are one write")
	}
}

// forwarded is whether request rid forwards a comment or a turn's return (db.ForwardedSQL): the task's page and the chat draw that instead.
func (r *rig) forwarded(rid int64) bool {
	r.t.Helper()
	var n int
	r.must(r.DB.QueryRow(r.sql("SELECT COUNT(*) FROM (")+string(db.ForwardedSQL)+") WHERE id = ?", rid).Scan(&n))
	return n == 1
}

// The founder's comment that gives a turn back is forwarded to the holder, and when the task then moves to a new holder the delivery sent
// again carries the comment on: both are the comment's, the withdrawn one too, and the new holder is one of its readers. A pass with no
// comment is forwarded as the turn's return.
func TestAForwardedCommentStaysTheCommentsWhenTheTaskMovesAndAPassIsTheTurns(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.agentUp(r.k("alice"))
	tid := r.beginCurrent(r.k("bob"), r.k(("alice")), "ship it")
	r.turnCall(r.k("bob"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"now?","turn":"human","request_id":"p1"}`, tid))
	r.turnCall(r.k("human"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"now","request_id":"c1"}`, tid))
	var back int64
	r.must(r.DB.QueryRow(r.sql("SELECT r.id FROM requests r JOIN task_requests l ON l.request_id = r.id WHERE l.task_id = ? AND r.target = 'bob' ORDER BY r.id DESC LIMIT 1"), tid).Scan(&back))
	r.turnCall(r.k("human"), "task.edit", fmt.Sprintf(`{"task":%d,"owner":"alice","request_id":"e1"}`, tid))
	var again int64
	r.must(r.DB.QueryRow(r.sql("SELECT r.id FROM requests r JOIN task_requests l ON l.request_id = r.id WHERE l.task_id = ? AND r.target = 'alice' ORDER BY r.id DESC LIMIT 1"), tid).Scan(&again))
	if !r.forwarded(back) || !r.forwarded(again) {
		t.Fatalf("the return %d and its resend %d are the comment's: %v %v", back, again, r.forwarded(back), r.forwarded(again))
	}
	var reader string
	r.must(r.DB.QueryRow(r.sql("SELECT reader FROM comment_tells WHERE request_id = ?"), again).Scan(&reader))
	if reader != r.k(("alice")) {
		t.Fatalf("the resend tells %q", reader)
	}

	r.turnCall(r.k("alice"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"ok?","turn":"human","request_id":"p2"}`, tid))
	r.turnCall(r.k("human"), "task.turn.pop", fmt.Sprintf(`{"task":%d,"outcome":"pass","request_id":"x1"}`, tid))
	var passed int64
	r.must(r.DB.QueryRow(r.sql("SELECT r.id FROM requests r JOIN task_requests l ON l.request_id = r.id WHERE l.task_id = ? AND r.target = 'alice' ORDER BY r.id DESC LIMIT 1"), tid).Scan(&passed))
	if passed == again || !r.forwarded(passed) {
		t.Fatalf("the pass's return %d is the turn's", passed)
	}
}

// A draft's opener may ask the founder on it: the turn keeps it a draft; their comment comes back to
// the opener with a notice, and its assignee hears nothing, nor is anything delivered; Run clears the turn the next ask put on it.
func TestADraftsOpenerAsksTheFounderAndTheAnswerComesBackToIt(t *testing.T) {
	r := newRig(t)
	r.bigTeam()
	r.agentUp(r.k("bob"))
	r.agentUp(r.k("carol"))
	tid, err := db.NewTask(r.DB, "a draft", r.k("bob"), r.k("carol"), 0, db.DefaultPriority, "", 0, "")
	r.must(err)
	state := func() string {
		t.Helper()
		row, err := db.GetTask(r.DB, tid)
		r.must(err)
		st, err := db.TaskState(r.DB, row)
		r.must(err)
		return st
	}
	r.turnCall(r.k("carol"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"GitLab too? I recommend later","turn":"human","request_id":"c1"}`, tid))
	if r.acting(tid) != actor.OwnerKey || state() != "draft" {
		t.Fatalf("acting %q, %s", r.acting(tid), state())
	}
	r.turnCall(r.k("human"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"later is fine","request_id":"h1"}`, tid))
	if turns, _ := db.Turns(r.DB, tid); len(turns) != 0 || state() != "draft" {
		t.Fatalf("turns %+v, %s", turns, state())
	}
	if says := strings.Join(r.saysTo("carol"), "\n"); strings.Count(says, "later is fine") != 1 {
		t.Fatalf("carol is told once: %q", says)
	}
	var toBob int
	r.must(r.DB.QueryRow(r.sql("SELECT COUNT(*) FROM requests WHERE target = 'bob' AND (body LIKE '%later is fine%' OR body LIKE '%GitLab%')")).Scan(&toBob))
	var linked int
	r.must(r.DB.QueryRow("SELECT COUNT(*) FROM task_requests WHERE task_id = ?", tid).Scan(&linked))
	if toBob != 0 || linked != 0 {
		t.Fatalf("bob told %d times, %d requests on the draft", toBob, linked)
	}
	// a new assignee on the asked draft is a plain edit: the question goes, and nothing is sent to the new one
	r.turnCall(r.k("carol"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"dave instead?","turn":"human","request_id":"c3"}`, tid))
	r.turnCall(r.k("human"), "task.edit", fmt.Sprintf(`{"task":%d,"owner":%q,"request_id":"e1"}`, tid, r.k("dave")))
	var toDave int
	r.must(r.DB.QueryRow(r.sql("SELECT COUNT(*) FROM requests WHERE target = 'dave' AND kind = 'task'")).Scan(&toDave))
	if turns, _ := db.Turns(r.DB, tid); len(turns) != 0 || state() != "draft" || toDave != 0 {
		t.Fatalf("turns %+v, %s, dave asked %d", turns, state(), toDave)
	}
	r.turnCall(r.k("carol"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"and the docs?","turn":"human","request_id":"c2"}`, tid))
	r.turnCall(r.k("human"), "task.queue", fmt.Sprintf(`{"tasks":[%d],"request_id":"q1"}`, tid))
	if turns, _ := db.Turns(r.DB, tid); len(turns) != 0 || r.acting(tid) != r.k("dave") {
		t.Fatalf("Run leaves turns %+v, acting %q", turns, r.acting(tid))
	}
}
