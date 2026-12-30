package taskwrites

import (
	"database/sql"
	"testing"

	"github.com/handline/handline/go/kit/sqltext"
)

func storyOK(t *testing.T, run func(string, string, string, string) map[string]any, actor, method, call, params string) {
	t.Helper()
	if got := run(actor, method, call, params); got["error"] != nil {
		t.Fatalf("%s: %v", call, got)
	}
}

func storyRows(t *testing.T, db *sql.DB, query sqltext.SQL, want int) {
	t.Helper()
	if got := count(t, db, query); got != want {
		t.Fatalf("%s: got %d, want %d", query, got, want)
	}
}

func storyOwnerFreed(t *testing.T, teller *fakeTeller) {
	t.Helper()
	if len(teller.edited) == 0 || len(teller.edited[0].Freed) == 0 || teller.edited[0].Freed[0] != "boss" {
		t.Fatalf("story owner not advanced: %+v", teller.edited)
	}
}

func TestStoryChildResultReachesItsOpenerWithoutAWait(t *testing.T) {
	sdb, _, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, own_part) VALUES(1, 'story', 'boss', 'p1', 1, 'open')",
		"INSERT INTO tasks(id, title, owner, opened_by, parent_task, created_at) VALUES(2, 'child', 'w', 'boss', 1, 1)")
	storyOK(t, run, "w", "task.done", "done-child", `,"task":2,"evidence":"finished"`)
	storyRows(t, sdb, "SELECT COUNT(*) FROM requests WHERE target='boss' AND body LIKE '%finished%'", 1)
}

func TestStoryOwnerHearsFailureOfWorkOpenedByAnotherAgent(t *testing.T) {
	sdb, _, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'open')",
		"INSERT INTO tasks(id, title, owner, opened_by, parent_task, request, queued_by, created_at) VALUES(2, 'child', 'w', 'mgr', 1, 1, 'mgr', 1)")
	storyOK(t, run, "w", "task.done", "child-fails", `,"task":2,"evidence":"FAILED: could not build"`)
	storyRows(t, sdb, "SELECT COUNT(*) FROM requests WHERE target='boss' AND body LIKE '%FAILED: could not build%'", 1)
}

func TestStoryTurnIsNotToldTwiceWhenItsExplicitChildFails(t *testing.T) {
	for _, test := range []struct {
		name   string
		queued bool
		want   int
	}{{"given story", true, 0}, {"draft story", false, 1}} {
		t.Run(test.name, func(t *testing.T) {
			sdb, _, run := reportEnv(t,
				"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'open')",
				"INSERT INTO tasks(id, title, owner, opened_by, parent_task, request, queued_by, created_at) VALUES(2, 'child', 'w', 'mgr', 1, 1, 'mgr', 1)",
				"INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'mgr', 'work on it', 'boss', 1)",
				"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 2, 1)")
			if test.queued {
				execArgs(t, sdb, "UPDATE tasks SET queued_by='p1' WHERE id=1")
			}
			storyOK(t, run, "w", "task.done", "explicit-child-fails", `,"task":2,"evidence":"FAILED: could not build"`)
			// Only a given story's unblock path will tell its acting agent.
			storyRows(t, sdb, "SELECT COUNT(*) FROM requests WHERE target='mgr' AND body LIKE '%FAILED: could not build%'", test.want)
		})
	}
}

func TestDraftStoryOpenerHearsItsExplicitChildFail(t *testing.T) {
	sdb, _, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'open')",
		"INSERT INTO tasks(id, title, owner, opened_by, parent_task, request, queued_by, created_at) VALUES(2, 'child', 'w', 'boss', 1, 1, 'boss', 1)",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 2, 1)")
	storyOK(t, run, "w", "task.done", "draft-parent-child-fails", `,"task":2,"evidence":"FAILED: could not build"`)
	storyRows(t, sdb, "SELECT COUNT(*) FROM requests WHERE target='boss' AND body LIKE '%FAILED: could not build%'", 1)
}

