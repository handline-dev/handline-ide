package reads

import (
	"encoding/json"
	"fmt"
	"github.com/handline/handline/go/kit/storetest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/protocol/rpc"
)

// pageRig is a chat of bob's: at writes a request of it, tool a step.
type pageRig struct {
	*bashRig
	bob, ann string
	seq      int
}

func newPageRig(t *testing.T) *pageRig {
	t.Helper()
	e := testEnv(t)
	dir := filepath.Join(teamtest.AccountDir(t, e.Home, "alpha"), ".claude", "projects", "p")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	r := &pageRig{bashRig: &bashRig{t, e, filepath.Join(dir, bashSession+".jsonl")}}
	addAgent(t, r.e, "bob", "")
	addAgent(t, r.e, "ann", "")
	r.bob, r.ann = teamtest.Key(t, r.e.Home, "bob"), teamtest.Key(t, r.e.Home, "ann")
	return r
}

func (r *pageRig) request(id, at int64, from, to, kind string, set sqltext.SQL, args ...any) {
	r.t.Helper()
	run(r.t, r.e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, typed_at, landed_at) VALUES(?, ?, ?, ?, ?, 'landed', ?, ?, ?)",
		id, at, from, to, fmt.Sprint("m", id), kind, at, at)
	if set != "" {
		run(r.t, r.e, "UPDATE board_requests SET "+set+" WHERE id = ?", append(args, id)...)
	}
}

func (r *pageRig) tool(at int64) {
	r.t.Helper()
	r.seq++
	run(r.t, r.e, "INSERT INTO "+storetest.TranscriptEvents(r.t, r.e.DB)+"(agent, seq, at, kind, body) VALUES(?, ?, ?, 'tool_use', ?)", r.bob, r.seq, at,
		fmt.Sprintf(`{"tool_use":{"id":"u%d","tool":"Bash","input":{"command":"at %d"}}}`, r.seq, at))
}

func (r *pageRig) event(id, at int64, agent, kind, payload string) {
	r.t.Helper()
	run(r.t, r.e, "INSERT INTO events(id, ts, agent, kind, payload) VALUES(?, ?, ?, ?, ?)", id, at, agent, kind, payload)
}

func (r *pageRig) page(c *rpc.Conn, params map[string]any) map[string]any {
	r.t.Helper()
	params["agent"] = r.bob
	got, err := r.e.chatPage(c, params)
	if err != nil {
		r.t.Fatal(err)
	}
	return got.(map[string]any)
}

// pages is the whole chat read in pages of limit parts, joined oldest first.
func (r *pageRig) pages(c *rpc.Conn, limit int) (messages, items []any, n int) {
	r.t.Helper()
	params := map[string]any{"limit": json.Number(fmt.Sprint(limit))}
	for {
		got := r.page(c, params)
		messages = append(slices.Clone(got["messages"].([]any)), messages...)
		items = append(slices.Clone(got["items"].([]any)), items...)
		n++
		if got["more"] != true {
			if got["before"] != nil || got["from"] != nil {
				r.t.Fatalf("the chat's start has a cursor: %v %v", got["before"], got["from"])
			}
			return messages, items, n
		}
		params["before"] = got["before"]
	}
}

// partsIn is each line's part, by its name: m<id> for a message, its text, command or kind for an item.
func partsIn(messages, items []any) map[string]int64 {
	out := map[string]int64{}
	for _, m := range messages {
		out[m.(map[string]any)["body"].(string)] = m.(map[string]any)["part"].(int64)
	}
	for _, i := range items {
		it := i.(map[string]any)
		name := it["kind"].(string)
		for _, k := range []string{"text", "command"} {
			if s, ok := it[k].(string); ok {
				name = s
			}
		}
		if ev, ok := it["task_event"].(map[string]any); ok {
			name = fmt.Sprint(ev["event"], " T", ev["task"])
		}
		out[name] = it["part"].(int64)
	}
	return out
}

