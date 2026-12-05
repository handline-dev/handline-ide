package supervisor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
)

// readersOf is who comment mid's tells went to, in order.
func (r *rig) readersOf(mid int64) []string {
	r.t.Helper()
	rows, err := r.DB.Query(r.sql("SELECT reader FROM comment_tells WHERE comment_id = ? ORDER BY rowid"), mid)
	r.must(err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var k string
		r.must(rows.Scan(&k))
		out = append(out, k)
	}
	r.must(rows.Err())
	return out
}

func (r *rig) commentAdded(out map[string]any) int64 {
	r.t.Helper()
	mid, _ := out["result"].(map[string]any)["comment"].(float64)
	return int64(mid)
}

// The founder's comment that passes their turn, sent with a new assignee, hands the task to that agent with the comment: the agent below
// the turn is told nothing of it.
func TestTheFoundersAnswerWithANewAssigneeGoesToItOnly(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.agentUp(r.k("alice"))
	tid := r.beginCurrent(r.k("bob"), r.k("alice"), "ship it")
	r.turnCall(r.k("bob"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"now?","turn":"human","request_id":"p1"}`, tid))
	mid := r.commentAdded(r.turnCall(r.k("human"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"look at it","owner":%q,"request_id":"c1"}`, tid, r.k("alice"))))
	task, _ := db.GetTask(r.DB, tid)
	if task.Owner != r.k("alice") || r.acting(tid) != r.k("alice") {
		t.Fatalf("owner %q acting %q", task.Owner, r.acting(tid))
	}
	if turns, _ := db.Turns(r.DB, tid); len(turns) != 0 {
		t.Fatalf("the founder's turn stays: %+v", turns)
	}
	if got := fmt.Sprint(r.readersOf(mid)); got != fmt.Sprint([]string{r.k("alice")}) {
		t.Fatalf("the comment went to %s", got)
	}
	var body string
	r.must(r.DB.QueryRow(r.sql("SELECT r.body FROM requests r JOIN comment_tells c ON c.request_id = r.id WHERE c.comment_id = ? AND r.kind = 'task'"), mid).Scan(&body))
	if body != fmt.Sprintf("T%d handed to you by <@%s>: ship it\n\nlook at it", tid, r.k("human")) {
		t.Fatalf("%q", body)
	}
	var toBob int
	r.must(r.DB.QueryRow(r.sql("SELECT COUNT(*) FROM requests WHERE target = 'bob' AND body LIKE '%look at it%'")).Scan(&toBob))
	if toBob != 0 {
		t.Fatalf("bob was told the comment %d times", toBob)
	}
}

// A plain comment sent with a new assignee goes to that agent, not to the one it leaves; a refused move refuses the comment too.
func TestACommentWithANewAssigneeGoesToItAndNotTheOldOne(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.agentUp(r.k("alice"))
	tid := r.beginCurrent(r.k("bob"), r.k("alice"), "ship it")
	mid := r.commentAdded(r.turnCall(r.k("human"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"look at it","owner":%q,"request_id":"c1"}`, tid, r.k("alice"))))
	if task, _ := db.GetTask(r.DB, tid); task.Owner != r.k("alice") {
		t.Fatalf("owner %q", task.Owner)
	}
	if got := fmt.Sprint(r.readersOf(mid)); got != fmt.Sprint([]string{r.k("alice")}) {
		t.Fatalf("the comment went to %s", got)
	}
	r.refusedCall(r.k("human"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"and you","owner":"nobody","request_id":"c2"}`, tid), "no agent named")
	r.refusedCall(r.k("human"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"and you","owner":%q,"turn":%q,"request_id":"c3"}`, tid, r.k("bob"), r.k("bob")), "owner goes with no turn")
	var n int
	r.must(r.DB.QueryRow(r.sql("SELECT COUNT(*) FROM task_comments WHERE task_id = ? AND body = 'and you'"), tid).Scan(&n))
	if n != 0 {
		t.Fatal("a refused move left its comment")
	}
}

// On a draft its opener asked the founder on, their answer with a new assignee goes back to the opener and the draft stays a draft, sent
// to no one.
func TestTheFoundersAnswerOnADraftWithANewAssigneeKeepsItADraft(t *testing.T) {
	r := newRig(t)
	r.bigTeam()
	r.agentUp(r.k("bob"))
	r.agentUp(r.k("carol"))
	tid, err := db.NewTask(r.DB, "a draft", r.k("bob"), r.k("carol"), 0, db.DefaultPriority, "", 0, "")
	r.must(err)
	r.turnCall(r.k("carol"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"dave?","turn":"human","request_id":"c1"}`, tid))
	r.turnCall(r.k("human"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"yes, dave","owner":%q,"request_id":"h1"}`, tid, r.k("dave")))
	row, _ := db.GetTask(r.DB, tid)
	st, _ := db.TaskState(r.DB, row)
	var toDave int
	r.must(r.DB.QueryRow(r.sql("SELECT COUNT(*) FROM requests WHERE target = 'dave' AND kind = 'task'")).Scan(&toDave))
	if row.Owner != r.k("dave") || st != "draft" || toDave != 0 {
		t.Fatalf("owner %q, %s, dave asked %d", row.Owner, st, toDave)
	}
	if says := strings.Join(r.saysTo("carol"), "\n"); !strings.Contains(says, "yes, dave") {
		t.Fatalf("carol is told: %q", says)
	}
}
