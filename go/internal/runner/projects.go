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
	r.noteCommit(c.Caller.Key, s)
	return map[string]any{"accepted": true}, nil
}

// noteCommit keeps the commit agent's worktree is at and the repository folder it belongs to on its session, and has the heartbeat tell the
// main computer now: it copies the commits (workcopy). A worktree with no commit tells nothing.
func (r *Runner) noteCommit(agent string, expected session) {
	r.noteCommitWith(agent, expected, r.gitOut)
}

func (r *Runner) noteCommitWith(agent string, expected session, git func(...string) (string, error)) {
	r.mu.Lock()
	s, ok := r.sessions[agent]
	if !ok || !s.same(expected) {
		r.mu.Unlock()
		return
	}
	r.commitRead++
	read := r.commitRead
	start := s.Start // before HEAD is read: a token learned meanwhile is not this read's
	r.mu.Unlock()
	sha, err := git("-C", expected.Folder, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if err != nil || sha == "" {
		return
	}
	common, err := git("-C", expected.Folder, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil || common == "" {
		return
	}
	r.mu.Lock()
	written := false
	if s, ok := r.sessions[agent]; ok && s.same(expected) && read > s.commitRead {
		s.Committed, s.Repo, s.CommittedStart = sha, filepath.Dir(common), start
		s.commitRead = read
		r.sessions[agent] = s
		written = true
		if err := r.save(); err != nil {
			r.cfg.Log("runner: the commit of %s could not be kept: %v", agent, err)
		}
	}
	r.mu.Unlock()
	if written {
		r.beatSoon()
	}
}

// startLearnWait is how long a task start waits for the beat that tells its token: the start is made already, and a slow link must not
// run the agent's call out of its time.
const startLearnWait = 5 * time.Second

// learnStart sends a beat, whose answer names agent's new start, and waits for it a short while: learned before the agent goes on, its
// next commit is read under it. A later beat tells it otherwise.
func (r *Runner) learnStart(agent string) {
	r.mu.Lock()
	if r.stopped {
		r.mu.Unlock()
		return
	}
	r.wg.Add(1)
	r.mu.Unlock()
	done := make(chan struct{})
	go func() {
		defer r.wg.Done()
		defer close(done)
		if err := r.SendBeat(); err != nil {
			r.cfg.Log("runner: the task start of %s was not learned yet: %v", agent, err)
		}
	}()
	select {
	case <-done:
	case <-time.After(startLearnWait):
	}
}

// keepStarts keeps the task start tokens a heartbeat's answer told of, and reads the commit of each session whose token is new, so the
// next heartbeat reports it under that start.
func (r *Runner) keepStarts(raw any) {
	starts, _ := raw.(map[string]any)
	for agent, v := range starts {
		token, _ := v.(string)
		r.mu.Lock()
		s, ok := r.sessions[agent]
		learned := ok && token != "" && s.Start != token
		if learned {
			s.Start = token
			r.sessions[agent] = s
		}
		r.mu.Unlock()
		if learned && s.Folder != "" {
			r.noteCommit(agent, s) // saves the token with the commit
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