func TestStoryReturnsToMakerAfterTheLanderFinishesItsPart(t *testing.T) {
	x := newSendBackFixture(t)
	execArgs(t, x.d, "UPDATE tasks SET owner=?, request=1, own_part='open' WHERE id=1", x.lander)
	execArgs(t, x.d, "INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, request, queued_by) VALUES(9, 'work', ?, ?, 1, 1, 1, ?)", x.other, x.worker, x.worker)
	execArgs(t, x.d, `INSERT INTO events(ts, agent, kind, payload) VALUES(1, ?, 'task_handoff', json_object('task_id',1,'from',?,'to',?))`, x.worker, x.worker, x.lander)
	if got := x.as(x.lander, "task.done", `"task":1,"evidence":"landed",`); got["error"] != nil {
		t.Fatalf("lander finish: %v", got)
	}
	if !x.owns(1, x.worker) {
		t.Fatal("story was not returned to its maker")
	}
}

func TestStoryOwnPartFinishesBeforeItsGivenChildren(t *testing.T) {
	sdb, teller, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'open')",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, queued_by, request) VALUES(2, 'child', 'w', 'boss', 1, 1, 'boss', 1), (3, 'outside', 'mgr', 'p1', 1, NULL, 'p1', 3), (4, 'same', 'w', 'boss', 1, 1, 'boss', 1)",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(3, 1, 1), (4, 1, 1)")
	if got := run("boss", "task.done", "finish-own", `,"task":1,"evidence":"my part is ready"`); got["error"] != nil {
		t.Fatalf("finish own part: %v", got)
	}
	if got := count(t, sdb, "SELECT COUNT(*) FROM tasks WHERE id=1 AND own_part='done' AND done_evidence IS NULL"); got != 1 {
		t.Fatalf("own part not kept, got %d", got)
	}
	if state := taskState(t, sdb, 1); state != "queued" {
		t.Fatalf("story must return to its owner after the children: %s", state)
	}
	if got := count(t, sdb, "SELECT COUNT(*) FROM task_blocks WHERE (task_id=1 AND blocks_on IN (2,4)) OR (task_id=3 AND blocks_on=1)"); got != 3 {
		t.Fatalf("story and outside waits: %d", got)
	}
	if got := count(t, sdb, "SELECT COUNT(*) FROM task_blocks WHERE task_id=4 AND blocks_on=1"); got != 0 {
		t.Fatal("same-request work still waits for the finished part")
	}
	if got := count(t, sdb, "SELECT COUNT(*) FROM task_comments WHERE task_id=1 AND body='my part is ready'"); got != 1 {
		t.Fatalf("own-part evidence comments: %d", got)
	}
	if len(teller.done) != 1 || teller.done[0] != "T1 boss boss 0 false" {
		t.Fatalf("partial finish telling: %v", teller.done)
	}
}

func TestNewRequestStaysOpenUntilItsWorkEnds(t *testing.T) {
	sdb, _, run := reportEnv(t)
	if got := run("human", "task.new", "request", `,"owner":"boss","title":"request","body":"work"`); got["error"] != nil {
		t.Fatalf("request: %v", got)
	}
	if got := run("boss", "task.new", "work", `,"owner":"w","title":"work","body":"do it"`); got["error"] != nil {
		t.Fatalf("work: %v", got)
	}
	if count(t, sdb, "SELECT COUNT(*) FROM tasks WHERE id=2 AND parent_task=1 AND request=1") != 1 {
		t.Fatal("work was not placed under the new request")
	}
	if got := run("boss", "task.done", "own-part", `,"task":1,"evidence":"my part"`); got["error"] != nil {
		t.Fatalf("own part: %v", got)
	}
	if count(t, sdb, "SELECT COUNT(*) FROM tasks WHERE id=1 AND own_part='done' AND done_evidence IS NULL") != 1 {
		t.Fatal("the request ended before its work")
	}
	if got := run("w", "task.done", "work-done", `,"task":2,"evidence":"finished"`); got["error"] != nil {
		t.Fatalf("finish work: %v", got)
	}
	if got := run("boss", "task.done", "story-done", `,"task":1,"evidence":"whole result"`); got["error"] != nil {
		t.Fatalf("finish story: %v", got)
	}
	if count(t, sdb, "SELECT COUNT(*) FROM tasks WHERE id=1 AND done_evidence='whole result'") != 1 {
		t.Fatal("the story did not close with the whole result")
	}
}

func TestPersonCannotFinishAStoryWithGivenWork(t *testing.T) {
	sdb, _, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'open', 'p1')",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, request, queued_by) VALUES(2, 'work', 'w', 'boss', 1, 1, 1, 'boss')")
	if got := run("human", "task.done", "person-finish", `,"task":1,"evidence":"finished"`); got["error"] == nil {
		t.Fatalf("person finished the story with work open: %v", got)
	}
	storyRows(t, sdb, "SELECT COUNT(*) FROM tasks WHERE id=1 AND own_part='open' AND done_evidence IS NULL", 1)
}

