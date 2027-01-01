package compose

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/scheduler/session"
	"github.com/handline/handline/go/taskboard/supervisor"
)

// The view's background list: the shells only while the footer reports work, the last as many as it counts, and the running subagents,
// oldest first.
func TestTheBackgroundListIsTheCountedShellsAndTheSubagentsOldestFirst(t *testing.T) {
	p, home := rigWith(t, func(*Config) {})
	p.Lifecycle(cfgOf(p), LifecycleConfig{Env: &supervisor.Env{DB: p.db, Home: home, Log: func(string, ...any) {}}})
	_ = sessiontest.Set(p.db, "alice", states.Idle, 0, "")
	now := time.Now().Unix()
	shell := func(cmd string, at int64) {
		t.Helper()
		if _, err := p.db.Exec("INSERT INTO events(ts, agent, kind, payload) VALUES(?, 'alice', ?, json_object('command', ?, 'job', ?))", at,
			session.BackgroundKind, cmd, "j-"+cmd); err != nil {
			t.Fatal(err)
		}
	}
	sub := func(what string, at int64, bg bool) {
		t.Helper()
		if err := db.RecordSubagentStart(p.db, "alice", "", "s1", at, db.SubagentMeta{Description: what, Background: bg}); err != nil {
			t.Fatal(err)
		}
	}
	shell("old", now-50) // past the footer's count
	shell("one", now-40)
	sub("fore", now-30, false)
	shell("two", now-20)
	sub("back", now-10, true)
	list := func() string {
		var out []string
		for _, j := range p.backgroundJobs(home, "alice", now) {
			s := j.Kind + ":" + j.Label
			if j.ID != "" {
				s += "#" + j.ID
			}
			if j.Foreground != nil {
				s += fmt.Sprintf(":%v", *j.Foreground)
			}
			out = append(out, s)
		}
		return strings.Join(out, " ")
	}
	if got := list(); got != "subagent:fore:true subagent:back:false" {
		t.Fatalf("no shells while the footer reports no work: %q", got)
	}
	db.SetCursor(p.db, "bgwork:alice", 1)
	db.SetCursor(p.db, "bgcount:alice", 2)
	if got := list(); got != "shell:one#j-one subagent:fore:true shell:two#j-two subagent:back:false" {
		t.Fatalf("the footer's work: %q", got)
	}
}

// What the last Stop listed names the ids the view cannot: a running subagent of the same description is given its id, and a monitor,
// which no hook of its own records, is listed from the Stop alone.
func TestTheBackgroundListGivesSubagentsTheirIDAndListsMonitors(t *testing.T) {
	p, home := rigWith(t, func(*Config) {})
	p.Lifecycle(cfgOf(p), LifecycleConfig{Env: &supervisor.Env{DB: p.db, Home: home, Log: func(string, ...any) {}}})
	if err := sessiontest.Set(p.db, "alice", states.Idle, 0, ""); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	if err := db.RecordSubagentStart(p.db, "alice", "", "s1", now-10, db.SubagentMeta{Description: "review", Background: true}); err != nil {
		t.Fatal(err)
	}
	p.turns = &turns.Tracker{}
	p.turns.Hook("alice", "Stop", map[string]any{"background_tasks": []any{
		map[string]any{"id": "a1", "type": "subagent", "status": "running", "description": "review"},
		map[string]any{"id": "m1", "type": "monitor", "status": "running", "description": "watch the log"},
	}}, now-5)
	if _, err := p.db.Exec("INSERT INTO events(ts, agent, kind, payload) VALUES(?, 'alice', 'Stop', json_object('background_tasks', json_array(json_object('id', 'm1'))))", now-5); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, j := range p.backgroundJobs(home, "alice", now) {
		got = append(got, j.Kind+":"+j.Label+"#"+j.ID)
		if j.Kind == "monitor" && j.Since != now-5 {
			t.Fatalf("a monitor began when the first Stop listed it: %d", j.Since)
		}
	}
	if strings.Join(got, " ") != "subagent:review#a1 monitor:watch the log#m1" {
		t.Fatalf("got %q", got)
	}
}
