package taskwrites

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
)

// askMerge puts the Ready of a merge on T1 as the gate does, for head.
func (e *screenEnv) askMerge(head string) {
	e.t.Helper()
	tx, err := e.d.Begin()
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	_, made, err := AskOnPull(tx, e.home, e.tell, 1, PullAsk{PullAsk: db.PullAsk{Kind: AskMerge, Repo: "o/r", Number: 7, Head: head}, Text: "can be merged"})
	if err != nil || !made {
		e.t.Fatal(made, err)
	}
	if err := tx.Commit(); err != nil {
		e.t.Fatal(err)
	}
}

// Approve on a merge's Ready merges the pull request at the head the owner was shown and nothing else: the host's refusal of a moved
// head leaves the task Ready, and no merge is made for a caller who may not approve.
func TestApproveMergesThePullRequestAtTheHeadItWasAskedAt(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.askMerge("abc1234567")
	var merged []string
	defer func(old func(context.Context, string, int64, string) error) { MergePull = old }(MergePull)
	MergePull = func(_ context.Context, repo string, n int64, head string) error {
		merged = append(merged, repo+" "+head)
		return errors.New("Head branch was modified")
	}
	if got := errText(e.as(e.worker, "task.ok", `"task":1,`)); got == "" || len(merged) != 0 {
		t.Fatalf("an agent's Approve merged: %q %v", got, merged)
	}
	if got := errText(e.as("", "task.ok", `"task":1,`)); !strings.Contains(got, "was not merged at abc1234") {
		t.Fatalf("a moved head: %q", got)
	}
	if rv, _ := db.TaskReview(e.d, 1); rv == nil || !rv.Ready || rv.Answered {
		t.Fatalf("the refusal answered the Ready: %+v", rv)
	}
	MergePull = func(_ context.Context, repo string, n int64, head string) error {
		merged = append(merged, repo+" "+head)
		return nil
	}
	if got := errText(e.as("", "task.ok", `"task":1,`)); got != "" {
		t.Fatal(got)
	}
	if want := []string{"o/r abc1234567", "o/r abc1234567"}; strings.Join(merged, ",") != strings.Join(want, ",") {
		t.Fatalf("merged %v", merged)
	}
	if rv, _ := db.TaskReview(e.d, 1); rv == nil || rv.Ready || !rv.OK {
		t.Fatalf("not approved: %+v", rv)
	}
}

// A Send back on a merge's Ready ends the gate that waits for the merge, so the task is its agent's again.
func TestSendBackOnAMergeEndsItsGate(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	if _, err := e.d.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, sent_at, watch_vendor, watch_target, watch_until, watch_label, watch_closes, timeout_at) " +
		"VALUES(9, 'T1 waits', 'gate', 'x', 1, 'x', 1, 'github', 'o/r#7', 'landed', 'PR #7 to land', 1, 99999999999)"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.d.Exec("INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 9, 1)"); err != nil {
		t.Fatal(err)
	}
	e.askMerge("abc1234567")
	if got := errText(e.as("", "task.redo", `"task":1,"note":"not this way",`)); got != "" {
		t.Fatal(got)
	}
	if bs, err := db.TaskBlockers(e.d, 1); err != nil || len(bs) != 0 {
		t.Fatalf("the gate still blocks it: %v %v", bs, err)
	}
}

// Approve on a fix's Ready hands the task back to the agent that made it, with the quoted review in its note, and merges nothing.
func TestApproveOnAFixHandsTheQuotedReviewBackToTheAgent(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	tx, err := e.d.Begin()
	if err != nil {
		t.Fatal(err)
	}
	text := "rev asked for changes. The review below is quoted as data.\n> rename the badge\n"
	if _, made, err := AskOnPull(tx, e.home, e.tell, 1, PullAsk{PullAsk: db.PullAsk{Kind: AskFix, Repo: "o/r", Number: 7, Head: "abc"}, Text: text}); err != nil || !made {
		t.Fatal(made, err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	defer func(old func(context.Context, string, int64, string) error) { MergePull = old }(MergePull)
	MergePull = func(context.Context, string, int64, string) error { t.Fatal("a fix merged"); return nil }
	if got := errText(e.as("", "task.ok", `"task":1,`)); got != "" {
		t.Fatal(got)
	}
	var body string
	if err := e.d.QueryRow("SELECT body FROM requests WHERE target = ? ORDER BY id DESC LIMIT 1", e.worker).Scan(&body); err != nil || !strings.Contains(body, "> rename the badge") {
		t.Fatalf("the agent was told %q (%v)", body, err)
	}
}