func TestQueueingStoryDraftReopensAndWaits(t *testing.T) {
	sdb, _, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, done_evidence, done_at) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'done', 'finished', 2)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, request) VALUES(2, 'draft', 'w', 'boss', 1, 1, 1)")
	storyOK(t, run, "boss", "task.queue", "queue-draft", `,"tasks":[2]`)
	storyRows(t, sdb, "SELECT COUNT(*) FROM tasks WHERE id=1 AND own_part='done' AND done_evidence IS NULL", 1)
	storyRows(t, sdb, "SELECT COUNT(*) FROM task_blocks WHERE task_id=1 AND blocks_on=2", 1)
}

func TestQueueingDraftUnderDiscardedStoryIsRefused(t *testing.T) {
	sdb, _, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, discarded_by, discarded_at) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'done', 'p1', 2)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, request) VALUES(2, 'draft', 'w', 'boss', 1, 1, 1)")
	if got := run("boss", "task.queue", "queue-discarded", `,"tasks":[2]`); got["error"] == nil {
		t.Fatalf("queue accepted: %v", got)
	}
	storyRows(t, sdb, "SELECT COUNT(*) FROM tasks WHERE id=2 AND queued_by IS NOT NULL", 0)
}

func TestDiscardingLastStoryChildReleasesWithoutAskingThePerson(t *testing.T) {
	sdb, teller, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, request, own_part) VALUES(1, 'story', 'boss', 'p1', 1, 'p1', 1, 'done')",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, queued_by, request) VALUES(2, 'child', 'w', 'boss', 1, 1, 'boss', 1)",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 2, 1)")
	if got := run("boss", "task.discard", "discard-child", `,"task":2,"reason":"not needed"`); got["error"] != nil {
		t.Fatalf("discard: %v", got)
	}
	if got := count(t, sdb, "SELECT COUNT(*) FROM task_blocks WHERE task_id=1 AND blocks_on=2"); got != 0 {
		t.Fatal("discarded child still blocks the story")
	}
	if got := count(t, sdb, "SELECT COUNT(*) FROM task_turns WHERE task_id=1 AND agent='p1'"); got != 0 {
		t.Fatal("discard put a turn on the person")
	}
	if len(teller.freed) != 1 || teller.freed[0] != "boss" {
		t.Fatalf("story owner was not advanced: %v", teller.freed)
	}
}

func TestParkingLastStoryChildReleasesItsOwner(t *testing.T) {
	sdb, teller, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, request, own_part) VALUES(1, 'story', 'boss', 'p1', 1, 'p1', 1, 'done')",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, queued_by, request) VALUES(2, 'child', 'w', 'boss', 1, 1, 'boss', 1)",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 2, 1)")
	storyOK(t, run, "boss", "task.draft", "park-child", `,"tasks":[2]`)
	storyRows(t, sdb, "SELECT COUNT(*) FROM task_blocks WHERE task_id=1 AND blocks_on=2", 0)
	storyOwnerFreed(t, teller)
}

func TestReopeningStoryStartsItsOwnPartAgain(t *testing.T) {
	sdb, _, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, done_evidence, done_at) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'done', 'finished', 2)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, done_evidence, done_at) VALUES(2, 'old child', 'w', 'boss', 1, 1, 'finished', 2), (3, 'old grandchild', 'w', 'boss', 1, 2, 'finished', 2)",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 2, 1), (1, 3, 1)")
	if got := run("boss", "task.reopen", "reopen-story", `,"task":1,"note":"another pass"`); got["error"] != nil {
		t.Fatalf("reopen: %v", got)
	}
	if got := count(t, sdb, "SELECT COUNT(*) FROM tasks WHERE id=1 AND own_part='open' AND done_evidence IS NULL"); got != 1 {
		t.Fatal("manual reopen did not restart the own part")
	}
	if got := count(t, sdb, "SELECT COUNT(*) FROM task_blocks WHERE task_id=1 AND blocks_on IN (2,3)"); got != 0 {
		t.Fatal("manual reopen kept the old finished child wait")
	}
}

