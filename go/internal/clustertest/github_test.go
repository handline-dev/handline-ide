package clustertest

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/github"
	"github.com/handline/handline/go/kit/joined"
)

func TestGitHubOfflineDisconnectSurvivesMainRestart(t *testing.T) {
	c := Start(t, Opts{})
	runner := c.Runners[0]
	node := joined.NodeIDOf(runner.Home)
	dir, err := github.Pending(runner.Home, "p1")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hosts.yml"), []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := github.Keep(runner.Home, "p1", dir, github.Who{ID: 42, Login: "probe-gh", Conn: "1-aa"}); err != nil {
		t.Fatal(err)
	}
	if who, ok := github.Connected(runner.Home, "p1"); !ok || who.Login != "probe-gh" {
		t.Fatalf("runner folder: %+v, %v", who, ok)
	}
	state := func() (string, bool) {
		got, err := c.Master.Call("github.list", map[string]any{})
		if err != nil {
			return "", false
		}
		connections, ok := got["connections"].([]any)
		if !ok {
			return "", false
		}
		for _, entry := range connections {
			row, _ := entry.(map[string]any)
			if row["login"] == "probe-gh" && row["machine"] == node {
				state, _ := row["state"].(string)
				return state, true
			}
		}
		return "", true
	}
	waitFor(t, "connection on the runner", func() bool { got, ok := state(); return ok && got == "connected" })
	if err := runner.Stop(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(github.Dir(runner.Home, "p1"), "who.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Master.Call("github.disconnect", map[string]any{"login": "probe-gh", "machine": node, "request_id": "offline-disconnect"}); err != nil {
		t.Fatal(err)
	}
	if got, ok := state(); !ok || got != "disconnecting" {
		t.Fatalf("offline state: %s, listed %v", got, ok)
	}
	if err := c.Master.Restart(); err != nil {
		t.Fatal(err)
	}
	if got, ok := state(); !ok || got != "disconnecting" {
		t.Fatalf("after restart: %s, listed %v", got, ok)
	}
	if err := runner.Restart(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the offline disconnect to finish", func() bool { got, ok := state(); return ok && got == "" })
	if _, unread := github.Inventory(runner.Home); len(unread) != 0 {
		t.Fatalf("runner still unreadable: %v", unread)
	}
	mark, err := os.ReadFile(filepath.Join(github.Dir(runner.Home, "p1"), "who.json"))
	if err != nil || string(mark) != `{"not_connected":true}` {
		t.Fatalf("runner did not install the disconnected marker: %q, %v", mark, err)
	}
}

// A GitHub login asked of the master for a runner runs gh there: the master answers the device page and code gh printed there,
// github.list names the login on the runner, and a cancel ends it. A connection the runner's heartbeat names is listed on that
// runner. (HANDLINE_LIVE=1, with gh installed: nothing is authorized.)
func TestLiveAGitHubLoginOnARunnerRunsThere(t *testing.T) {
	if os.Getenv("HANDLINE_LIVE") != "1" {
		t.Skip("HANDLINE_LIVE=1 runs it")
	}
	if _, err := exec.LookPath("gh"); err != nil {
		t.Skip("gh is not installed")
	}
	t.Parallel()
	c := Start(t, Opts{})
	node := joined.NodeIDOf(c.Runners[0].Home)
	waitFor(t, "runner online", func() bool { r := row(c.Master, node); return r != nil && r["online"] == true })
	got, err := c.Master.Call("github.connect", map[string]any{"machine": node, "request_id": "gh-connect"})
	if err != nil {
		t.Fatal(err)
	}
	url, _ := got["url"].(string)
	code, _ := got["device_code"].(string)
	if got["state"] != "waiting" || url != "https://github.com/login/device" || len(code) != 9 {
		t.Fatalf("%v", got)
	}
	t.Logf("the runner's gh gave the master %s and a code", url)
	if _, err := os.Stat(filepath.Join(github.Root(c.Runners[0].Home))); err != nil {
		t.Fatalf("the login's folder is not on the runner: %v", err)
	}
	list := func() map[string]any {
		got, err := c.Master.Call("github.list", map[string]any{})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if l, _ := list()["login"].(map[string]any); l["machine"] != node || l["state"] != "waiting" {
		t.Fatalf("the login: %v", l)
	}
	if _, err := c.Master.Call("action.cancel", map[string]any{"id": got["action"].(map[string]any)["id"], "request_id": "gh-cancel"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the login cancelled", func() bool { l, _ := list()["login"].(map[string]any); return l["state"] == "cancelled" })

	dir := github.Dir(c.Runners[0].Home, "p1")
	who, _ := json.Marshal(github.Who{ID: 42, Login: "probe-gh"})
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for f, b := range map[string][]byte{"hosts.yml": []byte("github.com:\n    oauth_token: none\n"), "who.json": who} {
		if err := os.WriteFile(filepath.Join(dir, f), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, "the runner's connection listed", func() bool {
		conns, _ := list()["connections"].([]any)
		for _, x := range conns {
			if m, _ := x.(map[string]any); m["machine"] == node && m["login"] == "probe-gh" && m["person"] == "p1" {
				return true
			}
		}
		return false
	})
	t.Logf("github.list: %s", strings.TrimSpace(func() string { b, _ := json.Marshal(list()["connections"]); return string(b) }()))
}
