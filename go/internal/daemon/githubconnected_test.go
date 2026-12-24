package daemon

import (
	"os"
	"path/filepath"
	"testing"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
)

// Connecting GitHub on a machine forgets the refusals of that person's agents there, and no other.
func TestConnectingGitHubForgetsTheOwnersRefusalsOnThatMachine(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(joined.NodeIDFile(home), []byte("n1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, q := range []sqltext.SQL{"INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'w', '', 0)",
		"INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(1, 1, 'mine', 'p1', 0), (2, 1, 'theirs', 'p2', 0), (3, 1, 'elsewhere', 'p1', 0)"} {
		if _, err := db.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	for agent, node := range map[string]string{"mine": "n1", "theirs": "n1", "elsewhere": "n2"} {
		if err := dbpkg.NoteGitHubRefused(db, agent, node, "o/r", 1); err != nil {
			t.Fatal(err)
		}
	}
	d := &Daemon{db: db, cfg: Config{Home: home, Log: func(string, ...any) {}}}
	d.githubConnected("p1", "")
	for _, agent := range []string{"theirs", "elsewhere"} {
		if _, found, _ := dbpkg.GitHubRefusalOf(db, agent); !found {
			t.Errorf("%s: its refusal went", agent)
		}
	}
	if _, found, _ := dbpkg.GitHubRefusalOf(db, "mine"); found {
		t.Error("mine: its refusal stays")
	}
}
