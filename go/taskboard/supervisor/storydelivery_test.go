package supervisor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/gitrun"
)

// A story's sub-task goes out with its brief and the branch it is committed on; another queued task goes out as its title.
func TestRunDeliversAStorysSubTaskWithItsBranch(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	main := func() string { return "main" }
	tid, _ := db.NewTask(r.DB, "story part", r.k("bob"), r.k("alice"), 0, db.DefaultPriority, "", 0, "")
	brief := "Draw the badge. " + strings.Repeat("It sits on the card's corner. ", 20)
	rid, err := db.AddRequest(r.DB, db.NewRequest{Requester: r.k("alice"), Target: r.k("bob"), Body: brief, Kind: "task", State: "withdrawn"})
	r.must(err)
	r.must(db.LinkRequest(r.DB, tid, rid))
	_, err = db.AddEvent(r.DB, r.k("alice"), "task_new", db.KV{K: "task_id", V: tid}, db.KV{K: "draft", V: true})
	r.must(err)
	db.SetTaskQueued(r.DB, tid, r.k("human"))
	row, _ := db.GetTask(r.DB, tid)
	_, err = r.QueueDeliver(r.DB, tid, r.k("human"), true, row)
	r.must(err)
	sent, _ := db.LiveDelivery(r.DB, tid, r.k("bob"))
	if sent == nil {
		t.Fatal("not delivered")
	}
	if want := "Commit on branch lead-T1 (made from origin/main; if it exists, carry on from it).\n\n" + strings.TrimSpace(brief); sent.Body != want {
		t.Fatalf("%q", sent.Body)
	}
	if got := tellText(r.DB, sent, 1, nil, notParked, nil, "", ""); !strings.Contains(got, "Commit on branch lead-T1 ") {
		t.Fatalf("the branch was cut off the typed delivery: %q", got)
	}

	// a story's sub-task with no brief goes out as its title and its branch, now its new assignee's
	bare, _ := db.NewTask(r.DB, "bare part", r.k("bob"), r.k("alice"), 0, db.DefaultPriority, "", 0, "")
	_, err = db.AddEvent(r.DB, r.k("alice"), "task_new", db.KV{K: "task_id", V: bare}, db.KV{K: "draft", V: true})
	r.must(err)
	_, err = r.DB.Exec("UPDATE tasks SET owner = ? WHERE id = ?", r.k("alice"), bare)
	r.must(err)
	row, _ = db.GetTask(r.DB, bare)
	branch := fmt.Sprintf("lead-T%d", bare) // alice leads its workspace, and its agent is named lead
	if body := queuedBody(r.DB, row, main); body != "Commit on branch "+branch+" (made from origin/main; if it exists, carry on from it).\n\nbare part" {
		t.Fatalf("%q", body)
	}

	// the branch named is the default branch of the agent's repository: main for an agent with none on record, master in a master repository
	if got := r.landsOn(r.DB, r.k("alice")); got != "main" {
		t.Fatalf("no repository on record: %q", got)
	}
	repo := t.TempDir()
	for _, args := range [][]string{{"init", "-q", "-b", "master"}, {"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "x"}} {
		if g := gitrun.Run(repo, args...); g.RC != 0 {
			t.Fatalf("git %v: %+v", args, g)
		}
	}
	teamtest.Set(t, r.home, "alice", "repo", repo)
	if body := queuedBody(r.DB, row, func() string { return r.landsOn(r.DB, r.k("alice")) }); body != "Commit on branch "+branch+" (made from origin/master; if it exists, carry on from it).\n\nbare part" {
		t.Fatalf("in a master repository: %q", body)
	}

	// a task not opened as a draft goes out as its title
	plain, _ := db.NewTask(r.DB, "plain", r.k("bob"), r.k("alice"), 0, db.DefaultPriority, "", 0, "")
	row, _ = db.GetTask(r.DB, plain)
	if body := queuedBody(r.DB, row, main); body != "plain" {
		t.Fatalf("%q", body)
	}
}
