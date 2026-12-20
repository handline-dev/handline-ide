package reads

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// claudeSession writes a Claude Code session file run in cwd under home's project folder, its lines as the CLI opens one: a few with no
// folder, then one with it; its file stamped at.
func claudeSession(t *testing.T, home, project, id, cwd string, at time.Time) {
	t.Helper()
	dir := filepath.Join(home, ".claude", "projects", project)
	noErr(t, os.MkdirAll(dir, 0o755))
	p := filepath.Join(dir, id+".jsonl")
	body := `{"type":"queue-operation"}` + "\n" + fmt.Sprintf(`{"type":"user","cwd":%q,"message":{"content":"hi"}}`, cwd) + "\n"
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	noErr(t, os.Chtimes(p, at, at))
}

func codexSession(t *testing.T, home, id, cwd string, at time.Time) {
	t.Helper()
	dir := filepath.Join(home, ".codex", "sessions", "2026", "12", "01")
	noErr(t, os.MkdirAll(dir, 0o755))
	p := filepath.Join(dir, "rollout-"+id+".jsonl")
	body := fmt.Sprintf(`{"type":"session_meta","payload":{"cwd":%q}}`, cwd) + "\n"
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	noErr(t, os.Chtimes(p, at, at))
}

// linkedWorktree makes wt a linked worktree of repo as git lays one out.
func linkedWorktree(t *testing.T, repo, wt string) {
	t.Helper()
	admin := filepath.Join(repo, ".git", "worktrees", filepath.Base(wt))
	noErr(t, os.MkdirAll(admin, 0o755))
	noErr(t, os.WriteFile(filepath.Join(admin, "commondir"), []byte("../..\n"), 0o644))
	noErr(t, os.MkdirAll(filepath.Join(wt, "sub"), 0o755))
	noErr(t, os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: "+admin+"\n"), 0o644))
}

func TestSessionFoldersCountsTheWindowsSessionsByGitRootMostFirst(t *testing.T) {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	now := time.Now()
	recent, old := now.Add(-24*time.Hour), now.Add(-31*24*time.Hour)
	a, b := filepath.Join(home, "code", "a"), filepath.Join(home, "code", "b")
	fakeRepo(t, a, recent, recent)
	fakeRepo(t, b, recent, recent)
	noErr(t, os.Mkdir(filepath.Join(a, "src"), 0o755))
	linkedWorktree(t, b, filepath.Join(home, "wt-b"))
	for i := range 3 {
		claudeSession(t, home, "-code-a", fmt.Sprint("s", i), filepath.Join(a, "src"), recent.Add(time.Duration(i)*time.Minute))
	}
	claudeSession(t, home, "-code-a", "old", a, old)
	claudeSession(t, home, "-wt-b", "w", filepath.Join(home, "wt-b", "sub"), recent) // a linked worktree counts as its main checkout
	codexSession(t, home, "1", b, recent)
	codexSession(t, home, "2", b, old)
	codexSession(t, home, "3", filepath.Join(home, "gone"), recent) // a folder no longer there
	codexSession(t, home, "4", home, recent)                        // home, a dotfiles repo, is never one
	fakeRepo(t, home, recent, recent)
	// A worktree of a bare repo is its own folder: the bare repo's parent is no checkout.
	bare := filepath.Join(home, "code", "c.git")
	noErr(t, os.MkdirAll(filepath.Join(bare, "worktrees", "c"), 0o755))
	noErr(t, os.WriteFile(filepath.Join(bare, "worktrees", "c", "commondir"), []byte("../..\n"), 0o644))
	c := filepath.Join(home, "c")
	noErr(t, os.MkdirAll(c, 0o755))
	noErr(t, os.WriteFile(filepath.Join(c, ".git"), []byte("gitdir: "+filepath.Join(bare, "worktrees", "c")+"\n"), 0o644))
	codexSession(t, home, "5", c, recent.Add(-time.Hour))

	got := sessionFolders(home, now)
	if len(got) != 3 || got[0].path != a || got[0].sessions != 3 || got[1].path != b || got[1].sessions != 2 || got[2].path != c {
		t.Fatalf("folders %+v, want a with 3, b with 2, then c", got)
	}
	if !got[0].last.Equal(recent.Add(2 * time.Minute)) {
		t.Fatalf("a last %v, want its newest session", got[0].last)
	}
}

// noErr fails the test on err: a fixture that cannot be written tests nothing.
func noErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
