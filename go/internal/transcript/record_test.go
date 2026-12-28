package transcript

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
)

// Lines in the shape Claude Code writes its session transcript.
const (
	replyLine  = `{"type":"assistant","timestamp":"2026-11-05T01:00:00Z","message":{"content":[{"type":"text","text":"Looking."},{"type":"tool_use","id":"tu1","name":"Bash","input":{"command":"ls\nwc -l"}}]}}`
	resultLine = `{"type":"user","timestamp":"2026-11-05T01:00:02Z","message":{"content":[{"type":"tool_result","tool_use_id":"tu1","content":[{"type":"text","text":"a\nb"}],"is_error":false}]}}`
)

func TestATranscriptsRepliesToolCallsAndResultsAreStoredAsChatReadsThem(t *testing.T) {
	r := newRows(t)
	for _, l := range []string{
		replyLine, resultLine,
		`{"type":"user","message":{"content":"a person's prompt"}}`,
		`{"type":"assistant","isSidechain":true,"message":{"content":[{"type":"text","text":"a subagent"}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"..."},{"type":"text","text":"  "}]}}`,
		`{"type":"summary"}`, `not json`,
	} {
		if err := RecordUnder(r.DB, "bob", "", []byte(l)); err != nil {
			t.Fatal(err)
		}
	}
	replies, err := RepliesIn(r.DB, "bob", 0, math.MaxInt64, 0)
	if err != nil || len(replies) != 1 || replies[0].Text != "Looking." || replies[0].At != 1793840400 || replies[0].ID != ItemID(1793840400, ItemReply, 2) {
		t.Fatalf("only the assistant's own text is a reply: %+v %v", replies, err)
	}
	tools, err := r.tools("bob", ToolWindow{Limit: 10})
	if err != nil || len(tools) != 2 || tools[0].Name != "Bash" || tools[0].Text != "ls\nwc -l" || tools[0].Output == nil || *tools[0].Output != "a\nb" {
		t.Fatalf("the call with its result: %+v %v", tools, err)
	}
	if !tools[1].Thinking || tools[1].Text != "..." || tools[1].Output != nil {
		t.Fatalf("the thinking block, after the call: %+v", tools[1])
	}
	var n int
	if err := r.DB.QueryRow("SELECT count(*) FROM transcript_events WHERE agent = 'bob'").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 4 {
		t.Fatalf("one row each for the text, the thinking, the call and the result: %d", n)
	}
}

func TestASubagentsLinesAreStoredUnderTheCallThatStartedItAndItsTextIsNoReply(t *testing.T) {
	r := newRows(t)
	sub := `{"type":"assistant","isSidechain":true,"message":{"content":[{"type":"text","text":"found it"},{"type":"tool_use","id":"tu9","name":"Grep","input":{}}]}}`
	if err := RecordUnder(r.DB, "bob", "tuTask", []byte(sub)); err != nil {
		t.Fatal(err)
	}
	if err := RecordUnder(r.DB, "bob", "tuTask", []byte(replyLine)); err != nil { // the session's own line is not the subagent's
		t.Fatal(err)
	}
	if replies, _ := RepliesIn(r.DB, "bob", 0, math.MaxInt64, 0); len(replies) != 0 {
		t.Fatalf("a subagent's text is not a reply: %+v", replies)
	}
	var n int
	r.DB.QueryRow("SELECT count(*) FROM transcript_events WHERE agent = 'bob' AND json_extract(body, '$.parent') = 'tuTask'").Scan(&n)
	if n != 2 {
		t.Fatalf("its text and its call, each under the parent: %d", n)
	}
}

