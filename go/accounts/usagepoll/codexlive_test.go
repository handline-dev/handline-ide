package usagepoll

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/livetest"
	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/data/team"
)

// TestLiveCodexReadingAndResume runs a real codex on a codex account of a scratch home, its login linked from HANDLINE_LIVE_CODEX_AUTH
// (default ~/.codex/auth.json) as account.adopt links it: the meter reads the account's reading from the rollout the turn wrote, and a
// second launch with the driver's resume arguments goes on in the same session.
// HANDLINE_LIVE=1 go test -run TestLiveCodexReadingAndResume -v -timeout 10m ./accounts/usagepoll
func TestLiveCodexReadingAndResume(t *testing.T) {
	livetest.Require(t)
	exe := codex.Driver{}.Binary()
	if exe == "" {
		t.Fatal("codex is not on PATH")
	}
	auth := os.Getenv("HANDLINE_LIVE_CODEX_AUTH")
	if auth == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			t.Fatal(err)
		}
		auth = filepath.Join(h, ".codex", "auth.json")
	}
	home := codexAccount(t, "")
	t.Setenv("HANDLINE_TEST_ROOT", home)
	cfg, err := team.AccountConfigDir(home, "cx")
	if err != nil {
		t.Fatal(err)
	}
	wd := filepath.Join(home, "wd")
	for _, d := range []string{cfg, wd} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(cfg, "auth.json")
	if err := os.Symlink(auth, link); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { // codex saving a refreshed login over the link would leave the real one stale
		if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
			t.Errorf("%s is no longer a link to %s: log in there again", link, auth)
		}
	})
	m := &Meter{Home: home}
	if r, _ := m.Read(context.Background(), "cx"); r != nil {
		t.Fatalf("a reading before any session: %+v", r)
	}

	sock := fmt.Sprintf("hl-codex-resume-%d", os.Getpid())
	tmux := func(args ...string) (string, error) {
		out, err := exec.Command("tmux", append([]string{"-L", sock, "-f", "/dev/null"}, args...)...).CombinedOutput()
		return string(out), err
	}
	t.Cleanup(func() { _, _ = tmux("kill-server") })
	drv := codex.Driver{}
	base := drv.LaunchArgv(exe, agent.LaunchArgs{Cwd: wd, Effort: "low", Preamble: "You are a test. Answer in as few words as you can."})
	run := func(extra ...string) {
		t.Helper()
		_, _ = tmux("kill-server") // the session before, when there is one
		argv := append(append([]string{}, base...), extra...)
		start := append([]string{"new-session", "-d", "-x", "200", "-y", "50", "-e", "CODEX_HOME=" + cfg, "-c", wd}, argv...)
		if out, err := tmux(start...); err != nil {
			t.Fatalf("start: %v %s", err, out)
		}
	}
	rollouts := func() []string {
		m, _ := filepath.Glob(filepath.Join(cfg, "sessions", "*", "*", "*", "rollout-*.jsonl"))
		return m
	}
	waitFor := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(3 * time.Minute); time.Now().Before(end); time.Sleep(time.Second) {
			if ok() {
				return
			}
		}
		out, _ := tmux("capture-pane", "-p")
		t.Fatalf("no %s within 3m; the screen:\n%s", what, out)
	}
	answered := func(word string) func() bool {
		return func() bool {
			for _, r := range rollouts() {
				if b, _ := os.ReadFile(r); strings.Contains(string(b), `"last_agent_message":"`+word) {
					return true
				}
			}
			return false
		}
	}

	run(drv.PromptArgv("Reply with the single word ONE.")...)
	waitFor("first answer", answered("ONE"))
	first := rollouts()
	r, refused := m.Read(context.Background(), "cx")
	if r == nil || refused {
		t.Fatalf("no reading from the rollout: %+v %v", r, refused)
	}
	t.Logf("reading: %s", Describe(r))
	sid := strings.TrimSuffix(filepath.Base(first[0]), ".jsonl")
	sid = sid[len(sid)-36:]
	if got := drv.ResumeID(drv.ResumeArgv(sid)); got != sid {
		t.Fatalf("resume id %q", got)
	}

	run(append(drv.ResumeArgv(sid), drv.PromptArgv("Reply with the single word TWO.")...)...)
	waitFor("the resumed answer", answered("TWO"))
	b, _ := os.ReadFile(first[0])
	if after := rollouts(); len(after) != 1 || !strings.Contains(string(b), `"last_agent_message":"TWO`) || !strings.Contains(string(b), "word ONE") {
		t.Fatalf("the resume did not go on in session %s: %v", sid, after)
	}
	t.Logf("resumed session %s: one rollout holds both turns", sid)
}
