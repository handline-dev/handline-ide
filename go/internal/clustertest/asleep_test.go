package clustertest

import (
	"database/sql"
	"fmt"
	"testing"

	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
)

// A runner that sleeps (stopped, its link left up and silent, as a Mac with its lid shut) reads offline after a minute, and its sessions
// stay its own however long it sleeps: nothing is taken back and its agent's task is told nothing. Woken, it reads online with them.
func TestARunnerAsleepKeepsItsSessionsAndIsOnlineAgainWhenItWakes(t *testing.T) {
	t.Parallel()
	c := Start(t, Opts{})
	q, err := sql.Open("sqlite", "file:"+paths.DBFile(c.Master.Home)+"?_pragma=busy_timeout(5000)") // the daemon writes it too
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	runner := joined.NodeIDOf(c.Runners[0].Home)
	for _, s := range []string{
		fmt.Sprintf("INSERT INTO workspaces(id, name, folder, created_at, machine) VALUES(90, 'shop', '/nowhere/shop', 1, '%s')", runner),
		"INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(90, 90, 'bob', 'p1', 1)",
		fmt.Sprintf("INSERT INTO node_sessions(agent, node, handle, opened_at) VALUES('a90', '%s', '%%9', 1)", runner),
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, sent_at) VALUES(90, 'one', 'a90', 'p1', 1, 'p1', 1)",
		"INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a90', 'RUNNING', 1, 90)",
	} {
		if _, err := q.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	online := func() bool { r := row(c.Master, runner); return r != nil && r["online"] == true }
	waitFor(t, "runner online", online)
	if err := c.Runners[0].Pause(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "runner offline while asleep", func() bool { return !online() })
	kept := func() {
		t.Helper()
		var sessions, comments int
		if err := q.QueryRow("SELECT COUNT(*) FROM node_sessions WHERE agent = 'a90'").Scan(&sessions); err != nil || sessions != 1 {
			t.Fatalf("its session on the sleeping runner: %d %v", sessions, err)
		}
		if err := q.QueryRow("SELECT COUNT(*) FROM task_comments WHERE task_id = 90").Scan(&comments); err != nil || comments != 0 {
			t.Fatalf("its task was told of the sleep: %d %v", comments, err)
		}
	}
	kept()
	if err := c.Runners[0].Resume(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "runner online once woken", online)
	kept()
}
