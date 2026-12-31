package nodes

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/storetest"
)

func TestOnlyAReportCapturedForTheCurrentStartCountsAsItsOwn(t *testing.T) {
	const inHand, stamping = true, true
	r := registry(t)
	c := workReportConn(r)
	storetest.Exec(t, r.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(7, 'one', 'a1', 'p1', 1), (8, 'two', 'a1', 'p1', 1)")
	storetest.Exec(t, r.DB, "INSERT INTO node_sessions(agent, node, handle, opened_at, session) VALUES('a1', 'n1', 'h', 1, 's1')")
	start := func(task int64, stamps bool) string {
		t.Helper()
		if err := db.SetCurrentTask(r.DB, "a1", task, inHand); err != nil {
			t.Fatal(err)
		}
		if err := db.SetStartToken(r.DB, "a1", stamps); err != nil {
			t.Fatal(err)
		}
		if _, err := db.AddEventAt(r.DB, 1, "a1", "task_start", db.KV{K: "task_id", V: task}); err != nil {
			t.Fatal(err)
		}
		starts, err := workrefs.Starts(r.DB, "n1")
		if err != nil {
			t.Fatal(err)
		}
		return starts["a1"]
	}
	sha := strings.Repeat("a", 40)
	report := func(session, token string) {
		r.noteWork(c, "n1", runner.BeatSession{Agent: "a1", Handle: "h", Session: session, Work: &runner.BeatWork{Repo: "/repo", SHA: sha, Start: token}})
	}
	counts := func(task int64) bool {
		t.Helper()
		reported, err := workrefs.ReportedSinceStart(r.DB, "a1", task, sha)
		if err != nil {
			t.Fatal(err)
		}
		return reported
	}

	first := start(7, stamping)
	report("s1", first)
	if !counts(7) {
		t.Fatal("a report of the current start did not count")
	}
	second := start(8, stamping)
	if second == "" || second == first {
		t.Fatalf("the second start's token is %q after %q", second, first)
	}
	// A report captured before the start and delivered after it, and one from a runner that stamps nothing.
	for _, token := range []string{first, ""} {
		report("s1", token)
		if counts(8) {
			t.Fatalf("a report stamped %q counted for the second start", token)
		}
	}
	row, err := workrefs.CurrentRow(r.DB, 8)
	if err != nil || row.ReportedSHA != sha {
		t.Fatalf("the work was not kept for recovery: %+v %v", row, err)
	}
	report("s1", second)
	report("s1", first)
	if !counts(8) {
		t.Fatal("a late old report took back what the current start reported")
	}

	again := start(8, stamping)
	report("s1", second)
	if counts(8) {
		t.Fatal("a report of the start before counted after the task was started again")
	}
	// Another task in hand ends the start, and coming back to the task does not revive it.
	report("s1", again)
	for _, task := range []int64{7, 8} {
		if err := db.SetCurrentTask(r.DB, "a1", task, inHand); err != nil {
			t.Fatal(err)
		}
	}
	if counts(8) {
		t.Fatal("the start outlived the task leaving the agent's hand")
	}

	// A new session is told nothing of a start it did not make.
	restarted := start(8, stamping)
	storetest.Exec(t, r.DB, "UPDATE node_sessions SET session = 's2' WHERE agent = 'a1'")
	if starts, err := workrefs.Starts(r.DB, "n1"); err != nil || len(starts) != 0 {
		t.Fatalf("a new session was told of the start: %v %v", starts, err)
	}
	report("s2", restarted)
	if counts(8) {
		t.Fatal("another session's report counted")
	}
	if token := start(8, !stamping); token != "" {
		t.Fatalf("a runner too old to stamp its reports got the token %q", token)
	}
}
