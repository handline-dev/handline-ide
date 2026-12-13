package supervisor

import (
	"fmt"
	"strings"
	"testing"
)

// lastTold is the body of the newest request to agent linked to task tid.
func (r *rig) lastTold(tid int64, agent string) string {
	r.t.Helper()
	var body string
	r.must(r.DB.QueryRow(r.sql("SELECT body FROM requests r JOIN task_requests l ON l.request_id = r.id WHERE l.task_id = ? AND r.target = '"+agent+"' ORDER BY r.id DESC LIMIT 1"), tid).Scan(&body))
	return body
}

// An agent's comment revises its own earlier one; the founder's answer that quotes the turn's question tells the agent to, and no other does.
func TestACommentRevisesItsAuthorsOwnCommentAndAQuotingAnswerSaysSo(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	held := r.beginCurrent(r.k("bob"), r.k("alice"), "ship it")
	other := r.newTask(r.k("bob"), r.k("alice"), "another")
	n := 0
	add := func(by, params string) int64 {
		n++
		out := r.turnCall(r.k(by), "task.comment.add", fmt.Sprintf(`{"task":%d,%s,"request_id":"a%d"}`, held, params, n))
		return int64(out["result"].(map[string]any)["comment"].(float64))
	}
	asked := add("bob", `"text":"beta now or after the fix? I recommend now","turn":"human"`)
	answer := add("human", `"text":"> I recommend now\nnot before the fix"`)
	if told := r.lastTold(held, "bob"); !strings.HasSuffix(told, fmt.Sprintf("\nThe answer quotes your comment %d: revise it with `hl task comment T%d add --revises %d --turn human --file -`, its changed text whole, rather than writing a new one beside it.", asked, held, asked)) {
		t.Fatalf("told %q", told)
	}
	refused := func(task, revises int64, want string) {
		n++
		r.refusedCall(r.k("bob"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"v","turn":"human","revises":%d,"request_id":"x%d"}`, task, revises, n), want)
	}
	refused(other, asked, fmt.Sprintf("T%d has no comment %d", other, asked))
	refused(held, answer, "you revise only a comment of your own")
	revised := add("bob", fmt.Sprintf(`"text":"after the fix, then","turn":"human","revises":%d`, asked))
	refused(held, asked, fmt.Sprintf("revise its newest version, comment %d", revised))
	gone := add("bob", `"text":"@alice a slip"`)
	r.turnCall(r.k("bob"), "task.comment.delete", fmt.Sprintf(`{"task":%d,"comment":%d,"request_id":"d1"}`, held, gone))
	refused(held, gone, fmt.Sprintf("no comment %d", gone))
	// a deleted middle version leaves one chain: the next revises what it revised
	v1 := add("bob", `"text":"v1","turn":"human"`)
	v2 := add("bob", fmt.Sprintf(`"text":"v2","turn":"human","revises":%d`, v1))
	v3 := add("bob", fmt.Sprintf(`"text":"v3","turn":"human","revises":%d`, v2))
	r.turnCall(r.k("bob"), "task.comment.delete", fmt.Sprintf(`{"task":%d,"comment":%d,"request_id":"d2"}`, held, v2))
	refused(held, v1, fmt.Sprintf("revise its newest version, comment %d", v3))
	var count int
	r.must(r.DB.QueryRow("SELECT COUNT(*) FROM task_comments WHERE task_id = ?", held).Scan(&count))
	if count != 5 {
		t.Fatalf("a refusal writes nothing: %d comments", count)
	}
	var of int64
	r.must(r.DB.QueryRow("SELECT revises FROM task_comments WHERE id = ?", revised).Scan(&of))
	if of != asked {
		t.Fatalf("comment %d revises %d", revised, of)
	}
	add("human", `"text":"fine"`)
	if told := r.lastTold(held, "bob"); strings.Contains(told, "--revises") {
		t.Fatalf("an answer that quotes nothing carries no hint: %q", told)
	}
}
