package reads

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/data/team/teamtest"

	"github.com/handline/handline/go/internal/cmdruns"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/attachments"
)

// chatOf is agent's whole chat as the owner reads it: chat.page's messages and items, oldest first.
func chatOf(t *testing.T, e *Env, agent string) (messages, items []map[string]any) {
	t.Helper()
	got, err := e.chatPage(asFounder, map[string]any{"agent": agent, "limit": json.Number("200")})
	if err != nil {
		t.Fatal(err)
	}
	page := got.(map[string]any)
	if page["more"] != false {
		t.Fatal("not the whole chat")
	}
	for _, m := range page["messages"].([]any) {
		messages = append(messages, m.(map[string]any))
	}
	for _, i := range page["items"].([]any) {
		items = append(items, i.(map[string]any))
	}
	return messages, items
}

func TestAMessageToAStructuredAgentCarriesItsReceiptAndLandsAsItSays(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	storetest.ExecAll(t, e.DB,
		storetest.Q("INSERT INTO board_requests(id, ts, requester, target, body, state, kind) VALUES(1, 1, 'p1', ?, 'held', 'queued', 'say')", bob),
		storetest.Q("INSERT INTO board_requests(id, ts, requester, target, body, state, kind) VALUES(2, 2, 'p1', ?, 'written', 'queued', 'say')", bob),
		storetest.Q("INSERT INTO board_requests(id, ts, requester, target, body, state, kind) VALUES(3, 3, 'p1', ?, 'echoed', 'queued', 'say')", bob),
		storetest.Q("INSERT INTO board_requests(id, ts, requester, target, body, state, kind) VALUES(4, 4, 'p1', ?, 'lost', 'queued', 'say')", bob),
		storetest.Q("INSERT INTO board_requests(id, ts, requester, target, body, state, kind) VALUES(5, 5, 'p1', ?, 'taken back', 'withdrawn', 'say')", bob),
		storetest.Q("INSERT INTO board_requests(id, ts, requester, target, body, state, kind) VALUES(6, 6, 'p1', ?, 'to a terminal', 'queued', 'say')", bob),
		storetest.Q("INSERT INTO board_requests(id, ts, requester, target, body, state, kind) VALUES(7, 7, 'p1', ?, 'held by the daemon', 'queued', 'say')", bob),
		storetest.Q("INSERT INTO cursors(name, row_id, updated) VALUES(?, 4, 1)", "send:"+bob+":request:7"),
		storetest.Q("INSERT INTO operations(id, kind, state, result_json, agent, created_at, updated_at) VALUES(?, 'send', 'queued', '{\"uuid\":\"u1\"}', ?, 1, 1)", "send:"+bob+":request:1", bob),
		storetest.Q("INSERT INTO operations(id, kind, state, result_json, agent, created_at, updated_at) VALUES(?, 'send', 'sent', '{\"uuid\":\"u2\"}', ?, 1, 1)", "send:"+bob+":request:2", bob),
		storetest.Q("INSERT INTO operations(id, kind, state, result_json, agent, created_at, updated_at) VALUES(?, 'send', 'confirmed', '{\"uuid\":\"u3\"}', ?, 1, 1)", "send:"+bob+":request:3", bob),
		storetest.Q("INSERT INTO operations(id, kind, state, result_json, agent, created_at, updated_at) VALUES(?, 'send', 'unknown', '{\"uuid\":\"u4\"}', ?, 1, 1)", "send:"+bob+":request:4", bob),
		storetest.Q("INSERT INTO operations(id, kind, state, result_json, agent, created_at, updated_at) VALUES(?, 'send', 'withdrawn', '{\"uuid\":\"u5\"}', ?, 1, 1)", "send:"+bob+":request:5", bob))
	got, _ := chatOf(t, e, bob)
	b, _ := json.Marshal(map[string]any{"messages": got})
	var out struct {
		Messages []struct {
			ID            int64
			Landing       string
			SendingReason any `json:"sending_reason"`
			Receipt       map[string]any
		}
	}
	json.Unmarshal(b, &out)
	type want struct{ landing, receipt string }
	wants := map[int64]want{1: {"queued", "queued"}, 2: {"typed", "sent"}, 3: {"delivered", "confirmed"}, 4: {"typed", "unknown"}, 6: {"queued", ""}, 7: {"queued", "queued"}}
	if len(out.Messages) != len(wants) { // the taken-back message is not drawn
		t.Fatalf("%s", b)
	}
	for _, m := range out.Messages {
		w := wants[m.ID]
		state, _ := m.Receipt["state"].(string)
		uuid := "u" + string(rune('0'+m.ID))
		if m.ID == 7 {
			uuid = delivery.UUIDFor("request:7")
		}
		if m.Landing != w.landing || state != w.receipt || (w.receipt != "" && m.Receipt["uuid"] != uuid) {
			t.Errorf("#%d: landing %s receipt %v, want %s %s", m.ID, m.Landing, m.Receipt, w.landing, w.receipt)
		}
		if m.ID == 4 && m.SendingReason != "unknown" {
			t.Errorf("a lost message says why it is not delivered: %v", m.SendingReason)
		}
	}
}

