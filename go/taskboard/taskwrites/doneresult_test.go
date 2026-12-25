package taskwrites

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/paths"

	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/taskresult"
)

// pngFile is a file with a PNG's first bytes.
func pngFile(t *testing.T, dir, name string, size int) string {
	t.Helper()
	p := filepath.Join(dir, name)
	b := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, size)...)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func newResultRig(t *testing.T) (home, repo, onMain, offMain string, done func(agent, rid string, task int, params string) map[string]any, ui func(task int)) {
	t.Helper()
	d, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	home = t.TempDir()
	teamtest.Seed(t, home, "w", "boss")
	repo = t.TempDir()
	knownFolder(t, home, repo)
	git := gitIn(t, repo)
	git("init", "-q", "-b", "main")
	git("commit", "-q", "--allow-empty", "-m", "on main")
	onMain = git("rev-parse", "HEAD")
	git("checkout", "-q", "-b", "side")
	git("commit", "-q", "--allow-empty", "-m", "off main")
	offMain = git("rev-parse", "HEAD")
	if _, err := d.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, expects) VALUES " +
		"(1, 'plain', 'w', 'boss', 1, 'report'), (2, 'screen', 'w', 'boss', 1, 'report'), (3, 'screen2', 'w', 'boss', 1, 'report'), " +
		"(4, 'screen3', 'w', 'boss', 1, 'report'), (5, 'needs sha', 'w', 'boss', 1, 'sha'), (6, 'screen4', 'w', 'boss', 1, 'report')"); err != nil {
		t.Fatal(err)
	}
	f := &fakeTeller{}
	srv := func(agent string) *rpc.Server { return writesServer(agent, d, home, f) }
	done = func(agent, rid string, task int, params string) map[string]any {
		return call(t, srv(agent), fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":"task.done","params":{"task":%d,"request_id":%q%s}}`, task, rid, params))[0]
	}
	ui = func(task int) {
		if err := taskresult.MarkUI(d, int64(task)); err != nil {
			t.Fatal(err)
		}
	}
	resultOf = func(task int) taskresult.Result {
		r, err := taskresult.Get(d, int64(task))
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	return
}

var resultOf func(task int) taskresult.Result

func TestDoneKeepsTheCommitItWasDoneAt(t *testing.T) {
	t.Parallel()
	_, repo, onMain, offMain, done, _ := newResultRig(t)
	ok := func(r map[string]any) {
		t.Helper()
		if r["result"] == nil {
			t.Fatalf("refused: %v", r)
		}
	}
	// a commit that is on no branch main reaches is kept as it is, with its place said
	ok(done("w", "r1", 1, fmt.Sprintf(`,"evidence":"built","commit":%q,"repo":%q`, offMain[:10], repo)))
	if got := resultOf(1); got.Commit != offMain || got.Landed {
		t.Fatalf("%+v", got)
	}
	// a sha as evidence is a commit on main
	ok(done("w", "r2", 5, fmt.Sprintf(`,"evidence":%q,"repo":%q`, onMain, repo)))
	if got := resultOf(5); got.Commit != onMain || !got.Landed || got.Branch != "main" {
		t.Fatalf("%+v", got)
	}
}

func TestDoneRefusesACommitThatIsNotOneAndAShaThatNeverLanded(t *testing.T) {
	_, repo, _, offMain, done, _ := newResultRig(t)
	if got := errText(done("w", "c1", 1, fmt.Sprintf(`,"evidence":"x","commit":"deadbeef","repo":%q`, repo))); !strings.Contains(got, "deadbeef is not a commit") {
		t.Fatalf("%q", got)
	}
	if got := errText(done("w", "c2", 1, `,"evidence":"x","commit":"deadbeef"`)); got != "a sha is checked against a repo: name one" {
		t.Fatalf("%q", got)
	}
	// evidence that is a sha must be on main
	if got := errText(done("w", "c4", 5, fmt.Sprintf(`,"evidence":%q,"repo":%q`, offMain, repo))); got != offMain+" is not an ancestor of main" {
		t.Fatalf("%q", got)
	}
	if resultOf(1).Commit != "" || resultOf(5).Commit != "" {
		t.Fatal("a refusal kept a commit")
	}
	// a task once expecting a sha takes words from its owner
	if r := done("w", "c5", 5, `,"evidence":"it is fine"`); r["error"] != nil {
		t.Fatalf("%v", r)
	}
}

// A push moves origin's main and not the clone's own: a sha pushed there is on main with the local main behind, and a refusal says
// which main it checked, then what to do when the merge was made on the remote (fetchHint), since the done fetches nothing.
func TestADoneShaPushedToOriginsMainIsOnMainWithTheLocalMainBehind(t *testing.T) {
	_, repo, _, offMain, done, _ := newResultRig(t)
	git := gitIn(t, repo)
	bare := t.TempDir()
	gitIn(t, bare)("init", "-q", "--bare", "-b", "main")
	git("remote", "add", "origin", bare)
	git("push", "-q", "origin", "main")
	git("push", "-q", "origin", "HEAD:main")
	if git("rev-parse", "main") == offMain {
		t.Fatal("the local main moved with the push")
	}
	if r := done("w", "o1", 5, fmt.Sprintf(`,"evidence":%q,"repo":%q`, offMain, repo)); r["result"] == nil {
		t.Fatalf("refused: %v", r)
	}
	if got := resultOf(5); got.Commit != offMain || !got.Landed {
		t.Fatalf("%+v", got)
	}
	git("commit", "-q", "--allow-empty", "-m", "not pushed")
	unpushed := git("rev-parse", "HEAD")
	if got := errText(done("w", "o2", 1, fmt.Sprintf(`,"evidence":%q,"repo":%q`, unpushed, repo))); got != unpushed+" is not an ancestor of main (checked origin/main, which a push there moves)"+fetchHint {
		t.Fatalf("%q", got)
	}
}

func TestAUITaskIsDoneWithOrWithoutAScreenshot(t *testing.T) {
	home, _, _, _, done, ui := newResultRig(t)
	ui(2)
	ui(3)
	ui(4)
	ui(6)
	ui(1)
	if r := done("w", "u1", 3, `,"evidence":"built"`); r["result"] == nil || !resultOf(3).Empty() {
		t.Fatalf("a ui task was refused without a shot: %v", r)
	}
	shot := pngFile(t, paths.AgentDir(home, "w"), "s.png", 1000)
	if r := done("w", "u2", 2, fmt.Sprintf(`,"evidence":"built","shots":[%q]`, shot)); r["result"] == nil {
		t.Fatalf("%v", r)
	}
	if got := resultOf(2); len(got.Shots) != 1 || got.Shots[0].N != 1 || got.Shots[0].Bytes != 1008 {
		t.Fatalf("%+v", got)
	}
	kept := filepath.Join(home, "shots", "T2", "1.png")
	st, err := os.Stat(kept)
	if err != nil || st.Mode().Perm() != 0o600 || st.Size() != 1008 {
		t.Fatalf("%v %v", st, err)
	}
	// what is not a screenshot is refused, and the task stays open
	txt := filepath.Join(t.TempDir(), "x.png")
	os.WriteFile(txt, []byte("not a png"), 0o644)
	for name, bad := range map[string]string{"not a png": txt, "relative": "s.png", "missing": "/no/such/shot.png"} {
		if r := done("w", "u-"+name, 4, fmt.Sprintf(`,"evidence":"built","shots":[%q]`, bad)); r["error"] == nil {
			t.Errorf("%s was taken: %v", name, r)
		}
	}
	// the founder closes it as they like
	if r := done("", "u4", 6, `,"evidence":"seen"`); r["result"] == nil {
		t.Fatalf("%v", r)
	}
}

func TestADoneTasksScreenshotIsKeptUnderTheHome(t *testing.T) {
	home, _, _, _, done, ui := newResultRig(t)
	ui(2)
	shot := pngFile(t, paths.AgentDir(home, "w"), "s.png", 5000)
	want, _ := os.ReadFile(shot)
	done("w", "s1", 2, fmt.Sprintf(`,"evidence":"built","shots":[%q]`, shot))
	if got := resultOf(2).Shots; len(got) != 1 || got[0].N != 1 || got[0].Bytes != int64(len(want)) {
		t.Fatalf("%+v", got)
	}
	if got, err := os.ReadFile(taskresult.ShotFile(home, 2, 1)); err != nil || !bytes.Equal(got, want) {
		t.Fatalf("%v", err)
	}
}

// outsideShotRoots is a folder under no place an agent's screenshot may come from. The scratch root holds a Claude session's $TMPDIR, so
// t.TempDir() can be inside it: a folder beside the scratch root cannot. Where none can be made there, $TMPDIR is not under it either.
func outsideShotRoots(t *testing.T) string {
	dir, err := os.MkdirTemp(filepath.Dir(paths.ScratchRoot()), "shots-elsewhere-")
	if err != nil {
		return t.TempDir()
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

func TestAnAgentsScreenshotsAreReadOnlyFromItsOwnPlaces(t *testing.T) {
	home, _, _, _, done, ui := newResultRig(t)
	ui(2)
	elsewhere := pngFile(t, outsideShotRoots(t), "other.png", 100) // any PNG on the host: not the agent's to hand over
	if got := errText(done("w", "p1", 2, fmt.Sprintf(`,"evidence":"built","shots":[%q]`, elsewhere))); !strings.Contains(got, "outside the places a screenshot may be taken from") {
		t.Fatalf("%q", got)
	}
	link := filepath.Join(paths.AgentDir(home, "w"), "link.png")
	if err := os.Symlink(elsewhere, link); err != nil {
		t.Fatal(err)
	}
	if got := errText(done("w", "p2", 2, fmt.Sprintf(`,"evidence":"built","shots":[%q]`, link))); !strings.Contains(got, "outside the places") {
		t.Fatalf("a link out of the folder: %q", got)
	}
	// the founder names any file
	if r := done("", "p3", 3, fmt.Sprintf(`,"evidence":"seen","shots":[%q]`, elsewhere)); r["result"] == nil {
		t.Fatalf("%v", r)
	}
}
