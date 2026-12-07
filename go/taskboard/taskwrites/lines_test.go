package taskwrites

import (
	"fmt"
	"strings"
	"testing"
)

func TestDoneLinesKeepTheirNumbersAndCoversFollowTheParentsLines(t *testing.T) {
	t.Parallel()
	db, _, mk := discardEnvHome(t)
	// T1 is a story; T2 and T3 sit under it; T4 has no parent.
	exec(t, db,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, priority, parent_task) VALUES"+
			"(1, 'story', 'manager', 'gp', 1, 2, NULL), (2, 'one', 'worker', 'manager', 1, 2, 1), (3, 'two', 'other', 'manager', 1, 2, 1),"+
			"(4, 'alone', 'worker', 'manager', 1, 2, NULL)")
	srv := mk("manager", &fakeTeller{})
	n := 0
	edit := func(tid int, params string) map[string]any {
		n++
		return call(t, srv, fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"task.edit","params":{"task":%d,%s"request_id":"e%d"}}`, n, tid, params, n))[0]
	}
	said := func(r map[string]any) string {
		res, _ := r["result"].(map[string]any)
		return fmt.Sprint(res["said"])
	}
	lines := func(tid int) (s string) {
		q := fmt.Sprintf("SELECT COALESCE(group_concat(x, ' '), '') FROM (SELECT n || '=' || COALESCE(text, '-') AS x FROM task_lines WHERE task_id = %d ORDER BY n)", tid)
		if err := db.QueryRow(q).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	covers := func(tid int) string {
		return fmt.Sprint(count(t, db, fmt.Sprintf("SELECT COALESCE(group_concat(n, ''), 0) FROM (SELECT n FROM task_covers WHERE task_id = %d ORDER BY n)", tid)))
	}
	if r := edit(1, `"lines":[{"text":"a"},{"text":"b"},{"text":" c "}],`); said(r) != "task T1 edited by manager: line 1 added, line 2 added, line 3 added" || lines(1) != "1=a 2=b 3=c" {
		t.Fatalf("three lines numbered in order: %v %s", r, lines(1))
	}
	if r := edit(2, `"covers":[3,1,1],`); said(r) != "task T2 covers lines 1, 3 of T1" || covers(2) != "13" {
		t.Fatalf("covers kept sorted, repeats once: %v", r)
	}
	if r := edit(3, `"covers":[2],`); refusalOf(r) != "" || covers(3) != "2" {
		t.Fatalf("%v", r)
	}
	refusals := []struct {
		tid          int
		params, want string
	}{
		{2, `"covers":[4],`, "refused: T1 has no line 4 - T1's lines: 1. a; 2. b; 3. c"},
		{4, `"covers":[1],`, "refused: a task with no parent covers no line: covers name the lines of the story it sits under"},
		{1, `"lines":[{"n":9,"text":"x"}],`, "refused: T1 has no line 9 - T1's lines: 1. a; 2. b; 3. c"},
		{1, `"lines":[{"text":"x\ny"}],`, "bad_request: a done line is one line: no line break"},
		{1, `"lines":[{"text":"  "}],`, "bad_request: a new line needs its text"},
		{1, `"lines":[{"n":2,"text":"  "}],`, "bad_request: line 2's text is blank: an empty text drops it"},
		{1, `"lines":[{"n":1,"text":"a"}],`, "refused: task T1's lines already read that way - nothing to edit"},
	}
	for _, c := range refusals {
		if got := refusalOf(edit(c.tid, c.params)); got != c.want {
			t.Fatalf("refused T%d %s: %q, want %q", c.tid, c.params, got, c.want)
		}
	}
	if covers(2) != "13" || lines(1) != "1=a 2=b 3=c" {
		t.Fatal("a refused edit leaves lines and covers as they were")
	}
	if r := edit(1, `"lines":[{"n":2,"text":"b2"},{"n":3,"text":""}],`); said(r) != "task T1 edited by manager: line 2 changed, line 3 dropped, and from the covers of T2" {
		t.Fatalf("dropping line 3 names the sub-task that lost it: %v", r)
	}
	if covers(2) != "1" || covers(3) != "2" {
		t.Fatalf("the dropped line leaves T2's cover; T3's stays: %s %s", covers(2), covers(3))
	}
	if r := edit(1, `"lines":[{"text":"d"}],`); said(r) != "task T1 edited by manager: line 4 added" || lines(1) != "1=a 2=b2 3=- 4=d" {
		t.Fatalf("a dropped number is not given again: %v %s", r, lines(1))
	}
	if refusalOf(edit(2, `"covers":[3],`)) != "refused: T1 has no line 3 - T1's lines: 1. a; 2. b2; 4. d" {
		t.Fatal("a dropped line cannot be covered")
	}
	if count(t, db, "SELECT COUNT(*) FROM events WHERE kind = 'edit_task' AND json_extract(payload, '$.task_id') = 2 AND json_extract(payload, '$.covers.old') = '1, 3' AND json_extract(payload, '$.covers.new') = '1'") != 1 {
		t.Fatal("the cover the drop took is kept in T2's history")
	}
	// A move to another parent leaves the old parent's covers behind, and the covers given in the same edit are checked against the new one.
	if r := edit(3, `"parent":4,"covers":[1],`); !strings.HasPrefix(refusalOf(r), "refused: T4 has no line 1 - T4 has no done lines") {
		t.Fatalf("covers are checked after the move: %v", r)
	}
	if r := edit(3, `"no_parent":true,`); said(r) != "task T3 moved from under T1 to the top, leaving its line 2 of T1" || covers(3) != "0" {
		t.Fatalf("a move leaves the covers of the parent it left: %v", r)
	}
	if r := edit(2, `"covers":[],`); said(r) != "task T2 covers no line of T1" || covers(2) != "0" {
		t.Fatalf("an empty list clears the covers: %v", r)
	}
}

func TestNewTakesItsLinesAndCoversItsParentsLines(t *testing.T) {
	t.Parallel()
	db, mk := discardEnv(t)
	exec(t, db, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'other story', 'manager', 'gp', 1)")
	srv := mk("manager", &fakeTeller{})
	n := 0
	open := func(params string) map[string]any {
		n++
		return call(t, srv, fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"task.new","params":{"owner":"worker","title":"t%d","body":"b","draft":true,%s"request_id":"n%d"}}`, n, n, params, n))[0]
	}
	if r := open(`"lines":[{"text":"shows A"},{"text":"shows B"}],`); refusalOf(r) != "" {
		t.Fatal(r)
	}
	if count(t, db, "SELECT COUNT(*) FROM task_lines WHERE task_id = 2 AND ((n = 1 AND text = 'shows A') OR (n = 2 AND text = 'shows B'))") != 2 {
		t.Fatal("the story's lines are numbered in order")
	}
	if r := open(`"parent":2,"covers":[2],`); refusalOf(r) != "" || count(t, db, "SELECT COUNT(*) FROM task_covers WHERE task_id = 3 AND line_task = 2 AND n = 2") != 1 {
		t.Fatalf("the sub-task covers line 2: %v", r)
	}
	if count(t, db, "SELECT COUNT(*) FROM events WHERE kind = 'task_new' AND json_extract(payload, '$.task_id') = 3 AND json_extract(payload, '$.covers') = '2'") != 1 {
		t.Fatal("task_new keeps the covers")
	}
	for params, want := range map[string]string{
		`"parent":2,"covers":[3],`:       "refused: T2 has no line 3 - T2's lines: 1. shows A; 2. shows B",
		`"parent":1,"covers":[1],`:       "refused: T1 has no line 1 - T1 has no done lines",
		`"no_parent":true,"covers":[1],`: "refused: a task with no parent covers no line: covers name the lines of the story it sits under",
		`"lines":[{"n":1,"text":"x"}],`:  "bad_request: a new task's lines are numbered in order: give each line's text only",
	} {
		if got := refusalOf(open(params)); got != want {
			t.Errorf("%s: %q, want %q", params, got, want)
		}
	}
	if count(t, db, "SELECT COUNT(*) FROM tasks") != 3 {
		t.Fatal("a refused cover opens no task")
	}
}