func TestAStoredToolOutputIsCutAndSaysHowManyLinesWentAndOldRowsArePruned(t *testing.T) {
	r := newRows(t)
	big := strings.Repeat("x\n", ResultMax) // twice ResultMax bytes
	line := `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"tu1","content":"` + strings.ReplaceAll(big, "\n", `\n`) + `","is_error":true}]}}`
	if err := RecordUnder(r.DB, "bob", "", []byte(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"tu1","name":"Read","input":{}}]}}`)); err != nil {
		t.Fatal(err)
	}
	if err := RecordUnder(r.DB, "bob", "", []byte(line)); err != nil {
		t.Fatal(err)
	}
	tools, _ := r.tools("bob", ToolWindow{Limit: 10})
	if len(tools) != 1 || tools[0].Output == nil || len(*tools[0].Output) != ResultMax || tools[0].Dropped != int64(ResultMax/2) {
		t.Fatalf("cut to ResultMax, the rest counted: %d %d", len(*tools[0].Output), tools[0].Dropped)
	}
	var notOK int
	r.DB.QueryRow("SELECT count(*) FROM transcript_events WHERE kind = 'tool_result' AND json_extract(body, '$.tool_result.ok') = 0").Scan(&notOK)
	if notOK != 1 {
		t.Fatal("an is_error result is stored as not ok")
	}
	for i := 0; i < Keep+500; i++ {
		if err := RecordUnder(r.DB, "bob", "", []byte(`{"type":"assistant","message":{"content":[{"type":"text","text":"t"}]}}`)); err != nil {
			t.Fatal(err)
		}
	}
	var n, low int
	r.DB.QueryRow("SELECT count(*), MIN(seq) FROM transcript_events WHERE agent = 'bob'").Scan(&n, &low)
	if n > Keep+500 || low <= 2 {
		t.Fatalf("the oldest rows go: %d rows from seq %d", n, low)
	}
}

// A subagent's call and thinking name the item of the call that started it; the subagent's text stays out.
func TestASubagentsStepsNameTheItemOfTheCallThatRanIt(t *testing.T) {
	r := newRows(t)
	if err := RecordUnder(r.DB, "bob", "", []byte(`{"type":"assistant","timestamp":"2026-11-05T01:00:00Z","message":{"content":[{"type":"tool_use","id":"tuTask","name":"Agent","input":{}}]}}`)); err != nil {
		t.Fatal(err)
	}
	sub := `{"type":"assistant","isSidechain":true,"timestamp":"2026-11-05T01:00:05Z","message":{"content":[{"type":"thinking","thinking":"look"},{"type":"text","text":"found it"},{"type":"tool_use","id":"tu9","name":"Grep","input":{}}]}}`
	if err := RecordUnder(r.DB, "bob", "tuTask", []byte(sub)); err != nil {
		t.Fatal(err)
	}
	tools, err := r.tools("bob", ToolWindow{Limit: 10})
	if err != nil || len(tools) != 3 {
		t.Fatalf("the call, the subagent's thinking and its call, not its text: %+v %v", tools, err)
	}
	if tools[0].Parent != 0 || tools[1].Parent != tools[0].ID || tools[2].Parent != tools[0].ID || !tools[1].Thinking || tools[2].Name != "Grep" {
		t.Fatalf("each subagent step under the Agent call's item: %+v", tools)
	}
}

// An edit's result line carries its change: the hunks as stored, cut at the start past ResultMax, and the lines it adds and removes.
func TestAnEditsResultCarriesItsDiff(t *testing.T) {
	r := newRows(t)
	if err := RecordUnder(r.DB, "bob", "", []byte(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"tu1","name":"Edit","input":{}}]}}`)); err != nil {
		t.Fatal(err)
	}
	result := `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"tu1","content":"updated"}]},` +
		`"toolUseResult":{"filePath":"a.go","structuredPatch":[{"oldStart":3,"oldLines":2,"newStart":3,"newLines":2,"lines":[" a","-b","+c"]},` +
		`{"oldStart":9,"oldLines":1,"newStart":9,"newLines":2,"lines":["+` + strings.Repeat("x", ResultMax) + `","+e"]}]}}`
	if err := RecordUnder(r.DB, "bob", "", []byte(result)); err != nil {
		t.Fatal(err)
	}
	tools, _ := r.tools("bob", ToolWindow{Limit: 10})
	if len(tools) != 1 || tools[0].Added != 3 || tools[0].Removed != 1 {
		t.Fatalf("counted over the whole change: %+v", tools)
	}
	b, _ := json.Marshal(tools[0].Diff)
	if want := `{"dropped_lines":2,"hunks":[{"lines":[" a","-b","+c"],"new_start":3,"old_start":3}]}`; string(b) != want {
		t.Fatalf("diff %s, want %s", b, want)
	}
	if err := RecordUnder(r.DB, "bob", "", []byte(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"tu2","name":"Write","input":{}}]}}`)); err != nil {
		t.Fatal(err)
	}
	if err := RecordUnder(r.DB, "bob", "", []byte(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"tu2","content":"created"}]},"toolUseResult":{"type":"create","structuredPatch":[]}}`)); err != nil {
		t.Fatal(err)
	}
	if tools, _ := r.tools("bob", ToolWindow{Limit: 10}); tools[1].Diff != nil {
		t.Fatalf("a new file has no diff: %+v", tools[1])
	}
}