func TestStoryCycleIncludesItsChildrenForOutsideWaits(t *testing.T) {
	sdb, _, _ := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'open')",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, request, queued_by) VALUES(2, 'child', 'w', 'boss', 1, 1, 1, 'boss'), (3, 'outside', 'mgr', 'p1', 1, NULL, 3, 'p1')",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(3, 1, 1)")
	tx, err := sdb.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if why, err := recordBlock(tx, 2, 3, "boss"); err != nil || why == "" {
		t.Fatalf("cycle accepted: %q %v", why, err)
	}
	if why, err := recordBlock(tx, 2, 1, "boss"); err != nil || why != "" {
		t.Fatalf("own part wait refused: %q %v", why, err)
	}
}

func TestFinishedStoryPartRefusesNewSameRequestWaits(t *testing.T) {
	sdb, _, _ := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'done')",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, queued_by) VALUES(2, 'same', 'w', 'boss', 1, 1, 'boss'), (3, 'outside', 'mgr', 'p1', 1, 3, 'p1')")
	tx, err := sdb.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if why, err := recordBlock(tx, 2, 1, "boss"); err != nil || why == "" {
		t.Fatalf("same-request wait accepted: %q %v", why, err)
	}
	if why, err := recordBlock(tx, 3, 1, "boss"); err != nil || why != "" {
		t.Fatalf("outside wait refused: %q %v", why, err)
	}
}

func TestNewRequestWorkIsPlacedWithoutHoldingTheStory(t *testing.T) {
	sdb, _, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'open', 'p1')",
		"INSERT INTO agent_state(agent, state, current_task, updated) VALUES('boss', 'IDLE', 1, 1)")
	for _, test := range []struct{ rid, params string }{
		{"default", `,"owner":"w","title":"default child","body":"work"`},
		{"request", `,"owner":"w","title":"requested child","body":"work","request":1`},
	} {
		if got := run("boss", "task.new", test.rid, test.params); got["error"] != nil {
			t.Fatalf("%s: %v", test.rid, got)
		}
	}
	if got := count(t, sdb, "SELECT COUNT(*) FROM tasks WHERE parent_task=1 AND request=1"); got != 2 {
		t.Fatalf("placed work: %d", got)
	}
	if got := count(t, sdb, "SELECT COUNT(*) FROM task_blocks WHERE task_id=1"); got != 0 {
		t.Fatalf("story has %d implicit waits", got)
	}
	if got := count(t, sdb, "SELECT COUNT(*) FROM agent_state WHERE agent='boss' AND current_task=1"); got != 1 {
		t.Fatal("the story's agent lost its own work")
	}
}

func TestExplicitStoryParentWaitsExceptForDrafts(t *testing.T) {
	sdb, _, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'open', 'p1')")
	if got := run("boss", "task.new", "explicit", `,"owner":"w","title":"explicit child","body":"work","parent":1`); got["error"] != nil {
		t.Fatalf("explicit child: %v", got)
	}
	if got := run("boss", "task.new", "draft", `,"owner":"w","title":"draft child","body":"work","parent":1,"draft":true`); got["error"] != nil {
		t.Fatalf("draft child: %v", got)
	}
	if got := count(t, sdb, "SELECT COUNT(*) FROM task_blocks b JOIN tasks t ON t.id=b.blocks_on WHERE b.task_id=1 AND t.title='explicit child'"); got != 1 {
		t.Fatal("explicit child does not hold the story")
	}
	if got := count(t, sdb, "SELECT COUNT(*) FROM task_blocks b JOIN tasks t ON t.id=b.blocks_on WHERE b.task_id=1 AND t.title='draft child'"); got != 0 {
		t.Fatal("draft child holds the story")
	}
}

func TestDefaultStoryChildCanWaitForItsOwnPart(t *testing.T) {
	sdb, _, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'open', 'p1')",
		"INSERT INTO agent_state(agent, state, current_task, updated) VALUES('boss', 'IDLE', 1, 1)")
	storyOK(t, run, "boss", "task.new", "child-wait", `,"owner":"w","title":"wait for own part","body":"work","blocked_by":[1]`)
	storyRows(t, sdb, "SELECT COUNT(*) FROM task_blocks b JOIN tasks t ON t.id=b.task_id WHERE t.title='wait for own part' AND b.blocks_on=1", 1)
}

