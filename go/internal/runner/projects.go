package runner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/handline/handline/go/internal/workhook"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/protocol/rpc"
)

// protocols are the transports a runner's git may use (GIT_ALLOW_PROTOCOL): never ext::, which runs a command.
var protocols = []string{"https", "ssh", "git", "file"}

// HooksDir is the hooks folder of every linked worktree a session here opens in (docs/several-machines.md).
func HooksDir(home string) string { return workhook.HooksDir(home) }

// hookUp gives the worktree folder is in the runner's hooks, so each commit there is told to the main computer (committed).
func (r *Runner) hookUp(folder string) error {
	return workhook.HookUp(func(args ...string) (string, error) { return r.gitOut(args...) }, folder, HooksDir(r.cfg.Home))
}

// committed is work.committed on the local socket, from the post-commit hook: the commit of the calling agent's worktree is told to the
// main computer, which copies it over the direct machine link. Nothing is pushed to a remote. Only the
// folder the master opened that agent's session in is: no other folder, and no other agent's.
func (r *Runner) committed(c *rpc.Conn, p map[string]any) (any, error) {
	if c.Caller.Kind != "agent" {
		return nil, rpc.Refused("work.committed is an agent's own hook", "agent", "")
	}
	folder, _ := p["folder"].(string)
	r.mu.Lock()
	s, ok := r.sessions[c.Caller.Key]
	r.mu.Unlock()
	if !ok || s.Folder == "" || !sameFolder(folder, s.Folder) {
		return nil, rpc.Refused(folder+" is not the folder of "+c.Caller.Key+"'s session here", "folder", "")
	}
	commit := r.noteCommit(c.Caller.Key, s)
	r.waitCommitBeat(c.Caller.Key, commit, 3*time.Second)
	return map[string]any{"accepted": true}, nil
}

func (r *Runner) noteSavedCommits(sessions map[string]session) {
	for agent, session := range sessions {
		if session.Folder != "" {
			r.wg.Add(1)
			go func() { defer r.wg.Done(); r.noteCommit(agent, session) }()
		}
	}
}

// noteCommit keeps the commit agent's worktree is at and the repository folder it belongs to on its session, and has the heartbeat tell the
// main computer now: it copies the commits (workcopy). A worktree with no commit tells nothing.
func (r *Runner) noteCommit(agent string, expected session) uint64 {
	return r.noteCommitWith(agent, expected, r.gitOut)
}

func (r *Runner) noteCommitWith(agent string, expected session, git func(...string) (string, error)) uint64 {
	r.mu.Lock()
	s, ok := r.sessions[agent]
	if !ok || !s.same(expected) {
		r.mu.Unlock()
		return 0
	}
	r.commitRead++
	read := r.commitRead
	r.mu.Unlock()
	sha, err := git("-C", expected.Folder, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if err != nil || sha == "" {
		return 0
	}
	common, err := git("-C", expected.Folder, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil || common == "" {
		return 0
	}
	r.mu.Lock()
	var written uint64
	if s, ok := r.sessions[agent]; ok && s.same(expected) && read > s.commitRead {
		s.Committed, s.Repo = sha, filepath.Dir(common)
		s.commitRead = read
		r.sessions[agent] = s
		r.commitBeat++
		written = r.commitBeat
		if err := r.save(); err != nil {
			r.cfg.Log("runner: the commit of %s could not be kept: %v", agent, err)
		}
	}
	r.mu.Unlock()
	if written != 0 {
		r.beatSoon()
	}
	return written
}

// waitCommitBeat waits only for an answered heartbeat that began after this commit was kept.
func (r *Runner) waitCommitBeat(agent string, commit uint64, wait time.Duration) {
	if commit == 0 {
		return
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	for {
		r.mu.Lock()
		if r.link == nil {
			r.mu.Unlock()
			return
		}
		if r.beatKept >= commit {
			again := r.workAgain[agent]
			r.mu.Unlock()
			if !again {
				return
			}
			delay := time.NewTimer(200 * time.Millisecond)
			select {
			case <-delay.C:
			case <-r.stop:
				delay.Stop()
				return
			case <-timer.C:
				delay.Stop()
				return
			}
			r.mu.Lock()
			r.commitBeat++
			commit = r.commitBeat
			r.mu.Unlock()
			r.beatSoon()
			continue
		}
		if r.beatKeptCh == nil {
			r.beatKeptCh = make(chan struct{})
		}
		next := r.beatKeptCh
		r.mu.Unlock()
		select {
		case <-next:
		case <-r.stop:
			return
		case <-timer.C:
			return
		}
	}
}

func sameFolder(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	ra, erra := filepath.EvalSymlinks(a)
	rb, errb := filepath.EvalSymlinks(b)
	return erra == nil && errb == nil && ra == rb
}

// origin is the URL of folder's repo's origin, "" when it has none: a project needs no remote.
func (r *Runner) origin(folder string) string {
	url, err := r.gitOut("-C", folder, "remote", "get-url", "origin")
	if err != nil {
		return ""
	}
	return url
}

func (r *Runner) git(args ...string) error {
	if out, err := r.gitOut(args...); err != nil {
		return fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
	return nil
}

// gitTimeout bounds one git command the runner runs.
const gitTimeout = 10 * time.Minute

// gitOut runs git with no one at it, in C locale, until gitTimeout or the runner stops; out is what it said, trimmed.
func (r *Runner) gitOut(args ...string) (out string, err error) { return r.gitEnv(nil, args...) }

// gitEnv is gitOut with env added to git's environment; an error says what git said.
func (r *Runner) gitEnv(env []string, args ...string) (out string, err error) {
	out, err = r.gitIn(append(gitBase(), env...), args...)
	if err != nil && env != nil {
		err = fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, out)
	}
	return out, err
}

// gitBase is the environment the runner's git runs in: its own, with no one to prompt, in C locale.
func gitBase() []string {
	return append(os.Environ(), append(gitrun.NoPrompts(protocols), "LC_ALL=C")...)
}

// gitIn runs git in exactly environ, as gitOut does.
func (r *Runner) gitIn(environ []string, args ...string) (out string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	go func() {
		select {
		case <-r.stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	cmd := gitrun.Command(ctx, args...)
	cmd.Env = environ
	b, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(b)), err
}

func shellQuote(s string) string { return workhook.ShellQuote(s) }
