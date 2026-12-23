package proposalwrites

import (
	"fmt"
	"strings"
	"testing"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

func TestARunProposalNamesTheTaskItsAgentIsDoing(t *testing.T) {
	t.Parallel()
	r, _, dir := runRig(t)
	for _, q := range []storetest.Stmt{
		storetest.Q("INSERT INTO tasks(id, title, owner, opened_by, created_at, sent_at) VALUES(7, 'w', ?, 'm', 1, 1), (8, 'q', ?, 'm', 1, NULL)", r.who("alice"), r.who("bob")),
		storetest.Q("INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'IDLE', 1, 7), (?, 'IDLE', 1, 8)", r.who("alice"), r.who("bob"))} {
		if _, err := r.db.Exec(string(q.Text), q.Args...); err != nil {
			t.Fatal(err)
		}
	}
	_, doing := r.proposeRun("alice", "alice", "echo a", dir)
	_, idle := r.proposeRun("bob", "bob", "echo b", dir) // it holds T8, queued: not doing it
	m := r.call("proposal.propose", fmt.Sprintf(`{"kind":"run","args":{"name":"alice","command":"echo c","cwd":%q},"why":"mine","request_id":"own"}`, dir))
	res, _ := m["result"].(map[string]any)
	n, _ := res["proposal"].(float64)
	own := fmt.Sprintf("%08x", int64(n))
	if doing == "" || idle == "" || res == nil {
		t.Fatalf("not raised: %v", m)
	}
	if got := r.e.ProposalView(doing)["task"]; got != int64(7) {
		t.Fatalf("alice's: task %v, want 7", got)
	}
	for _, pid := range []string{idle, own} {
		if v := r.e.ProposalView(pid); v == nil || v["task"] != nil {
			t.Fatalf("%s: %v, want no task", pid, v)
		}
	}
}

// A run proposal on the task its agent is doing puts the owner's turn there, naming it; Deny gives the task back to the agent, and so does
// Allow, whose run's end then comes to it.
func TestARunProposalIsItsTasksTurnUntilItsAnswer(t *testing.T) {
	t.Parallel()
	r, f, dir := runRig(t)
	r.e.Turns = taskwrites.RunTurns{Home: r.home, Tell: r.e.Say}
	for _, q := range []storetest.Stmt{
		storetest.Q("INSERT INTO tasks(id, title, owner, opened_by, created_at, sent_at) VALUES(7, 'w', ?, 'm', 1, 1)", r.who("alice")),
		storetest.Q("INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'IDLE', 1, 7)", r.who("alice"))} {
		if _, err := r.db.Exec(string(q.Text), q.Args...); err != nil {
			t.Fatal(err)
		}
	}
	top := func() dbpkg.Turn {
		turns, err := dbpkg.Turns(r.db, 7)
		if err != nil || len(turns) > 1 {
			t.Fatalf("%v %v", turns, err)
		}
		if len(turns) == 0 {
			return dbpkg.Turn{}
		}
		return turns[0]
	}
	for _, c := range []struct{ decision, told string }{{"reject", "denied your run proposal"}, {"approve", "allowed your run proposal"}} {
		if _, err := r.db.Exec("UPDATE agent_state SET current_task = 7 WHERE agent = ?", r.who("alice")); err != nil {
			t.Fatal(err)
		}
		_, pid := r.proposeRun("alice", "alice", "make "+c.decision, dir)
		if u := top(); u.OnPass != dbpkg.TurnOnPassRun || u.Evidence != pid || u.By != r.who("alice") || u.Agent != actor.OwnerKey {
			t.Fatalf("%s: the turn put on: %+v", c.decision, u)
		}
		n, _ := hexNum(pid)
		note := "Decision note for " + c.decision + "\nA second line."
		params := fmt.Sprintf(`{"proposal":%d,"decision":%q,"subject":%q,"note":%q,"request_id":%q}`,
			n, c.decision, r.e.ProposalView(pid)["subject"], note, "d-"+c.decision)
		if m := r.call("proposal.decide", params); m["result"] == nil {
			t.Fatalf("%v", m)
		}
		if u := top(); u.Agent != "" {
			t.Fatalf("%s: the turn stayed: %+v", c.decision, u)
		}
		var body string
		if err := r.db.QueryRow("SELECT body FROM requests WHERE target = ? AND kind = 'task' ORDER BY id DESC LIMIT 1", r.who("alice")).Scan(&body); err != nil ||
			!strings.Contains(body, c.told) || strings.Count(body, note) != 1 {
			t.Fatalf("%s: T7 went back to alice with %q (%v)", c.decision, body, err)
		}
		var count int
		if err := r.db.QueryRow("SELECT COUNT(*) FROM requests WHERE target = ? AND instr(body, ?) > 0", r.who("alice"), note).Scan(&count); err != nil || count != 1 {
			t.Fatalf("%s: %d deliveries with the note (%v)", c.decision, count, err)
		}
	}
	if len(f.started) != 1 {
		t.Fatalf("started: %q", f.started)
	}
}
