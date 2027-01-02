package daemon

import (
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/kit/storetest"
)

func hasDecidedRequest(view map[string]any, task float64) bool {
	for _, value := range view["decided"].([]any) {
		row := value.(map[string]any)
		if request, ok := row["request"].(map[string]any); ok && request["task"] == task {
			return true
		}
	}
	return false
}

func TestMarkEndedRequestsSeenUsesTheLastAgentsWorkspace(t *testing.T) {
	d, _, owner := signedInOwner(t)
	now := time.Now().Unix()
	for _, statement := range []storetest.Stmt{
		storetest.Q("INSERT INTO workspaces(id, name, folder, created_at) VALUES(81, 'one', '', 1), (82, 'two', '', 1)"),
		storetest.Q("INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(81, 81, 'one', 'p1', 1), (82, 82, 'two', 'p1', 1)"),
		storetest.Q("INSERT INTO tasks(id, title, owner, opened_by, created_at, request, done_evidence, done_at) VALUES(81, 'first', 'a81', 'p1', 1, 81, 'done', ?), (82, 'second', 'a81', 'p1', 1, 82, 'done', ?), (83, 'later', 'a81', 'p1', 1, 83, 'done', ?)", now-30, now-20, now-10),
		storetest.Q("INSERT INTO tasks(id, title, owner, opened_by, created_at, request, queued_by, done_evidence, done_at) VALUES(84, 'last', 'a82', 'p1', 1, 81, 'p1', 'done', ?), (85, 'open', 'a81', 'p1', 1, 83, 'p1', NULL, NULL)", now-5),
		storetest.Q("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(86, 'question', 'a81', 'a81', 1, 'a81')"),
		storetest.Q("INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(86, 1, 'p1', 'pick one', 'a81', 1)"),
	} {
		if _, err := d.db.Exec(string(statement.Text), statement.Args...); err != nil {
			t.Fatal(err)
		}
	}
	view := func() map[string]any {
		t.Helper()
		return rpcAs(owner, "requests.view", `{}`)["result"].(map[string]any)
	}
	ended := func() map[float64]bool {
		t.Helper()
		result := view()
		out := map[float64]bool{}
		for _, value := range result["ended"].([]any) {
			out[value.(map[string]any)["task"].(float64)] = true
		}
		return out
	}
	if got := ended(); !got[81] || !got[82] || got[83] {
		t.Fatalf("initial ended requests: %v", got)
	}
	before := view()["counts"].(map[string]any)["new"].(float64)
	first := rpcAs(owner, "requests.seen_all", `{"workspace":"w81","request_id":"one"}`)
	if first["error"] != nil {
		t.Fatal(first)
	}
	marked := first["result"].(map[string]any)["marked"].([]any)
	if len(marked) != 1 || marked[0].(map[string]any)["task"] != float64(82) || marked[0].(map[string]any)["at"] != time.Unix(now-20, 0).UTC().Format(time.RFC3339) {
		t.Fatalf("marked requests: %v", marked)
	}
	if got := ended(); !got[81] || got[82] || got[83] {
		t.Fatalf("workspace selection: %v", got)
	}
	after := view()
	if after["counts"].(map[string]any)["new"].(float64) != before-1 {
		t.Fatalf("unread count did not fall by one: %v", after["counts"])
	}
	if !hasDecidedRequest(after, 82) || len(after["turn"].([]any)) == 0 {
		t.Fatalf("seen request or waiting question missing: %v", after)
	}
	if _, err := d.db.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, request, done_evidence, done_at) VALUES(87, 'newer', 'a81', 'p1', 1, 87, 'done', ?)", now); err != nil {
		t.Fatal(err)
	}
	if result := rpcAs(owner, "requests.seen_all", `{"workspace":"w81","request_id":"one"}`); result["error"] != nil || !ended()[87] || result["result"].(map[string]any)["marked"].([]any)[0].(map[string]any)["task"] != float64(82) {
		t.Fatalf("replaying the same request marked a later end: %v", result)
	}
	var events int
	if err := d.db.QueryRow("SELECT COUNT(*) FROM events WHERE kind = 'rpc_write' AND json_extract(payload, '$.method') = 'requests.seen_all'").Scan(&events); err != nil || events != 1 {
		t.Fatalf("one bulk action should make one event: %d, %v", events, err)
	}
	if result := rpcAs(owner, "requests.seen_all", `{"request_id":"all"}`); result["error"] != nil {
		t.Fatal(result)
	}
	if got := ended(); len(got) != 0 {
		t.Fatalf("requests still unread: %v", got)
	}
	var callAt int64
	if err := d.db.QueryRow("SELECT ts FROM events WHERE kind = 'rpc_write' AND json_extract(payload, '$.request_id') = 'all'").Scan(&callAt); err != nil {
		t.Fatal(err)
	}
	if _, err := d.db.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, request, queued_by, done_evidence, done_at) VALUES(88, 'later child', 'a81', 'p1', 1, 82, 'p1', 'done', ?)", now-19); err != nil {
		t.Fatal(err)
	}
	if got := ended(); len(got) != 1 || !got[82] {
		t.Fatalf("later child did not make its request unread: %v", got)
	}
	if _, err := d.db.Exec("UPDATE tasks SET done_evidence = 'done', done_at = ? WHERE id = 85", callAt); err != nil {
		t.Fatal(err)
	}
	if got := ended(); len(got) != 2 || !got[82] || !got[83] {
		t.Fatalf("later end was marked seen: %v", got)
	}
}

