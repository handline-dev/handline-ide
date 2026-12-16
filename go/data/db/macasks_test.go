package db

import (
	"database/sql"
	"testing"
)

// holds is SetCurrentTask's set: the agent holds the task.
const holds = true

func TestAMacAskKeepsItsTaskAndWritesEachAnswerInTheChatOnceAndForGood(t *testing.T) {
	q := open(t)
	d := q.(*sql.DB)
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(7, 'a', 'a1', 'amy', 1), (8, 'b', 'a1', 'amy', 1)"); err != nil {
		t.Fatal(err)
	}
	if err := SetCurrentTask(q, "a1", 7, holds); err != nil {
		t.Fatal(err)
	}
	a := MacAsk{Node: "n1", Ref: "1.1", Agent: "a1", Command: "find /", Since: 900,
		Items: []MacAskItem{{Msg: "1.1", Service: "s", Name: "Desktop folder", State: "waiting", At: 900}}}
	if err := KeepMacAsk(d, a); err != nil {
		t.Fatal(err)
	}
	if err := SetCurrentTask(q, "a1", 8, holds); err != nil {
		t.Fatal(err)
	}
	a.Ended = true
	a.Items[0].State, a.Items[0].At = "denied", 950
	for range 2 {
		if err := KeepMacAsk(d, a); err != nil {
			t.Fatal(err)
		}
	}
	a.Items[0].State = "waiting" // an older copy told late
	if err := KeepMacAsk(d, a); err != nil {
		t.Fatal(err)
	}
	var task, ended, n int64
	var state string
	if err := d.QueryRow("SELECT task_id, ended, (SELECT state FROM macos_ask_items), (SELECT COUNT(*) FROM events WHERE kind = ? AND agent = 'a1') FROM macos_asks",
		MacAskAnswered).Scan(&task, &ended, &state, &n); err != nil {
		t.Fatal(err)
	}
	if task != 7 || ended != 1 || state != "denied" || n != 1 {
		t.Fatalf("task %d ended %d state %s events %d", task, ended, state, n)
	}
}
