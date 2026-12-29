package runner

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/data/github"
	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// isolate keeps the user's git config out of a test's git, and names who commits.
func isolate(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, k := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(k, "t")
	}
	for _, k := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(k, "t@t")
	}
}

func gitT(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// origin is a bare repo with one commit on main, and a checkout of it that can push there.
func origin(t *testing.T) (bare, src string) {
	dir := t.TempDir()
	bare, src = filepath.Join(dir, "o.git"), filepath.Join(dir, "src")
	gitT(t, "init", "-q", "--bare", "-b", "main", bare)
	gitT(t, "clone", "-q", bare, src)
	gitT(t, "-C", src, "commit", "-q", "--allow-empty", "-m", "first")
	gitT(t, "-C", src, "push", "-q", "origin", "HEAD:main")
	return bare, src
}

func remoteSha(t *testing.T, bare, branch string) string {
	out, _ := exec.Command("git", "-C", bare, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch).Output()
	return strings.TrimSpace(string(out))
}

func waitPushed(t *testing.T, bare, branch, sha string) {
	t.Helper()
	for end := time.Now().Add(15 * time.Second); remoteSha(t, bare, branch) != sha; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%s never reached the remote's %s (it has %q)", sha, branch, remoteSha(t, bare, branch))
		}
	}
}