func TestExplicitStoryDraftCanWaitForItsOwnPart(t *testing.T) {
	sdb, _, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'open', 'p1')")
	if got := run("boss", "task.new", "draft-wait", `,"owner":"w","title":"draft wait","body":"work","parent":1,"draft":true,"blocked_by":[1]`); got["error"] != nil {
		t.Fatalf("draft own-part wait: %v", got)
	}
	if count(t, sdb, "SELECT COUNT(*) FROM task_blocks b JOIN tasks t ON t.id=b.task_id WHERE t.title='draft wait' AND b.blocks_on=1") != 1 {
		t.Fatal("the draft does not wait for the own part")
	}
}

func TestEditingRequestPlacesWorkUnderTheStory(t *testing.T) {
	sdb, _, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'open', 'p1')",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(2, 'work', 'w', 'boss', 1, 'boss')")
	storyOK(t, run, "boss", "task.edit", "serve-story", `,"task":2,"request":1`)
	storyRows(t, sdb, "SELECT COUNT(*) FROM tasks WHERE id=2 AND request=1 AND parent_task=1", 1)
	storyRows(t, sdb, "SELECT COUNT(*) FROM task_blocks WHERE task_id=1 AND blocks_on=2", 0)
}

func TestEditingRequestReopensStoryAndDropsFinishedPartWait(t *testing.T) {
	sdb, _, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by, done_evidence, done_at) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'done', 'p1', 'done', 2)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(2, 'work', 'w', 'boss', 1, 'boss')",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(2, 1, 1)")
	if got := run("boss", "task.edit", "serve-ended-story", `,"task":2,"request":1`); got["error"] != nil {
		t.Fatalf("edit request: %v", got)
	}
	if count(t, sdb, "SELECT COUNT(*) FROM tasks WHERE id=1 AND own_part='done' AND done_evidence IS NULL") != 1 {
		t.Fatal("story did not reopen")
	}
	if count(t, sdb, "SELECT COUNT(*) FROM task_blocks WHERE task_id=2 AND blocks_on=1") != 0 || count(t, sdb, "SELECT COUNT(*) FROM task_blocks WHERE task_id=1 AND blocks_on=2") != 1 {
		t.Fatal("story waits were not reconciled")
	}
}

func TestEditingRequestRejectsCycleWhenStoryReopens(t *testing.T) {
	sdb, _, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by, done_evidence) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'done', 'p1', 'finished'), (3, 'other', 'mgr', 'boss', 1, 3, 'open', 'boss', NULL)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(2, 'work', 'w', 'boss', 1, 'boss')",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(2, 3, 1), (3, 1, 1)")
	if got := run("boss", "task.edit", "serve-cycle", `,"task":2,"request":1`); got["error"] == nil {
		t.Fatalf("edit created a cycle: %v", got)
	}
	storyRows(t, sdb, "SELECT COUNT(*) FROM tasks WHERE id=2 AND parent_task IS NULL AND request IS NULL", 1)
}

func TestStoryClosesWithOnlyDraftsAndReopensWhenOneIsQueued(t *testing.T) {
	sdb, _, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'open', 'p1')",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, request) VALUES(2, 'draft', 'w', 'boss', 1, 1, 1)",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(2, 1, 1)")
	if got := run("boss", "task.done", "close-story", `,"task":1,"evidence":"finished"`); got["error"] != nil {
		t.Fatalf("close story: %v", got)
	}
	if got := count(t, sdb, "SELECT COUNT(*) FROM tasks WHERE id=1 AND own_part='done' AND done_evidence='finished'"); got != 1 {
		t.Fatal("story did not close")
	}
	if got := count(t, sdb, "SELECT COUNT(*) FROM task_blocks WHERE task_id=2 AND blocks_on=1"); got != 0 {
		t.Fatal("draft still waits on the closed story")
	}
	if got := run("boss", "task.queue", "queue-later", `,"tasks":[2]`); got["error"] != nil {
		t.Fatalf("queue draft: %v", got)
	}
	if got := count(t, sdb, "SELECT COUNT(*) FROM tasks WHERE id=1 AND own_part='done' AND done_evidence IS NULL"); got != 1 {
		t.Fatal("story did not reopen when the draft was given")
	}
}

func TestLastGrandchildFinishReleasesItsStory(t *testing.T) {
	sdb, teller, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'done', 'p1')",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, request, queued_by, done_evidence, done_at) VALUES(2, 'ended child', 'w', 'boss', 1, 1, 1, 'boss', 'done', 2), (3, 'grandchild', 'w', 'boss', 1, 2, 1, 'boss', NULL, NULL)",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 3, 1)")
	storyOK(t, run, "w", "task.done", "finish-grandchild", `,"task":3,"evidence":"finished"`)
	storyRows(t, sdb, "SELECT COUNT(*) FROM task_blocks WHERE task_id=1 AND blocks_on=3", 0)
	storyOwnerFreed(t, teller)
}