func TestAChatServesAToolCallWithItsOutput(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	for i, ev := range []struct{ kind, body string }{
		{"tool_use", `{"tool_use":{"id":"u1","tool":"Bash","input":{"command":"seq 1 10\necho done","description":"Count to ten"}}}`},
		{"tool_result", `{"tool_result":{"tool_use_id":"u1","ok":true,"text":"1\n2\n","truncated":true,"dropped_lines":8}}`},
		{"tool_use", `{"tool_use":{"id":"u2","tool":"Bash","input":{"command":"true"}}}`},
	} {
		if _, err := e.DB.Exec(string(`INSERT INTO `+storetest.TranscriptEvents(t, e.DB)+`(agent, seq, at, kind, item, body) VALUES(?, ?, 1000, ?, NULL, ?)`), bob, i+1, ev.kind, ev.body); err != nil {
			t.Fatal(err)
		}
	}
	_, items := chatOf(t, e, bob)
	var tools []map[string]any
	for _, m := range items {
		if m["kind"] == "tool" {
			tools = append(tools, m)
		}
	}
	if len(tools) != 2 || tools[0]["text"] != "seq 1 10" || tools[0]["lines"] != 2 || tools[0]["dropped_lines"] != int64(8) || tools[0]["description"] != "Count to ten" {
		t.Fatalf("%v", tools)
	}
	if _, has := tools[0]["output"]; has {
		t.Fatalf("a page carries no output: chat.step reads it: %v", tools[0])
	}
	whole, err := e.chatStep(nil, map[string]any{"agent": bob, "item": json.Number(fmt.Sprint(tools[0]["id"]))})
	if err != nil {
		t.Fatal(err)
	}
	if w := whole.(map[string]any); w["output"] != "1\n2\n" || w["text"] != "seq 1 10\necho done" || w["dropped_lines"] != int64(8) || w["description"] != "Count to ten" {
		t.Fatalf("chat.step gives the call whole: %v", w)
	}
	if _, has := tools[1]["output"]; has || tools[1]["text"] != "true" {
		t.Fatalf("a call with no result has no output: %v", tools[1])
	}
	if _, has := tools[1]["description"]; has {
		t.Fatalf("a call that gave no description has none: %v", tools[1])
	}
	if _, has := tools[1]["dropped_lines"]; has {
		t.Fatalf("%v", tools[1])
	}
}

