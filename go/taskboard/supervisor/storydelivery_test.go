package supervisor

import (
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
	main := func(string) (string, string) { return "main", "" }
	none := func(string) bool { return false }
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
	if want := "Commit on branch lead-story-part (made from origin/main; if it exists, carry on from it).\n\n" + strings.TrimSpace(brief); sent.Body != want {
		t.Fatalf("%q", sent.Body)
	}
	if got := tellText(r.DB, sent, 1, nil, notParked, nil, "", ""); !strings.Contains(got, "Commit on branch lead-story-part ") {
		t.Fatalf("the branch was cut off the typed delivery: %q", got)
	}

	// a story's sub-task with no brief goes out as its title and its branch, now its new assignee's
	bare, _ := db.NewTask(r.DB, "bare part", r.k("bob"), r.k("alice"), 0, db.DefaultPriority, "", 0, "")
	_, err = db.AddEvent(r.DB, r.k("alice"), "task_new", db.KV{K: "task_id", V: bare}, db.KV{K: "draft", V: true})
	r.must(err)
	_, err = r.DB.Exec("UPDATE tasks SET owner = ? WHERE id = ?", r.k("alice"), bare)
	r.must(err)
	row, _ = db.GetTask(r.DB, bare)
	branch := "lead-bare-part" // alice leads its workspace, and its agent is named lead
	if body := queuedBody(r.DB, row, main, none); body != "Commit on branch "+branch+" (made from origin/main; if it exists, carry on from it).\n\nbare part" {
		t.Fatalf("%q", body)
	}

	// the branch named is the default branch of the agent's repository: main for an agent with none on record, master in a master repository
	if got, _ := r.landsOn(r.DB, r.k("alice"), branch); got != "main" {
		t.Fatalf("no repository on record: %q", got)
	}
	repo := t.TempDir()
	for _, args := range [][]string{{"init", "-q", "-b", "master"}, {"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "x"}} {
		if g := gitrun.Run(repo, args...); g.RC != 0 {
			t.Fatalf("git %v: %+v", args, g)
		}
	}
	teamtest.Set(t, r.home, "alice", "repo", repo)
	landsOn := func(b string) (string, string) { return r.landsOn(r.DB, r.k("alice"), b) }
	if body := queuedBody(r.DB, row, landsOn, none); body != "Commit on branch "+branch+" (made from origin/master; if it exists, carry on from it).\n\nbare part" {
		t.Fatalf("in a master repository: %q", body)
	}

	// a branch that is in another folder of the workspace is made there, from that folder's default branch, and names the folder
	other := t.TempDir()
	for _, args := range [][]string{{"init", "-q", "-b", "trunk"}, {"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "x"}, {"branch", branch}} {
		if g := gitrun.Run(other, args...); g.RC != 0 {
			t.Fatalf("git %v: %+v", args, g)
		}
	}
	_, err = r.DB.Exec("UPDATE workspaces SET added_folders = json_array(?)", other)
	r.must(err)
	if body := queuedBody(r.DB, row, landsOn, none); body != "Commit on branch "+branch+" in "+other+" (made from origin/trunk; if it exists, carry on from it).\n\nbare part" {
		t.Fatalf("in another folder: %q", body)
	}
	if g := gitrun.Run(repo, "branch", branch); g.RC != 0 {
		t.Fatalf("%+v", g)
	}
	if body := queuedBody(r.DB, row, landsOn, none); !strings.HasPrefix(body, "Commit on branch "+branch+" (made from origin/master;") {
		t.Fatalf("its own folder first: %q", body)
	}

	// a branch of that name that holds another task's recorded commit is taken: the next number is named
	if body := queuedBody(r.DB, row, main, func(b string) bool { return b == branch }); !strings.HasPrefix(body, "Commit on branch "+branch+"-2 ") {
		t.Fatalf("a taken name: %q", body)
	}
	taken := r.takenFor(r.DB, r.k("alice"), bare)
	if taken(branch) {
		t.Fatal("a branch with nothing recorded is taken")
	}
	for _, args := range [][]string{{"checkout", "-q", branch}, {"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "y"}} {
		if g := gitrun.Run(repo, args...); g.RC != 0 {
			t.Fatalf("git %v: %+v", args, g)
		}
	}
	cs, err := gitrun.Unlanded(repo, "HEAD")
	if err != nil || len(cs) != 1 {
		t.Fatal(cs, err)
	}
	r.must(db.RecordTaskChange(r.DB, db.RecordedChange{Task: bare + 100, Repo: repo, Commits: cs}, 1))
	if !taken(branch) {
		t.Fatal("a branch with another task's commit is not taken")
	}
	r.must(db.RecordTaskChange(r.DB, db.RecordedChange{Task: bare, Repo: repo, Commits: cs}, 1))
	if taken(branch) {
		t.Fatal("the task's own branch is taken")
	}

	// a task not opened as a draft goes out as its title
	plain, _ := db.NewTask(r.DB, "plain", r.k("bob"), r.k("alice"), 0, db.DefaultPriority, "", 0, "")
	row, _ = db.GetTask(r.DB, plain)
	if body := queuedBody(r.DB, row, main, none); body != "plain" {
		t.Fatalf("%q", body)
	}
}
