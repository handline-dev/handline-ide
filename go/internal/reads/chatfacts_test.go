package reads

import (
	"encoding/json"
	"fmt"
	"strconv"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
)

func TestAChatPageRunsAsManyStatementsHoweverManyMessagesItHas(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	addAgent(t, e, "alice", "")
	bob, alice := teamtest.Key(t, e.Home, "bob"), teamtest.Key(t, e.Home, "alice")
	// Each group of three: the founder's queued say with its receipt, a run, an image and a path ref; bob's task delivery to alice, queued
	// behind a blocker; alice's task delivery to bob, landed, whose task the founder's say opened.
	for k := 0; k < 30; k++ {
		say, ask, give := 3*k+1, 3*k+2, 3*k+3
		blocker, task := 2*k+1, 2*k+2
		for _, q := range []string{
			fmt.Sprintf("INSERT INTO requests(id, ts, requester, target, body, state, kind) VALUES(%d, %d, 'p1', '%s', 'look', 'queued', 'say')", say, say, bob),
			fmt.Sprintf("INSERT INTO operations(id, kind, state, result_json, agent, created_at, updated_at) VALUES('send:%s:request:%d', 'send', 'queued', '{\"uuid\":\"u\"}', '%s', 1, 1)", bob, say, bob),
			fmt.Sprintf(`INSERT INTO meta(name, value, updated) VALUES('run:%d:0', '{"block":"%d:0","terminal":"t","started":1,"state":"running"}', 1)`, say, say),
			fmt.Sprintf(`INSERT INTO meta(name, value, updated) VALUES('refs:%d', '[{"path":"/tmp/a"}]', 1)`, say),
			fmt.Sprintf(`INSERT INTO meta(name, value, updated) VALUES('attachments:%d', '[{"id":"img%d","mime":"image/png"}]', 1)`, say, say),
			fmt.Sprintf("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(%d, 'blocker', '%s', 'p1', 1)", blocker, alice),
			fmt.Sprintf("INSERT INTO tasks(id, title, owner, opened_by, created_at, from_request) VALUES(%d, 'work', '%s', '%s', 1, %d)", task, alice, bob, say),
			fmt.Sprintf("INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(%d, %d, 1)", task, blocker),
			fmt.Sprintf("INSERT INTO requests(id, ts, requester, target, body, state, kind) VALUES(%d, %d, '%s', '%s', 'do it', 'queued', 'task')", ask, ask, bob, alice),
			fmt.Sprintf("INSERT INTO requests(id, ts, requester, target, body, state, kind, landed_at) VALUES(%d, %d, '%s', '%s', 'done', 'landed', 'task', 1)", give, give, alice, bob),
			fmt.Sprintf("INSERT INTO task_requests(task_id, request_id) VALUES(%d, %d), (%d, %d)", task, ask, task, give),
		} {
			run(t, e, q)
		}
	}
	d, n := counted(t, e)
	e.DB = d
	page := func(parts int) (int64, []any) {
		n.Store(0)
		got, err := e.chatPage(asFounder, map[string]any{"agent": bob, "limit": json.Number(strconv.Itoa(parts))})
		if err != nil {
			t.Fatal(err)
		}
		return n.Load(), got.(map[string]any)["messages"].([]any)
	}
	short, few := page(2)
	long, many := page(60)
	if len(few) != 3 || len(many) != 90 {
		t.Fatalf("pages of %d and %d messages", len(few), len(many))
	}
	if short == 0 || short != long {
		t.Fatalf("a page of 3 messages ran %d statements, one of 90 ran %d", short, long)
	}
	var reasons, runs, refs, pictures, asked int
	for _, m := range many {
		m := m.(map[string]any)
		if m["sending_reason"] == "its own task waits on another" {
			reasons++
		}
		if m["runs"] != nil {
			runs++
		}
		if m["refs"] != nil {
			refs++
		}
		if m["attachments"] != nil {
			pictures++
		}
		if m["request_task"] != nil {
			asked++
		}
	}
	if reasons != 30 || runs != 30 || refs != 30 || pictures != 30 || asked != 30 {
		t.Fatalf("reasons %d runs %d refs %d pictures %d asked %d", reasons, runs, refs, pictures, asked)
	}
}
