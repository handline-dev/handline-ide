package runner

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/handline/handline/go/internal/lentrun"
)

// A run here sees the caller's main, origin/main and origin/HEAD as the caller's repo names them, each set again every run (a branch
// the caller no longer has goes), and the caller's identity in HANDLINE_PUSH_IDENTITY; a lent Mac's own HANDLINE_ variables never.
func TestALentRunSeesTheCallersBaseAndIdentity(t *testing.T) {
	g := newLentRig(t, map[string]string{"a.txt": "a\n"})
	git := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", g.top}, args...)...).Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return strings.TrimSpace(string(out))
	}
	branch := git("symbolic-ref", "--short", "HEAD")
	first := git("rev-parse", "HEAD")
	ahead := git("commit-tree", git("write-tree"), "-p", first, "-m", "landed since") // origin's main, not under the work
	git("update-ref", "refs/remotes/origin/"+branch, ahead)
	git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/"+branch)
	git("checkout", "-q", "-b", "work")
	base := lentrun.BaseOf(g.top)
	commit := g.send(base.Commits()...)
	const me = "7+someone@users.noreply.github.com"
	t.Setenv("HANDLINE_PUSH_IDENTITY", "the lent Mac's own")
	caller := func(b lentrun.Base) map[string]any {
		return map[string]any{"base": map[string]any{"refs": stringMap(b.Refs), "origin_head": b.OriginHead}, "identity": me}
	}
	show := "git rev-parse " + branch + " origin/" + branch + "; git symbolic-ref refs/remotes/origin/HEAD; echo $HANDLINE_PUSH_IDENTITY"
	end := g.runAs("s1", commit, caller(base), "sh", "-c", show)
	want := first + "\n" + ahead + "\nrefs/remotes/origin/" + branch + "\n" + me + "\n"
	if end["exit"] != 0 || string(g.out["s1"]) != want {
		t.Fatalf("%v %q, want %q", end, g.out["s1"], want)
	}

	git("symbolic-ref", "--delete", "refs/remotes/origin/HEAD")
	git("update-ref", "-d", "refs/remotes/origin/"+branch)
	end = g.runAs("s2", commit, caller(lentrun.BaseOf(g.top)), "sh", "-c",
		"git rev-parse -q --verify origin/"+branch+"; git symbolic-ref -q refs/remotes/origin/HEAD; git rev-parse "+branch)
	if end["exit"] != 0 || string(g.out["s2"]) != first+"\n" {
		t.Fatalf("a base the caller dropped is still named: %v %q", end, g.out["s2"])
	}
}

func stringMap(m map[string]string) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	return out
}
