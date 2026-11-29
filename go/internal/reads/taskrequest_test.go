package reads

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// Task.request reads back on the row; tasks.list request=N is N's tree, ended tasks too.
func TestTheTasksThatServeARequestAreItsTree(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	now := time.Now().Unix()
	at := func(n int64) string { return itoa(now - n) }
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, parent_task, created_at, request, done_evidence, done_at) VALUES"+
		"(1, 'made from a message', 'lead', 'lead', NULL, "+at(500)+", 1, NULL, NULL), "+
		"(2, 'build', 'dev', 'lead', 1, "+at(400)+", 1, 'built', "+at(300)+"), "+
		"(3, 'audit', 'auditor', 'dev', NULL, "+at(350)+", 1, NULL, NULL), "+
		"(4, 'ops', 'dev', 'dev', NULL, "+at(200)+", NULL, NULL, NULL), "+
		"(5, 'made before the field', 'dev', 'lead', 2, "+at(390)+", NULL, NULL, NULL), "+
		"(6, 'under the audit', 'dev', 'auditor', 3, "+at(340)+", NULL, NULL, NULL)")
	got, err := e.tasksList(asFounder, map[string]any{"request": json.Number("1")})
	if err != nil {
		t.Fatal(err)
	}
	var ids, reqs []string
	for _, it := range got.(map[string]any)["items"].([]any) {
		row := it.(map[string]any)
		ids = append(ids, fmt.Sprint(row["id"]))
		reqs = append(reqs, fmt.Sprint(row["request"]))
	}
	if fmt.Sprint(ids) != "[6 5 3 2 1]" || fmt.Sprint(reqs) != "[<nil> <nil> 1 1 1]" {
		t.Errorf("request 1's tree: %v, requests %v", ids, reqs)
	}
}
