package taskwrites

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
)

// handTo is the worker's handoff of task id to the lander with note, and what the lander's ask says.
func (e *screenEnv) handTo(id int, note string) string {
	e.t.Helper()
	if got := errText(e.as(e.worker, "task.handoff", fmt.Sprintf(`"task":%d,"to":%q,"note":%q,`, id, e.lander, note))); got != "" {
		e.t.Fatal(got)
	}
	return e.lastAsk()
}

func (e *screenEnv) lastAsk() string {
	e.t.Helper()
	var body string
	if err := e.d.QueryRow("SELECT body FROM requests WHERE target = ? ORDER BY id DESC LIMIT 1", e.lander).Scan(&body); err != nil {
		e.t.Fatal(err)
	}
	return body
}

// The lander is told the change the daemon read at the handoff: its branch, tip, files and lines; a sha in the note that is not the tip or
// one of its commits; or that the branch it read holds no commits off main.
func TestAHandoffToTheLanderSaysWhichChangeTheDaemonRead(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("go/a.go", 0, 2, "daemon")
	e.commit(1)
	first := e.git("rev-parse", "t1")
	e.edit("go/a.go", 3, 4, "more")
	e.commit(1)
	tip := e.git("rev-parse", "t1")
	land := e.git("merge-base", "t1", "main")[:12] + ".." + tip + " (2 commits)"
	got := e.handTo(1, "built it at "+tip[:9]+", first part "+first[:7])
	if want := "The change the daemon read: branch t1, tip " + tip + ", 2 commits, 1 files, +3 -3\n  M go/a.go +3 -3"; !strings.Contains(got, want) {
		t.Fatalf("want %q in %q", want, got)
	}
	if strings.Contains(got, "The note names") {
		t.Fatalf("the right shas: %q", got)
	}

	e.back(1)
	got = e.handTo(1, "built it at 4b825dc642cb, see 1234567 and the defaced word")
	if !strings.Contains(got, "\nThe note names 4b825dc642cb, which is not its tip or one of its commits: land "+land+".") {
		t.Fatalf("a wrong sha: %q", got)
	}
	if strings.Count(got, "The note names") != 1 {
		t.Fatalf("a number or a word is not a sha: %q", got)
	}
	e.back(1)
	ch, err := db.TaskChangeOf(e.d, 1)
	if err != nil || ch == nil || ch.Tip != tip || ch.Branch != "t1" || len(ch.Commits) != 2 {
		t.Fatalf("the change recorded at the finish: %+v %v", ch, err)
	}
	if got = e.handTo(1, "content "+ch.Content[:12]); !strings.Contains(got, "The note names "+ch.Content[:12]+", which is its content id, not a commit: land "+land+".") {
		t.Fatalf("the content id: %q", got)
	}
	e.back(1)

	e.task(2)
	got = e.handTo(2, "built it")
	if !strings.Contains(got, "The daemon read branch t2 in "+e.repo+": it holds no commits of T2 off the default branch. Ask its author") {
		t.Fatalf("no commit off main: %q", got)
	}
}

// A Ready keeps what the lander is to be told, and the founder's OK hands it on after the result.
func TestTheFoundersOKTellsTheLanderTheChangeRead(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("apps/web/src/a.tsx", 0, 2, "badge")
	e.commit(1)
	if got := e.finish(1, noRecord); !strings.Contains(got, "is Ready for human") {
		t.Fatalf("%q", got)
	}
	if got := errText(e.as("", "task.ok", `"task":1,`)); got != "" {
		t.Fatal(got)
	}
	want := "built it\n\nThe change the daemon read: branch t1, tip " + e.git("rev-parse", "t1") + ", 1 commit, 1 files, +2 -2\n  M apps/web/src/a.tsx +2 -2"
	if got := e.lastAsk(); !strings.Contains(got, want) {
		t.Fatalf("want %q in %q", want, got)
	}
}

// A handoff held for the founder's later steps hands the lander the change read with the note when the founder passes it; the change's base
// named in the note is not a stray sha.
func TestAHeldHandoffTellsTheLanderTheChangeRead(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("go/a.go", 0, 1, "daemon")
	e.commit(1)
	if got := errText(e.as(e.worker, "task.comment.add", `"task":1,"text":"log in on the mini","later":"p1",`)); got != "" {
		t.Fatal(got)
	}
	base := e.git("rev-parse", "main")
	if got := errText(e.as(e.worker, "task.handoff", fmt.Sprintf(`"task":1,"to":%q,"note":"rebased on %s",`, e.lander, base[:10]))); got != "" {
		t.Fatal(got)
	}
	if got := errText(e.as("", "task.turn.pop", `"task":1,"outcome":"pass",`)); got != "" {
		t.Fatal(got)
	}
	got := e.lastAsk()
	if !strings.Contains(got, "rebased on "+base[:10]+"\n\nThe change the daemon read: branch t1, tip "+e.git("rev-parse", "t1")) || strings.Contains(got, "The note names") {
		t.Fatalf("%q", got)
	}
}
