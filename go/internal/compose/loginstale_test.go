package compose

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/states/statestest"
)

func transcriptPayload(t *testing.T, errType, config string) string {
	t.Helper()
	data := map[string]any{"transcript_path": filepath.Join(config, "projects", "p", "s.jsonl")}
	if errType != "" {
		data["error"] = errType
	}
	b, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A login made again goes into a new config directory, and a session started on the old one never sees it.
func TestARefusalOnAReplacedLoginDoesNotStallTheAccount(t *testing.T) {
	d, accounts, cred := stallWorld(t)
	active := filepath.Dir(cred)
	replaced := filepath.Join(filepath.Dir(active), "logins", "login-1", ".claude")
	now := time.Now().Unix()
	l := loginRecovery{accounts: accounts}
	p := l.withRelogin(l.ports(nil, nil))

	addEvent(t, d, now, "old", "StopFailure", transcriptPayload(t, "authentication_failed", replaced))
	if _, _, _, _, ok := p.Failed(d, "old", "acct"); ok {
		t.Fatal("a refusal on a replaced login must not count against the account")
	}
	if !p.Relogin(d, "old", "acct") {
		t.Fatal("not taken for a restart")
	}
	if row, err := db.GetAgentState(d, "old"); err != nil || row.State != states.Stalled {
		t.Fatalf("it waits stalled for the lift's restart: %v %v", row, err)
	}

	addEvent(t, d, now, "new", "StopFailure", transcriptPayload(t, "authentication_failed", active))
	if _, _, _, _, ok := p.Failed(d, "new", "acct"); !ok || p.Relogin(d, "new", "acct") {
		t.Fatal("a refusal on the current login stalls the account and restarts nothing")
	}

	addEvent(t, d, now, "org", "StopFailure", transcriptPayload(t, "oauth_org_not_allowed", replaced))
	if _, _, _, _, ok := p.Failed(d, "org", "acct"); !ok {
		t.Fatal("an error about the account itself counts from any directory")
	}
}

func TestALiftRestartsAReplacedLoginInsteadOfTypingAtIt(t *testing.T) {
	d, accounts, cred := stallWorld(t)
	replaced := filepath.Join(filepath.Dir(filepath.Dir(cred)), "logins", "login-1", ".claude")
	board := db.Q(d)
	restarts, typed, works := 0, 0, false
	lift := (loginRecovery{accounts: accounts}).lift(func(db.Q, string, string) bool { return false },
		func(db.Q, string) bool { typed++; return true },
		func(string) (bool, string) { restarts++; return works, "a watcher runs" })
	if _, err := d.Exec("INSERT INTO agent_state(agent, account, state, updated) VALUES('a', 'acct', 'IDLE', 1)"); err != nil {
		t.Fatal(err)
	}
	if err := statestest.Stalled(board, "a", string(verdict.StuckLogin), "login expired", nil); err != nil {
		t.Fatal(err)
	}
	addEvent(t, d, time.Now().Add(-2*time.Hour).Unix(), "a", "StopFailure", transcriptPayload(t, "authentication_failed", replaced))
	row, err := db.GetAgentState(board, "a")
	if err != nil {
		t.Fatal(err)
	}
	var actions []string
	lift(board, "a", row, &actions)
	if row, _ = db.GetAgentState(board, "a"); restarts != 1 || row.State != states.Stalled {
		t.Fatalf("a refused restart keeps the stall: %d restarts, %s", restarts, row.State)
	}
	works = true
	lift(board, "a", row, &actions)
	if row, _ = db.GetAgentState(board, "a"); restarts != 2 || typed != 0 || row.State != states.Idle {
		t.Fatalf("%d restarts, %d typed, %s", restarts, typed, row.State)
	}
}