// A session opened in a linked worktree of a project on this machine gets the runner's hooks, the main checkout and the project's own
// config left as they were: a commit there runs the project's own post-commit hook and then hl from the worktree's top, and once the
// agent's hook tells the runner, the branch is on the remote: again after the remote was away, and never over a branch that moved on it.
// hookedWorktree is a runner whose session opened in a linked worktree (on branch bob) of a project cloned from bare, the session that
// opened in the project's main checkout left without hooks, and one commit made there; saw reads its log.
func hookedWorktree(t *testing.T) (r *Runner, wt, bare, src string, saw func(string) bool) {
	t.Helper()
	isolate(t)
	home := t.TempDir()
	called := filepath.Join(home, "hl-called")
	hl := filepath.Join(home, "hl")
	if err := os.WriteFile(hl, []byte("#!/bin/sh\necho \"$PWD $*\" >> "+called+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var logged []string
	log := func(format string, args ...any) {
		mu.Lock()
		logged = append(logged, fmt.Sprintf(format, args...))
		mu.Unlock()
	}
	saw = func(what string) bool {
		mu.Lock()
		defer mu.Unlock()
		return strings.Contains(strings.Join(logged, "\n"), what)
	}
	var err error
	r, err = Start(Config{Home: home, Term: &fakeTerm{}, Tokens: &fakeTokens{kept: map[string]int{}}, Auth: fakeAuth{}, HL: hl, Log: log})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	bare, src = origin(t)

	repo := filepath.Join(t.TempDir(), "project")
	gitT(t, "clone", "-q", bare, repo)
	own := filepath.Join(repo, ".git", "hooks", "post-commit")
	if err := os.WriteFile(own, []byte("#!/bin/sh\ntouch "+filepath.Join(home, "own-ran")+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := r.serve("runner.terminal.open", map[string]any{"agent": "pat", "folder": repo, "command": "claude"}); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", repo, "config", "--get", "core.hooksPath").Output(); err == nil {
		t.Fatalf("the main checkout got the runner's hooks: %s", out)
	}
	wt = filepath.Join(home, "wt")
	gitT(t, "-C", repo, "worktree", "add", "-q", "-b", "bob", wt, "origin/main")
	wt, _ = filepath.EvalSymlinks(wt)
	opened, err := r.serve("runner.terminal.open", map[string]any{"agent": "bob", "folder": wt, "command": "claude"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.serve("runner.respawn", map[string]any{"handle": opened.(map[string]any)["handle"]}); err != nil { // its folder stays the session's
		t.Fatal(err)
	}
	gitT(t, "-C", wt, "commit", "-q", "--allow-empty", "-m", "work")
	if _, err := os.Stat(filepath.Join(home, "own-ran")); err != nil {
		t.Fatal("the project's own post-commit hook did not run")
	}
	if b, _ := os.ReadFile(called); strings.TrimSpace(string(b)) != wt+" hook git-commit" {
		t.Fatalf("the hook called hl as %q", b)
	}
	if out, err := exec.Command("git", "-C", repo, "config", "--get", "core.hooksPath").Output(); err == nil {
		t.Fatalf("the project's own config was changed: core.hooksPath %s", out)
	}
	return r, wt, bare, src, saw
}

func TestFinishReportsTheCurrentBranchWithoutPushing(t *testing.T) {
	r, wt, bare, _, _ := hookedWorktree(t)
	gitT(t, "-C", wt, "switch", "-q", "-c", "new-branch")
	sha := gitT(t, "-C", wt, "rev-parse", "HEAD")
	params := map[string]any{"work": map[string]any{"branch": "forged", "sha": "forged"}}
	_, _ = r.forward(&rpc.Conn{Caller: rpc.Caller{Kind: "agent", Key: "bob"}}, "task.done", params)
	work, ok := params["work"].(map[string]any)
	if !ok || work["branch"] != "new-branch" || work["sha"] != sha {
		t.Fatalf("reported work: %+v", params["work"])
	}
	if remoteSha(t, bare, "new-branch") != "" {
		t.Fatal("the finish pushed the branch")
	}
	r.mu.Lock()
	reported := r.sessions["bob"].Committed
	r.mu.Unlock()
	if reported != sha {
		t.Fatalf("heartbeat commit %q, want %q", reported, sha)
	}
}

func TestASessionsWorktreeHasTheHooksAndEachCommitIsPushed(t *testing.T) {
	r, wt, bare, src, saw := hookedWorktree(t)
	commitAs := func(agent, folder string) (any, error) {
		return r.local.Dispatch(r.local.AgentCaller(agent), "hl", folder, "work.committed", map[string]any{"folder": folder})
	}
	commit := func(folder string) (any, error) { return commitAs("bob", folder) }
	if _, err := commit(wt); err != nil {
		t.Fatal(err)
	}
	waitPushed(t, bare, "bob", gitT(t, "-C", wt, "rev-parse", "HEAD"))
	r.mu.Lock()
	told := r.sessions["bob"]
	r.mu.Unlock()
	if told.Committed != gitT(t, "-C", wt, "rev-parse", "HEAD") || told.Repo != filepath.Dir(gitT(t, "-C", wt, "rev-parse", "--path-format=absolute", "--git-common-dir")) {
		t.Fatalf("the heartbeat is told %q in %q, not the commit and the repository its worktree belongs to", told.Committed, told.Repo)
	}

	if _, err := commit(src); err == nil || err.(*rpc.Error).Data["gate"] != "folder" {
		t.Fatalf("a folder that is not the agent's session's was pushed: %v", err)
	}
	if _, err := commitAs("ann", wt); err == nil || err.(*rpc.Error).Data["gate"] != "folder" {
		t.Fatalf("another agent pushed bob's worktree: %v", err)
	}

	gitT(t, "-C", wt, "commit", "-q", "--amend", "--allow-empty", "-m", "work, amended")
	if _, err := commit(wt); err != nil {
		t.Fatal(err)
	}
	waitPushed(t, bare, "bob", gitT(t, "-C", wt, "rev-parse", "HEAD"))
	if _, err := r.local.Dispatch(rpc.Caller{Kind: "person", Key: "p1", Role: "owner"}, "hl", wt, "work.committed", map[string]any{"folder": wt}); err == nil {
		t.Fatal("a caller that is not an agent pushed")
	}

	away := bare + ".away"
	if err := os.Rename(bare, away); err != nil {
		t.Fatal(err)
	}
	gitT(t, "-C", wt, "commit", "-q", "--allow-empty", "-m", "while away")
	if _, err := commit(wt); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(15 * time.Second); !saw("failed, again"); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the push did not fail while the remote was away")
		}
	}
	if err := os.Rename(away, bare); err != nil {
		t.Fatal(err)
	}
	waitPushed(t, bare, "bob", gitT(t, "-C", wt, "rev-parse", "HEAD"))

	gitT(t, "-C", src, "fetch", "-q", "origin")
	gitT(t, "-C", src, "commit", "-q", "--allow-empty", "-m", "elsewhere")
	gitT(t, "-C", src, "push", "-q", "-f", "origin", "HEAD:bob")
	moved := remoteSha(t, bare, "bob")
	gitT(t, "-C", wt, "commit", "-q", "--allow-empty", "-m", "behind")
	if _, err := commit(wt); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(15 * time.Second); !saw("was rejected") || r.pushing(wt); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("a rejected push is tried again")
		}
	}
	if remoteSha(t, bare, "bob") != moved {
		t.Fatal("the push went over a branch that moved on the remote")
	}
	name := repoName(bare)
	if why := r.whyFailed()[name]; !strings.Contains(why, "rejected") {
		t.Fatalf("the rejected push is not in the heartbeat: %q of %v", why, r.whyFailed())
	}
	gitT(t, "-C", wt, "fetch", "-q", "origin")
	gitT(t, "-C", wt, "reset", "-q", "--hard", "origin/bob")
	gitT(t, "-C", wt, "commit", "-q", "--allow-empty", "-m", "on top")
	if _, err := commit(wt); err != nil {
		t.Fatal(err)
	}
	waitPushed(t, bare, "bob", gitT(t, "-C", wt, "rev-parse", "HEAD"))
	for end := time.Now().Add(15 * time.Second); len(r.whyFailed()) != 0; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("a push that went through left the failure")
		}
	}
}

