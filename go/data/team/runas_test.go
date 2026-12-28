package team

import (
	"maps"
	"testing"

	"github.com/handline/handline/go/kit/sqltext"
)

// A land_by agent keeps its one seat when another person takes its task over; for that task it runs on the taker's accounts, and the
// task after it runs on its owner's again. A session on one person's account is another person's for a task that runs as someone else.
func TestATakenTaskRunsAsItsTakerAndTheNextOneAsTheOwner(t *testing.T) {
	home, d := keptHome(t)
	t.Setenv("HANDLINE_AGENT", "")
	_, err := d.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)")
	must(t, err)
	_, err = NewRoster(home).Register("shop/lander", RegisterOpts{})
	must(t, err)
	_, err = Accounts{Home: home}.Add("ours", "")
	must(t, err)
	_, err = Accounts{Home: home, Owner: "p2"}.Add("kims", "")
	must(t, err)
	var id string
	must(t, d.QueryRow("SELECT CAST(id AS TEXT) FROM agents WHERE name = 'lander'").Scan(&id))
	agent := "a" + id
	for _, q := range []struct {
		sql  sqltext.SQL
		args []any
	}{
		{"INSERT INTO tasks(id, title, owner, opened_by, created_at, run_as) VALUES(1, 'taken', ?, 'p1', 0, 'p2')", []any{agent}},
		{"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(2, 'next', ?, 'p1', 0)", []any{agent}},
		{"INSERT INTO agent_state(agent, state, updated, current_task, account) VALUES(?, 'IDLE', 0, 1, 'ours')", []any{agent}},
	} {
		_, err = d.Exec(string(q.sql), q.args...)
		must(t, err)
	}
	if got, err := RunAs(d, agent); err != nil || got != "p2" {
		t.Fatalf("run as %q %v", got, err)
	}
	if got, err := OthersAccounts(d, agent); err != nil || !maps.Equal(got, map[string]bool{"ours": true}) {
		t.Errorf("a taken task runs on the taker's accounts: %v %v", got, err)
	}
	for task, want := range map[int64]bool{1: true, 2: false} { // its session is on the owner's account
		if got, err := SessionIsOtherPerson(d, agent, task); err != nil || got != want {
			t.Errorf("task %d from the owner's session: %v %v", task, got, err)
		}
	}
	_, err = d.Exec("UPDATE agent_state SET current_task = 2, account = 'kims' WHERE agent = ?", agent)
	must(t, err)
	if got, err := RunAs(d, agent); err != nil || got != "" {
		t.Fatalf("the next task runs as its owner: %q %v", got, err)
	}
	if got, err := OthersAccounts(d, agent); err != nil || !maps.Equal(got, map[string]bool{"kims": true}) {
		t.Errorf("the next task is back on the owner's accounts: %v %v", got, err)
	}
	for task, want := range map[int64]bool{1: false, 2: true} { // its session is on the taker's account
		if got, err := SessionIsOtherPerson(d, agent, task); err != nil || got != want {
			t.Errorf("task %d from the taker's session: %v %v", task, got, err)
		}
	}
}
