package lifecycle

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/gitrun"
)

// homeDenied is the home's files and folders a session may not write, by the names their owners give them.
func homeDenied(home string) (files, dirs []string) {
	for _, p := range []string{"daemon.sock", "shared/.claude/settings.json", "shared/.codex/hooks.json", "shared/mcp.json", "master-doors.json", "ports.json"} {
		files = append(files, filepath.Join(home, filepath.FromSlash(p)))
	}
	for _, p := range []string{"agent-start", "network", "build", "build.part"} {
		dirs = append(dirs, filepath.Join(home, p))
	}
	return files, dirs
}

// A session in a linked worktree may not write what git reads later outside it, in its own git directory and in its repository's, nor
// the worktree's .git file, nor the home's files only the daemon, the app and hl write. A plain checkout's .git is a folder and is not
// named; a folder that is no checkout gets the home's alone, and no git setting in its environment.
func TestASessionMayNotWriteGitsSettingsNorTheHomesTrustedFiles(t *testing.T) {
	const originHeadNamed = true
	r := newLaunchRig(t)
	drv := fakeDriver{vendor: "claude"}
	repo, err := filepath.EvalSymlinks(cloneOf(t, originHeadNamed, "main"))
	if err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(filepath.Dir(repo), "linked")
	if res := gitrun.Run(repo, "worktree", "add", "-q", "-b", "feature", linked); res.RC != 0 {
		t.Fatalf("git worktree add: %+v", res)
	}
	common, gitDir := filepath.Join(repo, ".git"), filepath.Join(repo, ".git", "worktrees", "linked")
	refs := []string{"refs/heads/main", "refs/heads/main.lock", "packed-refs", "packed-refs.lock", "refs/remotes/origin/HEAD", "refs/remotes/origin/HEAD.lock"}
	under := func(dir string, names ...string) (out []string) {
		for _, n := range names {
			out = append(out, filepath.Join(dir, filepath.FromSlash(n)))
		}
		return out
	}
	settings := []string{"config", "config.worktree", "commondir", "gitdir"}
	homeFiles, homeDirs := homeDenied(r.l.Home)

	c, err := r.l.Confinement("ann", linked, drv, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantFiles := slices.Concat(under(common, refs...), under(gitDir, settings...), under(common, settings...), under(linked, ".git"), homeFiles)
	wantDirs := slices.Concat(under(gitDir, "hooks", "info"), under(common, "hooks", "info"), homeDirs)
	if !slices.Equal(c.NoWrite, wantFiles) || !slices.Equal(c.NoWriteDirs, wantDirs) || !c.mainRefs {
		t.Fatalf("a linked worktree:\nfiles %v\n want %v\n dirs %v\n want %v", c.NoWrite, wantFiles, c.NoWriteDirs, wantDirs)
	}
	if !slices.Contains(c.Hide, filepath.Join(r.l.Home, "network")) {
		t.Fatalf("the LAN door's key is not hidden: %v", c.Hide)
	}
	gitWorksWithout(t, repo, linked, c)

	c, err = r.l.Confinement("ann", repo, drv, nil)
	wantFiles, wantDirs = slices.Concat(under(common, refs...), under(common, settings...), homeFiles), slices.Concat(under(common, "hooks", "info"), homeDirs)
	if err != nil || !slices.Equal(c.NoWrite, wantFiles) || !slices.Equal(c.NoWriteDirs, wantDirs) {
		t.Fatalf("a plain checkout: %v\nfiles %v\n want %v\n dirs %v\n want %v", err, c.NoWrite, wantFiles, c.NoWriteDirs, wantDirs)
	}

	c, err = r.l.Confinement("ann", t.TempDir(), drv, nil)
	if err != nil || !slices.Equal(c.NoWrite, homeFiles) || !slices.Equal(c.NoWriteDirs, homeDirs) || c.mainRefs {
		t.Fatalf("no checkout: %v\nfiles %v\n dirs %v", err, c.NoWrite, c.NoWriteDirs)
	}
}

// gitWorksWithout is a session's git in the linked worktree with what c names denied to it, as the sandbox denies them (macOS's own
// sandbox-exec; skipped where it cannot be run): it commits, fetches, rebases onto the remote's new commit and pushes to the remote's
// main, and none of the denied files of git is written.
func gitWorksWithout(t *testing.T, repo, linked string, c Confined) {
	t.Helper()
	if err := exec.Command("sandbox-exec", "-p", "(version 1)(allow default)", "true").Run(); err != nil {
		t.Logf("no sandbox-exec here, so git is not run with the files denied: %v", err)
		return
	}
	profile := "(version 1)(allow default)(deny file-write*"
	for _, p := range c.NoWrite {
		profile += fmt.Sprintf(" (literal %q)", p)
	}
	for _, p := range c.NoWriteDirs {
		profile += fmt.Sprintf(" (subpath %q)", p)
	}
	profile += ")"
	denied := func(argv ...string) (string, error) {
		cmd := exec.Command("sandbox-exec", append([]string{"-p", profile}, argv...)...)
		cmd.Dir = linked
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	who := []string{"-c", "user.name=t", "-c", "user.email=t@example.com"}
	seed := filepath.Join(filepath.Dir(repo), "seed")
	if res := gitrun.Run(seed, append(slices.Clone(who), "commit", "-q", "--allow-empty", "-m", "landed by someone else")...); res.RC != 0 {
		t.Fatalf("%+v", res)
	}
	if res := gitrun.Run(seed, "push", "-q", filepath.Join(filepath.Dir(repo), "origin.git"), "main"); res.RC != 0 {
		t.Fatalf("%+v", res)
	}
	if err := os.WriteFile(filepath.Join(linked, "f"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "f"}, {"commit", "-q", "-m", "mine"}, {"fetch", "-q", "origin"}, {"rebase", "-q", "origin/main"}, {"push", "-q", "origin", "HEAD:main"}} {
		if said, err := denied(append(append([]string{"git"}, who...), args...)...); err != nil {
			t.Fatalf("git %v with the files denied: %v: %s", args, err, said)
		}
	}
	if got, want := strings.TrimSpace(gitrun.Run(seed, "ls-remote", filepath.Join(filepath.Dir(repo), "origin.git"), "main").Stdout),
		strings.TrimSpace(gitrun.Run(linked, "rev-parse", "HEAD").Stdout); !strings.HasPrefix(got, want) || want == "" {
		t.Fatalf("the remote's main is %q after the push of %q", got, want)
	}
	common, gitDir := filepath.Join(repo, ".git"), filepath.Join(repo, ".git", "worktrees", "linked")
	for _, argv := range [][]string{
		{"git", "config", "core.hooksPath", "/elsewhere"},
		{"sh", "-c", `echo "[core] hooksPath = /elsewhere" > "$1"`, "sh", filepath.Join(gitDir, "config.worktree")},
		{"sh", "-c", `mkdir -p "$1" && echo x > "$1/pre-commit"`, "sh", filepath.Join(common, "hooks")},
		{"sh", "-c", `mkdir -p "$1" && echo x > "$1/post-commit"`, "sh", filepath.Join(gitDir, "hooks")},
		{"sh", "-c", `echo "gitdir: /elsewhere" > "$1"`, "sh", filepath.Join(linked, ".git")},
		{"sh", "-c", `echo /elsewhere > "$1"`, "sh", filepath.Join(gitDir, "commondir")},
		{"sh", "-c", `echo /elsewhere > "$1"`, "sh", filepath.Join(gitDir, "gitdir")},
		{"mv", filepath.Join(common, "config"), filepath.Join(common, "config.old")},
	} {
		if said, err := denied(argv...); err == nil {
			t.Fatalf("%v went through: %s", argv, said)
		}
	}
	if res := gitrun.Run(linked, "config", "--get", "core.hooksPath"); res.RC == 0 {
		t.Fatalf("core.hooksPath was set: %q", res.Stdout)
	}
}
