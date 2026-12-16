package reads

import (
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
)

// A lead's batch discard is one card in its own chat, listing each task with its title and reason; the tasks' own discards are not
// shown there again.
func TestABatchDiscardIsOneCardInItsAuthorsChat(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "lead", "")
	addAgent(t, e, "one", "") // not w1, which reads as a workspace's key
	lead, w1 := teamtest.Key(t, e.Home, "lead"), teamtest.Key(t, e.Home, "one")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'first', '"+w1+"', '"+lead+"', 1), (2, 'mine', '"+lead+"', '"+lead+"', 1)")
	run(t, e, `INSERT INTO events(id, ts, agent, kind, payload) VALUES`+
		`(10, 100, '`+lead+`', 'discard_task', '{"task_id": 1, "reason": "merged", "batch": "b1"}'), `+
		`(11, 100, '`+lead+`', 'discard_task', '{"task_id": 2, "reason": "moot", "batch": "b1"}'), `+
		`(12, 100, '`+lead+`', 'discard_batch', '{"batch": "b1", "tasks": [{"task_id": 1, "title": "first", "reason": "merged", "withdrew": [5]}, `+
		`{"task_id": 2, "title": "mine", "reason": "moot", "withdrew": []}]}')`)

	_, items := chatOf(t, e, lead)
	if len(items) != 1 || items[0]["kind"] != "task_batch" {
		t.Fatalf("one card and no single discard in the lead's chat: %v", items)
	}
	card := items[0]["task_batch"].(map[string]any)
	tasks := card["tasks"].([]any)
	if card["who"] != lead || len(tasks) != 2 || tasks[0].(map[string]any)["title"] != "first" || tasks[1].(map[string]any)["reason"] != "moot" {
		t.Fatalf("each task with its title and reason: %v", card)
	}
}
