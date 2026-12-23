package daemon

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/agentctl/holder"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/paths"
)

// chatRunning has agent read as running under a Chat holder in home.
func chatRunning(t *testing.T, home, agent string) {
	t.Helper()
	socket := paths.ChatSocket(home, agent)
	if err := os.MkdirAll(filepath.Dir(socket), 0o755); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	if err := os.WriteFile(holder.PidFile(socket), []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A Chat or Codex agent's running turn reaches chat.page as reply and tool items.
func TestARunningTurnsTranscriptFillsAChatOrCodexAgentsChat(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"terminal", "chat", "codex"} {
		dir, err := os.MkdirTemp("", "hl")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.RemoveAll(dir) })
		tracker := &turns.Tracker{Log: t.Logf}
		d, err := Start(Config{Home: dir, DBFile: filepath.Join(dir, "db.sqlite"), SocketFile: filepath.Join(dir, "d.sock"),
			Auth: fakeAuth{key: "k"}, Turns: tracker, Log: t.Logf})
		if err != nil {
			if strings.Contains(err.Error(), "operation not permitted") {
				t.Skipf("this environment will not bind a socket: %v", err)
			}
			t.Fatal(err)
		}
		t.Cleanup(d.Close)
		teamtest.Seed(t, dir, "alice", "bob")
		bob := teamtest.Key(t, dir, "bob") // the hook and the tracker see the key, as hook.record's resolved agent
		if mode == "chat" {
			chatRunning(t, dir, bob)
		}
		if mode == "codex" {
			accountDir := teamtest.AccountDir(t, dir, "writer")
			if err := os.MkdirAll(accountDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(accountDir, "vendor"), []byte("codex"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := db.SetAccount(d.db, bob, "writer", "recorded"); err != nil {
				t.Fatal(err)
			}
		}
		path := filepath.Join(dir, "s1.jsonl")
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		tracker.Hook(bob, "UserPromptSubmit", map[string]any{"transcript_path": path, "session_id": "s1"}, time.Now().Unix())
		var contents string
		if mode == "codex" {
			contents = `{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"AgentMessage","content":[{"type":"text","text":"Reading it."}]}}}` + "\n" +
				`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"CommandExecution","id":"cmd","command":["cat","a.go"],"aggregated_output":"package a","exit_code":0,"status":"completed"}}}` + "\n"
		} else {
			contents = `{"type":"assistant","message":{"content":[{"type":"text","text":"Reading it."},{"type":"tool_use","id":"tu1","name":"Read","input":{"file_path":"/a.go"}}]}}` + "\n" +
				`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"tu1","content":"package a"}]}}` + "\n"
		}
		if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
		c := dial(t, d)
		c.raw(t, `{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"t","protocol":1,"key":"k"}}`)
		kinds := func() map[string]map[string]any {
			r := c.raw(t, `{"jsonrpc":"2.0","id":2,"method":"chat.page","params":{"agent":"bob"}}`)
			res, ok := r["result"].(map[string]any)
			if !ok {
				t.Fatalf("chat.page: %v", r)
			}
			items, _ := res["items"].([]any)
			out := map[string]map[string]any{}
			for _, it := range items {
				m := it.(map[string]any)
				if k, _ := m["kind"].(string); k == "reply" || k == "tool" {
					out[k] = m
				}
			}
			return out
		}
		// The tool row is told with its call and gets its output when the result line is read: wait for what is checked, not the rows.
		filled := func(g map[string]map[string]any) bool {
			return g["reply"]["text"] == "Reading it." && g["tool"]["lines"] == float64(1)
		}
		got := kinds()
		for end := time.Now().Add(5 * time.Second); mode != "terminal" && !filled(got) && time.Now().Before(end); got = kinds() {
			time.Sleep(50 * time.Millisecond)
		}
		if mode == "terminal" {
			// The watcher tells a line before it reads the line's tool call, so once Doing names the call the first line was told.
			for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
				if dg := tracker.Doing(bob); dg != nil && dg.Text == "Read /a.go" {
					break
				}
			}
			if dg := tracker.Doing(bob); dg == nil || dg.Text != "Read /a.go" {
				t.Fatalf("off: the watcher never read the tool call: %v", dg)
			}
			var n int
			d.db.QueryRow("SELECT count(*) FROM transcript_events").Scan(&n)
			if got = kinds(); len(got) != 0 || n != 0 {
				t.Fatalf("off: %d rows, %v", n, got)
			}
			continue
		}
		if !filled(got) {
			t.Fatalf("on: %v", got)
		}
	}
}
