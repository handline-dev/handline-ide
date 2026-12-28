package reads

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/sqltext"
)

// requestRows is every row of the founder's three request reads, as "read:task:kind", in order.
func requestRows(t *testing.T, e *Env) []string {
	t.Helper()
	var out []string
	items, _, err := e.ForYou()
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		out = append(out, fmt.Sprint("for_you:", it["id"], ":", it["need"]))
	}
	for _, r := range pending(t, e)["answer"].([]map[string]any) {
		out = append(out, fmt.Sprint("pending:", r["task"], ":", r["kind"]))
		if r["ask"] != nil {
			out[len(out)-1] += fmt.Sprint(":", r["ask"], ":", r["agent"])
		}
	}
	for _, r := range requestsViewOf(t, e, nil)["turn"].([]map[string]any) {
		if _, has := r["drafts"]; has {
			t.Fatalf("a view row carries no drafts: %v", r)
		}
		out = append(out, fmt.Sprint("view:", r["task"], ":", r["kind"]))
	}
	return out
}

// A draft is a request of the founder's only by an ask on it no story item stands for: not one queued work waits on, not a story's drafts,
// not one its agent left behind, not one asked on while its story asks them; one asked on alone is.
func TestADraftIsARequestRowOnlyByAnAskNoStoryStandsFor(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		setup []sqltext.SQL
		want  string
	}{
		"held by queued work": {[]sqltext.SQL{
			"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, queued_at) VALUES(1, 'draft', 'bob', 'p1', 10, NULL, NULL), (2, 'waits', 'amy', 'amy', 20, 'amy', 40)",
			"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(2, 1, 50)",
		}, ""},
		"a story's drafts": {[]sqltext.SQL{
			"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, queued_at, parent_task) VALUES" +
				"(1, 'story', 'amy', 'p1', 10, 'p1', 20, NULL), (2, 'one', 'bob', 'p1', 30, NULL, NULL, 1), (3, 'two', 'bob', 'p1', 40, NULL, NULL, 1)",
		}, ""},
		"left behind": {[]sqltext.SQL{
			"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'left', 'a7', 'a7', 100)",
			`INSERT INTO events(ts, agent, kind, payload) VALUES(150, 'a7', 'task_handoff', '{"task_id": 8}')`,
		}, ""},
		"asked": {[]sqltext.SQL{
			"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'asked', 'bob', 'amy', 10)",
			"INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p1', 'GitLab too?', 'amy', 20)",
		}, "for_you:1:decision pending:1:decide:GitLab too?:amy view:1:decide"},
		"asked while its story asks": {[]sqltext.SQL{
			"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, queued_at, parent_task) VALUES" +
				"(1, 'story', 'amy', 'p1', 10, 'p1', 20, NULL), (2, 'asked', 'bob', 'amy', 30, NULL, NULL, 1)",
			"INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p1', 'Run them?', 'amy', 40), (2, 1, 'p1', 'GitLab too?', 'amy', 50)",
		}, "for_you:1:decision pending:1:decide:Run them?:amy view:1:decide"},
		"asked, then queued": {[]sqltext.SQL{
			"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, queued_at) VALUES(1, 'asked', 'bob', 'amy', 10, 'amy', 30)",
			"INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p1', 'GitLab too?', 'amy', 20)",
		}, "for_you:1:decision pending:1:decide:GitLab too?:amy view:1:decide"},
		"a comment ask": {[]sqltext.SQL{
			"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'asked', 'bob', 'amy', 10)",
			"INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(7, 1, 'amy', '<@p1> is it right?', 30)",
			"INSERT INTO board_requests(id, ref, ts, requester, target, body, state, comment_id, edge_ok) VALUES(70, 'aaaaaaaaaaa7', 30, 'amy', 'p1', '<@p1> is it right?', 'queued', 7, 1)",
		}, "for_you:7:question pending:1:ask:is it right?:amy view:1:ask"},
		"a note": {[]sqltext.SQL{
			"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'asked', 'bob', 'amy', 10)",
			"INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(7, 1, 'amy', '<@p1> is it right?', 30)",
		}, ""},
		"a comment ask, then queued": {[]sqltext.SQL{
			"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, queued_at) VALUES(1, 'asked', 'bob', 'amy', 10, 'amy', 40)",
			"INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(7, 1, 'amy', '<@p1> is it right?', 30)",
			"INSERT INTO board_requests(id, ref, ts, requester, target, body, state, comment_id, edge_ok) VALUES(70, 'aaaaaaaaaaa7', 30, 'amy', 'p1', '<@p1> is it right?', 'queued', 7, 1)",
		}, "for_you:7:question pending:1:ask:is it right?:amy view:1:ask"},
	} {
		e := testEnv(t)
		for _, q := range c.setup {
			run(t, e, q)
		}
		if got := strings.Join(requestRows(t, e), " "); got != c.want {
			t.Fatalf("%s: %q", name, got)
		}
		_, n, err := e.ForYou()
		if err != nil {
			t.Fatal(err)
		}
		counts := requestsViewOf(t, e, nil)["counts"].(map[string]any)
		if want := strings.Count(c.want, "view:"); n != want || counts["turn"] != want {
			t.Fatalf("%s: counted %d and %v, want %d", name, n, counts["turn"], want)
		}
	}
}

