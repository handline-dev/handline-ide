package db

import (
	"strings"
	"testing"
)

// withScreen and noScreen say whether the change read has screen work.
const withScreen, noScreen = true, false

// A finish is Ready when its task was opened as a draft (a story's sub-task) or its change has screen work, until an OK holds for it.
func TestReadyDueForADraftOrScreenWorkUntilAnOK(t *testing.T) {
	q := open(t)
	for _, id := range []int64{3, 5, 6} {
		if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(?, 't', 'a1', 'a1', 1)", id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := AddEvent(q, "a1", "task_new", KV{"task_id", 6}, KV{"draft", true}); err != nil {
		t.Fatal(err)
	}
	for tid, want := range map[int64]bool{3: false, 5: false, 6: true} {
		if got, err := ReadyDue(q, tid, noScreen, ""); err != nil || got != want {
			t.Errorf("T%d Ready due: %v, want %v (%v)", tid, got, want, err)
		}
	}
	if err := AddVerdict(q, 6, "p1", VerdictOK, 0); err != nil {
		t.Fatal(err)
	}
	if due, _ := ReadyDue(q, 6, noScreen, ""); due {
		t.Error("an OK task is Ready due again")
	}
	if err := AddVerdict(q, 3, "p1", VerdictOK, 0); err != nil {
		t.Fatal(err)
	}
	// Screen work is due whoever asked for it; an OK holds only for the change it was given for.
	if due, _ := ReadyDue(q, 5, withScreen, "c1"); !due {
		t.Error("an agent's own screen change is not due")
	}
	if err := AddVerdict(q, 5, AutoVerdictBy, VerdictOK, 0, KV{"content", "c1"}, KV{"tip", "s1"}); err != nil {
		t.Fatal(err)
	}
	for content, want := range map[string]bool{"c1": false, "c2": true, "": false} {
		if due, _ := ReadyDue(q, 5, withScreen, content); due != want {
			t.Errorf("after an OK of c1, %q due %v, want %v", content, due, want)
		}
	}
	if due, _ := ReadyDue(q, 3, withScreen, "c1"); !due {
		t.Error("an OK given for no change read covers a change read later")
	}
	// The founder's Send back makes the next finish his whatever its work; after his OK the normal rule is back.
	if err := AddVerdict(q, 5, "p1", VerdictRedo, 0); err != nil {
		t.Fatal(err)
	}
	if due, err := ReadyDue(q, 5, noScreen, "c3"); err != nil || !due {
		t.Errorf("a non-screen finish after a Send back: due %v (%v)", due, err)
	}
	if err := AddVerdict(q, 5, "p1", VerdictOK, 0, KV{"content", "c3"}); err != nil {
		t.Fatal(err)
	}
	if due, _ := ReadyDue(q, 5, noScreen, "c4"); due {
		t.Error("after his OK, a non-screen change of an agent's own task is due")
	}
}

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
