package compose

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
)

// A handed-off branch is brought once for a task, tip and machine: the delivery waits while it runs, is let go when it is there, and a
// failed bring is tried again only on a new link or a new tip.
func TestAHandedOffBranchIsBroughtOncePerTipAndLink(t *testing.T) {
	p, _, _, _ := wired(t)
	var fetches atomic.Int64
	result := make(chan string, 4)
	to := bringTo{name: "Air", link: "link-1", fetch: func(node, repo string, task int64, branch, tip string) (string, bool) {
		fetches.Add(1)
		return <-result, false
	}}
	b := db.TaskBranch{Task: 7, Repo: "/repo", Branch: "work", Tip: "aaaa"}
	key := bringKey{task: b.Task, tip: b.Tip, node: "n1"}
	if why := p.branchBringStatus(key, "Air"); why != "" || fetches.Load() != 0 {
		t.Fatalf("reading an unstarted bring: %q, %d fetches", why, fetches.Load())
	}
	if why := p.bringBranch(to, "a1", "n1", "/copy", b); why == "" {
		t.Fatal("the delivery was not held while the branch is brought")
	}
	waitFor(t, func() bool { return fetches.Load() == 1 })
	if why := p.branchBringStatus(key, "Air"); why == "" || fetches.Load() != 1 {
		t.Fatalf("reading a running bring: %q, %d fetches", why, fetches.Load())
	}
	if why := p.bringBranch(to, "a1", "n1", "/copy", b); why == "" || fetches.Load() != 1 {
		t.Fatalf("a second check started another bring or let the task go: %q, %d fetches", why, fetches.Load())
	}
	result <- "waiting for a direct link"
	waitFor(t, func() bool { return p.bringBranch(to, "a1", "n1", "/copy", b) == "waiting for a direct link" })
	if why := p.branchBringStatus(key, "Air"); why != "waiting for a direct link" {
		t.Fatalf("reading a failed bring: %q", why)
	}
	if fetches.Load() != 1 {
		t.Fatalf("a failed bring was tried again on the same link: %d", fetches.Load())
	}
	to.link = "link-2"
	if why := p.bringBranch(to, "a1", "n1", "/copy", b); why == "" {
		t.Fatal("a new link did not start the bring again")
	}
	result <- ""
	waitFor(t, func() bool { return p.bringBranch(to, "a1", "n1", "/copy", b) == "" })
	amended := b
	amended.Tip = "bbbb"
	if why := p.bringBranch(to, "a1", "n1", "/copy", amended); why == "" {
		t.Fatal("an amended branch handed on again was not brought again")
	}
	result <- ""
}

func TestClosedThenReopenedTaskBringsItsBranchAgain(t *testing.T) {
	p, _, _, _ := wired(t)
	if p.reopenGeneration(7, 4) != 4 || p.reopenGeneration(7, 0) != 4 {
		t.Fatal("pruning a reopen event restored an older cache generation")
	}
	var fetches atomic.Int64
	to := bringTo{name: "Air", link: "link", fetch: func(string, string, int64, string, string) (string, bool) {
		fetches.Add(1)
		return "", false
	}}
	branch := db.TaskBranch{Task: 7, Branch: "work", Tip: "aaaa"}
	p.bringBranch(to, "a1", "n1", "/copy", branch)
	waitFor(t, func() bool { return p.bringBranch(to, "a1", "n1", "/copy", branch) == "" })
	to.reopened = 1 // the reopen reached delivery before the closed answer cleared its old cache
	p.bringBranch(to, "a1", "n1", "/copy", branch)
	waitFor(t, func() bool { return fetches.Load() == 2 })
	waitFor(t, func() bool { return p.bringBranch(to, "a1", "n1", "/copy", branch) == "" })
	p.forgetBranchBrings(7)
	p.bringBranch(to, "a1", "n1", "/copy", branch)
	waitFor(t, func() bool { return fetches.Load() == 3 })
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	until := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(until) {
			t.Fatal("not reached in time")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// A branch left as it was on the runner (it holds commits of its own) is said on the task, with the tip to use.
func TestABranchLeftOnTheRunnerIsSaidOnTheTask(t *testing.T) {
	p, _, _, _ := wired(t)
	if _, err := p.db.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(7, 'work', 'a1', 'p1', 1)"); err != nil {
		t.Fatal(err)
	}
	to := bringTo{name: "Air", link: "l", fetch: func(string, string, int64, string, string) (string, bool) { return "", true }}
	b := db.TaskBranch{Task: 7, Repo: "/repo", Branch: "work", Tip: "abc123"}
	p.bringBranch(to, "a1", "n1", "/copy", b)
	waitFor(t, func() bool {
		var n int
		return p.db.QueryRow("SELECT COUNT(*) FROM task_comments WHERE task_id = 7 AND body LIKE '%use the tip abc123%'").Scan(&n) == nil && n == 1
	})
}
