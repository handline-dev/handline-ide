package runner

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestCancellingGitMaintenanceLetsGitCleanItsLock(t *testing.T) {
	if got := diskGitCancelSignal([]string{"-c", "gc.auto=6700", "-c", "maintenance.auto=true", "maintenance", "run", "--auto", "--no-detach"}); got != syscall.SIGTERM {
		t.Fatalf("maintenance cancellation sends %s", got)
	}
	if got := diskGitCancelSignal([]string{"fetch", "maintenance", "run"}); got != syscall.SIGKILL {
		t.Fatalf("fetch cancellation sends %s", got)
	}
}

// git's answer past the link's message limit is refused on the runner, where it would otherwise close the link.
func TestAGitAnswerTooLargeForTheLinkIsRefused(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "big"), []byte(strings.Repeat("x\n", gitReplyMax/2+1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	r := &Runner{stop: make(chan struct{})}
	ask := func(args ...any) map[string]any {
		got, err := r.diskGit(map[string]any{"dir": dir, "args": args})
		if err != nil {
			t.Fatal(err)
		}
		return got.(map[string]any)
	}
	if got := ask("hash-object", "big"); got["rc"] != 0 {
		t.Fatalf("a small answer: %v", got)
	}
	got := ask("diff", "--no-index", "--", os.DevNull, "big")
	if got["rc"] != -1 || got["stdout"] != "" || !strings.Contains(got["stderr"].(string), "too large to send") {
		t.Fatalf("a large one: rc %v, %d bytes, %v", got["rc"], len(got["stdout"].(string)), got["stderr"])
	}
}

// A page of a committed file is read on the runner and answered whole; a commit that is not a full id is refused.
func TestRunnerReadsAPageOfACommittedFile(t *testing.T) {
	dir := t.TempDir()
	script := "git init -q && printf 'one\\ntwo\\nthree\\n' > a.txt && git add a.txt && " +
		"git -c user.name=t -c user.email=t@example.com commit -q -m seed && git rev-parse HEAD"
	cmd := exec.Command("sh", "-c", script)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v %s", err, out)
	}
	sha := strings.TrimSpace(string(out))
	r := &Runner{stop: make(chan struct{})}
	got, err := r.diskGitLines(map[string]any{"dir": dir, "commit": sha, "path": "a.txt", "from": json.Number("2"), "to": json.Number("0")})
	reply, _ := got.(map[string]any)
	if err != nil || strings.Join(reply["lines"].([]string), ",") != "two,three" || reply["total"] != 3 || reply["to"] != 3 {
		t.Fatalf("%v %v", got, err)
	}
	if _, err := r.diskGitLines(map[string]any{"dir": dir, "commit": "HEAD", "path": "a.txt"}); err == nil {
		t.Fatal("a ref read")
	}
}
