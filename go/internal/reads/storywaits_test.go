package reads

import (
	"reflect"
	"testing"
)

func TestStoryWaitEdgesUseOnlyRecordedWaits(t *testing.T) {
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, own_part) VALUES(1, 'old', 'a1', 'p1', 1, NULL, NULL), (2, 'old child', 'a2', 'a1', 1, 1, NULL), (3, 'story', 'a1', 'p1', 1, NULL, 'open'), (4, 'story child', 'a2', 'a1', 1, 3, NULL)")
	edges, err := e.waitEdgesOf()
	if err != nil {
		t.Fatal(err)
	}
	if got := edges.waitsOn(1); !reflect.DeepEqual(got, []int64{2}) {
		t.Fatalf("old waits: %v", got)
	}
	if got := edges.waitsOn(3); len(got) != 0 {
		t.Fatalf("story waits: %v", got)
	}
	run(t, e, "INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(3, 4, 2)")
	edges, err = e.waitEdgesOf()
	if err != nil {
		t.Fatal(err)
	}
	if got := edges.waitsOn(3); !reflect.DeepEqual(got, []int64{4}) {
		t.Fatalf("recorded wait: %v", got)
	}
}

func TestPlacedWorkDoesNotHoldTheStoryOnTheBoard(t *testing.T) {
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, own_part) VALUES(1, 'story', 'a1', 'p1', 1, NULL, 'open'), (2, 'child', 'a2', 'a1', 1, 1, NULL)")
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, edge_ok) VALUES(1, 1, 'a1', 'a2', 'work', 'queued', 'task', 1)")
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(2, 1)")
	const notBlocked = false
	got, err := e.heldBy(1, "a1", notBlocked)
	if err != nil {
		t.Fatal(err)
	}
	if got["kind"] == "sub_task" || got["kind"] == "held_as_sub_task" {
		t.Fatalf("placed work holds its story: %v", got)
	}
}
