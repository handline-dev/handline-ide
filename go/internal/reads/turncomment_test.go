package reads

import (
	"encoding/json"
	"fmt"
	"testing"
)

// A turn handed over with a comment reads as that comment: its ask is the comment's text as it reads now, comment names it, and the
// timeline's push row carries the same comment.
func TestATurnReadsTheCommentItWasHandedOverWith(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'pick', 'amy', 'amy', 1, 'amy')")
	run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(7, 1, 'amy', 'A or B? I recommend A', 10)")
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since, comment) VALUES(1, 1, 'p1', '', 'amy', 10, 7)")
	run(t, e, `INSERT INTO events(id, ts, agent, kind, payload) VALUES(1, 10, 'amy', 'task_turn_push', '{"task_id":1,"to":"p1","ask":"","comment":7}')`)
	got, err := e.taskGet(nil, map[string]any{"task": json.Number("1")})
	if err != nil {
		t.Fatal(err)
	}
	task := got.(map[string]any)
	turn := task["turns"].([]any)[0].(map[string]any)
	if turn["ask"] != "A or B? I recommend A" || turn["comment"] != int64(7) {
		t.Fatalf("%v", turn)
	}
	var push map[string]any
	for _, r := range task["timeline"].([]any) {
		if row := r.(map[string]any); row["kind"] == "turn" {
			push = row
		}
	}
	if push == nil || push["turn"] != "push" || push["comment"] != int64(7) {
		t.Fatalf("the push row: %v", push)
	}
}

// An agent's unread comment that opens with the founder is a note row on whatever task: listed in answer, counted in notes and not in answer, gone once the
// founder reads the task. A comment that only mentions the founder later is no note.
func TestAnUnreadCommentToTheFounderIsANoteNotTheirTurn(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(2, 'ship', 'amy', 'lead', 1, 'lead'), (3, 'other', 'amy', 'lead', 1, 'lead')")
	run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES"+
		"(8, 2, 'amy', '<@p1> shipped to beta', 20), (9, 3, 'amy', 'told <@p1> already', 21)")
	pending := func() map[string]any {
		t.Helper()
		got, err := e.requestsPending(nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		return got.(map[string]any)
	}
	p := pending()
	answer := p["answer"].([]map[string]any)
	if len(answer) != 1 || answer[0]["kind"] != "note" || answer[0]["task"] != int64(2) || answer[0]["id"] != "8" || answer[0]["agent"] != "amy" ||
		answer[0]["ask"] != "shipped to beta" || answer[0]["source"] != "comment" {
		t.Fatalf("%v", answer)
	}
	if turn, notes := turnAndNotes(p); turn != 0 || notes != 1 {
		t.Fatalf("a note is not the founder's turn: %d, %d", turn, notes)
	}
	run(t, e, "INSERT INTO cursors(name, row_id, updated) VALUES('task_seen:p1:2', 8, 1)")
	if p := pending(); len(p["answer"].([]map[string]any)) != 0 {
		t.Fatalf("read, the note is gone: %v", p)
	}
}

// A note the founder saw as a card in its author's chat is read: the chat seen up to a message at or after the comment.
func TestANoteSeenInItsAuthorsChatIsRead(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(2, 'ship', 'amy', 'lead', 1, 'lead')")
	run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(8, 2, 'amy', '<@p1> shipped to beta', 20)")
	run(t, e, "INSERT INTO requests(id, ts, requester, target, body, state, kind) VALUES(30, 10, 'amy', 'human', 'before', 'landed', 'say'), "+
		"(31, 25, 'amy', 'human', 'after', 'landed', 'say')")
	notes := func() int { _, n := turnAndNotes(pending(t, e)); return n }
	run(t, e, "INSERT INTO cursors(name, row_id, updated) VALUES('for_you_seen:p1:amy', 30, 1)")
	if n := notes(); n != 1 {
		t.Fatalf("the chat seen only before the comment: %v", n)
	}
	run(t, e, "UPDATE cursors SET row_id = 31 WHERE name = 'for_you_seen:p1:amy'")
	if n := notes(); n != 0 {
		t.Fatalf("the chat seen past the comment: %v", n)
	}
}

