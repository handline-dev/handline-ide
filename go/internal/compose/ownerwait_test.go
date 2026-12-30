package compose

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/taskboard/supervisor"
)

func TestTimeboxOwnerWaitUsesStopsMessagesAndPermissionCards(t *testing.T) {
	p, home := rig(t)
	agent := teamtest.Key(t, home, "alice")
	env := &supervisor.Env{DB: p.db, Home: home}
	ports := timeboxPorts{p: p, env: env}
	if _, err := p.db.Exec("INSERT INTO agent_state(agent, state, updated) VALUES(?, 'IDLE', 1)", agent); err != nil {
		t.Fatal(err)
	}
	if ports.OwnerWaits(p.db, agent) {
		t.Fatal("idle without a message does not wait")
	}
	if _, err := p.db.Exec("INSERT INTO events(ts, agent, kind) VALUES(100, ?, 'UserPromptSubmit'), (200, ?, 'Stop')", agent, agent); err != nil {
		t.Fatal(err)
	}
	if _, err := p.db.Exec("INSERT INTO board_requests(ts, requester, target, body, state, kind) VALUES(150, ?, 'p1', 'look', 'landed', 'say')", agent); err != nil {
		t.Fatal(err)
	}
	if !ports.OwnerWaits(p.db, agent) {
		t.Fatal("a message followed by a stop waits")
	}
	if _, err := p.db.Exec("INSERT INTO events(ts, agent, kind) VALUES(300, ?, 'UserPromptSubmit')", agent); err != nil {
		t.Fatal(err)
	}
	if ports.OwnerWaits(p.db, agent) {
		t.Fatal("the next turn resumes work")
	}
	if _, err := p.db.Exec("UPDATE agent_state SET state = 'STALLED', stop_kind = 'start', stop_tries = 3 WHERE agent = ?", agent); err != nil {
		t.Fatal(err)
	}
	if !ports.OwnerWaits(p.db, agent) {
		t.Fatal("a stop needing a person waits")
	}
	if _, err := p.db.Exec("UPDATE agent_state SET state = 'RUNNING', stop_kind = NULL, stop_tries = 0 WHERE agent = ?", agent); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, "waiting"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "waiting", agent+".json"), []byte(`{"tool":"Bash","command":"test","since":400}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if !ports.OwnerWaits(p.db, agent) {
		t.Fatal("an open permission card waits")
	}
}
