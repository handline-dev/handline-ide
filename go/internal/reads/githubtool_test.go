package reads

import (
	"os/exec"
	"strings"
	"testing"
)

// repoWithRemote is a git repository whose origin is url.
func repoWithRemote(t *testing.T, url string) string {
	t.Helper()
	dir := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", url}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	return dir
}

func ghRows(e *Env) []MissingTool {
	return append([]MissingTool(nil), e.githubTool()...)
}

// gh is reported missing only while a workspace folder has a GitHub remote and no gh is on PATH.
func TestGitHubToolIsMissingOnlyWhereAGitHubRemoteNeedsIt(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	e := testEnv(t)
	if got := ghRows(e); got != nil {
		t.Fatalf("no workspace: %v", got)
	}
	lab := repoWithRemote(t, "https://gitlab.com/a/b.git")
	run(t, e, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'lab', ?, 0)", lab)
	if got := ghRows(e); got != nil {
		t.Fatalf("a GitLab remote: %v", got)
	}
	hub := repoWithRemote(t, "git@github.com:a/b.git")
	run(t, e, "INSERT INTO workspaces(id, name, folder, added_folders, created_at) VALUES(2, 'hub', '', ?, 0)", `["`+hub+`"]`)
	got := ghRows(e)
	if len(got) != 1 || got[0].Tool != "gh" || !strings.Contains(got[0].Fix, "shasum -a 256 -c") || !strings.Contains(got[0].Fix, "tools/bin") {
		t.Fatalf("a GitHub remote in an added folder: %v", got)
	}
	if e.Claude = "claude"; e.Installable()["gh"] == "" {
		t.Fatalf("gh is not installable: %v", e.Installable())
	}
	tool(t, bin, "gh")
	if got := ghRows(e); got != nil {
		t.Fatalf("gh on PATH: %v", got)
	}
}