func TestBulkMarkDoesNotLowerANewerResultMarker(t *testing.T) {
	database := storetest.Open(t)
	key := db.ResultSeenKey("p1", 1)
	if err := db.SetCursor(database, key, 100); err != nil {
		t.Fatal(err)
	}
	if marked, err := markEndedRequests(database, "p1", map[int64]reads.EndedMark{1: {At: 99, LastTask: 1}}); err != nil || len(marked) != 0 {
		t.Fatal(err)
	}
	if got, err := db.Cursor(database, key); err != nil || got != 100 {
		t.Fatalf("marker = %d, %v", got, err)
	}
	if err := db.SetCursor(database, db.ResultSeenKey("p1", 2), 100); err != nil {
		t.Fatal(err)
	}
	if marked, err := markEndedRequests(database, "p1", map[int64]reads.EndedMark{3: {At: 100, LastTask: 2}}); err != nil || len(marked) != 0 {
		t.Fatalf("last task already seen: %v, %v", marked, err)
	}
}

func TestMarkEndedRequestsSeenIsPrivateToTheCaller(t *testing.T) {
	d, _, owner := signedInOwner(t)
	person, code := member(t, d, "Mira")
	device := joinAs(t, d, code, "member-phone", "ios", "")["result"].(map[string]any)
	other := helloAs(t, d, device["token"].(string))
	now := time.Now().Unix() - 10
	for _, item := range []struct {
		id     int
		person string
	}{{91, "p1"}, {92, person}} {
		if _, err := d.db.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, request, done_evidence, done_at) VALUES(?, 'finished', 'a1', ?, 1, ?, 'done', ?)", item.id, item.person, item.id, now); err != nil {
			t.Fatal(err)
		}
	}
	ended := func(client *wsClient, id float64) bool {
		t.Helper()
		view := rpcAs(client, "requests.view", `{}`)["result"].(map[string]any)
		for _, value := range view["ended"].([]any) {
			if value.(map[string]any)["task"] == id {
				return true
			}
		}
		return false
	}
	if !ended(owner, 91) || !ended(other, 92) {
		t.Fatal("each person should see their own ended request")
	}
	if result := rpcAs(owner, "requests.seen_all", `{"request_id":"owner"}`); result["error"] != nil {
		t.Fatal(result)
	}
	if ended(owner, 91) || !ended(other, 92) {
		t.Fatal("one person's mark changed another person's request")
	}
	if result := rpcAs(other, "requests.seen_all", `{"request_id":"member"}`); result["error"] != nil || ended(other, 92) {
		t.Fatalf("member's request remained unread: %v", result)
	}
}