func TestAChatListsTheConversationsAnAgentBeganAmongItsItems(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	storetest.ExecAll(t, e.DB,
		storetest.Q(`INSERT INTO p_7031.session_starts(id, agent, ts, session_id, cause, resumed, text, prompt) VALUES(1, `+"?"+`, 1000, 's1', 'launch', 0, '', '')`, bob),
		storetest.Q(`INSERT INTO p_7031.session_starts(id, agent, ts, session_id, cause, resumed, text, prompt) VALUES(2, `+"?"+`, 1001, 's1', 'wake', 1, 'kept', '')`, bob),
		storetest.Q(`INSERT INTO p_7031.session_starts(id, agent, ts, session_id, cause, resumed, text, prompt) VALUES(3, `+"?"+`, 1003, 's2', 'context_full', 0, 'the handoff', '')`, bob),
		storetest.Q(`INSERT INTO p_7031.session_starts(id, agent, ts, session_id, cause, resumed, text, prompt) VALUES(4, `+"?"+`, 1004, NULL, 'start', 0, '', '')`, bob),
		storetest.Q(`INSERT INTO p_7031.session_starts(id, agent, ts, session_id, cause, resumed, text, prompt) VALUES(5, 'ann', 1000, 's9', 'launch', 0, '', '')`),
		storetest.Q(`INSERT INTO p_7031.session_starts(id, agent, ts, session_id, cause, resumed, text, prompt, changed, changed_lines) VALUES(6, `+"?"+`, 1005, 's2', 'settings_applied', 1, 'a record, not given to it', '', 'model changed (opus-5-5 -> sonnet-5-5)', '[{"part":"team rules","added":["- reply in Korean"],"removed":[],"text":"# Rules\n- reply in Korean"}]')`, bob),
		storetest.Q(`INSERT INTO p_7031.session_starts(id, agent, ts, session_id, cause, resumed, text, prompt) VALUES(7, `+"?"+`, 1006, 's2', 'restart', 1, '`+"# handoff · bob\nrequest: none in progress\nwritten by the agent just before the close:\n  done: the fix\n  next: none\n\nwhere: x"+`', '')`, bob),
		storetest.Q(`INSERT INTO p_7031.session_starts(id, agent, ts, session_id, cause, resumed, text, prompt) VALUES(8, `+"?"+`, 1007, 's2', 'move', 1, '', '')`, bob),
		storetest.Q(`INSERT INTO p_7031.session_starts(id, agent, ts, session_id, cause, resumed, text, prompt) VALUES(9, `+"?"+`, 1008, 's2', 'wake', 1, '', '')`, bob),
		storetest.Q(`INSERT INTO p_7031.session_starts(id, agent, ts, session_id, cause, resumed, text, prompt, changed) VALUES(10, `+"?"+`, 1009, 's2', 'wake', 1, '', '', 'effort changed (high -> low)')`, bob),
		storetest.Q(`INSERT INTO `+storetest.TranscriptEvents(t, e.DB)+`(agent, seq, at, kind, item, body) VALUES(`+"?"+`, 1, 1002, 'tool_use', NULL, '{"tool_use":{"id":"u1","tool":"Bash","input":{"command":"true"}}}')`, bob))
	_, items := chatOf(t, e, bob)
	var kinds []string
	var sessions []map[string]any
	for _, m := range items {
		kinds = append(kinds, m["kind"].(string))
		if m["kind"] == "session" {
			sessions = append(sessions, m)
		}
	}
	// A resume that only woke a closed session is not listed, nor one whose session id is not known yet; a restart into the same
	// conversation is, and so is a wake that brought a settings change.
	if strings.Join(kinds, " ") != "session tool session session session session session" {
		t.Fatalf("%v", kinds)
	}
	restart := sessions[2]["session"].(map[string]any)
	if restart["cause"] != "settings_applied" || restart["resumed"] != true || restart["handoff"] != nil || restart["changed"] != "model changed (opus-5-5 -> sonnet-5-5)" {
		t.Fatalf("%v", restart)
	}
	// A restart says what the agent handed over at its close: its note, or null when it wrote none.
	if v, ok := restart["handoff_note"]; !ok || v != nil {
		t.Fatalf("a restart with no note of the agent's: %v", restart)
	}
	if note := sessions[3]["session"].(map[string]any); note["cause"] != "restart" || note["handoff_note"] != "done: the fix\nnext: none" || note["handoff"] != nil {
		t.Fatalf("a restart's note: %v", note)
	}
	if _, ok := sessions[1]["session"].(map[string]any)["handoff_note"]; ok {
		t.Fatal("a new conversation shows its handoff, not a note of the resume")
	}
	if b, _ := json.Marshal(restart["changed_lines"]); string(b) != `[{"added":["- reply in Korean"],"part":"team rules","removed":[],"text":"# Rules\n- reply in Korean"}]` {
		t.Fatalf("changed_lines: %s", b)
	}
	first, second := sessions[0]["session"].(map[string]any), sessions[1]["session"].(map[string]any)
	if _, ok := second["changed_lines"]; ok || second["resumed"] != false || second["changed"] != "" {
		t.Fatalf("%v", second)
	}
	if sessions[0]["id"] != int64(1000_400_001) || first["id"] != "s1" || first["cause"] != "launch" || first["handoff"] != nil || first["started"] != "1970-01-01T00:16:40Z" {
		t.Fatalf("%v", sessions[0])
	}
	if sessions[1]["id"] != int64(1003_400_003) || second["cause"] != "context_full" || second["handoff"] != "the handoff" {
		t.Fatalf("%v", sessions[1])
	}
}

func TestAMessageCarriesItsImages(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	storetest.ExecAll(t, e.DB,
		storetest.Q("INSERT INTO board_requests(id, ts, requester, target, body, state, kind) VALUES(1, 1, 'p1', ?, 'look', 'queued', 'say')", bob),
		storetest.Q("INSERT INTO board_requests(id, ts, requester, target, body, state, kind) VALUES(2, 2, 'p1', ?, 'plain', 'queued', 'say')", bob))
	img := attachments.Info{ID: "00000000000000aa", Name: "a.png", Mime: "image/png", Bytes: 70}
	if err := attachments.Record(e.DB, 1, []attachments.Info{img}); err != nil {
		t.Fatal(err)
	}
	got, _ := chatOf(t, e, bob)
	b, _ := json.Marshal(map[string]any{"messages": got})
	var out struct {
		Messages []struct {
			ID          int64
			Attachments []attachments.Info
		}
	}
	json.Unmarshal(b, &out)
	if len(out.Messages) != 2 || len(out.Messages[0].Attachments)+len(out.Messages[1].Attachments) != 1 {
		t.Fatalf("%s", b)
	}
	for _, m := range out.Messages {
		if (m.ID == 1) != (len(m.Attachments) == 1) || strings.Contains(string(b), `"attachments":null`) {
			t.Fatalf("%s", b)
		}
	}
}