// A warning about a draft waits, as its turn does, until it is queued.
func TestAWarningAboutADraftWaitsUntilItIsQueued(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	runAll(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(7, 'the task', 'gone', 'p1', 1)",
		"INSERT INTO board_requests(id, ts, requester, target, body, state, kind, edge_ok) VALUES(5, 50, 'p1', 'gone', 'b', 'landed', 'task', 1)",
		"INSERT INTO task_requests(task_id, request_id) VALUES(7, 5)")
	noteLost(t, e, db.RefusedTaskPrefix, 7, "gone", "refused")
	if r := answerRow(t, e, "machine", "undelivered:7"); r != nil {
		t.Fatalf("a draft's warning is not a row: %v", r)
	}
	run(t, e, "UPDATE tasks SET queued_by = 'p1', queued_at = 60 WHERE id = 7")
	if answerRow(t, e, "machine", "undelivered:7") == nil {
		t.Fatalf("queued, it is: %v", pending(t, e)["answer"])
	}
}

// The task page says what waits on a draft a turn asks the founder to run, as only the founder runs it; one with no turn on it, or one
// nothing waits on, is its opener's.
func TestADraftsStatusSaysWhatWaitsOnIt(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, queued_at) VALUES"+
		"(1, 'draft', 'bob', 'p1', 10, NULL, NULL), (2, 'waits', 'amy', 'amy', 20, 'amy', 40), (3, 'waits too', 'amy', 'amy', 20, 'amy', 30), "+
		"(4, 'alone', 'bob', 'amy', 10, NULL, NULL), (5, 'draft too', 'bob', 'p1', 10, NULL, NULL), (6, 'waits alone', 'amy', 'amy', 20, 'amy', 40)")
	run(t, e, "INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(2, 1, 50), (3, 2, 60), (6, 5, 70)")
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p1', 'run it?', 'bob', 1)")
	got, err := e.Tasks([]int64{1, 4, 5})
	if err != nil {
		t.Fatal(err)
	}
	if s := fmt.Sprint(got[1]["status"]); !strings.Contains(s, "waits for you to run it: T2, T3 wait on it") || !strings.Contains(s, "since:1970-01-01T00:00:50Z") {
		t.Fatalf("the chain waits since the first block: %s", s)
	}
	if s := fmt.Sprint(got[4]["status"]); !strings.Contains(s, "draft: amy has not queued it") {
		t.Fatalf("nothing waits: its opener's: %s", s)
	}
	if s := fmt.Sprint(got[5]["status"]); !strings.Contains(s, "draft: Owner has not queued it") {
		t.Fatalf("a task waits but no turn asks for its Run: its opener's: %s", s)
	}
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(5, 1, 'amy', 'look', 'bob', 1)")
	if got, err = e.Tasks([]int64{5}); err != nil {
		t.Fatal(err)
	}
	if s := fmt.Sprint(got[5]["status"]); !strings.Contains(s, "has not queued it") {
		t.Fatalf("an agent's turn asks the founder nothing: %s", s)
	}
}

// A founder's turn on a task queued work waits on says what waits, and keeps its place by age: a newer row that holds nothing comes first.
func TestAFounderTurnCarriesWhatWaitsBehindIt(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, queued_at) VALUES"+
		"(1, 'decide', 'bob', 'bob', 10, 'bob', 10), (2, 'waits', 'amy', 'amy', 20, 'amy', 20), (3, 'newer', 'bob', 'bob', 10, 'bob', 10)")
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p1', 'pick one', 'bob', 30), (3, 1, 'p1', 'look', 'bob', 90)")
	run(t, e, "INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(2, 1, 25)")
	rows := pending(t, e)["answer"].([]map[string]any)
	if len(rows) != 2 || rows[1]["task"] != int64(1) || fmt.Sprint(rows[1]["holds"]) != "[2]" || fmt.Sprint(rows[0]["holds"]) != "[]" {
		t.Fatalf("the newer turn first, the one that holds T2 up says so: %v", rows)
	}
}

// A cycle of blocks and a parent link ends, and each task waits from its earliest path.
func TestAWaitCycleEnds(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, queued_at, parent_task) VALUES"+
		"(1, 'draft', 'bob', 'p1', 10, NULL, NULL, 3), (2, 'a', 'amy', 'amy', 10, 'amy', 20, NULL), (3, 'b', 'amy', 'amy', 10, 'amy', 30, NULL)")
	run(t, e, "INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(2, 1, 25), (3, 2, 35), (2, 3, 40)")
	b, err := e.loadBoard()
	if err != nil {
		t.Fatal(err)
	}
	held, since, err := e.heldOn(1, b)
	if err != nil || fmt.Sprint(held) != "[2 3]" || since != 25 {
		t.Fatalf("both wait, the first since 25: %v %d %v", held, since, err)
	}
}

// A draft with no turn shows its agent opener's turn, as a person's comment on it is told there; queued, opened by a person, or carrying
// a turn, it shows who acts on it.
func TestADraftShowsItsOpenersTurn(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	addAgent(t, e, "carol", "")
	bob, carol := teamtest.Key(t, e.Home, "bob"), teamtest.Key(t, e.Home, "carol")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, queued_at) VALUES(1, 'draft', ?1, ?2, 10, NULL, NULL), (2, 'queued', ?1, ?2, 10, ?2, 20), (3, 'the founder''s draft', ?1, 'p1', 10, NULL, NULL)", bob, carol)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(4, 'a draft with a turn', ?, ?, 10)", bob, carol)
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, pushed_by, since) VALUES(4, 1, 'p1', 'p1', 20)")
	got, err := e.Tasks([]int64{1, 2, 3, 4})
	if err != nil {
		t.Fatal(err)
	}
	if got[1]["acting"] != carol || got[2]["acting"] != bob || got[3]["acting"] != bob || got[4]["acting"] != "p1" {
		t.Fatalf("draft %v, queued %v, the founder's draft %v, with a turn %v", got[1]["acting"], got[2]["acting"], got[3]["acting"], got[4]["acting"])
	}
}
