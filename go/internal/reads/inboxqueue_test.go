package reads

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
)

func queueOf(t *testing.T, e *Env, c *rpc.Conn, params map[string]any) map[string]any {
	t.Helper()
	got, err := e.inboxQueue(c, params)
	if err != nil {
		t.Fatal(err)
	}
	return got.(map[string]any)
}

// drawn is the reply as cmd_inbox prints it: only layout is added here, every word of a request and every sentence is the daemon's.
func drawn(q map[string]any, all bool) string {
	var b strings.Builder
	if q["whose"] == actor.OwnerKey {
		lines := q["lines"].([]any)
		if len(lines) == 0 && !all {
			return "nothing needs you\n"
		}
		fmt.Fprintf(&b, "%d waiting. `hl read <id>` shows one whole.\n", q["waiting"])
		for _, l := range lines {
			l := l.(map[string]any)
			mark, behind := ".", ""
			if l["decision"].(bool) {
				mark = "!"
			}
			if n := l["unread"].(int); n > 1 {
				behind = fmt.Sprintf(" (+%d)", n-1)
			}
			fmt.Fprintf(&b, "%s #%-5d %-12s %-9s %s%s\n", mark, l["id"], l["from"], l["kind"], l["line"], behind)
		}
		b.WriteString("`hl say <who> --parent <id> \"<text>\"` replies to one, in its thread.\n")
		if all {
			dealt := q["dealt"].([]any)
			fmt.Fprintf(&b, "\n%d most recent, already dealt with:\n", len(dealt))
			for _, d := range dealt {
				d := d.(map[string]any)
				arrow := "←"
				if d["outgoing"].(bool) {
					arrow = "→"
				}
				fmt.Fprintf(&b, "  #%-5d %s %-12s %-9s %s\n", d["id"], arrow, d["agent"], d["state"], d["line"])
			}
		}
		return b.String()
	}
	if all {
		rows := q["history"].([]any)
		if len(rows) == 0 {
			return fmt.Sprintf("%s: inbox empty\n", q["whose"])
		}
		fmt.Fprintf(&b, "%d total. `hl read <id>` shows one whole.\n", len(rows))
		for _, r := range rows {
			r := r.(map[string]any)
			fmt.Fprintf(&b, "#%-5d from %-12s %-9s depth=%d %s\n", r["id"], r["requester"], r["state"], r["chain_depth"], r["line"])
		}
		return b.String()
	}
	head, ok := q["head"].(map[string]any)
	if !ok {
		return fmt.Sprintf("%s: inbox empty\n", q["whose"])
	}
	fmt.Fprintf(&b, "#%d from %s  depth=%d\n\n%s\n", head["id"], head["requester"], head["chain_depth"], head["body"])
	if w := head["more_waiting_line"].(string); w != "" {
		fmt.Fprintf(&b, "\n%s\n", w)
	}
	fmt.Fprintf(&b, "\n%s. `hl inbox --all` shows the whole queue and its history.\n", head["how_to_close"])
	return b.String()
}

// printsAs holds the reply, drawn, to the recorded output of hl inbox for the same rows
// (testdata/inboxqueue). UPDATE_GOLDEN=1 rewrites the files.
func printsAs(t *testing.T, e *Env, whose, name string) {
	t.Helper()
	for _, all := range []bool{false, true} {
		got := drawn(queueOf(t, e, asFounder, map[string]any{"whose": whose, "all": all}), all)
		file := filepath.Join("testdata", "inboxqueue", name+map[bool]string{false: ".txt", true: "-all.txt"}[all])
		if os.Getenv("UPDATE_GOLDEN") != "" {
			if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if got != string(want) {
			t.Errorf("hl inbox %s (all %v)\ngot:\n%s\nwant:\n%s", whose, all, got, want)
		}
	}
}

func TestInboxQueueOfAnAgentPrintsAsHlInboxDid(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	printsAs(t, e, "bob", "agent-empty") // empty
	long := strings.Repeat("a long first line ", 6)
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, edge_ok, chain_depth) VALUES"+
		"(1, 1, 'amy', 'bob', 'old news', 'landed', 'ask', 1, 0), (2, 2, 'amy', 'bob', 'fyi', 'queued', 'say', 1, 0), "+
		"(3, 3, 'amy', 'bob', ?, 'queued', 'ask', 1, 2), (4, 4, 'cy', 'bob', 'T1 handed to you', 'queued', 'task', 1, 0), "+
		"(5, 5, 'cy', 'bob', 'refused', 'denied', 'ask', 0, 0), (6, 6, 'cy', 'bob', 'taken back', 'withdrawn', 'ask', 1, 0)", long+"\nsecond line")
	printsAs(t, e, "bob", "agent-ask-at-head") // an ask at the head, a say and a task behind it
	got := queueOf(t, e, asBob, nil)
	if head := got["head"].(map[string]any); head["id"] != int64(3) || head["more_waiting"] != 2 || got["newest"] != int64(4) {
		t.Fatalf("the head is the oldest queued request that is not a say, and newest the newest still open: %v", got)
	}
	run(t, e, "UPDATE board_requests SET state = 'landed' WHERE id = 3")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 't', 'bob', 'cy', 1)")
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 4)")
	printsAs(t, e, "bob", "agent-task-at-head") // a task at the head
	run(t, e, "UPDATE board_requests SET state = 'landed' WHERE id = 4")
	printsAs(t, e, "bob", "agent-only-a-say") // only a say left: no head
}

