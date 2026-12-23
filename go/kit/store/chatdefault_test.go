package store

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/kit/sqltext"
)

// Agents run in Chat: every workspace says chat, an agent's own terminal is dropped (its chat kept), and each open session is read as
// already moved (a mark cleared before too, an Open terminal mark kept), so the session-mode pass restarts none of them; a closed one starts in Chat at its next start.
func TestEveryAgentRunsInChatFromItsNextSession(t *testing.T) {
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
		if m.name == "chat_by_default" {
			step = m
		}
	}
	for _, q := range []sqltext.SQL{
		"UPDATE workspaces SET session_mode = 'terminal'",
		"INSERT INTO workspaces(id, name, folder, session_mode, created_at) VALUES(1, 'team', '', 'terminal', 0)",
		"INSERT INTO agents(id, workspace, name, owner, created_at, session_mode) VALUES(1, 1, 'a', 'p1', 0, 'terminal'), (2, 1, 'b', 'p1', 0, 'chat')",
		"INSERT INTO agent_state(agent, state, updated, terminal) VALUES('a1', 'idle', 1, 'w1')",
		"INSERT INTO agent_state(agent, state, updated, terminal, closed_at) VALUES('a2', 'idle', 1, 'w2', 5)",
		"INSERT INTO agent_state(agent, state, updated, terminal) VALUES('a3', 'idle', 1, 'w3'), ('a4', 'idle', 1, 'w4')",
		"INSERT INTO meta(name, value, updated) VALUES('session_mode_applied:a3', NULL, 1), ('session_mode_applied:a4', 'terminal', 1)",
		step.sql,
	} {
		if _, err := db.Exec(string(q)); err != nil {
			t.Fatal(q, err)
		}
	}
	var ws, a, b string
	db.QueryRow("SELECT session_mode FROM workspaces WHERE id = 1").Scan(&ws)
	db.QueryRow("SELECT COALESCE(session_mode, '') FROM agents WHERE id = 1").Scan(&a)
	db.QueryRow("SELECT COALESCE(session_mode, '') FROM agents WHERE id = 2").Scan(&b)
	if ws != "chat" || a != "" || b != "chat" {
		t.Fatalf("workspace %q, agents %q %q", ws, a, b)
	}
	var open, closed string
	db.QueryRow("SELECT value FROM meta WHERE name = 'session_mode_applied:a1'").Scan(&open)
	db.QueryRow("SELECT COALESCE(MAX(value), '') FROM meta WHERE name = 'session_mode_applied:a2'").Scan(&closed)
	var cleared, kept string
	db.QueryRow("SELECT COALESCE(value, '') FROM meta WHERE name = 'session_mode_applied:a3'").Scan(&cleared)
	db.QueryRow("SELECT COALESCE(value, '') FROM meta WHERE name = 'session_mode_applied:a4'").Scan(&kept)
	if open != "chat" || closed != "" || cleared != "chat" || kept != "terminal" {
		t.Fatalf("applied: open %q, closed %q, cleared %q, kept %q", open, closed, cleared, kept)
	}
}
