package watcher

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/reads"
)

// agent.detail sends an agent's detail whole when it changes and only that agent's; its first look and a look with nothing changed say
// nothing.
func TestAgentDetailTellsTheAgentWhoseDetailChanged(t *testing.T) {
	d, l := rig(t)
	hire(t, d, "bob", "amy")
	exec(t, d, "INSERT INTO agent_state(agent, state, updated) VALUES('a1', 'idle', 1), ('a2', 'idle', 1)")
	var seq int
	var name, file string
	if err := d.QueryRow("PRAGMA database_list").Scan(&seq, &name, &file); err != nil {
		t.Fatal(err)
	}
	w := &AgentDetails{Reads: &reads.Env{DB: d, Home: filepath.Dir(file)}}
	told := 0
	look := func() (out []string) {
		t.Helper()
		if err := w.Scan(d, l.Append); err != nil {
			t.Fatal(err)
		}
		got, err := l.Since(0, []string{"agents"}, "", 100)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range got[told:] {
			var data map[string]any
			if err := json.Unmarshal(e.Data, &data); err != nil {
				t.Fatal(err)
			}
			out = append(out, fmt.Sprint(e.Type, " ", *e.Agent, " ", data["key"], " ", data["terminal"], " ", data["prompt"] != nil))
		}
		told = len(got)
		return out
	}
	if got := look(); len(got) != 0 {
		t.Fatalf("the first look told %q", got)
	}
	exec(t, d, "UPDATE agent_state SET terminal = 'w1' WHERE agent = 'a1'")
	if got := look(); fmt.Sprint(got) != "[agent.detail a1 a1 w1 false]" {
		t.Fatalf("a terminal: %q", got)
	}
	if got := look(); len(got) != 0 {
		t.Fatalf("nothing changed: %q", got)
	}
	exec(t, d, "UPDATE agent_state SET updated = 2 WHERE agent = 'a2'")
	if got := look(); len(got) != 0 {
		t.Fatalf("a row moved and its detail did not: %q", got)
	}
	// A prompt shows while it is seen, and goes when it is no longer seen for its time, with nothing written.
	now := time.Now().Unix()
	exec(t, d, "INSERT INTO p_7031.prompt_blocks(agent, kind, fingerprint, title, panel, detail, first_seen, last_seen) VALUES('a2', 'permission', 'f', 'Bash', '[]', '{}', ?, ?)", now-9, now-9)
	if got := look(); fmt.Sprint(got) != "[agent.detail a2 a2 <nil> true]" {
		t.Fatalf("a prompt: %q", got)
	}
	if !w.Pending() {
		time.Sleep(time.Until(time.Unix(w.due, 0)))
	}
	if !w.Pending() {
		t.Fatalf("a prompt going stale at %d is not due", w.due)
	}
	if got := look(); fmt.Sprint(got) != "[agent.detail a2 a2 <nil> false]" {
		t.Fatalf("a stale prompt: %q", got)
	}
	if w.Pending() {
		t.Fatal("nothing is due")
	}
}
