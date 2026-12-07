package reads

import (
	"encoding/json"
	"testing"
)

// A comment's revises reads back on the comment that revises, and is absent on the others.
func TestACommentReadsTheCommentItRevises(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'pick', 'amy', 'amy', 1, 'amy')")
	run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(7, 1, 'amy', 'I recommend A', 10)")
	run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at, revises) VALUES(8, 1, 'amy', 'I recommend B', 20, 7)")
	got, err := e.taskGet(nil, map[string]any{"task": json.Number("1")})
	if err != nil {
		t.Fatal(err)
	}
	comments := got.(map[string]any)["comments"].([]any)
	first, second := comments[0].(map[string]any), comments[1].(map[string]any)
	if _, has := first["revises"]; has || second["revises"] != int64(7) {
		t.Fatalf("%v\n%v", first, second)
	}
}
