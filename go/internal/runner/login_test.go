package runner

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/handline/handline/go/agentctl/agent/vendors" // codex, as the daemon the runner runs in has it
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// A login the master starts here runs in the account's folder here (a new one under accounts/.unregistered/ when there is none), answers
// its URL, takes the code, and says how it is until it has ended; a login it still runs for the account is one the master lost and is
// cancelled; a codex folder it makes records its vendor.
func TestALoginTheMasterStartsRunsHereAndTakesTheCode(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("SANDBOX_RUNTIME", "")
	bin := t.TempDir()
	script := "#!/bin/sh\necho \"Open: https://claude.example/authorize?x=1\"\nread code\necho \"$code\" > \"$CLAUDE_CONFIG_DIR/got\"\n" +
		"touch \"$CLAUDE_CONFIG_DIR/.credentials.json\"\n"
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	home := t.TempDir()
	r := &Runner{cfg: Config{AccountsHome: home, Log: t.Logf}}
	t.Cleanup(func() { r.logins().Close() })

	got, err := r.serve("runner.login.start", map[string]any{"account": "main", "vendor": "claude"})
	if err != nil {
		t.Fatal(err)
	}
	l, _ := got.(map[string]any)
	id, _ := l["login_id"].(string)
	if l["url"] != "https://claude.example/authorize?x=1" || l["state"] != "waiting" || id == "" {
		t.Fatalf("%v", l)
	}
	if _, err := r.serve("runner.login.code", map[string]any{"login_id": id, "code": "abc-123"}); err != nil {
		t.Fatal(err)
	}
	state := ""
	for i := 0; i < 400 && state != "done"; i++ {
		s, err := r.serve("runner.login.state", map[string]any{"login_id": id})
		if err != nil {
			t.Fatal(err)
		}
		state, _ = s.(map[string]any)["state"].(string)
		time.Sleep(10 * time.Millisecond)
	}
	if state != "done" {
		t.Fatalf("the login is %s", state)
	}
	if _, err := os.Stat(filepath.Join(home, "accounts", paths.Unregistered, "main", team.MasterLoginMark)); err != nil {
		t.Fatalf("the folder made for the master's login is not marked: %v", err)
	}
	b, _ := os.ReadFile(filepath.Join(home, "accounts", paths.Unregistered, "main", ".claude", "got"))
	if strings.TrimSpace(string(b)) != "abc-123" {
		t.Fatalf("the login read %q", b)
	}

	e := (*rpc.Error)(nil)
	if _, err := r.serve("runner.login.state", map[string]any{"login_id": "login_nope"}); !errors.As(err, &e) || e.RPCCode != rpc.NotFound {
		t.Fatalf("an unknown login: %v", err)
	}
	if _, err := r.serve("runner.login.start", map[string]any{"account": "../x", "vendor": "claude"}); !errors.As(err, &e) || e.Code != "bad_request" {
		t.Fatalf("a path for an account: %v", err)
	}
	// a login still running here when the master starts one is one it lost: it is cancelled, not a refusal of the new one
	lost, err := r.serve("runner.login.start", map[string]any{"account": "two", "vendor": "claude"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.serve("runner.login.start", map[string]any{"account": "two", "vendor": "claude"}); err != nil {
		t.Fatalf("a login the master lost refuses the next: %v", err)
	}
	if s, _ := r.serve("runner.login.state", map[string]any{"login_id": lost.(map[string]any)["login_id"]}); s.(map[string]any)["state"] != "cancelled" {
		t.Fatalf("the lost login is %v", s)
	}
	t.Setenv("PATH", bin)
	_, err = r.serve("runner.login.start", map[string]any{"account": "cx", "vendor": "codex"})
	if !errors.As(err, &e) || e.Code != "refused" || e.Message != "codex is not installed" {
		t.Fatalf("codex with no codex here: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(home, "accounts", paths.Unregistered, "cx", "vendor")); string(b) != "codex\n" {
		t.Fatalf("the codex folder records %q", b)
	}
}

// The master logs out a folder a login it started made here: the vendor's own logout runs in it, and the folder goes; a folder of this
// machine's own is left, and the heartbeat tells the two apart.
func TestTheMasterLogsOutAFolderHere(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	home := t.TempDir()
	const marked, unmarked = true, false
	folder := func(name string, mark bool) string {
		cdir := filepath.Join(home, "accounts", paths.Unregistered, name, ".claude")
		files := map[string]string{filepath.Join(cdir, ".credentials.json"): "{}",
			filepath.Join(cdir, ".claude.json"): `{"oauthAccount":{"emailAddress":"` + name + `@example.com"}}`}
		if mark {
			files[filepath.Join(filepath.Dir(cdir), team.MasterLoginMark)] = ""
		}
		if err := os.MkdirAll(cdir, 0o700); err != nil {
			t.Fatal(err)
		}
		for f, text := range files {
			if err := os.WriteFile(f, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return cdir
	}
	cdir, _ := folder("kims", marked), folder("own", unmarked)
	marks := map[string]bool{}
	for _, a := range LoggedInAccounts(home) {
		marks[a.Name] = a.MasterLogin
	}
	if !maps.Equal(marks, map[string]bool{"kims": true, "own": false}) {
		t.Fatalf("the heartbeat's marks: %v", marks)
	}
	var ran []string
	r := &Runner{cfg: Config{AccountsHome: home, Log: t.Logf}, runLogout: func(argv []string, env map[string]string) int {
		ran = append(ran, strings.Join(argv, " ")+" "+env["CLAUDE_CONFIG_DIR"])
		os.Remove(filepath.Join(env["CLAUDE_CONFIG_DIR"], ".credentials.json")) // claude removes its own credential
		return 0
	}}
	if _, err := r.serve("runner.login.logout", map[string]any{"account": "../x"}); err == nil {
		t.Fatal("a path is no folder")
	}
	if _, err := r.serve("runner.login.logout", map[string]any{"account": "kims"}); err != nil {
		t.Fatal(err)
	}
	if len(ran) != 1 || ran[0] != "claude auth logout "+cdir {
		t.Fatalf("logouts: %v", ran)
	}
	if _, err := os.Stat(filepath.Dir(cdir)); !os.IsNotExist(err) {
		t.Fatalf("the folder is still here: %v", err)
	}
	t.Cleanup(func() { r.logins().Close() })
	if _, err := r.serve("runner.login.start", map[string]any{"account": "own", "vendor": "claude", "foreign": true}); err == nil ||
		!strings.Contains(err.Error(), "the account folder own there is the machine's own") {
		t.Fatalf("another person's login took this machine's own folder: %v", err)
	}
	got, err := r.serve("runner.login.logout", map[string]any{"account": "own"})
	if left, _ := got.(map[string]any)["left"].(bool); err != nil || !left || len(ran) != 1 {
		t.Fatalf("this machine's own folder: %v %v %v", got, err, ran)
	}
}
