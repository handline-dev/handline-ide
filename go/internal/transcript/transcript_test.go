package transcript

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/storetest"
)

// rows is a database the tests write transcript rows into, one put at a time: seq counts up from 1 and at a second per row.
type rows struct {
	t   *testing.T
	DB  *sql.DB
	seq int64
}

func (r *rows) tools(agent string, window ToolWindow) ([]Tool, error) {
	return Tools(r.DB, agent, window, db.TranscriptParent)
}

func newRows(t *testing.T) *rows {
	t.Helper()
	d, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	storetest.Usage(t, d) // the owner's store, which holds the transcript
	return &rows{t: t, DB: d}
}

func (r *rows) put(agent, kind string, body map[string]any) {
	r.t.Helper()
	r.seq++
	b, _ := json.Marshal(body)
	if _, err := r.DB.Exec(string("INSERT INTO "+storetest.TranscriptEvents(r.t, r.DB)+"(agent, seq, at, kind, item, body) VALUES(?,?,?,?,NULL,?)"),
		agent, r.seq, 1_000_000+r.seq, kind, string(b)); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rows) call(agent, id, name string, input map[string]any) {
	r.put(agent, "tool_use", map[string]any{"tool_use": map[string]any{"id": id, "tool": name, "input": input}})
}

func (r *rows) result(agent, id, text string, dropped int) {
	res := map[string]any{"tool_use_id": id, "ok": true, "text": text, "truncated": dropped > 0}
	if dropped > 0 {
		res["dropped_lines"] = dropped
	}
	r.put(agent, "tool_result", map[string]any{"tool_result": res})
}

func TestToolsPairACallWithItsResultAndReadTheLinesTheCutTook(t *testing.T) {
	r := newRows(t)
	r.call("bob", "a", "Bash", map[string]any{"command": "seq 1 9"})
	r.result("bob", "a", "1\n2\n", 0)
	r.call("bob", "b", "Read", map[string]any{"file_path": "/x/y"})
	r.result("bob", "b", strings.Repeat("x", 10), 3)
	r.call("bob", "c", "Bash", map[string]any{"command": "true"})
	tools, err := r.tools("bob", ToolWindow{Limit: 10})
	if err != nil || len(tools) != 3 {
		t.Fatalf("%v %v", tools, err)
	}
	a, b, c := tools[0], tools[1], tools[2] // oldest first
	if c.Text != "true" || c.Output != nil {
		t.Errorf("unpaired call: %+v", c)
	}
	if b.Name != "Read" || b.Text != "/x/y" || b.Output == nil || b.Dropped != 3 {
		t.Errorf("cut result: %+v", b)
	}
	if a.Text != "seq 1 9" || a.Output == nil || *a.Output != "1\n2\n" || a.Dropped != 0 {
		t.Errorf("whole result: %+v", a)
	}
	if a.ID >= b.ID || b.ID >= c.ID {
		t.Errorf("ids not in call order: %d %d %d", a.ID, b.ID, c.ID)
	}
}

func TestAnOldCutRowWithNoLineCountReadsAsCut(t *testing.T) {
	r := newRows(t)
	r.call("bob", "b", "Bash", map[string]any{"command": "old"})
	r.put("bob", "tool_result", map[string]any{"tool_result": map[string]any{"tool_use_id": "b", "ok": true, "text": "cut", "truncated": true}})
	tools, err := r.tools("bob", ToolWindow{Limit: 10})
	if err != nil || len(tools) != 1 || tools[0].Output == nil || tools[0].Dropped != 1 {
		t.Fatalf("a row from before the count was kept reads as cut: %+v %v", tools, err)
	}
}

func TestToolsReadOnlyTheCallsTheWindowNeedsAndFitOutputSaysWhatItCut(t *testing.T) {
	r := newRows(t) // a second per row: a call and its result are two seconds
	for _, id := range []string{"a", "b", "c", "d"} {
		r.call("bob", id, "Bash", map[string]any{"command": id})
		r.result("bob", id, "out-"+id, 0)
	}
	newest, _ := r.tools("bob", ToolWindow{Limit: 2})
	if len(newest) != 2 || newest[0].Text != "c" || newest[1].Text != "d" || *newest[1].Output != "out-d" {
		t.Fatalf("the newest two, oldest first: %+v", newest)
	}
	span, _ := r.tools("bob", ToolWindow{From: newest[0].At, To: newest[1].At})
	if len(span) != 1 || span[0].Text != "c" {
		t.Fatalf("from the second of c up to d's: %+v", span)
	}
	if last, _ := r.tools("bob", ToolWindow{To: newest[1].At, Limit: 1}); len(last) != 1 || last[0].Text != "c" {
		t.Fatalf("the newest one before d: %+v", last)
	}
	if kept, dropped := FitOutput("1\n2\n3\n", 4); kept != "1\n2\n" || dropped != 1 {
		t.Errorf("%q %d", kept, dropped)
	}
	if kept, dropped := FitOutput("1\n2\n", 0); kept != "" || dropped != 2 {
		t.Errorf("%q %d", kept, dropped)
	}
	if kept, dropped := FitOutput("whole", 10); kept != "whole" || dropped != 0 {
		t.Errorf("%q %d", kept, dropped)
	}
	if kept, dropped := FitOutput("é"+strings.Repeat("x", 3), 1); kept != "" || dropped != 1 {
		t.Errorf("a cut at a character boundary: %q %d", kept, dropped)
	}
}

// A reply item is its newest text event with that item id, of whichever agent; a non-text event with an item id is no reply.
func TestReplyByIDIsTheNewestTextOfThatItem(t *testing.T) {
	r := newRows(t)
	for _, row := range []struct {
		seq        int64
		kind, body string
		item       int64
	}{
		{1, "text", `{"text":"first"}`, 1000},
		{2, "text", `{"text":"then this"}`, 1000},
		{3, "tool_use", `{}`, 2000},
	} {
		if _, err := r.DB.Exec(string("INSERT INTO "+storetest.TranscriptEvents(r.t, r.DB)+"(agent, seq, at, kind, item, body) VALUES('bob', ?, 100, ?, ?, ?)"),
			row.seq, row.kind, row.item, row.body); err != nil {
			t.Fatal(err)
		}
	}
	got, agent, ok, err := ReplyByID(r.DB, 1000)
	if err != nil || !ok || agent != "bob" || got.ID != 1000 || got.Text != "then this" {
		t.Fatalf("%+v %q %v %v", got, agent, ok, err)
	}
	if _, _, ok, err := ReplyByID(r.DB, 2000); err != nil || ok {
		t.Fatalf("a tool call's item is no reply: %v %v", ok, err)
	}
	if mine, err := IsReply(r.DB, "bob", 2000); err != nil || mine {
		t.Fatalf("nor for IsReply: %v %v", mine, err)
	}
}