// An error's or an MCP tool's result line, whose toolUseResult is a string or a list, keeps its result.
func TestAResultWhoseToolUseResultIsNoObjectIsKept(t *testing.T) {
	r := newRows(t)
	for i, extra := range []string{`"Error: boom"`, `[{"type":"text","text":"x"}]`} {
		id := string(rune('a' + i))
		if err := RecordUnder(r.DB, "bob", "", []byte(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"`+id+`","name":"Bash","input":{}}]}}`)); err != nil {
			t.Fatal(err)
		}
		if err := RecordUnder(r.DB, "bob", "", []byte(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"`+id+`","content":"failed","is_error":true}]},"toolUseResult":`+extra+`}`)); err != nil {
			t.Fatal(err)
		}
	}
	tools, _ := r.tools("bob", ToolWindow{Limit: 10})
	if len(tools) != 2 {
		t.Fatalf("%+v", tools)
	}
	for _, tl := range tools {
		if tl.Output == nil || *tl.Output != "failed" || tl.Diff != nil {
			t.Fatalf("%+v", tools)
		}
	}
}

// A subagent step whose Agent call is older than the page still names that call's item.
func TestASubagentStepNamesItsCallFromBeforeThePage(t *testing.T) {
	r := newRows(t)
	if err := RecordUnder(r.DB, "bob", "", []byte(`{"type":"assistant","timestamp":"2026-11-05T01:00:00Z","message":{"content":[{"type":"tool_use","id":"tuTask","name":"Agent","input":{}}]}}`)); err != nil {
		t.Fatal(err)
	}
	if err := RecordUnder(r.DB, "bob", "tuTask", []byte(`{"type":"assistant","isSidechain":true,"timestamp":"2026-11-05T01:00:09Z","message":{"content":[{"type":"tool_use","id":"tu9","name":"Grep","input":{}}]}}`)); err != nil {
		t.Fatal(err)
	}
	all, _ := r.tools("bob", ToolWindow{Limit: 10})
	page, _ := r.tools("bob", ToolWindow{Limit: 1})
	if len(page) != 1 || page[0].Name != "Grep" || page[0].Parent != all[0].ID {
		t.Fatalf("%+v %+v", page, all)
	}
}

func TestTheSequenceAndCursorGoOnWhenTheAgentSwitchesToAnotherPersonsAccount(t *testing.T) {
	r := newRows(t)
	if err := store.AttachPerson(r.DB, "p2", store.PersonStorePath(t.TempDir(), "p2")); err != nil {
		t.Fatal(err)
	}
	storetest.ExecAll(t, r.DB,
		storetest.Q("INSERT INTO accounts(name, owner, created_at) VALUES('one', 'p1', 0), ('two', 'p2', 0)"),
		storetest.Q("INSERT INTO agent_state(agent, state, updated, account) VALUES('a1', 'IDLE', 1, 'one')"))
	rows := []Row{{"tool_use", map[string]any{"tool_use": map[string]any{"id": "x", "tool": "Bash"}}}, {"thinking", map[string]any{"text": "t"}}}
	if ok, err := WriteFrom(r.DB, "a1", "h", 1, 10, rows); err != nil || !ok {
		t.Fatal(ok, err)
	}
	storetest.Exec(t, r.DB, "UPDATE agent_state SET account = 'two' WHERE agent = 'a1'")
	if ok, err := WriteFrom(r.DB, "a1", "h", 1, 11, rows); err != nil || ok {
		t.Fatalf("a record of the same holder already taken is not written again: %v %v", ok, err)
	}
	if ok, err := WriteFrom(r.DB, "a1", "h", 2, 11, rows); err != nil || !ok {
		t.Fatal(ok, err)
	}
	var seqs string
	if err := r.DB.QueryRow("SELECT group_concat(seq) FROM (SELECT seq FROM transcript_events WHERE agent = 'a1' ORDER BY seq)").Scan(&seqs); err != nil || seqs != "1,2,3,4" {
		t.Fatalf("one sequence across the two stores: %q %v", seqs, err)
	}
	var cursors int
	if err := r.DB.QueryRow("SELECT COUNT(*) FROM transcript_cursors WHERE agent = 'a1'").Scan(&cursors); err != nil || cursors != 1 {
		t.Fatalf("one cursor: %d %v", cursors, err)
	}
}
