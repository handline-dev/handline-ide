package db

import (
	"strings"
	"testing"
)

// A Ready carries the founder's own words of the request its task serves: the brief he wrote and his comments on its tasks, nobody else's.
func TestRequestWordsAreTheFoundersOwnOnTheRequestTree(t *testing.T) {
	q := open(t)
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, request, parent_task) VALUES(1, 't', 'a1', 'p1', 1, 1, NULL), " +
		"(2, 't', 'a2', 'a1', 1, 1, 1), (3, 't', 'a2', 'a2', 1, NULL, NULL)"); err != nil {
		t.Fatal(err)
	}
	brief, err := AddRequest(q, NewRequest{Requester: "p1", Target: "a1", Body: "make the badge red", Kind: "task"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO task_requests(task_id, request_id) VALUES(1, ?)", brief); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][2]any{{2, "p1"}, {2, "a1"}, {3, "p1"}} {
		if _, err := AddComment(q, int64(c[0].(int)), c[1].(string), c[1].(string)+" says"); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := RequestWords(q, 2); err != nil || got != "make the badge red\n\np1 says" {
		t.Fatalf("%q %v", got, err)
	}
	if got, err := RequestWords(q, 3); err != nil || got != "" {
		t.Fatalf("a task of no request: %q %v", got, err)
	}
}

// A text the founder's words already hold (the brief copied as his comment, the same OK on two tasks) is taken once, the first kept.
func TestRequestWordsTakeEachTextOnce(t *testing.T) {
	q := open(t)
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, request, parent_task) VALUES(1, 't', 'a1', 'p1', 1, 1, NULL), " +
		"(2, 't', 'a2', 'a1', 1, 1, 1)"); err != nil {
		t.Fatal(err)
	}
	brief, err := AddRequest(q, NewRequest{Requester: "p1", Target: "a1", Body: "make the badge red", Kind: "task"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO task_requests(task_id, request_id) VALUES(1, ?)", brief); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		task int64
		body string
	}{{1, "make the badge red\n"}, {1, "OK"}, {2, "make it darker"}, {2, " OK"}} {
		if _, err := AddComment(q, c.task, "p1", c.body); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := RequestWords(q, 2); err != nil || got != "make the badge red\n\nOK\n\nmake it darker" {
		t.Fatalf("%q %v", got, err)
	}
	long := strings.Repeat("x", requestWordsMax)
	if _, err := AddComment(q, 2, "p1", long); err != nil {
		t.Fatal(err)
	}
	want := "make the badge red\n\nOK\n\nmake it darker\n\n" + long
	if got, err := RequestWords(q, 2); err != nil || got != want[:requestWordsMax]+"…" {
		t.Fatalf("the cut moved: len %d %v", len(got), err)
	}
}

// The newest Ready's request words and fresh-eyes answer are what TaskReview reports; an older Ready's are not.
func TestTaskReviewKeepsTheNewestReadysWordsAndFreshEyes(t *testing.T) {
	q := open(t)
	if err := AddReady(q, 4, "a1", "a8", 10, KV{"request", "old words"}, KV{"fresh_eyes", "old answer"}); err != nil {
		t.Fatal(err)
	}
	if err := AddReady(q, 4, "a1", "a8", 11, KV{"request", "make it short"}, KV{"fresh_eyes", "it is short"}); err != nil {
		t.Fatal(err)
	}
	r, err := TaskReview(q, 4)
	if err != nil || r == nil {
		t.Fatal(r, err)
	}
	if r.Request != "make it short" || r.FreshEyes != "it is short" || r.Comment != 11 {
		t.Errorf("review = %+v", r)
	}
}
