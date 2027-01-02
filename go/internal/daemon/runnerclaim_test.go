package daemon

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/workcopy"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
)

// However a task comes to be worked in a runner's open session, its agent finishes it from there.
func TestAnAgentOnARunnerFinishesATaskKeptElsewhereOrNowhere(t *testing.T) {
	t.Parallel()
	for name, way := range map[string]struct {
		started bool // the agent runs `hl task start`; else the daemon's request reached the session
		former  bool // the task is still kept on the main computer, where a former holder had it
		earlier bool // the request reached an earlier session, so this one has not been given the task
	}{
		"started by the agent, kept nowhere":           {started: true},
		"started by the agent, kept on another device": {started: true, former: true},
		"sent by the daemon, kept nowhere":             {},
		"sent by the daemon, kept on another device":   {former: true},
		"held from an earlier session, stays there":    {former: true, earlier: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			finishOnRunner(t, way.started, way.former, way.earlier)
		})
	}
}

func finishOnRunner(t *testing.T, started, former, earlier bool) {
	master, node, home, hl, _ := masterWithRunner(t, nil)
	root, err := filepath.EvalSymlinks(t.TempDir()) // git reports a worktree's repository by its real path
	if err != nil {
		t.Fatal(err)
	}
	main, theirs, worktree := filepath.Join(root, "main"), filepath.Join(root, "runner"), filepath.Join(home, "work")
	gitIn(t, root, "init", "-q", "-b", "main", main)
	gitIn(t, main, "config", "user.name", "test")
	gitIn(t, main, "config", "user.email", "test@example.com")
	gitIn(t, main, "commit", "-q", "--allow-empty", "-m", "base")
	gitIn(t, root, "clone", "-q", main, theirs)
	gitIn(t, theirs, "config", "user.name", "test")
	gitIn(t, theirs, "config", "user.email", "test@example.com")
	gitIn(t, theirs, "worktree", "add", "-q", "-b", "runner-work", worktree)
	gitIn(t, worktree, "commit", "-q", "--allow-empty", "-m", "work")
	sha := gitIn(t, worktree, "rev-parse", "HEAD")
	teamtest.Set(t, master.cfg.Home, "bob", "repo", main)
	bob := teamtest.Key(t, master.cfg.Home, "bob")
	storetest.Exec(t, master.db, "UPDATE workspaces SET machine = ? WHERE name = 'bob'", master.nodes.Self)
	folders, _ := json.Marshal(map[string]string{main: theirs})
	storetest.Exec(t, master.db, "INSERT INTO workspace_copies(workspace, node, folders, copied_at) SELECT id, ?, ?, 1 FROM workspaces WHERE name = 'bob'", node, string(folders))
	device := ""
	if former {
		device = master.nodes.Self
	}
	storetest.Exec(t, master.db, "INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'work', ?, 'p1', 1, NULLIF(?, ''))", bob, device)

	// The session is open and the agent holds no task yet, as before it takes one.
	rn, _ := master.nodes.Runner(node)
	handle, err := rn.Open(bob, worktree, "cd "+worktree)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetNode(master.db, bob, node); err != nil {
		t.Fatal(err)
	}
	storetest.Exec(t, master.db, "UPDATE agent_state SET terminal = ? WHERE agent = ?", handle, bob)

	run := func(command, mark string) {
		t.Helper()
		if err := rn.Keys(handle, hl+" "+command+"; echo "+mark+"-$?", pressEnter); err != nil {
			t.Fatal(err)
		}
		for end := time.Now().Add(hangWait); ; time.Sleep(100 * time.Millisecond) {
			rows, err := rn.Screen(handle, 40, unstyled)
			screen := strings.Join(rows, "\n")
			if err == nil && strings.Contains(screen, mark+"-0") {
				return
			}
			if time.Now().After(end) || strings.Contains(screen, mark+"-1") {
				t.Fatalf("%s did not succeed: %q %v", command, rows, err)
			}
		}
	}
	if started {
		run("task start T"+"1", "started")
	} else {
		sendTask(t, master, bob, earlier)
		storetest.Exec(t, master.db, "UPDATE agent_state SET current_task = 1 WHERE agent = ?", bob)
	}

	var row workrefs.Row
	for end := time.Now().Add(hangWait); ; time.Sleep(100 * time.Millisecond) {
		row, err = workrefs.CurrentRow(master.db, 1)
		if err == nil && row.ReportedSHA == sha {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("the runner's work was not reported: %+v %v", row, err)
		}
	}
	if earlier {
		if got := db.TaskDevice(master.db, 1); got != master.nodes.Self {
			t.Fatalf("the task moved to %q before this session was given it", got)
		}
		return
	}
	puller := &workcopy.Puller{DB: master.db, Self: master.nodes.Self, Dir: filepath.Join(home, "bundles"), Call: master.nodes.Call}
	if err := puller.Pull(row); err != nil {
		t.Fatal(err)
	}
	run("task done T"+"1 finished", "finished")
	if got := db.TaskDevice(master.db, 1); got != node {
		t.Fatalf("the task is kept on %q, not on the runner %q", got, node)
	}
}

// sendTask records the daemon's request of task 1 as delivered to agent, before its open session began when earlier.
func sendTask(t *testing.T, master *Daemon, agent string, earlier bool) {
	t.Helper()
	request, err := db.AddRequest(master.db, db.NewRequest{Requester: "p1", Target: agent, Kind: "task", Body: "work"})
	if err == nil {
		err = db.LinkRequest(master.db, 1, request)
	}
	if err == nil {
		_, err = db.MarkSent(master.db, db.RequestOp(request), "", nil)
	}
	if err == nil && earlier {
		_, err = store.ExecRequests(master.db, "UPDATE @requests SET delivered_at = 1 WHERE id = ?", request)
	}
	if err != nil {
		t.Fatal(err)
	}
}
