package reads

import (
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/storetest"
)

// Every reader of the founder's turn gives one answer: the for_you count, requests.view's turn and counts, the need of an item and of its
// row, the notice's word, "needs you" on the task, and the workspace of the row and its count.
func TestEveryReaderOfTheTurnGivesOneAnswer(t *testing.T) {
	t.Parallel()
	now := time.Now().Unix()
	for name, c := range map[string]struct {
		setup  []storetest.Stmt
		need   string // "" when nothing is asked
		verb   string
		asked  bool // "needs you" on task 1
		spaces string
	}{
		"a request the founder sent themself on a task expecting a decision": {[]storetest.Stmt{storetest.Q("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, expects) VALUES(1, 'mine', 'p1', 'p1', 10, 'p1', 'decision')"), storetest.Q("INSERT INTO board_requests(id, ts, requester, target, body, state, kind, edge_ok) VALUES(20, 10, 'p1', 'p1', 'mine', 'queued', 'task', 1)"), storetest.Q("INSERT INTO task_requests(task_id, request_id) VALUES(1, 20)")}, "", "", false, "map[]"},
		"another person's turn on top":                                       {[]storetest.Stmt{storetest.Q("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)"), storetest.Q("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'hers', 'a8', 'a8', 10, 'a8')"), storetest.Q("INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p2', 'look', 'a8', 20)")}, "", "", false, "map[]"},
		"a turn on a draft of no story, an item of its own":                  {[]storetest.Stmt{storetest.Q("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'draft', 'a8', 'a8', 10)"), storetest.Q("INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p1', 'GitLab too?', 'a8', 20)")}, NeedDecision, "Decide · handline", true, "map[w1:1]"},
		"a Ready": {[]storetest.Stmt{storetest.Q("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'ready', 'a8', 'a8', 10, 'a8')"), storetest.Q("INSERT INTO task_tags(task_id, tag) VALUES(1, 'look')"), storetest.Q("INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(5, 1, 'a8', 'Ready: look', 20)"), storetest.Q("INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since, comment) VALUES(1, 1, 'p1', '', 'a8', 20, 5)"), storetest.Q("INSERT INTO events(ts, agent, kind, payload) VALUES(20, 'a8', ?"+`, '{"task_id": 1, "comment": 5}')`, db.ReadyKind)}, NeedApproval, "Approve · handline", true, "map[w1:1]"},
		"a turn on a task tagged review, which is no Ready":                      {[]storetest.Stmt{storetest.Q("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'pick', 'a8', 'a8', 10, 'a8')"), storetest.Q("INSERT INTO task_tags(task_id, tag) VALUES(1, 'review')"), storetest.Q("INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p1', 'A or B?', 'a8', 20)")}, NeedDecision, "Decide · handline", true, "map[w1:1]"},
		"a turn on a task of an agent no longer known, which is in no workspace": {[]storetest.Stmt{storetest.Q("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'gone', 'a99', 'a99', 10, 'a99')"), storetest.Q("INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p1', 'A or B?', 'a99', 20)")}, NeedDecision, "Decide", true, "map[]"},
		"a permission prompt": {[]storetest.Stmt{storetest.Q("INSERT INTO p_7031.prompt_blocks(agent, kind, fingerprint, title, panel, detail, first_seen, last_seen) VALUES('a8', 'permission', 'fp1', 't', '[]', "+`'{"tool":"Bash","command":"ls"}', `+"?, ?)", strconv.FormatInt(now-10, 10), strconv.FormatInt(now, 10))}, NeedPermission, "Allow a command · handline", false, "map[w1:1]"},
	} {
		e := testEnv(t)
		for _, q := range append([]storetest.Stmt{storetest.Q("INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'handline', '', 0)"), storetest.Q("INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(8, 1, 'ui', 'p1', 0)")}, c.setup...) {
			run(t, e, q.Text, q.Args...)
		}
		items, count, err := e.ForYou()
		if err != nil {
			t.Fatal(err)
		}
		v := requestsViewOf(t, e, nil)
		turn, counts := v["turn"].([]map[string]any), v["counts"].(map[string]any)
		want := 0
		if c.need != "" {
			want = 1
		}
		if count != want || len(turn) != want || counts["turn"] != want || fmt.Sprint(counts["workspaces"]) != c.spaces {
			t.Errorf("%s: for_you %d, turn %d, counts %v; want %d", name, count, len(turn), counts, want)
			continue
		}
		if want == 1 {
			by := counts["by"].(map[string]any)
			n, err := e.Notice(items[0])
			if err != nil {
				t.Fatal(err)
			}
			if items[0]["need"] != c.need || turn[0]["need"] != c.need || by[c.need] != 1 || n["title"] != c.verb {
				t.Errorf("%s: item %v, row %v, by %v, notice %v; want %s", name, items[0]["need"], turn[0]["need"], by, n["title"], c.need)
			}
			space := any(nil)
			if c.spaces != "map[]" {
				space = "w1"
			}
			if turn[0]["workspace"] != space {
				t.Errorf("%s: row workspace %v, counts %s", name, turn[0]["workspace"], c.spaces)
			}
		}
		if _, asked, err := personAsked(e, 1); err != nil || asked != c.asked {
			t.Errorf("%s: needs you %v (%v), want %v", name, asked, err, c.asked)
		}
	}
}

// personAsked is whether task tid asks the person something.
func personAsked(e *Env, tid int64) (int64, bool, error) {
	asked, err := e.askedIn([]int64{tid}, e.person())
	since, ok := asked[tid]
	return since, ok, err
}
