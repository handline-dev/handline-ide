package gates

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/taskboard/landok"
)

// A commit with screen work that reaches origin's default branch with no OK (pushed past land.check) is told to the founder once, and
// its done task goes back to its assignee. The first look only marks where the branch is.
func TestScreenWorkLandedWithNoOKIsToldAndItsTaskReopened(t *testing.T) {
	r := newLandRig(t, "main")
	shop, _, _ := team.WorkspaceID(r.d, "shop")
	if err := team.SetRule(r.d, shop, team.RuleLandCheck, landok.Command, "p1", 1); err != nil {
		t.Fatal(err)
	}
	r.pass(1000)
	r.exec("UPDATE tasks SET done_evidence = 'abc', done_at = 1 WHERE id = 2")
	if err := os.MkdirAll(filepath.Join(r.other, "apps/web/src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.other, "apps/web/src/a.tsx"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitAt(t, r.other, "add", "apps/web/src/a.tsx")
	gitAt(t, r.other, "commit", "-q", "-m", "the badge")
	recordHead(t, r, 2)
	gitAt(t, r.other, "push", "-q", "origin", "main")
	r.pass(1000 + 10) // not due yet
	if ev, _, _ := r.task(2); ev != "abc" {
		t.Fatalf("T2 moved before the repo was due a look: %q", ev)
	}
	r.pass(1000 + LandWatchEveryS)
	if ev, _, _ := r.task(2); ev != "" {
		t.Fatalf("T2 is still done (%q), want it reopened", ev)
	}
	if len(r.tell.notified) == 0 {
		t.Fatal("nobody was told T2 was reopened")
	}
	notices, err := db.FounderNotices(r.d)
	if err != nil {
		t.Fatal(err)
	}
	if len(notices) != 1 || !landedNotice(notices, "Landed with no OK: T2", "reopened T2") {
		t.Fatalf("founder notices %v, want one about T2", notices)
	}
	r.exec("UPDATE tasks SET done_evidence = 'again', done_at = 2 WHERE id = 2")
	r.pass(1000 + 2*LandWatchEveryS)
	if ev, _, _ := r.task(2); ev != "again" {
		t.Fatalf("T2 was reopened again (%q) for the same commit", ev)
	}
}

// recordHead records the commit at r.other's HEAD as task tid's change, as its finish would have: the watcher finds the task by it, no
// subject naming one.
func recordHead(t *testing.T, r *landRig, tid int64) {
	t.Helper()
	sha, at, _ := strings.Cut(gitAt(t, r.other, "log", "-1", "--format=%H %at"), " ")
	n, _ := strconv.ParseInt(at, 10, 64)
	cs := []gitrun.AuthoredCommit{{SHA: sha, Key: gitrun.AuthorKey{Date: n, Email: "t@example.com"}}}
	if err := db.RecordTaskChange(r.d, db.RecordedChange{Task: tid, Repo: r.other, Tip: sha, Commits: cs}, 1); err != nil {
		t.Fatal(err)
	}
}

func landedNotice(notices map[string]db.FounderNotice, says ...string) bool {
	for _, n := range notices {
		all := n.Reason != ""
		for _, w := range says {
			all = all && strings.Contains(n.Text, w)
		}
		if all {
			return true
		}
	}
	return false
}

// A rewritten default branch is read from where the old and new tips meet, so screen work the rewrite brought is still told.
func TestScreenWorkBroughtByAForcePushIsToldToo(t *testing.T) {
	r := newLandRig(t, "main")
	shop, _, _ := team.WorkspaceID(r.d, "shop")
	if err := team.SetRule(r.d, shop, team.RuleLandCheck, landok.Command, "p1", 1); err != nil {
		t.Fatal(err)
	}
	gitAt(t, r.other, "commit", "-q", "--allow-empty", "-m", "to be dropped")
	gitAt(t, r.other, "push", "-q", "origin", "main")
	r.pass(1000)
	gitAt(t, r.other, "reset", "-q", "--hard", "HEAD~1")
	if err := os.MkdirAll(filepath.Join(r.other, "apps/web/src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.other, "apps/web/src/a.tsx"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitAt(t, r.other, "add", "apps/web/src/a.tsx")
	gitAt(t, r.other, "commit", "-q", "-m", "the badge")
	recordHead(t, r, 2)
	gitAt(t, r.other, "push", "-q", "--force", "origin", "main")
	r.pass(1000 + LandWatchEveryS)
	notices, err := db.FounderNotices(r.d)
	if err != nil {
		t.Fatal(err)
	}
	if !landedNotice(notices, "Landed with no OK: T2") {
		t.Fatalf("founder notices %v, want the force-pushed screen work told", notices)
	}
}
