package store

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/kit/sqltext"
)

// A session that runs as the step is applied is taken to run as its agent's setting says, else its workspace's, else in Chat; one Open
// terminal gave a terminal, in a terminal.
func TestRunningSessionsAreTakenToRunAsTheirSettingSays(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ms, err := migrations()
	if err != nil {
		t.Fatal(err)
	}
	var step migration
	for _, m := range ms {
		if m.name == "runs_chat" {
			step = m
		}
	}
	for _, q := range []sqltext.SQL{
		"ALTER TABLE agent_state ADD COLUMN terminal_hold INTEGER NOT NULL DEFAULT 0", // the column this step read, dropped by a later one
		"INSERT INTO workspaces(id, name, folder, session_mode, created_at) VALUES(11, 'chats', '', 'chat', 0), (12, 'terminals', '', 'terminal', 0)",
		"INSERT INTO agents(id, workspace, name, owner, created_at, session_mode) VALUES(1, 11, 'a', 'p1', 0, NULL), (2, 11, 'b', 'p1', 0, 'terminal'), " +
			"(3, 12, 'c', 'p1', 0, NULL), (4, 12, 'd', 'p1', 0, 'chat'), (5, 11, 'e', 'p1', 0, NULL), (6, 11, 'f', 'p1', 0, NULL)",
		"INSERT INTO agent_state(agent, state, updated, terminal_hold) VALUES('a1', 'IDLE', 1, 0), ('a2', 'IDLE', 1, 0), ('a3', 'IDLE', 1, 0), " +
			"('a4', 'IDLE', 1, 0), ('a5', 'IDLE', 1, 1), ('a6', 'IDLE', 1, 2)",
		"ALTER TABLE agent_state DROP COLUMN runs_chat",
		step.sql,
	} {
		if _, err := db.Exec(string(q)); err != nil {
			t.Fatal(q, err)
		}
	}
	for agent, want := range map[string]bool{"a1": true, "a2": false, "a3": false, "a4": true, "a5": true, "a6": false} {
		var got bool
		if err := db.QueryRow("SELECT runs_chat FROM agent_state WHERE agent = ?", agent).Scan(&got); err != nil || got != want {
			t.Errorf("%s runs in Chat: %v %v, want %v", agent, got, err, want)
		}
	}
}
