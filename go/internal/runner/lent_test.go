package runner

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/lentrun"
)

// lentRig is a runner with a project's repo as the main computer holds it, and the notices runs send up.
type lentRig struct {
	t       *testing.T
	r       *Runner
	top     string
	project string
	mu      sync.Mutex
	out     map[string][]byte         // by stream, what fd 1 and 2 said, in order
	ends    map[string]map[string]any // by stream, its end notice
	heard   func(stream string)       // called on each output notice
}

func newLentRig(t *testing.T, files map[string]string) *lentRig {
	t.Helper()
	top, _ := filepath.EvalSymlinks(t.TempDir())
	files[".gitignore"] = "node_modules/\nignored/\n"
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(top, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.name", "Test"}, {"config", "user.email", "test@example.invalid"},
		{"add", "-A"}, {"commit", "-q", "-m", "first"}} {
		if out, err := exec.Command("git", append([]string{"-C", top}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	project, err := lentrun.Project(top)
	if err != nil {
		t.Fatal(err)
	}
	return &lentRig{t: t, r: &Runner{cfg: Config{Home: t.TempDir()}, stop: make(chan struct{})}, top: top, project: project,
		out: map[string][]byte{}, ends: map[string]map[string]any{}}
}

// send sends the worktree as it is now, its bundle in two pieces, and is its commit.
func (g *lentRig) send(also ...string) string {
	g.t.Helper()
	commit, _, err := lentrun.Snapshot(g.top)
	if err != nil {
		g.t.Fatal(err)
	}
	got, err := g.r.lentHave(map[string]any{"project": g.project})
	if err != nil {
		g.t.Fatal(err)
	}
	file := filepath.Join(g.t.TempDir(), "b.bundle")
	if sent, err := lentrun.Bundle(g.top, append([]string{commit}, also...), got.(map[string]any)["have"].([]string), file); err != nil || !sent {
		return commit
	}
	b, _ := os.ReadFile(file)
	half := len(b) / 2
	for i, piece := range [][]byte{b[:half], b[half:]} {
		if _, err := g.r.lentPut(map[string]any{"project": g.project, "send": "x1", "data": base64.StdEncoding.EncodeToString(piece),
			"first": i == 0, "last": i == 1}); err != nil {
			g.t.Fatal(err)
		}
	}
	return commit
}

// run runs argv at commit as stream and waits for its end notice.
func (g *lentRig) run(stream, commit string, argv ...any) map[string]any {
	g.t.Helper()
	return g.runAs(stream, commit, nil, argv...)
}

// runAs is run with the caller's base and identity params added.
func (g *lentRig) runAs(stream, commit string, caller map[string]any, argv ...any) map[string]any {
	g.t.Helper()
	notify := func(method string, p map[string]any) bool {
		g.mu.Lock()
		defer g.mu.Unlock()
		if method != "runner.output" || p["stream"] != stream {
			g.t.Errorf("notice %s %v", method, p)
		}
		if end, _ := p["end"].(bool); end {
			g.ends[stream] = p
		} else {
			g.out[stream] = append(g.out[stream], p["data"].([]byte)...)
			if g.heard != nil {
				g.heard(stream)
			}
		}
		return true
	}
	params := map[string]any{"project": g.project, "stream": stream, "commit": commit, "dir": ".", "argv": argv}
	for k, v := range caller {
		params[k] = v
	}
	if _, err := g.r.lentRun(params, notify, nil); err != nil {
		g.t.Fatal(err)
	}
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		g.mu.Lock()
		end := g.ends[stream]
		g.mu.Unlock()
		if end != nil {
			return end
		}
	}
	g.t.Fatalf("run %s did not end", stream)
	return nil
}

// patch reads run stream's changes, in pieces, into a file.
func (g *lentRig) patch(stream string) string {
	g.t.Helper()
	var all []byte
	for {
		got, err := g.r.lentPatch(map[string]any{"project": g.project, "stream": stream, "offset": len(all)})
		if err != nil {
			g.t.Fatal(err)
		}
		m := got.(map[string]any)
		all = append(all, m["data"].([]byte)...)
		if m["eof"].(bool) {
			break
		}
	}
	file := filepath.Join(g.t.TempDir(), "run.patch")
	if err := os.WriteFile(file, all, 0o600); err != nil {
		g.t.Fatal(err)
	}
	return file
}

// A run checks out the sent commit (an uncommitted change in it), says what the command printed and its exit, and what it changed comes
// back to the worktree; what it wrote in an ignored folder does not.
func TestALentRunRunsAtTheSentCommitAndItsChangesComeBack(t *testing.T) {
	g := newLentRig(t, map[string]string{"fmt.sh": "#!/bin/sh\ncat a.txt\necho warn >&2\necho tidy > a.txt\nmkdir -p ignored\necho x > ignored/c\nexit 4\n",
		"a.txt": "a\n"})
	if err := os.WriteFile(filepath.Join(g.top, "a.txt"), []byte("uncommitted\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	end := g.run("s1", g.send(), "./fmt.sh")
	if end["exit"] != 4 || end["files"] != 1 || end["home"] != nil {
		t.Fatalf("end %v", end)
	}
	if got := string(g.out["s1"]); got != "uncommitted\nwarn\n" && got != "warn\nuncommitted\n" {
		t.Fatalf("output %q", got)
	}
	if err := lentrun.Apply(g.top, g.patch("s1")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(g.top, "a.txt")); string(b) != "tidy\n" {
		t.Fatalf("a.txt %q", b)
	}
	if _, err := os.Stat(filepath.Join(g.top, "ignored")); err == nil {
		t.Fatal("an ignored file came back")
	}
	if _, err := g.r.lentPatch(map[string]any{"project": g.project, "stream": "s1", "offset": 0}); err == nil {
		t.Fatal("the changes are kept after they were read")
	}
}

// A command not on this Mac's PATH, or one that runs a command that is not there (exit 127), goes home; a stopped run ends at once.
func TestALentRunWithoutItsToolGoesHomeAndAStopEndsIt(t *testing.T) {
	g := newLentRig(t, map[string]string{"a.txt": "a\n"})
	commit := g.send()
	if end := g.run("s1", commit, "no-such-tool-here"); end["home"] != "there is no no-such-tool-here" {
		t.Fatalf("end %v", end)
	}
	if end := g.run("s2", commit, "sh", "-c", "no-such-tool-here"); !strings.Contains(end["home"].(string), "exit 127") {
		t.Fatalf("end %v", end)
	}
	g.heard = func(string) { go g.r.lent.stop("s3") }
	began := time.Now()
	if end := g.run("s3", commit, "sh", "-c", "echo up; exec sleep 30"); end["stopped"] != true || time.Since(began) > 10*time.Second {
		t.Fatalf("end %v after %v", end, time.Since(began))
	}
}

// Packages are installed with the lockfile's own installer when the lockfile changed since the last run, and not again when it did not;
// an installer that is not here sends the run home.
func TestALentRunInstallsOnlyWhenItsLockfileChanged(t *testing.T) {
	g := newLentRig(t, map[string]string{"pnpm-lock.yaml": "v1\n"})
	bin := t.TempDir()
	count := filepath.Join(t.TempDir(), "installs")
	stub := "#!/bin/sh\n[ \"$*\" = 'install --frozen-lockfile' ] || exit 9\necho >> " + count + "\nmkdir -p node_modules\n"
	if err := os.WriteFile(filepath.Join(bin, "pnpm"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	g.r.lent.pathOf = func() string { return "/usr/bin:/bin" } // no pnpm, whatever this machine has
	if end := g.run("s0", g.send(), "true"); end["home"] != "there is no pnpm to install from pnpm-lock.yaml" {
		t.Fatalf("no pnpm: %v", end)
	}
	g.r.lent.pathOf = func() string { return bin + ":/usr/bin:/bin" }
	installs := func() int { b, _ := os.ReadFile(count); return strings.Count(string(b), "\n") }
	for i, stream := range []string{"s1", "s2"} {
		if end := g.run(stream, g.send(), "true"); end["exit"] != 0 || end["files"] != 0 || installs() != 1 {
			t.Fatalf("run %d: %v, %d installs", i+1, end, installs())
		}
	}
	if err := os.WriteFile(filepath.Join(g.top, "pnpm-lock.yaml"), []byte("v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if end := g.run("s3", g.send(), "true"); end["exit"] != 0 || installs() != 2 {
		t.Fatalf("a changed lockfile: %v, %d installs", end, installs())
	}
}
