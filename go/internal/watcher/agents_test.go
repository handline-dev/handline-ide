package watcher

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/reads"
)

// agentsOn is the agents topic over d, its rows read as agents.list reads them, in the home d's file is in.
func agentsOn(t *testing.T, d *sql.DB) *Agents {
	t.Helper()
	var seq int
	var name, file string
	if err := d.QueryRow("PRAGMA database_list").Scan(&seq, &name, &file); err != nil {
		t.Fatal(err)
	}
	return &Agents{Reads: &reads.Env{DB: d, Home: filepath.Dir(file)}}
}

// hire registers agents named names in one workspace, the first as a1 and so on, as agents.list lists them.
func hire(t *testing.T, d *sql.DB, names ...string) {
	t.Helper()
	exec(t, d, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'team', '', 0)")
	for i, n := range names {
		exec(t, d, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(?, 1, ?, 'p1', 0)", i+1, n)
	}
}

func view(state string) string { return `{"name":"bob","state":"` + state + `"}` }

func TestAgentChangedCarriesSessionDevice(t *testing.T) {
	d, log := rig(t)
	hire(t, d, "bob")
	exec(t, d, "UPDATE workspaces SET machine = 'workspace' WHERE id = 1")
	exec(t, d, "INSERT INTO agent_view(agent, view, updated) VALUES('a1', ?, 0)", view("running"))
	exec(t, d, "INSERT INTO agent_state(agent, state, updated, node, terminal) VALUES('a1', 'RUNNING', 1, 'workspace', '%1')")
	agents := agentsOn(t, d)
	if err := agents.Scan(d, log.Append); err != nil {
		t.Fatal(err)
	}
	exec(t, d, "UPDATE agent_state SET node = 'session' WHERE agent = 'a1'")
	if err := agents.Scan(d, log.Append); err != nil {
		t.Fatal(err)
	}
	events, err := log.Since(0, []string{"agents"}, "", 100)
	if err != nil || len(events) != 1 {
		t.Fatalf("events: %v %v", events, err)
	}
	var row map[string]any
	if err := json.Unmarshal(events[0].Data, &row); err != nil || events[0].Type != "agent.changed" || row["node"] != "session" {
		t.Fatalf("event: %s %v", events[0].Data, err)
	}
}

func TestAnAgentViewThatChangesOrGoesIsToldOnceEach(t *testing.T) {
	d, l := rig(t)
	hire(t, d, "bob", "amy")
	exec(t, d, "INSERT INTO agent_view(agent, view, updated) VALUES('a1', ?, 0), ('a2', ?, 0)", view("idle"), `{"name":"amy","state":"idle"}`)
	a := agentsOn(t, d)
	emit := func(e stream.Entry) (*stream.Event, error) { return l.Append(e) }
	all := func() []*stream.Event {
		got, err := l.Since(0, []string{"agents"}, "", 100)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if err := a.Scan(d, emit); err != nil || len(all()) != 0 {
		t.Fatalf("the first look said something: %v %v", err, all())
	}
	if err := a.Scan(d, emit); err != nil || len(all()) != 0 {
		t.Fatalf("nothing changed: %v", all())
	}
	exec(t, d, "UPDATE agent_view SET view = ? WHERE agent = 'a1'", view("running"))
	a.Scan(d, emit)
	if got := all(); len(got) != 1 || got[0].Type != "agent.changed" || *got[0].Agent != "a1" || string(got[0].Target) != `{"id":"a1","screen":"agent"}` || got[0].Title != nil {
		t.Fatalf("%+v", got)
	}
	exec(t, d, "UPDATE agent_view SET view = ? WHERE agent = 'a1'", view("stalled"))
	a.Scan(d, emit)
	got := all()
	if len(got) != 2 || got[1].Type != "agent.changed" {
		t.Fatalf("%+v", got)
	}
	exec(t, d, "UPDATE agent_view SET view = ? WHERE agent = 'a1'", `{"name":"bob","state":"stalled","detail":"more"}`)
	a.Scan(d, emit)
	if got := all(); len(got) != 3 {
		t.Fatalf("a new detail is one more row: %d rows", len(got))
	}
	// An agent leaves the list when it leaves the roster, as agents.list no longer lists it.
	exec(t, d, "DELETE FROM agents WHERE id = 2")
	a.Scan(d, emit)
	got = all()
	if last := got[len(got)-1]; len(got) != 4 || last.Type != "agent.removed" || *last.Agent != "a2" || string(last.Data) != `{"key":"a2"}` {
		t.Fatalf("%+v", got)
	}
	// One hired stalled is new to the list: changed.
	exec(t, d, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(3, 1, 'dan', 'p1', 0)")
	exec(t, d, "INSERT INTO agent_view(agent, view, updated) VALUES('a3', ?, 0)", view("stalled"))
	a.Scan(d, emit)
	if got = all()[4:]; len(got) != 1 || got[0].Type != "agent.changed" || *got[0].Agent != "a3" {
		t.Fatalf("%+v", got)
	}
}

// A client puts agent.changed in place of its listed row: the row carries the queue count and the other fields agents.list reads
// beside the stored view, and a task that joins the queue sends it again with no change to the view.
func TestAgentChangedCarriesTheListedRowWithItsQueueCount(t *testing.T) {
	d, l := rig(t)
	hire(t, d, "bob")
	exec(t, d, "INSERT INTO agent_view(agent, view, updated) VALUES('a1', ?, 0)", view("idle"))
	exec(t, d, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'a', 'a1', 'p1', 1, 'p1')")
	exec(t, d, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'IDLE', 0, 1)")
	a := agentsOn(t, d)
	emit := func(e stream.Entry) (*stream.Event, error) { return l.Append(e) }
	row := func(i int) map[string]any {
		t.Helper()
		got, err := l.Since(0, []string{"agents"}, "", 100)
		if err != nil || len(got) <= i {
			t.Fatalf("%v %d events", err, len(got))
		}
		var v map[string]any
		if err := json.Unmarshal(got[i].Data, &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	a.Scan(d, emit)
	exec(t, d, "UPDATE agent_view SET view = ? WHERE agent = 'a1'", view("running"))
	a.Scan(d, emit)
	v := row(0)
	for _, k := range []string{"task_count", "ready", "kind", "last_to_founder", "founder_unread", "folder", "node"} {
		if _, has := v[k]; !has {
			t.Errorf("agent.changed lacks %s: %v", k, v)
		}
	}
	if v["task_count"] != float64(1) || v["state"] != "running" {
		t.Fatalf("%v", v)
	}
	exec(t, d, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(2, 'b', 'a1', 'p1', 1, 'p1')")
	a.Scan(d, emit)
	if v := row(1); v["task_count"] != float64(2) {
		t.Fatalf("a queued task sends the row again with its count: %v", v)
	}
	exec(t, d, "UPDATE agent_view SET view = ? WHERE agent = 'a1'", `{"name":"bob","state":"running","task":{"id":1,"title":"a"}}`)
	a.Scan(d, emit)
	if err := db.SetTaskTodo(d, 1, &db.TaskTodo{By: "a1", Done: 2, Total: 5, Current: "x"}); err != nil {
		t.Fatal(err)
	}
	a.Scan(d, emit)
	if v := row(3); fmt.Sprint(v["steps"]) != "map[done:2 total:5]" {
		t.Fatalf("a new step count sends the row again with it: %v", v)
	}
}

func TestAReadThatFailsAfterTheFirstRowSaysNothing(t *testing.T) {
	d, l := rig(t)
	hire(t, d, "amy", "bob")
	exec(t, d, "INSERT INTO agent_view(agent, view, updated) VALUES('a1', ?, 0), ('a2', ?, 0)", view("idle"), view("stalled"))
	emit := func(e stream.Entry) (*stream.Event, error) { return l.Append(e) }
	a := agentsOn(t, d)
	if err := a.Scan(d, emit); err != nil {
		t.Fatal(err)
	}
	// the read fails on bob's row, after amy's: a short list must not read as bob gone
	a.query = "SELECT agent, CASE WHEN agent = 'a2' THEN json_extract('{', '$') ELSE view END FROM agent_view"
	if err := a.Scan(d, emit); err == nil {
		t.Fatal("the failed read was swallowed")
	}
	a.query = ""
	if err := a.Scan(d, emit); err != nil {
		t.Fatal(err)
	}
	if got, _ := l.Since(0, []string{"agents"}, "", 100); len(got) != 0 {
		t.Fatalf("a failed read said %d things: %+v", len(got), got[0])
	}
}

// Open terminal's restart moves a Chat session to its terminal with the stored view as it was: the row's session_mode_now is what changes,
// so agent.changed tells the app, whose cached agent.get then shows the screen.
func TestASessionMovedFromChatToItsTerminalIsAgentChanged(t *testing.T) {
	d, l := rig(t)
	hire(t, d, "bob")
	exec(t, d, "INSERT INTO agent_view(agent, view, updated) VALUES('a1', ?, 0)", view("idle"))
	exec(t, d, "INSERT INTO agent_state(agent, state, updated, terminal) VALUES('a1', 'idle', 1, 'w1')")
	a := agentsOn(t, d)
	chat := true
	a.Reads.Headless = func(agent, handle string) bool { return chat && agent == "a1" && handle == "w1" }
	emit := func(e stream.Entry) (*stream.Event, error) { return l.Append(e) }
	if err := a.Scan(d, emit); err != nil {
		t.Fatal(err)
	}
	chat = false // the holder ended; the same conversation goes on in the terminal
	exec(t, d, "UPDATE agent_state SET resume_session = 's2', updated = 2 WHERE agent = 'a1'")
	if err := a.Scan(d, emit); err != nil {
		t.Fatal(err)
	}
	got, err := l.Since(0, []string{"agents"}, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	var row map[string]any
	if len(got) != 1 || got[0].Type != "agent.changed" || json.Unmarshal(got[0].Data, &row) != nil || row["session_mode_now"] != "terminal" {
		t.Fatalf("%+v", got)
	}
}

// A member's own seen mark on an agent, and the agent's new word to them, send agent.changed though the row read for the owner is
// unchanged; the member's connection reads it with their own fields and the owner's with the owner's.
func TestAChangeInAnotherPersonsOwnFieldsSendsTheAgent(t *testing.T) {
	d, l := rig(t)
	hire(t, d, "bob")
	exec(t, d, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)")
	exec(t, d, "INSERT INTO agent_view(agent, view, updated) VALUES('a1', ?, 0)", view("idle"))
	exec(t, d, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind) VALUES(1, 1, 'a1', 'p2', 'for Kim', 'queued', 'ask')")
	a := agentsOn(t, d)
	emit := func(e stream.Entry) (*stream.Event, error) { return l.Append(e) }
	changed := func() []*stream.Event {
		t.Helper()
		got, err := l.Since(0, []string{"agents"}, "", 100)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	unread := func(person string, ev *stream.Event) any {
		t.Helper()
		if mine := a.Reads.EventFor(person, ev); mine != nil {
			ev = mine
		}
		var v map[string]any
		if err := json.Unmarshal(ev.Data, &v); err != nil {
			t.Fatal(err)
		}
		return v["founder_unread"]
	}
	if err := a.Scan(d, emit); err != nil {
		t.Fatal(err)
	}
	exec(t, d, "INSERT INTO cursors(name, row_id, updated) VALUES(?, 1, 1)", db.ForYouSeenOf("p2")+"a1")
	if err := a.Scan(d, emit); err != nil {
		t.Fatal(err)
	}
	got := changed()
	if len(got) != 1 || got[0].Type != "agent.changed" || unread("p2", got[0]) != float64(0) || unread("p1", got[0]) != float64(0) {
		t.Fatalf("Kim's seen mark: %+v", got)
	}
	exec(t, d, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind) VALUES(2, 2, 'a1', 'p2', 'more for Kim', 'queued', 'ask')")
	if err := a.Scan(d, emit); err != nil {
		t.Fatal(err)
	}
	if got = changed(); len(got) != 2 || unread("p2", got[1]) != float64(1) || unread("p1", got[1]) != float64(0) {
		t.Fatalf("bob's new word to Kim: %+v", got)
	}
	if err := a.Scan(d, emit); err != nil {
		t.Fatal(err)
	}
	if got = changed(); len(got) != 2 {
		t.Fatalf("nothing changed: %d events", len(got))
	}
}