// history is one chat with every way a part begins and every kind of line.
func history(t *testing.T) *pageRig {
	r := newPageRig(t)
	run(t, r.e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'one', ?, 'p1', 1), (2, 'two', ?, ?, 1), (3, 'three', ?, ?, 1)",
		r.ann, r.bob, r.ann, r.ann, r.bob)
	r.tool(50) // before anything was given
	r.request(1, 100, "p1", r.bob, "say", "")
	r.tool(100) // in the second the part begins
	r.request(2, 110, r.bob, "p1", "say", "parent_id = 1")
	r.request(3, 200, r.ann, r.bob, "task", "state = 'withdrawn', landed_at = NULL") // closed once its work was done
	run(t, r.e, "INSERT INTO task_requests(task_id, request_id) VALUES(2, 3), (1, 4)")
	r.tool(210)
	r.request(4, 300, "p1", r.bob, "task", "") // a person's task delivery: never listed
	r.tool(310)
	r.request(5, 400, "p1", r.bob, "say", "state = 'withdrawn', typed_at = NULL, landed_at = NULL") // taken back before it was given
	r.tool(410)
	r.request(6, 420, r.ann, r.bob, "say", "") // another agent's word gives it nothing
	r.tool(430)
	r.request(8, 500, "p1", r.bob, "say", "") // two in one second
	r.request(9, 500, "p1", r.bob, "say", "")
	r.tool(500)
	r.request(20, 250, "p1", r.bob, "say", "") // put back: an old time under a new number
	r.tool(260)
	r.request(10, 600, "p1", r.bob, "say", "body = '!x', typed_session = ?, landed_at = 720", bashSession)
	r.request(11, 700, "p1", r.bob, "say", "")
	r.ran("late", 710, "x", "out")
	r.ran("term", 715, "typed at the terminal", "t")
	run(t, r.e, "INSERT INTO p_7031.session_starts(id, agent, ts, session_id, cause, resumed, text, prompt) VALUES(1, ?, 90, ?, 'start', 0, '', '')", r.bob, bashSession)
	run(t, r.e, "INSERT INTO p_7031.prompt_blocks(agent, kind, fingerprint, title, panel, detail, first_seen, last_seen, gone_at) VALUES(?, 'question', 'f', 't', '', '{}', 320, 321, 322)", r.bob)
	r.event(1, 120, r.bob, "task_new", `{"task_id": 3, "request_id": 30, "owner": "`+r.ann+`"}`)
	r.event(2, 220, r.ann, "mark_task_done", `{"task_id": 2, "done": "ok"}`) // ann's, though bob holds the task
	r.event(3, 320, r.bob, "mark_task_done", `{"task_id": 1, "done": "ok"}`) // bob's, though ann holds the task
	r.event(4, 510, r.ann, "task_unblocked", `{"task_id": 2, "request_id": 6, "closed_task": 1}`)
	r.event(5, 520, r.bob, "task_unblocked", `{"task_id": 3, "request_id": 12, "closed_task": 1}`) // ann is told of it
	r.request(12, 520, "sys", r.ann, "say", "")
	r.event(6, 730, "p1", "queue_task", `{"task_id": 2}`)
	return r
}