func TestReopeningGrandchildUnderEndedTaskReopensStory(t *testing.T) {
	sdb, _, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by, done_evidence, done_at) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'done', 'p1', 'finished', 2)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, request, queued_by, done_evidence, done_at) VALUES(2, 'ended child', 'w', 'boss', 1, 1, 1, 'boss', 'done', 2), (3, 'ended grandchild', 'w', 'boss', 1, 2, 1, 'boss', 'done', 2)")
	if got := run("boss", "task.reopen", "reopen-grandchild", `,"task":3,"note":"more work"`); got["error"] != nil {
		t.Fatalf("reopen: %v", got)
	}
	if count(t, sdb, "SELECT COUNT(*) FROM tasks WHERE id=1 AND own_part='done' AND done_evidence IS NULL") != 1 || count(t, sdb, "SELECT COUNT(*) FROM task_blocks WHERE task_id=1 AND blocks_on=3") != 1 {
		t.Fatal("the story did not reopen and wait for its grandchild")
	}
}

func TestNewGrandchildReleasesAStoryAlreadyBackInHand(t *testing.T) {
	sdb, teller, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'done', 'p1')",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, request, queued_by, done_evidence, done_at) VALUES(2, 'ended child', 'w', 'boss', 1, 1, 1, 'boss', 'finished', 2)",
		"INSERT INTO agent_state(agent, state, current_task, updated) VALUES('boss', 'IDLE', 1, 1)")
	storyOK(t, run, "boss", "task.new", "new-grandchild", `,"owner":"w","title":"more work","body":"do it","parent":2`)
	storyRows(t, sdb, "SELECT COUNT(*) FROM agent_state WHERE agent='boss' AND current_task=1", 0)
	storyOwnerFreed(t, teller)
}

func TestReopeningWorkReleasesAStoryAlreadyBackInHand(t *testing.T) {
	sdb, _, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'done', 'p1')",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, request, queued_by, done_evidence, done_at) VALUES(2, 'child', 'w', 'boss', 1, 1, 1, 'boss', 'finished', 2)",
		"INSERT INTO agent_state(agent, state, current_task, updated) VALUES('boss', 'IDLE', 1, 1)")
	storyOK(t, run, "boss", "task.reopen", "reopen-work", `,"task":2,"note":"more work"`)
	storyRows(t, sdb, "SELECT COUNT(*) FROM agent_state WHERE agent='boss' AND current_task=1", 0)
}

func TestHandingADraftToAnAgentMakesItsStoryWait(t *testing.T) {
	sdb, teller, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'done', 'p1')",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, request) VALUES(2, 'draft', 'w', 'boss', 1, 1, 1)",
		"INSERT INTO agent_state(agent, state, current_task, updated) VALUES('boss', 'IDLE', 1, 1)")
	storyOK(t, run, "boss", "task.handoff", "give-draft", `,"task":2,"to":"mgr","note":"please do it"`)
	storyRows(t, sdb, "SELECT COUNT(*) FROM task_blocks WHERE task_id=1 AND blocks_on=2", 1)
	storyRows(t, sdb, "SELECT COUNT(*) FROM agent_state WHERE agent='boss' AND current_task=1", 0)
	if len(teller.handed) != 1 || len(teller.handed[0].Freed) != 1 || teller.n(teller.handed[0].Freed[0]) != "boss" {
		t.Fatalf("story owner was not advanced: %+v", teller.handed)
	}
}

func TestMovingSubtreeUnderStoryUpdatesItsRequest(t *testing.T) {
	sdb, _, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'open', 'p1')",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, queued_by, done_evidence) VALUES(2, 'work', 'w', 'boss', 1, NULL, 'boss', NULL), (3, 'ended child', 'mgr', 'boss', 1, 2, 'boss', 'done')")
	storyOK(t, run, "boss", "task.edit", "move-under", `,"task":2,"parent":1`)
	storyRows(t, sdb, "SELECT COUNT(*) FROM tasks WHERE id IN (2,3) AND request=1", 2)
}

