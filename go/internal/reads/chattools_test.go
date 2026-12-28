package reads

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/handline/handline/go/kit/storetest"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/transcript"
	"github.com/handline/handline/go/protocol/rpc"
)

// steps writes agent's transcript rows at second 1000, seq from 1, and reads its chat's tool and thinking items.
func steps(t *testing.T, e *Env, agent string, rows ...[2]string) []map[string]any {
	t.Helper()
	for i, r := range rows {
		if _, err := e.DB.Exec(string(`INSERT INTO `+storetest.TranscriptEvents(t, e.DB)+`(agent, seq, at, kind, item, body) VALUES(?, ?, 1000, ?, NULL, ?)`),
			agent, i+1, r[0], r[1]); err != nil {
			t.Fatal(err)
		}
	}
	return readSteps(t, e, agent)
}

func readSteps(t *testing.T, e *Env, agent string) []map[string]any {
	t.Helper()
	_, items := chatOf(t, e, agent)
	var out []map[string]any
	for _, m := range items {
		if m["kind"] == "tool" || m["kind"] == "thinking" {
			out = append(out, m)
		}
	}
	return out
}

func TestAThinkingBlockASubagentsStepsAndAnEditsDiffAreItems(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	items := steps(t, e, bob,
		[2]string{"thinking", `{"text":"weighing the two"}`},
		[2]string{"tool_use", `{"tool_use":{"id":"a1","tool":"Agent","input":{"description":"look"}}}`},
		[2]string{"thinking", `{"text":"in the subagent","parent":"a1"}`},
		[2]string{"tool_use", `{"tool_use":{"id":"e1","tool":"Edit","input":{"file_path":"a.go"}},"parent":"a1"}`},
		[2]string{"tool_result", `{"tool_result":{"tool_use_id":"e1","ok":true,"text":"updated","diff":{"hunks":[{"old_start":3,"new_start":3,"lines":["-b","+c"]}],"dropped_lines":0},"added":1,"removed":1},"parent":"a1"}`},
		[2]string{"tool_result", `{"tool_result":{"tool_use_id":"a1","ok":true,"text":"the subagent's last word"}}`},
	)
	if len(items) != 4 || items[0]["kind"] != "thinking" || items[0]["lines"] != 1 {
		t.Fatalf("%v", items)
	}
	for _, it := range items {
		for _, k := range []string{"output", "diff"} {
			if _, has := it[k]; has {
				t.Fatalf("a page carries no %s: %v", k, it)
			}
		}
		if _, has := it["text"]; has && it["kind"] == "thinking" {
			t.Fatalf("a page carries no thinking text: %v", it)
		}
	}
	agentCall := items[1]["id"]
	if _, has := items[1]["parent"]; has {
		t.Fatalf("the agent's own call: %v", items[1])
	}
	if items[2]["kind"] != "thinking" || items[2]["parent"] != agentCall || items[3]["parent"] != agentCall {
		t.Fatalf("the subagent's steps name the call that ran it: %v", items)
	}
	if items[3]["added"] != int64(1) || items[3]["removed"] != int64(1) {
		t.Fatalf("the edit's size: %v", items[3])
	}
	whole := func(id any) map[string]any {
		got, err := e.chatStep(nil, map[string]any{"agent": bob, "item": json.Number(fmt.Sprint(id))})
		if err != nil {
			t.Fatal(err)
		}
		return got.(map[string]any)
	}
	if w := whole(items[0]["id"]); w["text"] != "weighing the two" {
		t.Fatalf("chat.step gives the thinking text: %v", w)
	}
	if w := whole(agentCall); w["output"] != "the subagent's last word" || w["diff"] != nil {
		t.Fatalf("the agent's own call, with the subagent's final word and no diff: %v", w)
	}
	b, _ := json.Marshal(whole(items[3]["id"])["diff"])
	if string(b) != `{"dropped_lines":0,"hunks":[{"lines":["-b","+c"],"new_start":3,"old_start":3}]}` {
		t.Fatalf("the edit's change: %s", b)
	}
	_, err := e.chatStep(nil, map[string]any{"agent": bob, "item": json.Number(fmt.Sprint(items[0]["id"].(int64) + 1_000_000))})
	var nf *rpc.Error
	if !errors.As(err, &nf) || nf.Code != "not_found" {
		t.Fatalf("an item it does not have: %v", err)
	}
}

func TestARowCarriesTheFirstLineOfItsCallCutTo200Characters(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("é", rowMax+5)
	for in, want := range map[string]string{"one": "one", "a\nb": "a", "\n  \ncd\ne": "cd", long + "\nx": long[:2*rowMax], "": ""} {
		if got := rowText(in); got != want {
			t.Errorf("rowText(%q) = %q, want %q", in, got, want)
		}
	}
}

// background is a Delivery whose agents all run background work.
type background struct{ Delivery }

func (background) HasBackgroundWork(db.Q, string) (bool, error) { return true, nil }