func TestInboxQueueOfAnAgentShowsFirstWhatItCanActOn(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'held up', 'bob', 'cy', 1), (2, 'free', 'bob', 'cy', 1), (9, 'first', 'amy', 'cy', 1)")
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, edge_ok, queue_order) VALUES"+
		"(1, 1, 'cy', 'bob', 'T1 handed to you', 'landed', 'task', 1, 1), (2, 2, 'cy', 'bob', 'T2 handed to you', 'queued', 'task', 1, 2)")
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 1), (2, 2)")
	run(t, e, "INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 9, 1)")
	head := func() any { return queueOf(t, e, asBob, nil)["head"].(map[string]any)["id"] }
	if got := head(); got != int64(2) {
		t.Fatalf("T1 waits on T9, so the head is T2's delivery: %v", got)
	}
	onHold := func(got map[string]any) string {
		var out []string
		for _, h := range got["on_hold"].([]any) {
			m := h.(map[string]any)
			out = append(out, fmt.Sprintf("T%v on %v", m["task"], m["on"]))
		}
		return strings.Join(out, ", ")
	}
	if held := onHold(queueOf(t, e, asBob, nil)); held != "T1 on [9]" {
		t.Fatalf("T1's delivery is on hold behind T9: %s", held)
	}
	// A story waits on an open child of its own as on a blocker: with nothing else to act on there is no head, and when the child ends
	// the story's delivery is the head again.
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, parent_task, created_at) VALUES(3, 'a child', 'amy', 'cy', 2, 1)")
	got := queueOf(t, e, asBob, nil)
	if got["head"] != nil || onHold(got) != "T1 on [9], T2 on [3]" {
		t.Fatalf("with everything waiting there is no head: %v", got)
	}
	// A child the story is also blocked by is one thing it waits on, listed once.
	run(t, e, "INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(2, 3, 1)")
	if held := onHold(queueOf(t, e, asBob, nil)); held != "T1 on [9], T2 on [3]" {
		t.Fatalf("a child that is also a blocker is listed once: %s", held)
	}
	run(t, e, "UPDATE tasks SET done_evidence = 'sha' WHERE id = 3")
	if got := head(); got != int64(2) {
		t.Fatalf("the child done, the story's delivery is the head again: %v", got)
	}
}

func TestInboxShowsBlockedUnsentTask(t *testing.T) {
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'waiting', 'bob', 'cy', 1, 'cy'), (2, 'blocker', 'amy', 'cy', 1, 'cy')")
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, edge_ok) VALUES(1, 1, 'cy', 'bob', 'brief', 'withdrawn', 'task', 1)")
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 1)")
	run(t, e, "INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 2, 1)")
	got := queueOf(t, e, asBob, nil)
	held := got["on_hold"].([]any)
	if len(held) != 1 || held[0].(map[string]any)["task"] != int64(1) || !reflect.DeepEqual(held[0].(map[string]any)["on"], []any{int64(2)}) {
		t.Fatalf("blocked task missing: %v", got)
	}
}