func TestAProposalsOutcomeMessageIsNotListedInTheChat(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	storetest.ExecAll(t, e.DB,
		storetest.Q("INSERT INTO board_requests(id, ts, requester, target, body, state, kind) VALUES(1, 1, 'sys', ?, 'proposal aaaa0007 applied: ...', 'queued', 'say')", bob),
		storetest.Q("INSERT INTO board_requests(id, ts, requester, target, body, state, kind) VALUES(2, 2, 'p1', ?, 'plain', 'queued', 'say')", bob),
		storetest.Q(`INSERT INTO events(ts, agent, kind, payload, dedup_key) VALUES(1, 'p1', 'proposal_outcome', '{"proposal": 2684354567, "request": 1}', 'proposal_outcome:1')`))
	got, _ := chatOf(t, e, bob)
	b, _ := json.Marshal(map[string]any{"messages": got})
	var out struct{ Messages []struct{ ID int64 } }
	json.Unmarshal(b, &out)
	if len(out.Messages) != 1 || out.Messages[0].ID != 2 {
		t.Fatalf("the outcome, the board's word, is drawn as its run card, not listed: %s", b)
	}
}

func TestATaskEventSaysWhatAnEditAndAHandoffChanged(t *testing.T) {
	t.Parallel()
	ev := func(kind, payload string) map[string]any {
		item, ok := taskItemOf(row{"id": int64(1), "ts": int64(5), "kind": kind, "payload": payload})
		if !ok {
			t.Fatalf("%s is not shown", kind)
		}
		return item["task_event"].(map[string]any)
	}
	if got := ev("edit_task", `{"task_id": 7, "owner": {"old": "a", "new": "b"}, "priority": {"old": 2, "new": 1}}`); got["change"] != "assigned to b, priority 2 -> 1" || got["event"] != "changed" {
		t.Fatalf("%v", got)
	}
	if got := ev("edit_task", `{"task_id": 7, "title": {"old": "x", "new": "y"}}`); got["change"] != "title changed" {
		t.Fatalf("%v", got)
	}
	if got := ev("edit_task", `{"task_id": 7, "request": {"old": null, "new": 5}}`); got["change"] != "serves request T5" {
		t.Fatalf("%v", got)
	}
	if got := ev("edit_task", `{"task_id": 7, "request": {"old": 5, "new": null}}`); got["change"] != "serves no request" {
		t.Fatalf("%v", got)
	}
	if got := ev("task_handoff", `{"task_id": 7, "to": "bob", "note": "n"}`); got["change"] != "handed to bob" {
		t.Fatalf("%v", got)
	}
	for _, kind := range []string{"task_new", "mark_task_done", "queue_task"} {
		if _, has := ev(kind, `{"task_id": 7, "done": "ok"}`)["change"]; has {
			t.Errorf("%s names a change it has not got", kind)
		}
	}
}

func TestANoticeTheDigestListedIsNotDrawnAgainBesideTheDigest(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	storetest.ExecAll(t, e.DB,
		storetest.Q("INSERT INTO board_requests(id, ts, requester, target, body, state, kind, notice, landed_at) VALUES(1, 1, 'p1', ?, 'T1 comment 4 by you: a', 'landed', 'say', 2, 1)", bob),
		storetest.Q("INSERT INTO board_requests(id, ts, requester, target, body, state, kind, notice, landed_at, delivered_at) VALUES(2, 2, 'p1', ?, 'T3 comment 5 by you: b', 'landed', 'say', 2, 2, 3)", bob),
		storetest.Q("INSERT INTO board_requests(id, ts, requester, target, body, state, kind, landed_at) VALUES(3, 4, 'sys', ?, 'Result digest - 1 result since 00:00', 'landed', 'say', 4)", bob))
	got, _ := chatOf(t, e, bob)
	b, _ := json.Marshal(map[string]any{"messages": got})
	var out struct{ Messages []struct{ ID int64 } }
	json.Unmarshal(b, &out)
	if len(out.Messages) != 1 || out.Messages[0].ID != 1 {
		t.Fatalf("a notice still waiting for the digest is drawn; the digested one and the board's digest are not: %s", b)
	}
}

func TestEveryTaskEventNamesWhoDidIt(t *testing.T) {
	t.Parallel()
	for kind := range transcriptEvents {
		who := "by." + kind // the writer records the actor as the event's agent
		item, ok := taskItemOf(row{"id": int64(1), "ts": int64(5), "agent": who, "kind": kind, "payload": `{"task_id": 7}`})
		if !ok || item["task_event"].(map[string]any)["who"] != who {
			t.Errorf("%s: %v", kind, item)
		}
	}
}