// whyFailed is why each repo's last push failed, as the heartbeat tells it.
func (r *Runner) whyFailed() map[string]string {
	out := map[string]string{}
	for _, f := range r.failedPushes() {
		out[f.Repo] = f.Reason
	}
	return out
}

// git's one-line reason, with no credentials; a remote's repo as a person names it.
func TestAPushFailureIsGitsOneLineReason(t *testing.T) {
	for out, want := range map[string]string{
		"To x\n!\trefs/heads/b:refs/heads/b\t[rejected] (stale info)\nDone":                                                 "[rejected] (stale info)",
		"remote: nope\nfatal: unable to access 'https://u:secret@example.com/o/r.git/': 403":                                "unable to access 'https://example.com/o/r.git/': 403",
		"git@github.com: Permission denied (publickey).\nfatal: Could not read from remote repository.\n\nPlease make sure": "git@github.com: Permission denied (publickey).",
		"fatal: Could not read from remote repository.":                                                                     "Could not read from remote repository.",
		"something odd": "something odd",
		"":              "git push failed",
	} {
		if got := pushReason(out); got != want {
			t.Errorf("%q: %q", out, got)
		}
	}
	for url, want := range map[string]string{"git@github.com:o/shop.git": "shop", "https://github.com/o/shop/": "shop", "/tmp/x/bare": "bare"} {
		if got := repoName(url); got != want {
			t.Errorf("%s: %s", url, got)
		}
	}
}

func (r *Runner) pushing(folder string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.pushers[folder] != nil
}

