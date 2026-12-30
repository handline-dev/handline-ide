package reads

import (
	"encoding/json"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/workrank"
	"github.com/handline/handline/go/data/workrows"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
)

// everyRow is a plan line that reads all of one store's rows of the requests or the token log.
var everyRow = regexp.MustCompile(`SCAN (main\.board_requests|p_\w+\.(requests|token_calls))`)

// With more than one store, requests and token_calls are views that join them, and SQLite looks a row up by each store's index only for
// some shapes of query: a join ordered by a column it does not select, an aggregate or DISTINCT over a join, and a lookup ordered by a
// column it does not select all read every store whole, which on a real board takes seconds.
func TestReadsOverSeveralStoresLookRowsUpByIndex(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	if err := store.AttachPerson(e.DB, "p2", store.PersonStorePath(e.Home, "p2")); err != nil {
		t.Fatal(err)
	}
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, edge_ok, ref) VALUES(1, 1, 'p1', 'bob', 'b', 'queued', 'task', 1, 'abcdef0123')")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, from_request) VALUES(1, 'a', 'bob', 'p1', 1, 1)")
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 1)")

	// A founder's message in bob's turn, and a task bob opened in it.
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, founder_auth, landed_at, edge_ok) VALUES(2, 2, 'p1', 'bob', 'c', 'landed', 'say', 1, 2, 1)")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(2, 'b', 'bob', 'bob', 3)")
	e.LoginNeedFor = func(string, string, string) (*team.LoginNeed, string, error) { return nil, "", nil }

	var mu sync.Mutex
	sent := map[string]bool{} // every statement the reads below send
	store.Trace(e.DB, func(text string) {
		mu.Lock()
		defer mu.Unlock()
		sent[text] = true
	})
	owner := &rpc.Conn{Caller: rpc.Caller{Kind: "person", Key: "p1", Role: "owner"}}
	must := func(_ any, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(e.tasksList(owner, map[string]any{}))
	must(e.taskGet(owner, map[string]any{"task": json.Number("1")}))
	must(commentReaders(e.DB, 1))
	must(withDeliveries(e, 1, nil))
	must((&LiveChat{e: e}).Replaced([]int64{1}))
	must(db.MsgNamesOf(e.DB, []string{"abcdef0123"}), nil)
	must(db.InHand(e.DB, "bob", 1))
	_, _, _, err := db.SessionTies(e.DB, "bob", 1, 0, 0)
	must(nil, err)
	_, _, _, err = db.TaskBrief(e.DB, 1)
	must(nil, err)
	must(workrank.TaskWorkRank(e.DB, 1))
	must(workrank.RequestRanks(e.DB, []*db.Request{{ID: 1}}))
	must(workrows.ResumeContexts(e.DB))
	const blocked = false
	must(e.heldBy(2, "p1", blocked))
	must(e.loginGroups("p1", "", 0))
	must(nil, db.SetTaskRequest(e.DB, 2))
	var touched int64
	must(nil, e.DB.QueryRowContext(t.Context(), string(LinesNewest[LinesTouched])).Scan(&touched))
	store.Trace(e.DB, func(string) {})

	for text := range sent {
		if !strings.Contains(text, "requests") && !strings.Contains(text, "token_calls") {
			continue
		}
		var args []any
		var plan []row
		// EXPLAIN wants each parameter bound, to anything
		explained := sqltext.SQL("EXPLAIN QUERY PLAN " + text) //nolint:gocritic // the statement the driver was sent
		for range 200 {
			if plan, err = query(e.DB, explained, args...); err == nil || !strings.Contains(err.Error(), "argument") {
				break
			}
			args = append(args, nil)
		}
		if err != nil {
			t.Fatalf("%v: %s", err, text)
		}
		merge := map[int64]bool{} // the lines of a merge, which reads each store only as far as its LIMIT needs
		for _, line := range plan {
			merge[line.i("id")] = merge[line.i("parent")] || strings.HasPrefix(line.str("detail"), "MERGE")
			if !merge[line.i("id")] && everyRow.MatchString(line.str("detail")) {
				t.Errorf("reads every row (%s): %s", line.str("detail"), text)
				break
			}
		}
	}
}