func TestAMessageToTheFounderCarriesTheButtonsItsTaskStateAsksFor(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	storetest.ExecAll(t, e.DB,
		storetest.Q("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'bobs', ?, 'p1', 1)", bob),
		storetest.Q("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(2, 'decide', 'p1', ?, 1)", bob),
		storetest.Q("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(3, 'not theirs', ?, ?, 1)", bob, bob),
		storetest.Q("INSERT INTO board_requests(id, ts, requester, target, body, state, kind) VALUES(1, 1, ?, 'p1', 'T1 reported', 'queued', 'say'), (2, 2, ?, 'p1', 'T2 please decide', 'queued', 'task'), (3, 3, ?, 'p1', 'a question with no task', 'queued', 'say'), (4, 4, ?, 'p1', 'T3 reported', 'queued', 'say')", bob, bob, bob, bob),
		storetest.Q("INSERT INTO task_requests(task_id, request_id) VALUES(1, 1), (2, 2), (3, 4)"))
	got, _ := chatOf(t, e, bob)
	b, _ := json.Marshal(map[string]any{"messages": got})
	var out struct{ Messages []map[string]any }
	json.Unmarshal(b, &out)
	keys := map[float64][]string{}
	verbs := map[string]string{}
	for _, m := range out.Messages {
		actions, _ := m["actions"].([]any)
		for _, a := range actions {
			am := a.(map[string]any)
			keys[m["id"].(float64)] = append(keys[m["id"].(float64)], am["key"].(string))
			verbs[am["key"].(string)] = am["verb"].(string)
		}
	}
	if fmt.Sprint(keys) != "map[2:[ok no]]" || verbs["ok"] != "task.done" || verbs["no"] != "task.handoff" {
		t.Fatalf("%v %v: %s", keys, verbs, b)
	}
	if _, err := e.DB.Exec("UPDATE tasks SET done_evidence = 'ok' WHERE id = 2"); err != nil {
		t.Fatal(err)
	}
	got, _ = chatOf(t, e, bob)
	if b, _ = json.Marshal(got); strings.Contains(string(b), `"actions"`) {
		t.Fatalf("a closed task keeps its buttons: %s", b)
	}
}

// The names chat.locate is given in the tests below: msg_ and a prefix of the refs they insert.
const nameA, nameB = "msg_aaaa111", "msg_bbbb333" // local-ref-ok: test messages