func TestMovingIndependentRequestKeepsItsSubtree(t *testing.T) {
	sdb, _, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'open', 'p1'), (2, 'other request', 'w', 'boss', 1, 2, 'open', 'boss')",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, request, queued_by) VALUES(3, 'child', 'mgr', 'boss', 1, 2, 2, 'boss')")
	if got := run("boss", "task.edit", "move-root", `,"task":2,"parent":1`); got["error"] != nil {
		t.Fatalf("move: %v", got)
	}
	if got := count(t, sdb, "SELECT COUNT(*) FROM tasks WHERE id IN (2,3) AND request=2"); got != 2 {
		t.Fatalf("independent request changed: %d", got)
	}
	if got := count(t, sdb, "SELECT COUNT(*) FROM task_blocks WHERE task_id=1 AND blocks_on=2"); got != 1 {
		t.Fatal("the containing story does not wait on the independent request")
	}
}

func TestMergeMovesWorkBetweenStoriesAndReleasesTheOldStory(t *testing.T) {
	sdb, teller, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by) VALUES(1, 'old story', 'boss', 'p1', 1, 1, 'done', 'p1'), (4, 'new story', 'boss', 'p1', 1, 4, 'open', 'p1')",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, request, queued_by) VALUES(2, 'source', 'w', 'boss', 1, 1, 1, 'boss'), (3, 'child', 'mgr', 'boss', 1, 2, 1, 'boss')",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 2, 1), (2, 3, 1)")
	storyOK(t, run, "boss", "task.merge", "merge-work", `,"into":4,"tasks":[2]`)
	storyRows(t, sdb, "SELECT COUNT(*) FROM tasks WHERE id=3 AND parent_task=4 AND request=4", 1)
	storyRows(t, sdb, "SELECT COUNT(*) FROM task_blocks WHERE task_id=1", 0)
	storyOwnerFreed(t, teller)
}

func TestMovingGuessedRequestJoinsOnlyWhenNobodyServesIt(t *testing.T) {
	sdb, _, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'open', 'p1'), (2, 'unserved guess', 'w', 'boss', 1, 2, 'open', 'boss'), (3, 'served guess', 'w', 'boss', 1, 3, 'open', 'boss')",
		"UPDATE tasks SET from_request=98+id WHERE id IN (2,3)",
		"UPDATE tasks SET reporter='mgr' WHERE id=2",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, queued_by) VALUES(4, 'serves guess', 'mgr', 'boss', 1, 3, 'boss')")
	for _, task := range []struct{ id, call string }{{"2", "unserved"}, {"3", "served"}} {
		if got := run("boss", "task.edit", task.call, `,"task":`+task.id+`,"parent":1`); got["error"] != nil {
			t.Fatalf("move %s: %v", task.call, got)
		}
	}
	if got := count(t, sdb, "SELECT COUNT(*) FROM tasks WHERE id=2 AND request=1 AND own_part IS NULL AND from_request IS NULL"); got != 1 {
		t.Fatal("the unserved guessed request did not join the story")
	}
	if got := count(t, sdb, "SELECT COUNT(*) FROM tasks WHERE id=3 AND request=3 AND own_part='open' AND from_request=101"); got != 1 {
		t.Fatal("the served guessed request did not keep its identity")
	}
}

func TestMovingLastWorkOutOfFinishedStoryReleasesIt(t *testing.T) {
	sdb, teller, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'done', 'p1')",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, request, queued_by) VALUES(2, 'work', 'w', 'boss', 1, 1, 1, 'boss')",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 2, 1)")
	if got := run("boss", "task.edit", "move-top", `,"task":2,"no_parent":true`); got["error"] != nil {
		t.Fatalf("move: %v", got)
	}
	if got := count(t, sdb, "SELECT COUNT(*) FROM tasks WHERE id=2 AND parent_task IS NULL AND request IS NULL"); got != 1 {
		t.Fatal("work still serves the story")
	}
	if got := count(t, sdb, "SELECT COUNT(*) FROM task_blocks WHERE task_id=1 AND blocks_on=2"); got != 0 {
		t.Fatal("story still waits for the moved work")
	}
	if len(teller.edited) == 0 || len(teller.edited[0].Freed) == 0 {
		t.Fatal("story owner was not advanced")
	}
}