func TestACallRunsWhileItsTurnGoesOnOrItsBackgroundJobDoes(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	e.DB.Exec(`INSERT INTO agent_view(agent, view, updated) VALUES(?, '{"state":"running","status":{"reason":"working"}}', 1)`, bob)
	e.DB.Exec(`INSERT INTO events(ts, agent, kind) VALUES(900, ?, 'Stop')`, bob)
	items := steps(t, e, bob,
		[2]string{"tool_use", `{"tool_use":{"id":"r1","tool":"Bash","input":{"command":"make"}}}`},
		[2]string{"tool_use", `{"tool_use":{"id":"r2","tool":"Bash","input":{"command":"ls"}}}`},
		[2]string{"tool_result", `{"tool_result":{"tool_use_id":"r2","ok":true,"text":"a"}}`},
		[2]string{"tool_use", `{"tool_use":{"id":"b1","tool":"Bash","input":{"command":"serve","run_in_background":true}}}`},
		[2]string{"tool_result", `{"tool_result":{"tool_use_id":"b1","ok":true,"text":"running in the background"}}`},
	)
	if items[0]["running"] != true || items[1]["running"] != nil || items[2]["running"] != nil {
		t.Fatalf("only the call with no result runs in the turn; a background call runs only while its job is listed: %v", items)
	}
	e.Delivery = background{}
	e.DB.Exec(`INSERT INTO events(ts, agent, kind, payload) VALUES(1000, ?, ?, '{"command":"serve","tool_use_id":"b1"}')`, bob, db.BackgroundStartedKind)
	if items = readSteps(t, e, bob); items[2]["running"] != true {
		t.Fatalf("a background call runs while its job is in the list: %v", items[2])
	}
	e.DB.Exec(`INSERT INTO events(ts, agent, kind) VALUES(1001, ?, 'Stop')`, bob)
	if items = readSteps(t, e, bob); items[0]["running"] != nil || items[2]["running"] != true {
		t.Fatalf("a turn that ended without the result ends its call; the background job goes on: %v", items)
	}
	e.DB.Exec(`DELETE FROM events WHERE kind = 'Stop' AND ts = 1001`)
	e.DB.Exec(`INSERT INTO events(ts, agent, kind) VALUES(1002, ?, 'UserPromptSubmit')`, bob)
	if items = readSteps(t, e, bob); items[0]["running"] != nil {
		t.Fatalf("a turn cut off with no Stop ends its call once the next prompt comes: %v", items[0])
	}
	e.DB.Exec(`DELETE FROM events WHERE kind = 'UserPromptSubmit'`)
	e.DB.Exec(`UPDATE agent_view SET view = '{"state":"idle"}' WHERE agent = ?`, bob)
	if items = readSteps(t, e, bob); items[0]["running"] != nil {
		t.Fatalf("no call runs once the turn is over: %v", items[0])
	}
}

// A Bash call whose hl use ran on a lent Mac carries that Mac's name; one whose run went home, and any other call, carry none.
func TestACallWhoseHeavyRunRanOnALentMacNamesIt(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	for _, p := range []string{`{"node":"air","machine":"Air","minutes":1,"exit":0,"home":"","use":"u1"}`,
		`{"node":"air","machine":"Air","minutes":0,"exit":0,"home":"on Air, there is no go","use":"u2"}`} {
		if _, err := e.DB.Exec("INSERT INTO events(ts, agent, kind, payload) VALUES(1000, ?, 'lent_run', ?)", bob, p); err != nil {
			t.Fatal(err)
		}
	}
	items := steps(t, e, bob,
		[2]string{"tool_use", `{"tool_use":{"id":"u1","tool":"Bash","input":{"command":"hl use heavy -- go test ./..."}}}`},
		[2]string{"tool_use", `{"tool_use":{"id":"u2","tool":"Bash","input":{"command":"hl use heavy -- go test ./x"}}}`},
		[2]string{"tool_use", `{"tool_use":{"id":"u3","tool":"Bash","input":{"command":"ls"}}}`})
	if len(items) != 3 || items[0]["ran_on"] != "Air" || items[1]["ran_on"] != nil || items[2]["ran_on"] != nil {
		t.Fatalf("%v", items)
	}
}

// A call whose result came back as an error says so in the folded read and in chat.step; a call that succeeded, or has no result, does not.
func TestACallThatFailedSaysSo(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	items := steps(t, e, bob,
		[2]string{"tool_use", `{"tool_use":{"id":"f1","tool":"Bash","input":{"command":"hl bad"}}}`},
		[2]string{"tool_result", `{"tool_result":{"tool_use_id":"f1","ok":false,"text":"refused"}}`},
		[2]string{"tool_use", `{"tool_use":{"id":"f2","tool":"Bash","input":{"command":"ls"}}}`},
		[2]string{"tool_result", `{"tool_result":{"tool_use_id":"f2","ok":true,"text":"a"}}`},
		[2]string{"tool_use", `{"tool_use":{"id":"f3","tool":"Bash","input":{"command":"old"}}}`},
		[2]string{"tool_result", `{"tool_result":{"tool_use_id":"f3","text":"no ok kept"}}`},
	)
	if len(items) != 3 || items[0]["failed"] != true || items[1]["failed"] != nil || items[2]["failed"] != nil {
		t.Fatalf("only the call with ok false fails: %v", items)
	}
}

func TestAStepOfAFailedCallSaysSo(t *testing.T) {
	t.Parallel()
	if stepItem(transcript.Tool{Name: "Bash", Failed: true})["failed"] != true || stepItem(transcript.Tool{Name: "Bash"})["failed"] != nil {
		t.Fatal("chat.step carries failed for a failed call only")
	}
}
