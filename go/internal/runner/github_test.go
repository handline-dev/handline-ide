package runner

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/data/github"
)

// A GitHub login the master starts here, in place of one it lost, runs gh in the person's folder here, answers its page and code, and once authorized the
// heartbeat names the person connected; a drop ends the connection here and the heartbeat no longer names them.
func TestAGitHubLoginTheMasterStartsConnectsThePersonHere(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	gh, err := filepath.Abs("../../accounts/ghlogin/testdata/gh")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.Symlink(gh, filepath.Join(bin, "gh")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HOME", t.TempDir()) // the stand-in gh waits here for its authorization
	home := t.TempDir()
	r := &Runner{cfg: Config{Home: home, AccountsHome: home, Log: t.Logf}}
	t.Cleanup(func() { r.githubLogins().Close() })

	if _, err := r.serve("runner.github.start", map[string]any{"person": "a5"}); err == nil {
		t.Fatal("a login was started for an agent's key")
	}
	got, err := r.serve("runner.github.start", map[string]any{"person": "p2"})
	if err != nil {
		t.Fatal(err)
	}
	lost, _ := got.(map[string]any)["login_id"].(string)
	if got, err = r.serve("runner.github.start", map[string]any{"person": "p2"}); err != nil { // the master lost the first
		t.Fatal(err)
	}
	l := got.(map[string]any)
	id, _ := l["login_id"].(string)
	if s, _ := r.serve("runner.github.state", map[string]any{"login_id": lost}); s.(map[string]any)["state"] != "cancelled" {
		t.Fatalf("the lost login: %v", s)
	}
	if id == "" || l["url"] != "https://github.com/login/device" || l["device_code"] != "ABCD-1234" {
		t.Fatalf("start: %v", l)
	}
	if err := os.WriteFile(filepath.Join(os.Getenv("HOME"), "authorized"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	state := map[string]any{}
	for deadline := time.Now().Add(10 * time.Second); state["state"] != "done" && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		s, err := r.serve("runner.github.state", map[string]any{"login_id": id})
		if err != nil {
			t.Fatal(err)
		}
		state = s.(map[string]any)
	}
	if state["state"] != "done" || state["account"] != "kim-gh" {
		t.Fatalf("state: %v", state)
	}
	if c, _ := r.githubConnections(); len(c) != 1 || c[0].Person != "p2" || c[0].Login != "kim-gh" || c[0].ID != 42 {
		t.Fatalf("the heartbeat's connections: %+v", c)
	}
	if _, err := r.serve("runner.github.drop", map[string]any{"person": "p2"}); err != nil {
		t.Fatal(err)
	}
	if c, _ := r.githubConnections(); len(c) != 0 {
		t.Fatalf("connected after the drop: %+v", c)
	}
	if _, ok := github.Connected(home, "p2"); ok {
		t.Fatal("p2 is still connected here")
	}
}
