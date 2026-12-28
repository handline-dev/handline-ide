package watcher

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/handline/handline/go/agentctl/agent/vendors"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/cmdruns"
)

type chatRig struct {
	t    *testing.T
	d    *sql.DB
	l    *stream.Log
	emit Emit
}

func newChatRig(t *testing.T) *chatRig {
	d, l := rig(t)
	return &chatRig{t, d, l, func(e stream.Entry) (*stream.Event, error) { return l.Append(e) }}
}

func (r *chatRig) scan(c *Chat) {
	r.t.Helper()
	if err := c.Scan(r.d, r.emit); err != nil {
		r.t.Fatal(err)
	}
}

func (r *chatRig) rows() []*stream.Event {
	r.t.Helper()
	got, err := r.l.Since(0, []string{"chat"}, "", 100)
	if err != nil {
		r.t.Fatal(err)
	}
	return got
}

func (r *chatRig) types() []string {
	var out []string
	for _, e := range r.rows() {
		out = append(out, e.Type+":"+*e.Agent)
	}
	return out
}

func wantTypes(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestAnAgentsWorkingFlagIsToldWhenItFlipsAndNotWhenItDoesNot(t *testing.T) {
	r := newChatRig(t)
	exec(t, r.d, "INSERT INTO agent_view(agent, view, updated) VALUES('bob', ?, 0)", `{"name":"bob","state":"idle"}`)
	c := &Chat{}
	r.scan(c)
	exec(t, r.d, "UPDATE agent_view SET view = ? WHERE agent = 'bob'", `{"name":"bob","state":"running","state_since":"x"}`)
	r.scan(c)
	r.scan(c)
	wantTypes(t, r.types(), "chat.working:bob")
	var w map[string]any
	json.Unmarshal(r.rows()[0].Data, &w)
	if w["turn_running"] != true || w["since"] != "x" {
		t.Fatalf("%v", w)
	}
	exec(t, r.d, "UPDATE agent_view SET view = ? WHERE agent = 'bob'", `{"name":"bob","state":"running","state_since":"x","other":1}`)
	r.scan(c)
	wantTypes(t, r.types(), "chat.working:bob")
}

const bashTestSession = "11111111-2222-3333-4444-555555555555"

// bashRig is a chat rig with one session transcript under its home.
type bashRig struct {
	*chatRig
	dir string
}

func (r *bashRig) writeAt(at int64, uuid, parent, content string) {
	r.t.Helper()
	b, _ := json.Marshal(map[string]any{"type": "user", "uuid": uuid, "parentUuid": parent, "timestamp": time.Unix(at, 0).UTC().Format(time.RFC3339Nano),
		"message": map[string]any{"content": content}})
	f, err := os.OpenFile(filepath.Join(r.dir, bashTestSession+".jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		r.t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.Write(append(b, '\n')); err != nil {
		r.t.Fatal(err)
	}
}

// toldAbout is the says the task board queued for agent, oldest first.
func toldAbout(t *testing.T, d *sql.DB, agent string) []string {
	t.Helper()
	rows, err := d.Query("SELECT body FROM requests WHERE requester = 'sys' AND target = ? AND kind = 'say' AND state = 'queued' ORDER BY id", agent)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var b string
		rows.Scan(&b)
		out = append(out, b)
	}
	return out
}

// A run that ends is told to the agent it ran for, once, as a queued say: the command, its exit and the window's last rows. A stopped
// run says its window closed; a run kept with no agent tells no one; neither reads rows.
func TestARunThatEndsIsToldToItsAgentWithItsExitAndLastRows(t *testing.T) {
	r := newChatRig(t)
	exec(t, r.d, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, ref) VALUES(1, 100, 'p1', 'bob', 'run it', 'landed', 'say', 'abc1234')")
	started := cmdruns.Now() - 10
	panes := map[string]term.PaneRun{}
	var read []string
	c := &Chat{}
	c.Panes = func() (map[string]term.PaneRun, func(string) bool) { return panes, nil }
	var logged []string
	c.Log = func(format string, args ...any) { logged = append(logged, fmt.Sprintf(format, args...)) }
	c.Tail = func(handle string, rows int) []string {
		read = append(read, fmt.Sprintf("%s/%d", handle, rows))
		return []string{"ok  \tpkg/a", "FAIL\tpkg/b"}
	}
	r.scan(c)
	failed, _ := cmdruns.StartWith(r.d, cmdruns.Block{Message: 1, N: 0}, "%4", "bob", "go test ./...", started, nil)
	reply, _ := cmdruns.StartWith(r.d, cmdruns.Block{Message: 1000, N: 1, Owner: cmdruns.ByReply}, "%5", "bob", "make", started, nil)
	unowned, _ := cmdruns.StartWith(r.d, cmdruns.Block{Message: 1, N: 1}, "%6", "", "true", started, nil)
	panes["%4"] = term.PaneRun{Tag: failed.Tag()}
	panes["%5"] = term.PaneRun{Tag: reply.Tag()}
	panes["%6"] = term.PaneRun{Tag: unowned.Tag()}
	r.scan(c)
	if told := toldAbout(t, r.d, "bob"); len(told) != 0 || len(read) != 0 {
		t.Fatalf("a running run tells nothing: %q %v", told, read)
	}
	panes["%4"] = term.PaneRun{Tag: failed.Tag(), Dead: true, Status: 1, DeadTime: started + 3}
	delete(panes, "%5") // its window was closed
	panes["%6"] = term.PaneRun{Tag: unowned.Tag(), Dead: true}
	r.scan(c)
	r.scan(c)
	told := toldAbout(t, r.d, "bob")
	want := []string{
		"The run of code block 1 of msg_abc1234 ended with exit 1 after 3s. Command: go test ./...\nLast rows of its window:\nok      pkg/a\nFAIL    pkg/b",
		"The run of your reply's code block 2 was stopped: its window was closed before the command ended. Command: make",
	}
	if strings.Join(told, "\n--\n") != strings.Join(want, "\n--\n") {
		t.Fatalf("told:\n%s", strings.Join(told, "\n--\n"))
	}
	if strings.Join(read, ",") != "%4/200" {
		t.Fatalf("the rows read: %v", read)
	}
	if want := fmt.Sprintf(`  run r1000:1 stopped: window %%5, run tag %q; the host listed [%%4=%s %%6=%s]`, reply.Tag(), failed.Tag(), unowned.Tag()); strings.Join(logged, "\n") != want {
		t.Fatalf("logged %q, want %q", logged, want)
	}
	if n := len(toldAbout(t, r.d, "")); n != 0 {
		t.Fatalf("a run with no agent told %d", n)
	}
}

func TestTheWindowOfARunThatStartsOrEndsIsToldOnce(t *testing.T) {
	r := newChatRig(t)
	panes := map[string]term.PaneRun{}
	var changed []string
	c := &Chat{RunChanged: func(handle string) { changed = append(changed, handle) }}
	c.Panes = func() (map[string]term.PaneRun, func(string) bool) { return panes, nil }
	run, _ := cmdruns.StartWith(r.d, cmdruns.Block{Message: 1, N: 0}, "%4", "", "make", cmdruns.Now()-5, nil)
	panes["%4"] = term.PaneRun{Tag: run.Tag()}
	r.scan(c)
	r.scan(c)
	if strings.Join(changed, ",") != "%4" {
		t.Fatalf("a run started is told once: %v", changed)
	}
	panes["%4"] = term.PaneRun{Tag: run.Tag(), Dead: true}
	r.scan(c)
	r.scan(c)
	if strings.Join(changed, ",") != "%4,%4" {
		t.Fatalf("a run ended is told once: %v", changed)
	}
}