func TestInboxQueueOfTheFounderPrintsAsHlInboxDid(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	printsAs(t, e, actor.OwnerKey, "founder-empty") // nothing waiting
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, edge_ok, landed_at) VALUES"+
		"(1, 10, 'amy', 'p1', 'seen before', 'landed', 'say', 1, 10), (2, 20, 'amy', 'p1', 'report one', 'landed', 'say', 1, 20), "+
		"(3, 30, 'amy', 'p1', 'report two\nmore', 'landed', 'say', 1, 30), (4, 40, 'bob', 'p1', 'which one?', 'queued', 'ask', 1, NULL), "+
		"(5, 50, 'bob', 'p1', 'approve the plan', 'queued', 'task', 1, NULL), (6, 60, 'p1', 'cy', 'do it', 'landed', 'ask', 1, 60), "+
		"(7, 70, 'cy', 'p1', 'done as asked', 'landed', 'say', 1, 70), (8, 80, 'p1', 'cy', 'and this', 'withdrawn', 'ask', 1, NULL), "+
		"(9, 90, 'bob', 'p1', 'old question', 'landed', 'ask', 1, 90), (10, 95, 'dee', 'p1', 'no kind', 'queued', NULL, 1, NULL)")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'decide', 'p1', 'bob', 1)")
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 5)")
	run(t, e, "INSERT INTO cursors(name, row_id, updated) VALUES('for_you_seen:p1:amy', 1, 1)")
	run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES(91, 'p1', 'dismissed', '{"request_id": 9, "by": "p1", "reason": "stale"}')`)
	printsAs(t, e, actor.OwnerKey, "founder-mailbox")
	got := queueOf(t, e, asFounder, nil)
	if got["waiting"] != 7 || got["newest"] != int64(10) || got["head"] != nil || got["dealt"] != nil {
		t.Fatalf("%v", got)
	}
	first := got["lines"].([]any)[0].(map[string]any)
	if name, _ := first["name"].(string); !strings.HasPrefix(name, "msg_") {
		t.Fatalf("a line is named msg_<hash>: %v", first)
	}
	delete(first, "name")
	if want := map[string]any{"id": int64(5), "from": "bob", "kind": "task", "decision": true, "answer": false, "line": "approve the plan", "unread": 1}; !reflect.DeepEqual(first, want) {
		t.Fatalf("a decision comes first: %v", first)
	}
}

func TestInboxQueueListsOnlyForTheAgentAndTheFounder(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	teamtest.Seed(t, e.Home, "bob", "bob/kid", "amy")
	bob, kid, amy := teamtest.Key(t, e.Home, "bob"), teamtest.Key(t, e.Home, "bob/kid"), teamtest.Key(t, e.Home, "amy")
	for whose, ok := range map[string]bool{bob: true, kid: false, amy: false, actor.OwnerKey: false} {
		_, err := e.inboxQueue(asAgent(bob), map[string]any{"whose": whose})
		var refused *rpc.Error
		if ok && err != nil {
			t.Errorf("bob lists %s: %v", whose, err)
		} else if !ok && (!errors.As(err, &refused) || refused.Code != "refused" || refused.Data["gate"] != "listing" ||
			refused.Message != bob+" may not list "+whose+"'s messages: only "+whose+" and the human may. `hl read <id>` shows one request by number.") {
			t.Errorf("bob lists %s: %v", whose, err)
		}
	}
	if _, err := e.inboxQueue(asFounder, map[string]any{"whose": amy}); err != nil {
		t.Fatal(err)
	}
	// a member's device whose people.role an agent raised to owner still lists only its own
	run(t, e, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'owner', 0)")
	kim := &rpc.Conn{Caller: rpc.Caller{Role: "member", Kind: "device", Key: "p2", Person: "p2"}}
	if _, err := e.inboxQueue(kim, map[string]any{"whose": amy}); err == nil {
		t.Fatal("a role only the database says lists another's messages")
	}
}

func TestInboxQueueWaitsForSomethingNewerThanSince(t *testing.T) {
	e := testEnv(t)
	queue(t, e, 1, "ask")
	began := time.Now()
	if got := queueOf(t, e, asBob, map[string]any{"wait_s": num64(5)}); got["newest"] != int64(1) || time.Since(began) > 2*time.Second {
		t.Fatalf("something waits, so the call does not: %v after %v", got, time.Since(began))
	}
	go func() {
		time.Sleep(100 * time.Millisecond)
		_, _ = e.DB.Exec("INSERT INTO board_requests(id, ts, requester, target, body, state, kind, edge_ok) VALUES(2, 2, 'amy', 'bob', 'b', 'queued', 'say', 1)")
	}()
	if got := queueOf(t, e, asBob, map[string]any{"since": num64(1), "wait_s": num64(5)}); got["newest"] != int64(2) || got["head"].(map[string]any)["id"] != int64(1) {
		t.Fatalf("held until a newer one came: %v", got)
	}
	began = time.Now()
	if got := queueOf(t, e, asBob, map[string]any{"since": num64(2), "wait_s": num64(1)}); got["newest"] != int64(2) || time.Since(began) < time.Second {
		t.Fatalf("nothing newer: the inbox as it is, after the wait: %v after %v", got, time.Since(began))
	}
	for _, bad := range []map[string]any{{"wait_s": num64(601)}, {"since": "x"}, {"all": "yes"}, {"whose": num64(1)}} {
		if _, err := e.inboxQueue(asBob, bad); err == nil {
			t.Errorf("%v is refused", bad)
		}
	}
}

// A task held for a fresh session is not the head: shown, the agent would take it up in the session it is to leave.
func TestInboxQueueHidesATaskHeldForAFreshSession(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(2, 'next', 'bob', 'cy', 1)")
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, edge_ok) VALUES(2, 2, 'cy', 'bob', 'T2 handed to you', 'queued', 'task', 1)")
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(2, 2)")
	e.Delivery = fakeDelivery{fresh: map[int64]bool{2: true}}
	got := queueOf(t, e, asBob, nil)
	if fresh, _ := got["fresh_held"].(map[string]any); got["head"] != nil || fresh == nil || fresh["id"] != int64(2) {
		t.Fatalf("held: %v", got)
	}
	e.Delivery = fakeDelivery{}
	if got := queueOf(t, e, asBob, nil); got["head"] == nil || got["fresh_held"] != nil {
		t.Fatalf("not held: %v", got)
	}
}