func TestMovingAStoryWaiterRespectsItsOwnPart(t *testing.T) {
	for _, part := range []string{"open", "done"} {
		t.Run(part, func(t *testing.T) {
			sdb, _, run := reportEnv(t,
				"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'open', 'p1')",
				"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(2, 'work', 'w', 'boss', 1, 'boss')",
				"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(2, 1, 1)")
			execArgs(t, sdb, "UPDATE tasks SET own_part=? WHERE id=1", part)
			got := run("boss", "task.edit", "move-waiter", `,"task":2,"parent":1`)
			if part == "open" {
				if got["error"] == nil {
					t.Fatalf("move created a cycle: %v", got)
				}
				if count(t, sdb, "SELECT COUNT(*) FROM tasks WHERE id=2 AND parent_task IS NULL AND request IS NULL") != 1 {
					t.Fatal("refused move was not rolled back")
				}
				return
			}
			if got["error"] != nil {
				t.Fatalf("move: %v", got)
			}
			if count(t, sdb, "SELECT COUNT(*) FROM task_blocks WHERE task_id=2 AND blocks_on=1") != 0 {
				t.Fatal("work still waits on the finished own part")
			}
		})
	}
}

func TestMovingWorkUnderStoryRefusesAnOutsideWaitCycle(t *testing.T) {
	sdb, _, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'open', 'p1'), (3, 'outside', 'mgr', 'boss', 1, 3, 'open', 'boss')",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(2, 'work', 'w', 'boss', 1, 'boss')",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(2, 3, 1), (3, 1, 1)")
	if got := run("boss", "task.edit", "move-cycle", `,"task":2,"parent":1`); got["error"] == nil {
		t.Fatalf("cycle accepted: %v", got)
	}
	if count(t, sdb, "SELECT COUNT(*) FROM tasks WHERE id=2 AND parent_task IS NULL AND request IS NULL") != 1 {
		t.Fatal("refused move was not rolled back")
	}
}

func TestMovingIndependentWaiterUnderFinishedStoryRefusesCycle(t *testing.T) {
	sdb, _, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by, done_evidence) VALUES(1, 'finished story', 'boss', 'p1', 1, 1, 'done', 'p1', 'finished'), (2, 'other request', 'w', 'boss', 1, 2, 'open', 'boss', NULL)",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(2, 1, 1)")
	if got := run("boss", "task.edit", "move-independent-waiter", `,"task":2,"parent":1`); got["error"] == nil {
		t.Fatalf("move made the reopened story and the independent request wait on each other: %v", got)
	}
	storyRows(t, sdb, "SELECT COUNT(*) FROM tasks WHERE id=2 AND parent_task IS NULL AND request=2", 1)
}

func TestQueueingGrandchildUnderDiscardedStoryIsRefused(t *testing.T) {
	sdb, _, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, discarded_by, discarded_at) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'done', 'p1', 2)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, request) VALUES(2, 'child', 'w', 'boss', 1, 1, 1), (3, 'draft', 'w', 'boss', 1, 2, 1)")
	if got := run("boss", "task.queue", "queue-grandchild", `,"tasks":[3]`); got["error"] == nil {
		t.Fatalf("queue accepted: %v", got)
	}
	if got := count(t, sdb, "SELECT COUNT(*) FROM tasks WHERE id=3 AND queued_by IS NOT NULL"); got != 0 {
		t.Fatal("the refused draft was queued")
	}
}

func TestLastOfTwoChildrenReleasesTheStoryOnce(t *testing.T) {
	sdb, teller, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'done', 'p1')",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, request, queued_by) VALUES(2, 'first', 'w', 'boss', 1, 1, 1, 'boss'), (3, 'second', 'mgr', 'boss', 1, 1, 1, 'boss')",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 2, 1), (1, 3, 1)")
	if got := run("w", "task.done", "first-finish", `,"task":2,"evidence":"finished"`); got["error"] != nil {
		t.Fatalf("first finish: %v", got)
	}
	if count(t, sdb, "SELECT COUNT(*) FROM task_blocks WHERE task_id=1 AND blocks_on=3") != 1 || len(teller.edited) != 0 {
		t.Fatal("the first finish released the story")
	}
	if got := run("mgr", "task.done", "second-finish", `,"task":3,"evidence":"finished"`); got["error"] != nil {
		t.Fatalf("second finish: %v", got)
	}
	if len(teller.edited) != 1 || len(teller.edited[0].Freed) != 1 || teller.edited[0].Freed[0] != "boss" {
		t.Fatalf("story advances: %+v", teller.edited)
	}
}
