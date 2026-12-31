package reads

import (
	"strconv"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/sqltext"
)

// The needs: what an ask wants of the person, one word every surface names it by, set from what the ask is.
const (
	NeedApproval   = "approval"   // a task Ready for their Approve
	NeedDecision   = "decision"   // their turn on a task, a decision raised for them, a prompt that is not a permission
	NeedQuestion   = "question"   // an agent's ask in a comment
	NeedPermission = "permission" // a permission prompt
	NeedProposal   = "proposal"   // a proposal that waits
	NeedAlert      = "alert"      // what the machine needs done by hand
	NeedNote       = "note"       // news of a task: its holder or opener acts on it
	NeedRunning    = "running"    // a run the person allowed, while it runs: listed with its Stop, in no count
)

// needs are the needs a row of the turn counts by, in the order every count names them.
var needs = []string{NeedApproval, NeedDecision, NeedQuestion, NeedPermission, NeedProposal}

// needKind is a need as a Requests row's kind.
var needKind = map[string]string{NeedApproval: "decide", NeedDecision: "decide", NeedQuestion: "ask", NeedPermission: "allow",
	NeedProposal: "allow", NeedAlert: "warning", NeedNote: "note", NeedRunning: "allow"}

// needRank orders needs: a task's row is named by its strongest ask.
var needRank = map[string]int{NeedNote: 0, NeedRunning: 0, NeedAlert: 1, NeedQuestion: 3, NeedDecision: 4, NeedApproval: 4, NeedPermission: 5, NeedProposal: 5}

// inTurn is whether a row named by need is the person's turn: an alert, a note or a run that runs is not.
func inTurn(need string) bool { return need != NeedAlert && need != NeedNote && need != NeedRunning }

// openAskSQL is a request r, linked to a task by l, that asks its target something: open, not a say, and not the brief of their own todo.
const openAskSQL = "(r.state = 'queued' AND COALESCE(r.kind, '') != 'say' AND NOT " + selfTodoSQL + ")"

// taskAsk is what a person is asked on one open task: their own turn on top, the open asks to them linked to it, and since when. A turn
// also has when its newest ask was made, the time its agent dated it from (0: now), and the run proposal it is (db.TurnOnPassRun), "" for none.
type taskAsk struct {
	turn     bool
	run      string
	since    int64
	asked    int64
	from     int64
	requests []int64
}

// asksOn is each task's taskAsk for person; a task that asks them nothing is absent. It is the one answer to whether a task is the
// person's turn: ForYou, requests.view's rows and "needs you" all read it.
func (e *Env) asksOn(ids []int64, person string) (map[int64]*taskAsk, error) {
	out := map[int64]*taskAsk{}
	if len(ids) == 0 {
		return out, nil
	}
	tops, err := query(e.DB, "SELECT task_id, agent, since, MAX(since, COALESCE((SELECT created_at FROM task_comments WHERE id = u.comment), 0)) AS asked, "+
		"COALESCE(from_at, 0) AS from_at, CASE WHEN on_pass = ? THEN COALESCE(evidence, '') ELSE '' END AS run FROM task_turns u WHERE task_id IN ("+sqltext.Marks(len(ids))+
		") AND pos = (SELECT MAX(pos) FROM task_turns WHERE task_id = u.task_id)", append([]any{db.TurnOnPassRun}, db.Args(ids)...)...)
	if err != nil {
		return nil, err
	}
	for _, t := range tops {
		if t.str("agent") == person {
			out[t.i("task_id")] = &taskAsk{turn: true, since: t.i("since"), asked: t.i("asked"), from: t.i("from_at"), run: t.str("run")}
		}
	}
	// CROSS JOIN reads the tasks' few links first; left to plan, sqlite walks every request to the person for each task.
	asks, err := query(e.DB, "SELECT l.task_id, r.id, r.ts FROM task_requests l CROSS JOIN requests r ON l.request_id = r.id "+
		"WHERE l.task_id IN ("+sqltext.Marks(len(ids))+") AND r.target = ? AND "+openAskSQL+" ORDER BY l.task_id, r.id", append(db.Args(ids), person)...)
	if err != nil {
		return nil, err
	}
	for _, a := range asks {
		t := out[a.i("task_id")]
		if t == nil {
			t = &taskAsk{since: a.i("ts")}
			out[a.i("task_id")] = t
		} else if !t.turn && a.i("ts") < t.since {
			t.since = a.i("ts")
		}
		t.requests = append(t.requests, a.i("id"))
	}
	return out, nil
}

// Asked is whether a question to person is open on task tid: Task.waiting then says they are needed, and names no other cause.
func (e *Env) Asked(tid int64, person string) (bool, error) {
	asks, err := e.asksOn([]int64{tid}, person)
	return asks[tid] != nil, err
}

// taskNeed is what an ask on task tid wants: approval while it is Ready, else a decision.
func (e *Env) taskNeed(tid int64) (string, error) {
	r, err := db.TaskReview(e.DB, tid)
	if err != nil || r == nil || !r.Ready {
		return NeedDecision, err
	}
	return NeedApproval, nil
}

// TurnCount is the number of rows the person's turn shows for items: one per task and one per item with none, leaving out the items
// put off and a row whose strongest ask is an alert or a note. It is the count every badge shows.
func TurnCount(items []map[string]any) int {
	best := map[string]string{}
	for _, it := range items {
		if _, put := it["later"]; put {
			continue
		}
		key := it["kind"].(string) + ":" + it["id"].(string)
		if t, _ := it["task"].(int64); t != 0 {
			key = "task:" + strconv.FormatInt(t, 10)
		}
		need := it["need"].(string)
		if prev, ok := best[key]; !ok || needRank[need] > needRank[prev] {
			best[key] = need
		}
	}
	n := 0
	for _, need := range best {
		if inTurn(need) {
			n++
		}
	}
	return n
}

// need is what the warning asks of the founder: news of a task is a note, and the rest an alert.
func (w founderWarning) need() string {
	if w.task != 0 && w.view["kind"] == "notice" {
		return NeedNote
	}
	return NeedAlert
}