func TestChatLocateTakesAMessageNameAndReturnsTheTranscriptOfItsWindow(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	for _, q := range []sqltext.SQL{
		"INSERT INTO board_requests(id, ts, requester, target, body, state, kind, ref) VALUES(1, 1000, 'p1', 'bob', 'first', 'queued', 'say', 'aaaa11112222')",
		"INSERT INTO board_requests(id, ts, requester, target, body, state, kind, ref) VALUES(2, 2000, 'p1', 'bob', 'second', 'queued', 'say', 'bbbb33334444')",
		"INSERT INTO board_requests(id, ts, requester, target, body, state, kind, ref) VALUES(3, 3000, 'p1', 'bob', 'third', 'queued', 'say', 'cccc55556666')",
	} {
		if _, err := e.DB.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	for i, at := range []int64{500, 1500, 2000, 2500, 3500} {
		body := fmt.Sprintf(`{"tool_use":{"id":"u%d","tool":"Bash","input":{"command":"at %d"}}}`, i, at)
		if _, err := e.DB.Exec(string(`INSERT INTO `+storetest.TranscriptEvents(t, e.DB)+`(agent, seq, at, kind, item, body) VALUES('bob', ?, ?, 'tool_use', NULL, ?)`), i+1, at, body); err != nil {
			t.Fatal(err)
		}
	}
	tools := func(got any) []string {
		var out []string
		for _, it := range got.(map[string]any)["transcript"].([]any) {
			out = append(out, it.(map[string]any)["text"].(string))
		}
		return out
	}
	for _, name := range []string{nameB, "bbbb33334444"} {
		got, err := e.chatLocate(nil, map[string]any{"request": name})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		m := got.(map[string]any)
		if m["message"].(map[string]any)["id"] != int64(2) || len(m["messages"].([]any)) != 3 {
			t.Fatalf("%s locates message 2: %v", name, m)
		}
		if strings.Join(tools(got), ",") != "at 500,at 1500,at 2000,at 2500,at 3500" {
			t.Fatalf("%s: %v", name, tools(got))
		}
	}
	got, err := e.chatLocate(nil, map[string]any{"request": nameB, "limit": json.Number("1")})
	if err != nil {
		t.Fatal(err)
	}
	if m := got.(map[string]any); m["more_newer"] != true || strings.Join(tools(got), ",") != "at 2000,at 2500" {
		t.Fatalf("a window of one is the message's part: %v", tools(got))
	}
}

// A message the daemon typed on a schedule has no person at either end: it is found by its number or its ref in its agent's chat, in the
// scope that shows everything the agent received (schedules.list gives both for each time a schedule ran).
func TestChatLocateFindsAScheduledMessageInItsAgentsChat(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	for _, q := range []sqltext.SQL{
		"INSERT INTO board_requests(id, ts, requester, target, body, state, kind, ref) VALUES(1, 1000, 'p1', 'bob', 'first', 'queued', 'say', 'aaaa11112222')",
		"INSERT INTO board_requests(id, ts, requester, target, body, state, kind, ref) VALUES(7, 2000, 'schedule', 'bob', '[schedule 0 9 * * *] look', 'queued', 'say', 'dddd77778888')",
	} {
		if _, err := e.DB.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []any{json.Number("7"), "dddd77778888"} {
		got, err := e.chatLocate(nil, map[string]any{"request": name})
		if err != nil {
			t.Fatalf("%v: %v", name, err)
		}
		m := got.(map[string]any)
		msg := m["message"].(map[string]any)
		if m["agent"] != "bob" || msg["id"] != int64(7) || msg["from"] != "schedule" || len(m["messages"].([]any)) != 2 {
			t.Fatalf("%v: %v", name, m)
		}
	}
}

// A closed prompt says how it ended: what prompt.answer kept on the block, or the label the daemon wrote, at its close.
func TestAClosedPromptCarriesItsAnswer(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, "INSERT INTO p_7031.prompt_blocks(id, agent, kind, fingerprint, title, panel, detail, first_seen, last_seen, gone_at, answered_at, answer_label, answer_note, answer_by) VALUES"+
		"(1, ?1, 'question', 'a', 't', '[]', '{}', 1, 1, 9, 7, 'Other', 'main', 'casey'), (2, ?1, 'question', 'b', 't', '[]', '{}', 2, 2, 9, NULL, 'Withdrawn', NULL, NULL), "+
		"(3, ?1, 'question', 'c', 't', '[]', '{}', 3, 3, 9, NULL, NULL, NULL, NULL)", bob)
	_, items := chatOf(t, e, bob)
	want := []string{`{"at":"1970-01-01T00:00:07Z","by":"casey","label":"Other","note":"main"}`, `{"at":"1970-01-01T00:00:09Z","by":"","label":"Withdrawn"}`, "null"}
	if len(items) != len(want) {
		t.Fatalf("%v", items)
	}
	for i, w := range want {
		if got, _ := json.Marshal(items[i]["answer"]); string(got) != w || items[i]["open"] != false {
			t.Errorf("prompt %d: %s, want %s", i+1, got, w)
		}
	}
}

// A reply item carries the runs of its command blocks; one with none has no runs, and a message's runs of the same id are not its.
func TestAChatServesAReplysRuns(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	for i, item := range []int64{1000, 1002} {
		if _, err := e.DB.Exec(string(`INSERT INTO `+storetest.TranscriptEvents(t, e.DB)+`(agent, seq, at, kind, item, body) VALUES(?, ?, 1000, 'text', ?, '{"text":"run it"}')`), bob, i+1, item); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := cmdruns.StartWith(e.DB, cmdruns.Block{Message: 1000, N: 0, Owner: cmdruns.ByReply}, "%4", "", "", 1000, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := cmdruns.StartWith(e.DB, cmdruns.Block{Message: 1002, N: 0}, "%5", "", "", 1000, nil); err != nil {
		t.Fatal(err)
	}
	_, items := chatOf(t, e, bob)
	replies := map[int64]map[string]any{}
	for _, m := range items {
		if m["kind"] == "reply" {
			replies[m["id"].(int64)] = m
		}
	}
	runs, _ := replies[1000]["runs"].([]any)
	if len(runs) != 1 || runs[0].(map[string]any)["block"] != "r1000:0" || runs[0].(map[string]any)["state"] != "running" {
		t.Fatalf("%v", replies[1000])
	}
	if _, has := replies[1002]["runs"]; has {
		t.Fatalf("message 1002's run is not reply 1002's: %v", replies[1002])
	}
}

// A turn's return that told a comment still on the task is not drawn again in the chat; a Give back with no comment and a return whose
// comment was deleted keep theirs. The board's line telling a comment is never listed.
func TestTheChatLeavesOutAReturnThatToldAComment(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind) VALUES(1, 1, 'p1', ?1, 'T1 is your turn again: human passed it: a', 'landed', 'task'), "+
		"(2, 2, 'p1', ?1, 'T2 is your turn again: human passed it: b', 'landed', 'task'), (3, 3, 'p1', ?1, 'plain', 'landed', 'say'), "+
		"(4, 4, 'p1', ?1, 'T3 is your turn again: human passed it: c', 'landed', 'task'), (5, 5, 'sys', ?1, 'T1 comment by the founder', 'landed', 'say')", bob)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'a', ?, 'p1', 1)", bob)
	run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(7, 1, 'p1', 'now', 1), (9, 1, 'p1', 'also', 5)")
	// 8 is a comment since deleted: its return shows again
	run(t, e, "INSERT INTO comment_tells(comment_id, reader, request_id) VALUES(7, ?1, 1), (8, ?1, 4), (9, ?1, 5)", bob)
	messages, _ := chatOf(t, e, bob)
	ids := map[string]bool{}
	for _, m := range messages {
		ids[fmt.Sprint(m["id"])] = true
	}
	if len(ids) != 3 || ids["1"] || ids["5"] {
		t.Fatalf("%v", ids)
	}
}