// The founder's part in a task is a task_comment card in the chat it concerns: the turn put on them in the chat of the agent below, their
// comment that gave it back in the chat of the agent it went back to, a comment to the founder in its author's. Each reads the comment as it is now.
// A comment to the founder that a turn on the founder hangs on is one card, the turn's, and a question asked again is a turn card too.
func TestTheFoundersTurnTheirAnswerAndANoteAreCardsInTheAgentsChat(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'pick', 'amy', 'amy', 1, 'amy')")
	run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES"+
		"(7, 1, 'amy', 'A or B?', 10), (8, 1, 'p1', 'A', 20), (9, 1, 'amy', '<@p1> A is in', 30), (10, 1, 'amy', 'plain', 40), (11, 1, 'amy', '<@p1> C or D?', 50)")
	run(t, e, `INSERT INTO events(id, ts, agent, kind, payload) VALUES`+
		`(1, 10, 'amy', 'task_turn_push', '{"task_id":1,"to":"p1","ask":"","comment":7}'), `+
		`(2, 20, 'p1', 'task_turn_pop', '{"task_id":1,"agent":"p1","outcome":"pass","note":"A","to":"amy","comment":8}'), `+
		`(3, 30, 'amy', 'comment_add', '{"task_id":1,"comment":9,"now":"<@p1> A is in"}'), `+
		`(4, 40, 'amy', 'comment_add', '{"task_id":1,"comment":10,"now":"plain"}'), `+
		`(5, 50, 'amy', 'comment_add', '{"task_id":1,"comment":11,"now":"<@p1> C or D?"}'), `+
		`(6, 50, 'amy', 'task_turn_ask', '{"task_id":1,"agent":"p1","from":"A or B?","ask":"<@p1> C or D?","comment":11}')`)
	run(t, e, "UPDATE task_comments SET body = 'A or B? I recommend A' WHERE id = 7")
	items, err := e.transcriptItems("amy", nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range items {
		if it["kind"] == "task_comment" {
			c := it["task_comment"].(map[string]any)
			got = append(got, fmt.Sprintf("%s %v %s %q", c["kind"], c["comment"], c["who"], c["text"]))
		}
	}
	want := `[turn 7 amy "A or B? I recommend A" answer 8 p1 "A" note 9 amy "<@p1> A is in" note 11 amy "<@p1> C or D?"]`
	if fmt.Sprint(got) != want {
		t.Fatalf("got  %v\nwant %v", got, want)
	}
	for id := int64(1); id <= 3; id++ {
		if _, agent, ok, err := e.TaskEventItem(id); err != nil || !ok || agent != "amy" {
			t.Fatalf("event %d goes live to %q %v %v", id, agent, ok, err)
		}
	}
	if _, _, ok, _ := e.TaskEventItem(5); !ok {
		t.Fatal("a comment to the founder goes live as its line")
	}
	if _, _, ok, _ := e.TaskEventItem(6); ok {
		t.Fatal("the turn put with that comment does not draw it again")
	}
	if items, _ := e.transcriptItems("bob", nil); len(items) != 0 {
		t.Fatalf("not bob's: %v", items)
	}
}

// A person's turn holding an agent's done reads as finish with the done's words, and one holding a handoff as handoff with its note.
func TestAHeldTurnReadsAsWhatItsPassDoes(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'a', 'amy', 'amy', 1, 'amy'), (2, 'b', 'amy', 'amy', 1, 'amy'), "+
		"(3, 'c', 'amy', 'amy', 1, 'amy')")
	run(t, e, `INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since, on_pass, evidence, pass_to) VALUES`+
		`(1, 1, 'p1', '', 'amy', 10, 'finish', '{"Sha":"abc1234","Full":"abc1234deadbeef"}', NULL), `+
		`(2, 1, 'p1', '', 'amy', 10, 'finish', '{"Words":"no code to land"}', NULL), `+
		`(3, 1, 'p1', '', 'amy', 10, 'handoff', 'branch is ready', 'bob')`)
	for tid, want := range map[string][2]string{"1": {"finish", "abc1234"}, "2": {"finish", "no code to land"}, "3": {"handoff", "branch is ready"}} {
		got, err := e.taskGet(nil, map[string]any{"task": json.Number(tid)})
		if err != nil {
			t.Fatal(err)
		}
		turn := got.(map[string]any)["turns"].([]any)[0].(map[string]any)
		if turn["on_pass"] != want[0] || turn["evidence"] != want[1] {
			t.Fatalf("T%s: on_pass %v, evidence %v", tid, turn["on_pass"], turn["evidence"])
		}
	}
}

// A person's turn given back is the row of the person who answered it, whoever's turn it was; one an agent took back, or an agent's own, names whose it was.
func TestATurnGivenBackNamesThePersonWhoAnswered(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'pick', 'a1', 'p2', 1, 'p2')")
	run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES`+
		`(10, 'p3', 'task_turn_pop', '{"task_id":1,"agent":"p2","outcome":"pass","to":"a1"}'), `+
		`(20, 'p2', 'task_turn_pop', '{"task_id":1,"agent":"p2","outcome":"pass","to":"a1"}'), `+
		`(30, 'a1', 'task_turn_pop', '{"task_id":1,"agent":"p2","outcome":"pass","to":"a1"}'), `+
		`(40, 'p1', 'task_turn_pop', '{"task_id":1,"agent":"a2","outcome":"pass","to":"a1"}')`)
	got, err := e.taskGet(nil, map[string]any{"task": json.Number("1")})
	if err != nil {
		t.Fatal(err)
	}
	var who []any
	for _, r := range got.(map[string]any)["timeline"].([]any) {
		who = append(who, r.(map[string]any)["who"])
	}
	if want := "[p3 → a1 p2 → a1 p2 → a1 a2 → a1]"; fmt.Sprint(who) != want {
		t.Fatalf("got %v, want %s", who, want)
	}
}
