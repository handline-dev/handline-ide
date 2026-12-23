package store

import (
	"testing"

	"github.com/handline/handline/go/kit/sqltext"
)

// A response filed under two accounts keeps one row, the one with a task, else the first; then a second account's row for it conflicts.
func TestATokenCallIsOneRowPerResponse(t *testing.T) {
	db := atVersion(t, 163)
	const cols = "INSERT INTO token_calls(account, session, req, ts, model, cwd, inp, cc, cr, out, thinking, task_id) VALUES "
	for _, q := range []sqltext.SQL{
		cols + "('a', 's', 'r1', 1, 'm', '', 1, 0, 0, 0, 0, NULL), ('b', 's', 'r1', 1, 'm', '', 1, 0, 0, 0, 0, 7), " +
			"('a', 's', 'r2', 2, 'm', '', 1, 0, 0, 0, 0, NULL), ('b', 's', 'r2', 2, 'm', '', 1, 0, 0, 0, 0, NULL), " +
			"('a', 's', 'r3', 3, 'm', '', 1, 0, 0, 0, 0, NULL)",
		step(t, "token_calls_one_per_response"),
	} {
		if _, err := db.Exec(string(q)); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	var got string
	db.QueryRow("SELECT group_concat(req || '=' || account, ',') FROM (SELECT * FROM token_calls ORDER BY req)").Scan(&got)
	if got != "r1=b,r2=a,r3=a" {
		t.Fatalf("%s", got)
	}
	if _, err := db.Exec(cols + "('c', 's', 'r3', 3, 'm', '', 1, 0, 0, 0, 0, NULL)"); err == nil {
		t.Fatal("a second account's row for one response was taken")
	}
}
