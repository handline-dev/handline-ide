package taskwrites

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/taskboard/attachments"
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

func TestApprovalNoteIsTheApproversCommentAndReachesTheFinisher(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("apps/web/src/a.tsx", 0, 2, "badge")
	e.commit(1)
	if got := e.finish(1, noRecord); !strings.Contains(got, "is Ready for human") {
		t.Fatal(got)
	}
	review, err := db.TaskReview(e.d, 1)
	if err != nil || review == nil {
		t.Fatal(review, err)
	}
	image := putImage(t, e.d, attachments.New(e.home))
	note := "The spacing looks good. " + ref(image)
	approve := func(by string, ready int64, more string) map[string]any {
		return e.as(by, "task.ok", fmt.Sprintf(`"task":1,"ready":%d,"note":%q,%s`, ready, note, more))
	}
	e.tell.deny = "no route"
	if got := errCode(approve("", review.Comment, "")); got != "refused" {
		t.Fatal(got)
	}
	e.tell.deny = ""
	if got := errCode(approve("", review.Comment+1, "")); got != "refused" {
		t.Fatal(got)
	}
	if got := errCode(approve(e.worker, review.Comment, fmt.Sprintf(`"comment":%d,`, review.Comment))); got != "bad_request" {
		t.Fatalf("an agent supplied an owner's note: %s", got)
	}
	const comments = "SELECT COUNT(*) FROM task_comments WHERE task_id = 1 AND author = 'p1'"
	if count(t, e.d, comments) != 0 {
		t.Fatal("a refused approval kept a comment")
	}
	if got := errText(approve("", review.Comment, "")); got != "" {
		t.Fatal(got)
	}
	var comment int64
	var body string
	if err := e.d.QueryRow("SELECT id, body FROM task_comments WHERE task_id = 1 AND author = 'p1'").Scan(&comment, &body); err != nil || body != note {
		t.Fatalf("comment = %q, %v", body, err)
	}
	if held, err := attachments.Held(e.d, 5); err != nil || held[image] == 0 {
		t.Fatalf("the comment keeps its image: %v, %v", held, err)
	}
	if len(e.tell.notified) != 1 || !strings.Contains(e.tell.notified[0].Text, note) {
		t.Fatalf("approval delivery: %v", e.tell.notified)
	}
	if err := e.d.QueryRow("SELECT r.body FROM comment_tells c JOIN requests r ON r.id = c.request_id WHERE c.comment_id = ? AND r.target = ?", comment, e.worker).Scan(&body); err != nil || !strings.Contains(body, note) {
		t.Fatalf("delivery to the finisher = %q, %v", body, err)
	}
	if got := e.lastAsk(); !strings.Contains(got, "built it") || strings.Contains(got, note) {
		t.Fatalf("handoff to the lander: %q", got)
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