// A move that landed, a person's move that could not run and a new conversation on another tool are one line each in the agent's own
// chat.
func TestAChatShowsAnAccountMoveAndAFailedOne(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	storetest.ExecAll(t, e.DB,
		storetest.Q(`INSERT INTO events(id, ts, agent, kind, payload) VALUES(1, 1000, `+"?"+`, 'moved_account', '{"from":"alpha","to":"beta","trigger":"forced","note_written":true,"resumed":true,"reason":"You moved it to beta."}')`, bob),
		storetest.Q(`INSERT INTO events(id, ts, agent, kind, payload) VALUES(2, 1001, `+"?"+`, 'moved_account', '{"from":"beta","to":"alpha","trigger":"usage"}')`, bob),
		storetest.Q(`INSERT INTO events(id, ts, agent, kind, payload) VALUES(3, 1002, `+"?"+`, 'move_failed', '{"to":"gamma","reason":"gamma has no free slot"}')`, bob),
		storetest.Q(`INSERT INTO events(id, ts, agent, kind, payload) VALUES(4, 1003, `+"?"+`, 'tool_moved', '{"from":"claude","to":"codex","by":"p1"}')`, bob),
		storetest.Q(`INSERT INTO events(id, ts, agent, kind, payload) VALUES(5, 1004, 'ann', 'moved_account', '{"from":"alpha","to":"beta","trigger":"forced"}')`))
	_, items := chatOf(t, e, bob)
	want := []map[string]any{
		{"kind": "account_moved", "account_moved": map[string]any{"from": "alpha", "to": "beta", "cause": "manual", "note_written": true, "resumed": true, "reason": "You moved it to beta."}},
		{"kind": "account_moved", "account_moved": map[string]any{"from": "beta", "to": "alpha", "cause": "policy", "note_written": false, "resumed": false,
			"reason": "beta's 5-hour limit was reached."}}, // written before moves kept a reason: read from its trigger
		{"kind": "move_failed", "move_failed": map[string]any{"to": "gamma", "reason": "gamma has no free slot"}},
		{"kind": "tool_moved", "tool_moved": map[string]any{"from": "Claude Code", "to": "Codex", "by": "p1"}},
	}
	if len(items) != len(want) {
		t.Fatalf("%d items: %v", len(items), items)
	}
	for i, w := range want {
		m := items[i]
		k := w["kind"].(string)
		if m["kind"] != k || !reflect.DeepEqual(m[k], w[k]) {
			t.Fatalf("item %d: %v, want %v", i, m, w)
		}
	}
}

// An agent at its prompt waiting on its background work reads as running, but no turn runs: the chat offers no Stop for it.
func TestBackgroundWorkIsNoTurnToStop(t *testing.T) {
	for _, c := range []struct {
		reason string
		turn   bool
	}{{"turn", true}, {"background", false}} {
		v := map[string]any{"state": "running", "status": map[string]any{"state": "running", "reason": c.reason}}
		if got := workingFrom(v)["turn_running"]; got != c.turn {
			t.Errorf("%s: turn_running %v", c.reason, got)
		}
	}
}