// A project with no remote: an agent's commit there starts no push, and what its session left uncommitted is kept on a local rescue
// branch in the project, its own branch and worktree left as they were. With nothing uncommitted no branch is made, as its commits are
// on its branch here already, unless no branch holds them (a detached HEAD).
func TestAProjectWithNoRemoteIsNeverPushedAndItsRescueStaysLocal(t *testing.T) {
	isolate(t)
	home := t.TempDir()
	var mu sync.Mutex
	var logged []string
	saw := func(what string) bool {
		mu.Lock()
		defer mu.Unlock()
		return strings.Contains(strings.Join(logged, "\n"), what)
	}
	r, err := Start(Config{Home: home, Term: &fakeTerm{}, Tokens: &fakeTokens{kept: map[string]int{}}, Auth: fakeAuth{}, HL: "true",
		Log: func(format string, args ...any) {
			mu.Lock()
			logged = append(logged, fmt.Sprintf(format, args...))
			mu.Unlock()
		}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	repo := filepath.Join(t.TempDir(), "project")
	gitT(t, "init", "-q", "-b", "main", repo)
	gitT(t, "-C", repo, "commit", "-q", "--allow-empty", "-m", "first")
	wt := filepath.Join(home, "wt")
	gitT(t, "-C", repo, "worktree", "add", "-q", "-b", "bob", wt)
	wt, _ = filepath.EvalSymlinks(wt)
	if _, err := r.serve("runner.terminal.open", map[string]any{"agent": "bob", "folder": wt, "command": "claude"}); err != nil {
		t.Fatal(err)
	}
	gitT(t, "-C", wt, "commit", "-q", "--allow-empty", "-m", "work")
	head := gitT(t, "-C", wt, "rev-parse", "HEAD")
	if _, err := r.local.Dispatch(r.local.AgentCaller("bob"), "hl", wt, "work.committed", map[string]any{"folder": wt}); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(5 * time.Second); r.pushing(wt); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("a push is tried in a project with no remote")
		}
	}
	if saw("push of") {
		t.Fatal("a push was tried in a project with no remote")
	}

	if where, err := r.rescueBranch("bob", wt); where != "" || err != nil {
		t.Fatalf("a worktree with nothing uncommitted was rescued: %q %v", where, err)
	}
	if err := os.WriteFile(filepath.Join(wt, "left.txt"), []byte("not committed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.rescue("bob")
	branch := gitT(t, "-C", repo, "for-each-ref", "--format=%(refname:short)", "refs/heads/rescue/")
	if !strings.HasPrefix(branch, "rescue/bob-") || strings.Contains(branch, "\n") {
		t.Fatalf("the project's rescue branches: %q", branch)
	}
	if !saw("is on the local branch " + branch) {
		t.Fatal("the log does not say the work is on a local branch")
	}
	if files := gitT(t, "-C", repo, "ls-tree", "--name-only", branch); files != "left.txt" {
		t.Fatalf("the rescue branch holds %q", files)
	}
	if parent := gitT(t, "-C", repo, "rev-parse", branch+"^"); parent != head {
		t.Fatalf("the rescue commit is on %s, not on bob's %s", parent, head)
	}
	if got := gitT(t, "-C", repo, "rev-parse", "bob"); got != head {
		t.Fatalf("bob's branch moved to %s", got)
	}
	if st := gitT(t, "-C", wt, "status", "--porcelain"); st != "?? left.txt" {
		t.Fatalf("the worktree changed: %q", st)
	}

	os.Remove(filepath.Join(wt, "left.txt"))
	gitT(t, "-C", repo, "branch", "-q", "-D", branch) // a rescue within the same second would take its name
	gitT(t, "-C", wt, "checkout", "-q", "--detach")
	gitT(t, "-C", wt, "commit", "-q", "--allow-empty", "-m", "on no branch")
	detached := gitT(t, "-C", wt, "rev-parse", "HEAD")
	where, err := r.rescueBranch("bob", wt)
	if err != nil || !strings.HasPrefix(where, "the local branch rescue/bob-") {
		t.Fatalf("a detached HEAD's commit was not rescued: %q %v", where, err)
	}
	if got := gitT(t, "-C", repo, "rev-parse", strings.TrimPrefix(where, "the local branch ")); got != detached {
		t.Fatalf("the rescue branch is at %s, not at the detached commit %s", got, detached)
	}
}

// A heartbeat says what each folder the master listed is cloned from: a remote another machine reaches, with no password, or "".
func TestABeatSaysWhereTheListedFoldersAreClonedFrom(t *testing.T) {
	isolate(t)
	_, local := origin(t)
	web := t.TempDir()
	gitT(t, "init", "-q", web)
	gitT(t, "-C", web, "remote", "add", "origin", "https://user:pw@example.com/o/r.git")
	bare := t.TempDir()
	gitT(t, "init", "-q", bare)
	gone := filepath.Join(t.TempDir(), "gone")
	r := &Runner{}
	if got := origins(r.folders); got != nil {
		t.Fatalf("no folders asked for: %v", got)
	}
	r.keepFolders([]any{web, local, bare, gone})
	got := origins(r.folders)
	if _, said := got[bare]; len(got) != 3 || got[web] != "https://example.com/o/r.git" || got[local] != "" || !said {
		t.Fatalf("origins %v", got)
	}
	r.keepFolders([]any{})
	if got := origins(r.folders); got == nil || len(got) != 0 {
		t.Fatalf("an empty list asks for none: %v", got)
	}
}

// A member's session pushes its worktree as the GitHub folder its launch named here; while that person has not connected GitHub here,
// as the machine owner's own session does, it pushes as this machine's git.
func TestASeatsWorktreeIsPushedAsItsPersonsGitHub(t *testing.T) {
	t.Setenv("GH_CONFIG_DIR", "/the-machines-own-gh")
	r, wt, bare, _, _ := hookedWorktree(t)
	seen := filepath.Join(t.TempDir(), "seen")
	hook := "#!/bin/sh\necho \"$GH_CONFIG_DIR|$GIT_SSH_COMMAND\" > " + seen + "\n"
	if err := os.WriteFile(filepath.Join(bare, "hooks", "pre-receive"), []byte(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	pushAs := func(gh string) {
		t.Helper()
		r.mu.Lock()
		s := r.sessions["bob"]
		s.GitHub = gh
		r.sessions["bob"] = s
		r.mu.Unlock()
		gitT(t, "-C", wt, "commit", "-q", "--allow-empty", "-m", "as "+gh)
		if _, err := r.local.Dispatch(r.local.AgentCaller("bob"), "hl", wt, "work.committed", map[string]any{"folder": wt}); err != nil {
			t.Fatal(err)
		}
	}
	carried := func() string { b, _ := os.ReadFile(seen); return strings.TrimSpace(string(b)) }

	pushAs("")
	waitPushed(t, bare, "bob", gitT(t, "-C", wt, "rev-parse", "HEAD"))
	if got := carried(); !strings.HasPrefix(got, "/the-machines-own-gh|") {
		t.Fatalf("the owner's own push did not run as this machine's git: %q", got)
	}

	home := r.cfg.Home
	mine := connect(t, home, "p2")
	pushAs(mine)
	waitPushed(t, bare, "bob", gitT(t, "-C", wt, "rev-parse", "HEAD"))
	if got := carried(); !strings.HasPrefix(got, mine+"|") || !strings.Contains(got, github.SSHLine) {
		t.Fatalf("the member's push did not carry their GitHub folder and the ssh refusal: %q", got)
	}

	pushAs(github.Dir(home, "p3")) // p3 has not connected GitHub here
	waitPushed(t, bare, "bob", gitT(t, "-C", wt, "rev-parse", "HEAD"))
	if got := carried(); !strings.HasPrefix(got, "/the-machines-own-gh|") {
		t.Fatalf("a push of a person not connected here did not run as this machine's git: %q", got)
	}

	// What a session leaves is kept on a local rescue branch, never pushed, and reported as the session's last commit for the main
	// computer to copy.
	if err := os.WriteFile(filepath.Join(wt, "left.txt"), []byte("left\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := gitT(t, "--git-dir", bare, "for-each-ref", "refs/heads")
	where, err := r.rescueBranch("bob", wt)
	if err != nil || !strings.HasPrefix(where, "the local branch rescue/bob-") {
		t.Fatalf("the rescue of a repository with an origin: %q %v", where, err)
	}
	if after := gitT(t, "--git-dir", bare, "for-each-ref", "refs/heads"); after != before {
		t.Fatalf("a rescue pushed to the origin:\n%s\n--\n%s", before, after)
	}
	branchSHA := gitT(t, "-C", wt, "rev-parse", "refs/heads/"+strings.TrimPrefix(where, "the local branch "))
	beat := r.rescuedNow()
	if len(beat) != 1 || beat[0].Agent != "bob" || beat[0].SHA != branchSHA || beat[0].Repo == "" {
		t.Fatalf("the heartbeat lists the rescue as %+v, not bob's branch at %s", beat, branchSHA)
	}
	r.mu.Lock()
	rescued := r.sessions["bob"]
	rescued.Rescued = true // its rescue is the one above
	r.sessions["bob"] = rescued
	r.mu.Unlock()
	r.rescue("bob")
	if r.holds("bob") {
		t.Fatal("the rescued session was not forgotten")
	}
	// The session is gone, and its work is still served by its commit until the main computer says it holds it, across a restart.
	served, err := r.workPull(map[string]any{"agent": "bob", "rescue": branchSHA})
	if err != nil || served.(workbundle.Answer).SHA != branchSHA {
		t.Fatalf("the rescue is served as %v, not the branch at %s: %v", served, branchSHA, err)
	}
	if list, err := loadRescued(r.cfg.Home); err != nil || len(list) != 1 || list[0].SHA != branchSHA {
		t.Fatalf("the rescue file holds %+v: %v", list, err)
	}
	r.keepRescuesHeld([]any{"0000000000000000000000000000000000000000"})
	if len(r.rescuedNow()) != 1 {
		t.Fatal("a commit the main computer did not name dropped the rescue")
	}
	r.keepRescuesHeld([]any{branchSHA})
	if left := r.rescuedNow(); len(left) != 0 {
		t.Fatalf("a rescue the main computer holds is still listed: %+v", left)
	}
	if _, err := os.Stat(RescuedFile(r.cfg.Home)); err == nil {
		t.Fatal("the rescue file stays with nothing in it")
	}
}

// A push GitHub refused this machine's ssh key for names the person whose GitHub, connected here, clears it; one to another host, through
// a host alias, or refused for another cause names none. Once they connect, it is pushed again as them and its failure is gone, the
// session open since before.
func TestAPushRefusedForTheKeyGoesUpOnceItsPersonConnects(t *testing.T) {
	r, wt, bare, _, _ := hookedWorktree(t)
	seen := filepath.Join(t.TempDir(), "seen")
	if err := os.WriteFile(filepath.Join(bare, "hooks", "pre-receive"), []byte("#!/bin/sh\necho \"$GH_CONFIG_DIR\" > "+seen+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_SSH_COMMAND", `f() { echo "git@host: Permission denied (publickey)." >&2; exit 255; }; f`)
	as := seatRef{person: "p2"}
	r.mu.Lock()
	s := r.sessions["bob"]
	s.Person, s.Agent = "p2", filepath.Join("agents", "a1")
	r.sessions["bob"] = s
	r.mu.Unlock()
	env, ran := r.pushEnv(as)
	if ran != asMachine {
		t.Fatal("the machine owner's session does not push as this machine's git")
	}
	for url, want := range map[string]string{
		"git@gitlab.com:o/shop.git": "", "git@github-work:o/shop.git": "",
		"git@github.com:o/shop.git": "p2", "ssh://git@github.com/o/shop.git": "p2",
	} {
		gitT(t, "-C", wt, "remote", "set-url", "origin", url)
		out, err := r.gitIn(env, "-C", wt, "push", "--porcelain", "-u", "origin", "HEAD")
		if err == nil {
			t.Fatalf("%s: pushed", url)
		}
		r.pushFailed(wt, as, asMachine, out)
		if got := r.failedPushes(); len(got) != 1 || got[0] != (PushFailure{Repo: "shop", Reason: "git@host: Permission denied (publickey).", ConnectGitHub: want}) {
			t.Fatalf("%s: %+v", url, got)
		}
	}
	gitT(t, "-C", wt, "remote", "set-url", "origin", "git@github.com:o/shop.git")
	r.pushFailed(wt, as, asMachine, "ERROR: Repository not found.\nfatal: Could not read from remote repository.")
	if got := r.failedPushes(); len(got) != 1 || got[0] != (PushFailure{Repo: "shop", Reason: "ERROR: Repository not found."}) {
		t.Fatalf("another cause: %+v", got)
	}
	r.pushFailed(wt, as, asMachine, "git@host: Permission denied (publickey).")
	r.pushConnected()
	if got := r.failedPushes(); len(got) != 1 || got[0].ConnectGitHub != "p2" {
		t.Fatalf("not connected yet: %+v", got)
	}

	gitT(t, "-C", wt, "remote", "set-url", "origin", bare) // what GitHub over https would be
	mine := connect(t, r.cfg.Home, "p2")
	r.pushConnected()
	if got := r.failedPushes(); len(got) != 0 {
		t.Fatalf("the failure stayed once connected: %+v", got)
	}
	waitPushed(t, bare, "bob", gitT(t, "-C", wt, "rev-parse", "HEAD"))
	if b, _ := os.ReadFile(seen); strings.TrimSpace(string(b)) != mine {
		t.Fatalf("pushed as %q, not as the person connected", b)
	}
}

// A push waiting for its person's GitHub outlives another's push to its repo, waits for its worktree's session to be launched, and with no
// session there goes only on top of the remote's branch. One that ran as its person connected waits for no one.
func TestAWaitingPushIsMadeOnlyAsItsPersonAndOverNothingNewer(t *testing.T) {
	r, wt, bare, _, _ := hookedWorktree(t)
	gitT(t, "-C", wt, "push", "-q", "-u", "origin", "HEAD")
	stale := gitT(t, "-C", wt, "rev-parse", "HEAD")
	as, repo := seatRef{dir: github.Dir(r.cfg.Home, "p2"), person: "p2"}, repoName(bare)
	gitT(t, "-C", wt, "remote", "set-url", "origin", "git@github.com:o/shop.git")
	r.pushFailed(wt, as, asMachine, "git@host: Permission denied (publickey).")
	gitT(t, "-C", wt, "remote", "set-url", "origin", bare)
	r.mu.Lock()
	r.pushFail["/other"] = pushFailure{PushFailure{Repo: "shop", Reason: "[rejected]"}, seatRef{}, time.Now().Add(time.Hour)}
	r.mu.Unlock()
	if got := r.failedPushes(); len(got) != 1 || got[0].ConnectGitHub != "p2" {
		t.Fatalf("a later rejection hides the one connecting clears: %+v", got)
	}
	src := filepath.Join(filepath.Dir(bare), "src")
	r.pushWent(src, seatRef{person: "p1"})
	if got := r.failedPushes(); len(got) != 1 || got[0].ConnectGitHub != "p2" {
		t.Fatalf("another person's push dropped the one that waits: %+v", got)
	}

	connect(t, r.cfg.Home, "p2")
	r.pushConnected() // bob's session is open and not launched: whose it is now is not known
	if got := r.failedPushes(); len(got) != 1 || r.pushing(wt) {
		t.Fatalf("pushed for a session not launched yet: %+v", got)
	}

	// The branch went on elsewhere, and a fetch here saw it.
	gitT(t, "-C", src, "fetch", "-q", "origin")
	gitT(t, "-C", src, "checkout", "-q", "-B", "bob", "origin/bob")
	gitT(t, "-C", src, "commit", "-q", "--allow-empty", "-m", "elsewhere")
	gitT(t, "-C", src, "push", "-q", "origin", "bob")
	newer := remoteSha(t, bare, "bob")
	gitT(t, "-C", wt, "fetch", "-q", "origin")
	gitT(t, "-C", wt, "commit", "-q", "--allow-empty", "-m", "left here")
	r.mu.Lock()
	delete(r.sessions, "bob")
	r.mu.Unlock()
	r.pushConnected()
	for end := time.Now().Add(15 * time.Second); !strings.Contains(r.whyFailed()[repo], "rejected") || r.pushing(wt); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("the stale worktree's push was not rejected: %v", r.whyFailed())
		}
	}
	if got := remoteSha(t, bare, "bob"); got != newer || newer == stale {
		t.Fatalf("the remote's bob is %s, not the newer %s", got, newer)
	}

	gitT(t, "-C", wt, "remote", "set-url", "origin", "git@github.com:o/shop.git")
	r.pushFailed(wt, as, asPerson, "git@host: Permission denied (publickey).\n"+unread)
	if got := r.whyFailed()["shop"]; got == "" || r.failedPushes()[len(r.failedPushes())-1].ConnectGitHub != "" {
		t.Fatalf("a push made as its person waits for them: %+v", r.failedPushes())
	}
}

// connect has person connected to GitHub in home, and is their GitHub folder there.
func connect(t *testing.T, home, person string) string {
	t.Helper()
	dir := github.Dir(home, person)
	who, _ := json.Marshal(github.Who{ID: 7, Login: "member"})
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for f, b := range map[string][]byte{"hosts.yml": []byte("github.com:\n    oauth_token: x\n"), "who.json": who} {
		if err := os.WriteFile(filepath.Join(dir, f), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestALaunchsGitHubFolderIsOneOfTheHomes(t *testing.T) {
	home := t.TempDir()
	mine := github.Dir(home, "p2")
	for env, want := range map[string]string{
		"A=1|GH_CONFIG_DIR=" + mine:          mine,
		"GH_CONFIG_DIR=/elsewhere/gh":        "",
		"GH_CONFIG_DIR=" + github.Root(home): "",
		"A=1":                                "",
	} {
		var list []any
		for _, kv := range strings.Split(env, "|") {
			list = append(list, kv)
		}
		if got := githubDir(home, list); got != want {
			t.Errorf("%s: %q", env, got)
		}
	}
}

// launchMaster is a master's end of a link that answers node.launch with launch.
type launchMaster struct {
	launch  map[string]any
	params  map[string]any
	answers chan []byte
}

func (m *launchMaster) ReadMessage(time.Duration) ([]byte, error) {
	if b, ok := <-m.answers; ok {
		return b, nil
	}
	return nil, os.ErrClosed
}

func (m *launchMaster) WriteMessage(b []byte) error {
	var call struct {
		ID     string         `json:"id"`
		Params map[string]any `json:"params"`
	}
	if err := json.Unmarshal(b, &call); err != nil {
		return err
	}
	m.params, _ = call.Params["params"].(map[string]any)
	answer, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": call.ID, "result": m.launch})
	m.answers <- answer
	return err
}

func (m *launchMaster) Pending() bool { return false }

func TestLaunchForwardsTheRunnersCLIPathsAndCodexVersion(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	home, accountsHome := t.TempDir(), t.TempDir()
	runner, err := Start(Config{Home: home, AccountsHome: accountsHome, Term: &fakeTerm{}, Tokens: &fakeTokens{kept: map[string]int{}}, Auth: fakeAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	defer runner.Close()
	if _, err := runner.serve("runner.terminal.open", map[string]any{"agent": "bob", "folder": home, "command": "claude"}); err != nil {
		t.Fatal(err)
	}
	dir := paths.AccountsDir(home)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	for _, name := range []string{"claude", "codex"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\necho 'codex-cli 0.179.0'\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	m := &launchMaster{answers: make(chan []byte, 1), launch: map[string]any{
		"files": []any{}, "agent_dir": filepath.Join("agents", "a1"), "binary_local": true,
		"argv": []any{filepath.Join(dir, "codex"), filepath.Join(dir, "settings")},
	}}
	link := rpc.NewLink(m, nil)
	go func() { _ = link.Run(time.Minute) }()
	defer close(m.answers)
	result, err := runner.launch(link, "bob", nil)
	if err != nil {
		t.Fatal(err)
	}
	argv, _ := result.(map[string]any)["argv"].([]any)
	if len(argv) != 2 || argv[0] != filepath.Join(dir, "codex") || argv[1] != filepath.Join(paths.AccountsDir(accountsHome), "settings") {
		t.Fatalf("executable should stay literal while the account path is translated: %q", argv)
	}
	tools, _ := m.params["runner_clis"].(map[string]any)
	codex, _ := tools["codex"].(map[string]any)
	claude, _ := tools["claude"].(map[string]any)
	if codex["path"] != filepath.Join(dir, "codex") || codex["version"] != "0.179.0" || claude["path"] != filepath.Join(dir, "claude") {
		t.Fatalf("runner CLI facts: %v", tools)
	}
}

// A launch keeps the GitHub folder the master named for the session's gh, which its pushes then run as.
func TestALaunchKeepsItsGitHubFolderForThePush(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	home := t.TempDir()
	r, err := Start(Config{Home: home, Term: &fakeTerm{}, Tokens: &fakeTokens{kept: map[string]int{}}, Auth: fakeAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if _, err := r.serve("runner.terminal.open", map[string]any{"agent": "bob", "folder": home, "command": "claude"}); err != nil {
		t.Fatal(err)
	}
	mine := github.Dir(home, "p2")
	m := &launchMaster{answers: make(chan []byte, 1), launch: map[string]any{
		"files": []any{}, "agent_dir": filepath.Join("agents", "a1"), "argv": []any{"claude"}, "env": []any{"A=1", "GH_CONFIG_DIR=" + mine}, "person": "p2"}}
	l := rpc.NewLink(m, nil)
	go func() { _ = l.Run(time.Minute) }()
	defer close(m.answers)
	if _, err := r.launch(l, "bob", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if got := r.sessions["bob"].as(); got != (seatRef{dir: mine, person: "p2"}) {
		t.Fatalf("the session's GitHub: %+v", got)
	}
}
