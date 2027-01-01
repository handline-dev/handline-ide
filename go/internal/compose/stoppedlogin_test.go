package compose

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
)

func TestUnreadableReplacedCodexLoginRequestsARestart(t *testing.T) {
	p, home := rig(t)
	agent := teamtest.Key(t, home, "alice")
	account := teamtest.Account(t, home, "test-account")
	accountDir := teamtest.AccountDir(t, home, account)
	if err := os.MkdirAll(accountDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(accountDir, "vendor"), []byte("codex"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(accountDir, ".codex")
	if err := os.MkdirAll(filepath.Join(old, "sessions"), 0o700); err != nil {
		t.Fatal(err)
	}
	candidate, err := team.NewLoginCandidate(home, account, "codex", old)
	if err != nil {
		t.Fatal(err)
	}
	if err := candidate.Promote(); err != nil {
		t.Fatal(err)
	}
	transcript := filepath.Join(old, "sessions", "turn.jsonl")
	line := `{"type":"event_msg","payload":{"type":"task_complete","turn_id":"t1","completed_at":5,"error":{"message":"failed to deserialize CLI auth from file: EOF","codex_error_info":"other"}}}`
	if err := os.WriteFile(transcript, []byte(line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	failure, ok := (codex.Account{}).FailedTurn(transcript)
	if !ok {
		t.Fatal("failure not found")
	}
	if err := sessionstate.Terminal(p.db, agent, "%1", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := db.SetAccount(p.db, agent, account, "recorded"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddEventFor(p.db, agent, account, "StopFailure", db.KV{K: "error", V: failure.Error}, db.KV{K: "transcript_path", V: transcript}); err != nil {
		t.Fatal(err)
	}
	recovery := loginRecovery{accounts: team.Accounts{Home: home}}
	if !recovery.relogin(p.db, agent, account) {
		t.Fatal("old login did not request a restart")
	}
	row, err := db.GetAgentState(p.db, agent)
	if err != nil || row.State != states.Stalled {
		t.Fatalf("row=%+v err=%v", row, err)
	}
	restarts := 0
	lift := recovery.lift(func(db.Q, string, string) bool { return false }, nil, func(string) (bool, string) { restarts++; return true, "" })
	var actions []string
	lift(p.db, agent, row, &actions)
	if restarts != 1 {
		t.Fatalf("restarts=%d actions=%v", restarts, actions)
	}
}
