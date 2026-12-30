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

// A session opened in a linked worktree of a project on this machine gets the runner's hooks, the main checkout and the project's own
// config left as they were: a commit there runs the project's own post-commit hook and then hl from the worktree's top.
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

func TestASessionsWorktreeHasTheHooksAndEachCommitIsToldAndPushedNowhere(t *testing.T) {
	r, wt, bare, src, _ := hookedWorktree(t)
	commitAs := func(agent, folder string) (any, error) {
		return r.local.Dispatch(r.local.AgentCaller(agent), "hl", folder, "work.committed", map[string]any{"folder": folder})
	}
	commit := func(folder string) (any, error) { return commitAs("bob", folder) }
	if _, err := commit(wt); err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	told := r.sessions["bob"]
	r.mu.Unlock()
	if told.Committed != gitT(t, "-C", wt, "rev-parse", "HEAD") || told.Repo != filepath.Dir(gitT(t, "-C", wt, "rev-parse", "--path-format=absolute", "--git-common-dir")) {
		t.Fatalf("the heartbeat is told %q in %q, not the commit and the repository its worktree belongs to", told.Committed, told.Repo)
	}
	if _, err := commit(src); err == nil || err.(*rpc.Error).Data["gate"] != "folder" {
		t.Fatalf("a folder that is not the agent's session's was taken: %v", err)
	}
	if _, err := commitAs("ann", wt); err == nil || err.(*rpc.Error).Data["gate"] != "folder" {
		t.Fatalf("another agent told of bob's worktree: %v", err)
	}
	if _, err := r.local.Dispatch(rpc.Caller{Kind: "person", Key: "p1", Role: "owner"}, "hl", wt, "work.committed", map[string]any{"folder": wt}); err == nil {
		t.Fatal("a caller that is not an agent was taken")
	}
	r.Close() // whatever it started has ended
	if remoteSha(t, bare, "bob") != "" {
		t.Fatal("the commit was pushed to the remote")
	}
}

// What a session leaves in a repository with an origin is kept on a local rescue branch, never pushed, reported for the main computer
// to copy, and served until the main computer says it holds it.
func TestARescueOfARepositoryWithAnOriginStaysHereUntilTheMainComputerHoldsIt(t *testing.T) {
	r, wt, bare, _, _ := hookedWorktree(t)
	// What a session leaves is kept on a local rescue branch, never pushed, and reported as the session's last commit for the main
	// computer to copy.
	if err := os.WriteFile(filepath.Join(wt, "left.txt"), []byte("left\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := gitT(t, "--git-dir", bare, "for-each-ref", "refs/heads")
	where, err := r.rescueBranch("bob", "session-one", wt)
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
	r.rescue("bob", rescued)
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
	r.keepRescuesHeld([]any{map[string]any{"session": "session-one", "sha": branchSHA}})
	if left := r.rescuedNow(); len(left) != 0 {
		t.Fatalf("a rescue the main computer holds is still listed: %+v", left)
	}
	if _, err := os.Stat(RescuedFile(r.cfg.Home)); err == nil {
		t.Fatal("the rescue file stays with nothing in it")
	}
}

// A project with no remote: what its session left uncommitted is kept on a local rescue
// branch in the project, its own branch and worktree left as they were. With nothing uncommitted no branch is made, as its commits are
// on its branch here already, unless no branch holds them (a detached HEAD).
func TestAProjectWithNoRemoteKeepsItsRescueLocal(t *testing.T) {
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
	if where, err := r.rescueBranch("bob", "", wt); where != "" || err != nil {
		t.Fatalf("a worktree with nothing uncommitted was rescued: %q %v", where, err)
	}
	if err := os.WriteFile(filepath.Join(wt, "left.txt"), []byte("not committed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	observed := r.sessions["bob"]
	r.mu.Unlock()
	r.rescue("bob", observed)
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
	where, err := r.rescueBranch("bob", "", wt)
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
	runner.mu.Lock()
	kept := runner.sessions["bob"]
	kept.MemoryUnknown = true
	runner.sessions["bob"] = kept
	runner.mu.Unlock()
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
	runner.mu.Lock()
	unknown := runner.sessions["bob"].MemoryUnknown
	runner.mu.Unlock()
	if unknown {
		t.Fatal("launch did not clear unknown memory")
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