// One rule says what an agent's chat lists, and its page, its live events and chat.locate all follow it.
func TestAnAgentsChatListsByOneRule(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	addAgent(t, e, "amy", "")
	bob, amy := teamtest.Key(t, e.Home, "bob"), teamtest.Key(t, e.Home, "amy")
	addAgent(t, e, "temp", "")
	temp := teamtest.Key(t, e.Home, "temp")
	run(t, e, "UPDATE agents SET hired_from = ? WHERE 'a' || id = ?", bob, temp)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 't', ?, 'p1', 1)", bob)
	ins := func(id int, from, to, kind string) {
		run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind) VALUES(?, ?, ?, ?, 'x', 'landed', ?)", id, id, from, to, kind)
	}
	ins(1, "p1", bob, "say")       // the person's word: listed
	ins(2, bob, "p1", "say")       // its answer: listed
	ins(3, "p1", bob, "task")      // the person's task delivery: its task card
	ins(4, "sys", bob, "say")      // a proposal's outcome, the board's: its run card
	ins(5, bob, amy, "say")        // to another agent: a quiet line
	ins(6, amy, bob, "say")        // another agent's word: not listed
	ins(7, amy, bob, "task")       // another agent's task: a card
	ins(8, temp, bob, "say")       // its temp's note: not in bob's chat
	ins(9, "schedule", bob, "say") // on a schedule: listed
	ins(10, "sys", bob, "say")     // the board's own: never
	ins(11, bob, temp, "say")      // to its own temp: not in bob's chat
	ins(12, temp, bob, "task")     // a task its temp hands back: not in bob's chat
	ins(13, bob, amy, "task")      // the brief of a task bob opened, unsent: listed
	ins(14, amy, bob, "task")      // the brief of a task amy opened, unsent: not in bob's chat
	ins(15, "p1", bob, "say")      // the person's word taken back: not listed
	ins(16, bob, amy, "say")       // bob's word taken back: not listed
	ins(17, bob, amy, "task")      // the brief of a task bob opened, moved before delivery: not listed
	ins(18, bob, "a9", "task")     // its resend to the new owner: listed
	run(t, e, "UPDATE board_requests SET state = 'withdrawn' WHERE id IN (13, 14, 15, 16, 17)")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(2, 't', ?, ?, 1), (3, 't', ?, ?, 1), (4, 't', 'a9', ?, 1)", amy, bob, bob, amy, bob)
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 3), (1, 7), (1, 12), (2, 13), (3, 14), (4, 17), (4, 18)")
	run(t, e, `INSERT INTO events(ts, agent, kind, payload, dedup_key) VALUES(4, 'p1', 'proposal_outcome', '{"proposal": 1, "request": 4}', 'proposal_outcome:4')`)
	messages, _ := chatOf(t, e, bob)
	var ids []int64
	for _, m := range messages {
		ids = append(ids, m["id"].(int64))
	}
	if slices.Sort(ids); fmt.Sprint(ids) != "[1 2 5 7 9 13 18]" {
		t.Fatalf("bob's chat lists %v", ids)
	}
	for id := int64(1); id <= 18; id++ {
		listed, err := e.chatListed(id, bob, actor.OwnerKey)
		if err != nil || listed != slices.Contains(ids, id) {
			t.Errorf("chatListed(%d) = %v (%v), the page says %v", id, listed, err, slices.Contains(ids, id))
		}
	}
	if found, err := e.locateMessage(6, bob, actor.OwnerKey); err != nil || found.kind != "chat" || found.agent != amy {
		t.Fatalf("amy's word to bob is found in amy's chat: %+v %v", found, err)
	}
	if found, err := e.locateMessage(14, bob, actor.OwnerKey); err != nil || found.kind != "chat" || found.agent != amy {
		t.Fatalf("the unsent brief amy wrote is found in amy's chat: %+v %v", found, err)
	}
	if found, err := e.locateMessage(15, bob, actor.OwnerKey); err != nil || found.kind != "alone" {
		t.Fatalf("a word taken back is in no chat: %+v %v", found, err)
	}
	if found, err := e.locateMessage(10, bob, actor.OwnerKey); err != nil || found.kind != "alone" {
		t.Fatalf("the board's word is in no chat: %+v %v", found, err)
	}
	if HasChat("gate") || HasChat("sys") || HasChat("schedule") || HasChat("p1") || !HasChat(bob) {
		t.Fatal("only an agent has a chat")
	}
	// bob's own search finds what its chat lists, amy's word to it and its temp's, each in the chat that lists it; never the board's
	got, err := e.chatSearch(&rpc.Conn{Caller: rpc.Caller{Role: "agent", Key: bob}}, map[string]any{"query": "x"})
	if err != nil {
		t.Fatal(err)
	}
	where := map[int64]string{}
	for _, m := range got.(map[string]any)["messages"].([]any) {
		where[m.(map[string]any)["id"].(int64)] = m.(map[string]any)["agent"].(string)
	}
	if fmt.Sprint(len(where)) != "10" || where[13] != bob || where[18] != bob || where[6] != amy || where[8] != temp || where[12] != temp || where[1] != bob || where[4] != "" || where[10] != "" {
		t.Fatalf("bob's search: %v", where)
	}
}

// A person's message that answered a question names the prompt's line, so the app draws the answer once, as the person's line.
func TestAMessageThatAnsweredAQuestionNamesThePromptLine(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	storetest.ExecAll(t, e.DB,
		storetest.Q("INSERT INTO p_7031.prompt_blocks(id, agent, kind, fingerprint, title, panel, detail, first_seen, last_seen, gone_at, answered_at, answer_ok, answer_label, answer_note) VALUES(7, ?, 'question', 'f', 'Which work?', '[]', '{\"source\":\"stream\"}', 5, 5, 6, 6, 1, 'Answered', 'that one')", bob),
		storetest.Q("INSERT INTO board_requests(id, ts, requester, target, body, state, kind, answers_prompt) VALUES(1, 6, 'p1', ?, 'that one', 'landed', 'say', 7)", bob),
		storetest.Q("INSERT INTO board_requests(id, ts, requester, target, body, state, kind) VALUES(2, 7, 'p1', ?, 'thanks', 'queued', 'say')", bob))
	messages, items := chatOf(t, e, bob)
	var prompt any
	for _, it := range items {
		if it["kind"] == "prompt" {
			prompt = it["id"]
		}
	}
	if len(messages) != 2 || prompt == nil || messages[0]["answers"] != prompt || messages[1]["answers"] != nil {
		t.Fatalf("answers %v and %v, prompt line %v", messages[0]["answers"], messages[1]["answers"], prompt)
	}
}

// A reply item carries the images its text names, with their sizes, so a client can size each before it arrives.
func TestAChatServesTheSizesOfAReplysImages(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 3))); err != nil {
		t.Fatal(err)
	}
	img, err := attachments.New(e.Home).Add("a.png", "image/png", b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	body := `{"text":"see ![shot](attachment:` + img.ID + `)"}`
	if _, err := e.DB.Exec(string(`INSERT INTO `+storetest.TranscriptEvents(t, e.DB)+`(agent, seq, at, kind, item, body) VALUES(?, 1, 1000, 'text', 1000, ?)`), bob, body); err != nil {
		t.Fatal(err)
	}
	_, items := chatOf(t, e, bob)
	got, _ := json.Marshal(items)
	if !strings.Contains(string(got), `"height":3,`) || !strings.Contains(string(got), `"width":4`) {
		t.Fatalf("%s", got)
	}
}