func TestALinesPartBeginsWhereTheAgentWasLastGivenSomething(t *testing.T) {
	t.Parallel()
	r := history(t)
	messages, items, _ := r.pages(asPerson("p1", "owner"), maxLimit)
	want := map[string]int64{"at 50": 0, "session": 0, "m1": 1, "at 100": 1, "m2": 1, "opened T3": 1, "at 210": 3, "m20": 20, "at 260": 20,
		"at 310": 4, "prompt": 4, "done T1": 4, "at 410": 4, "at 430": 4, "m8": 8, "m9": 9, "at 500": 9, "unblocked T2": 9, "!x": 10, "x": 10, "m11": 11,
		"typed at the terminal": 11}
	if got := partsIn(messages, items); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func TestPagesOfAnyLimitJoinedAreOneWholeRead(t *testing.T) {
	t.Parallel()
	r := history(t)
	pagesJoinToOneRead(t, r)
	run(t, r.e, "DELETE FROM p_7031.session_starts") // a ! line's session with no start on record
	pagesJoinToOneRead(t, r)
}

func pagesJoinToOneRead(t *testing.T, r *pageRig) {
	t.Helper()
	for _, c := range []*rpc.Conn{asPerson("p1", "owner"), asPerson("p2", "member")} {
		wantM, wantI, n := r.pages(c, maxLimit)
		if n != 1 {
			t.Fatalf("the whole chat took %d pages", n)
		}
		for limit := 1; limit < 12; limit++ {
			m, i, n := r.pages(c, limit)
			if !reflect.DeepEqual(m, wantM) || !reflect.DeepEqual(i, wantI) {
				t.Errorf("%s, pages of %d: %v, want %v", c.Caller.Key, limit, partsIn(m, i), partsIn(wantM, wantI))
			}
			if limit == 1 && c.Caller.Key == "p1" && n != 9 {
				t.Errorf("a part a page is %d pages, want the 9 parts that hold a line", n)
			}
		}
	}
}

// A page ends at 400 steps, with the part that reached them whole, and reads task changes past the newest 500.
func TestAPageNeverCutsAPartAndReadsEverySourceOfItsSpan(t *testing.T) {
	t.Parallel()
	r := newPageRig(t)
	run(t, r.e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'one', ?, ?, 1)", r.bob, r.bob)
	r.request(1, 1000, "p1", r.bob, "say", "")
	r.event(1, 1001, r.bob, "queue_task", `{"task_id": 1}`)
	r.request(2, 2000, "p1", r.bob, "say", "")
	for i := range int64(600) {
		r.tool(2000 + i)
		r.event(10+i, 2000+i, r.bob, "queue_task", `{"task_id": 1}`)
	}
	r.request(3, 3000, "p1", r.bob, "say", "")
	r.tool(3001)
	c := asPerson("p1", "owner")
	got := r.page(c, map[string]any{})
	if n := len(got["items"].([]any)); n != 1201 || got["more"] != true || got["from"] != ts(int64(2000)) {
		t.Fatalf("the newest page: %d items, more %v, from %v", n, got["more"], got["from"])
	}
	got = r.page(c, map[string]any{"before": got["before"]})
	if items := got["items"].([]any); len(items) != 1 || got["more"] != false || items[0].(map[string]any)["kind"] != "task_event" {
		t.Fatalf("the older page: %v", got)
	}
	for _, bad := range []any{"x", "1", json.Number("5")} {
		if _, err := r.e.chatPage(c, map[string]any{"agent": r.bob, "before": bad}); err == nil {
			t.Errorf("before %v is taken", bad)
		}
	}
}

// A line of a task change carries what its card draws, and the page the rows of the tasks its lines name.
func TestATaskChangeCarriesWhatItsCardDraws(t *testing.T) {
	t.Parallel()
	r := newPageRig(t)
	run(t, r.e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'one', ?, ?, 1), (2, 'two', ?, ?, 1)", r.ann, r.bob, r.ann, r.ann)
	run(t, r.e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(7, 1, ?, 'as it reads now', 1), (8, 1, ?, 'asks', 1)", r.bob, r.bob)
	r.event(1, 10, r.bob, "task_new", `{"task_id": 1, "request_id": 5, "owner": "`+r.ann+`"}`)
	r.event(2, 11, r.bob, "edit_task", `{"task_id": 1, "priority": {"old": 2, "new": 1}, "body": {"old": "a", "new": "first\nsecond"}}`)
	r.event(3, 12, r.bob, "task_handoff", `{"task_id": 1, "from": "`+r.bob+`", "to": "`+r.ann+`", "note": "n"}`)
	r.event(4, 13, r.bob, "block_task", `{"task_id": 1, "blocks_on": 2}`)
	r.event(5, 14, r.bob, "draft_task", `{"task_id": 1}`)
	r.event(6, 15, r.bob, "comment_add", `{"task_id": 1, "comment": 7, "now": "as written"}`)
	r.event(7, 16, r.bob, "comment_add", `{"task_id": 1, "comment": 8, "now": "asks"}`) // its turn is the line
	r.event(8, 16, r.bob, "task_turn_push", `{"task_id": 1, "to": "p1", "ask": "", "comment": 8}`)
	r.event(9, 17, r.ann, "comment_add", `{"task_id": 1, "comment": 9, "now": "ann's"}`)
	r.event(10, 18, r.bob, "task_request", `{"task_id": 1, "chat_request": 9, "owner": "`+r.ann+`"}`)
	field := func(name string, was, now any) any {
		f := map[string]any{"field": name, "now": now}
		if was != nil {
			f["was"] = was
		}
		return f
	}
	want := []map[string]any{
		{"event": "opened", "title": "one", "assignee": r.ann},
		{"event": "changed", "title": "one", "fields": []any{field("body", "a", "first"), field("priority", "2", "1")}},
		{"event": "changed", "title": "one", "assignee": r.ann, "fields": []any{field("assignee", r.bob, r.ann)}},
		{"event": "changed", "title": "one", "fields": []any{field("blocked_by", "", "T2")}}, // local-ref-ok: a test task
		{"event": "changed", "title": "one", "fields": []any{field("state", nil, "draft")}},
		{"kind": "comment", "text": "as it reads now", "comment": int64(7)},
		{"kind": "turn", "text": "asks", "comment": int64(8)},
		{"event": "opened", "title": "one", "assignee": r.ann},
	}
	got := r.page(asPerson("p1", "owner"), map[string]any{})
	items := got["items"].([]any)
	if len(items) != len(want) {
		t.Fatalf("%d lines, want %d: %v", len(items), len(want), items)
	}
	for i, w := range want {
		it := items[i].(map[string]any)
		body, _ := it[it["kind"].(string)].(map[string]any)
		for _, k := range []string{"event", "title", "assignee", "fields", "kind", "text", "comment"} {
			if !reflect.DeepEqual(body[k], w[k]) {
				t.Errorf("line %d: %s is %v, want %v", i, k, body[k], w[k])
			}
		}
	}
	if tasks := got["tasks"].([]any); len(tasks) != 1 || tasks[0].(map[string]any)["title"] != "one" || tasks[0].(map[string]any)["state"] == nil {
		t.Errorf("the tasks its lines name: %v", tasks)
	}
}

func TestAReplyCarriesItsParentsFirstWords(t *testing.T) {
	t.Parallel()
	r := newPageRig(t)
	long := strings.Repeat("가", parentMax+1)
	r.request(1, 10, "p1", r.bob, "say", "body = ?", long)
	r.request(2, 20, r.bob, "p1", "say", "parent_id = 1")
	r.request(3, 30, r.bob, r.ann, "say", "parent_id = 1") // whoever reads this one may not read p1's words
	got := r.page(asPerson("p1", "owner"), map[string]any{})
	messages := got["messages"].([]any)
	words := func(i int) any { return messages[i].(map[string]any)["parent_text"] }
	// A task is read by everyone, so it never carries what p1 and bob said to each other.
	r.request(4, 40, r.bob, "p1", "task", "parent_id = 1")
	if m := r.page(asPerson("p1", "owner"), map[string]any{})["messages"].([]any); len(m) != 4 || m[3].(map[string]any)["parent_text"] != nil {
		t.Errorf("a task carries the words of a private chat: %v", m)
	}
	if words(0) != nil || words(1) != strings.Repeat("가", parentMax) || words(2) != nil {
		t.Errorf("%v, %v, %v", words(0), words(1), words(2))
	}
	if got["wrote_at"] != ts(int64(10)) {
		t.Errorf("the person last wrote at %v", got["wrote_at"])
	}
}

// Kim, who has no seat of bob, reads none of his chat by its page; a message of it she may read is located with its messages alone.
func TestAnotherPersonsChatHasNoItems(t *testing.T) {
	t.Parallel()
	r := newPageRig(t)
	run(t, r.e, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)")
	r.request(1, 10, "p1", r.bob, "say", "")
	r.request(2, 20, r.bob, r.ann, "say", "")
	r.tool(20)
	kim := asPerson("p2", "member")
	if page := r.page(kim, map[string]any{}); len(page["messages"].([]any))+len(page["items"].([]any)) != 0 || page["more"] != false {
		t.Errorf("%v", page)
	}
	got, err := r.e.chatLocate(kim, map[string]any{"request": json.Number("2")})
	if err != nil {
		t.Fatal(err)
	}
	if m := got.(map[string]any); len(m["messages"].([]any)) != 1 || len(m["transcript"].([]any)) != 0 {
		t.Errorf("%v", m)
	}
}

func TestChatLocateAnswersWholeParts(t *testing.T) {
	t.Parallel()
	r := history(t)
	c := asPerson("p1", "owner")
	messages, items, _ := r.pages(c, maxLimit)
	whole := partsIn(messages, items)
	for limit, want := range map[string][]int64{"1": {4}, "2": {4, 8}, "3": {20, 4, 8}, "200": {0, 1, 3, 20, 4, 8, 9, 10, 11}} {
		run(t, r.e, "UPDATE board_requests SET kind = 'say' WHERE id = 4")
		got, err := r.e.chatLocate(c, map[string]any{"request": json.Number("4"), "limit": json.Number(limit)})
		if err != nil {
			t.Fatal(err)
		}
		m := got.(map[string]any)
		lines := partsIn(m["messages"].([]any), m["transcript"].([]any))
		delete(lines, "m4")
		wantLines := map[string]int64{}
		for name, part := range whole {
			if slices.Contains(want, part) {
				wantLines[name] = part
			}
		}
		if !reflect.DeepEqual(lines, wantLines) || m["more_older"] != (limit != "200") || m["more_newer"] != (limit != "200") || m["tasks"] == nil {
			t.Errorf("limit %s: %v, want %v (older %v, newer %v)", limit, lines, wantLines, m["more_older"], m["more_newer"])
		}
	}
}

// More parts in one second than a page first reads back: none of their lines is lost or moved.
func TestPartsThatShareASecondAreEachReadWhole(t *testing.T) {
	t.Parallel()
	r := newPageRig(t)
	for id := range int64(12) {
		r.request(id+1, 100, "p1", r.bob, "say", "")
	}
	r.tool(100)
	c := asPerson("p1", "owner")
	whole, _, _ := r.pages(c, maxLimit)
	for limit := 1; limit < 4; limit++ {
		messages, items, _ := r.pages(c, limit)
		if !reflect.DeepEqual(messages, whole) || len(items) != 1 || items[0].(map[string]any)["part"] != int64(12) {
			t.Errorf("limit %d: %v", limit, partsIn(messages, items))
		}
	}
}

// Each side of a located message ends at 200 steps, with the part that reached them whole.
func TestChatLocateEndsEachSideAt200Steps(t *testing.T) {
	t.Parallel()
	r := newPageRig(t)
	for id := int64(1); id <= 5; id++ {
		r.request(id, id*1000, "p1", r.bob, "say", "")
		for i := range int64(250) {
			r.tool(id*1000 + i)
		}
	}
	got, err := r.e.chatLocate(asPerson("p1", "owner"), map[string]any{"request": json.Number("3"), "limit": json.Number("200")})
	if err != nil {
		t.Fatal(err)
	}
	m := got.(map[string]any)
	if len(m["transcript"].([]any)) != 500 || len(m["messages"].([]any)) != 2 || m["more_older"] != true || m["more_newer"] != true {
		t.Errorf("%d items, %d messages", len(m["transcript"].([]any)), len(m["messages"].([]any)))
	}
}

// The tasks of a page are those its messages name too, a batch discard is one line, and a person's task is no word of theirs.
func TestAPageNamesItsMessagesTasksAndCountsOnlyWordsAsWritten(t *testing.T) {
	t.Parallel()
	r := newPageRig(t)
	run(t, r.e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, from_request) VALUES(1, 'given', ?, ?, 1, NULL), (2, 'asked', ?, ?, 1, 1)",
		r.bob, r.ann, r.ann, r.ann)
	r.request(1, 10, "p1", r.bob, "say", "")
	r.request(2, 20, r.ann, r.bob, "task", "")
	r.request(3, 30, "p1", r.bob, "task", "")
	r.request(4, 40, "p1", r.bob, "say", "state = 'withdrawn'")
	run(t, r.e, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 2), (1, 3)")
	r.event(1, 50, r.bob, "discard_task", `{"task_id": 1, "reason": "moot", "batch": "b1"}`)
	r.event(2, 50, r.bob, "discard_batch", `{"batch": "b1", "tasks": [{"task_id": 1, "title": "given", "reason": "moot"}]}`)
	got := r.page(asPerson("p1", "owner"), map[string]any{})
	if tasks := got["tasks"].([]any); len(tasks) != 2 {
		t.Errorf("tasks: %v", tasks)
	}
	if items := got["items"].([]any); len(items) != 1 || items[0].(map[string]any)["kind"] != "task_batch" {
		t.Errorf("a batch is one line: %v", items)
	}
	if got["wrote_at"] != ts(int64(10)) {
		t.Errorf("wrote at %v", got["wrote_at"])
	}
}

func TestAPageMarksTheCallThatRuns(t *testing.T) {
	t.Parallel()
	r := newPageRig(t)
	run(t, r.e, `INSERT INTO agent_view(agent, view, updated) VALUES(?, '{"state":"running","status":{"reason":"working"}}', 1)`, r.bob)
	r.tool(10)
	got := r.page(asPerson("p1", "owner"), map[string]any{})
	if got["working"].(map[string]any)["turn_running"] != true || got["items"].([]any)[0].(map[string]any)["running"] != true {
		t.Errorf("%v %v", got["working"], got["items"])
	}
}
