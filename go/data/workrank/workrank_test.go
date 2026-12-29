package workrank

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
	"strconv"
	"testing"
)

func ask(t *testing.T, q db.Q, from, to, body, kind string) int64 {
	t.Helper()
	id, err := db.AddRequest(q, db.NewRequest{Requester: from, Target: to, Body: body, Kind: kind})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestRequestRanksPersonChainAndTaskPriority(t *testing.T) {
	q := storetest.Open(t)
	person := ask(t, q, "p1", "a1", "work", "ask")
	if _, err := store.ExecRequests(q, "UPDATE @requests SET ts = 10 WHERE id = ?", person); err != nil {
		t.Fatal(err)
	}
	agent := ask(t, q, "a1", "a2", "delegate", "task")
	if _, err := store.ExecRequests(q, "UPDATE @requests SET chain_id = ?, chain_depth = 1 WHERE id = ?", strconv.FormatInt(person, 10), agent); err != nil {
		t.Fatal(err)
	}
	priority := ask(t, q, "a1", "a2", "priority", "task")
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, priority) VALUES(1, 'work', 'a2', 'a1', 1, 1)"); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO task_requests(task_id, request_id) VALUES(1, ?)", priority); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id   int64
		tier int
	}{{agent, 0}, {priority, 1}} {
		rank, err := RequestRanks(q, []*db.Request{{ID: tc.id}})
		if err != nil || rank.Tier != tc.tier {
			t.Fatalf("request %d: %+v, %v", tc.id, rank, err)
		}
	}
	rank, err := RequestRanks(q, []*db.Request{{ID: agent}})
	if err != nil || rank.Since != 10 {
		t.Fatalf("chain rank = %+v, %v", rank, err)
	}
}

func TestRanksUseTheServedRequestsTime(t *testing.T) {
	q := storetest.Open(t)
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, priority) VALUES(1, 'request', 'a1', 'p1', 10, 2), (2, 'work', 'a2', 'a1', 50, 3)"); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("UPDATE tasks SET request = 1 WHERE id = 2"); err != nil {
		t.Fatal(err)
	}
	rid := ask(t, q, "a1", "a2", "work", "task")
	if err := db.LinkRequest(q, 2, rid); err != nil {
		t.Fatal(err)
	}
	requestRank, err := RequestRanks(q, []*db.Request{{ID: rid}})
	if err != nil || requestRank.Tier != 0 || requestRank.Since != 10 {
		t.Fatalf("request rank = %+v, %v", requestRank, err)
	}
	taskRank, err := TaskWorkRank(q, 2)
	if err != nil || taskRank.Tier != 0 || taskRank.Since != 10 {
		t.Fatalf("task rank = %+v, %v", taskRank, err)
	}
	if _, err := q.Exec("UPDATE tasks SET opened_by = 'p1' WHERE id = 2"); err != nil {
		t.Fatal(err)
	}
	taskRank, err = TaskWorkRank(q, 2)
	if err != nil || taskRank.Tier != 0 || taskRank.Since != 10 {
		t.Fatalf("person child rank = %+v, %v", taskRank, err)
	}
}

func TestTaskRankKeepsALaterPersonRequest(t *testing.T) {
	q := storetest.Open(t)
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, priority) VALUES(1, 'work', 'a2', 'a1', 1, 3)"); err != nil {
		t.Fatal(err)
	}
	rid := ask(t, q, "p1", "a2", "please continue", "ask")
	if _, err := store.ExecRequests(q, "UPDATE @requests SET ts = 50 WHERE id = ?", rid); err != nil {
		t.Fatal(err)
	}
	if err := db.LinkRequest(q, 1, rid); err != nil {
		t.Fatal(err)
	}
	rank, err := TaskWorkRank(q, 1)
	if err != nil || rank.Tier != 0 || rank.Since != 50 {
		t.Fatalf("rank = %+v, %v", rank, err)
	}
}

func TestPersonStoreRequestsAreRankedThroughTheView(t *testing.T) {
	q := storetest.Open(t)
	if err := store.AttachPerson(q, "p1", store.PersonStorePath(t.TempDir(), "p1")); err != nil {
		t.Fatal(err)
	}
	rid := ask(t, q, "p1", "a2", "work", "say")
	if _, err := store.ExecRequests(q, "UPDATE @requests SET ts = 25 WHERE id = ?", rid); err != nil {
		t.Fatal(err)
	}
	rank, err := RequestRanks(q, []*db.Request{{ID: rid}})
	if err != nil || rank.Tier != 0 || rank.Since != 25 {
		t.Fatalf("rank = %+v, %v", rank, err)
	}
	descendant, err := db.AddRequest(q, db.NewRequest{Requester: "a2", Target: "a3", Body: "delegate", Kind: "task", ChainID: strconv.FormatInt(rid, 10), ChainDepth: 1})
	if err != nil {
		t.Fatal(err)
	}
	rank, err = RequestRanks(q, []*db.Request{{ID: descendant}})
	if err != nil || rank.Tier != 0 || rank.Since != 25 {
		t.Fatalf("descendant rank = %+v, %v", rank, err)
	}
}

func TestPersonOpenedTaskRanksFromWhenItWasAsked(t *testing.T) {
	q := storetest.Open(t)
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_at, priority) VALUES(1, 'work', 'a2', 'p1', 10, 50, 3)"); err != nil {
		t.Fatal(err)
	}
	rank, err := TaskWorkRank(q, 1)
	if err != nil || rank.Tier != 0 || rank.Since != 10 {
		t.Fatalf("rank = %+v, %v", rank, err)
	}
}
