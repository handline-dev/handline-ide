package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/handline/handline/go/data/github"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/protocol/rpc"
)

// protocols are the transports a runner's git may use (GIT_ALLOW_PROTOCOL): never ext::, which runs a command.
var protocols = []string{"https", "ssh", "git", "file"}

// HooksDir is the hooks folder of every linked worktree a session here opens in (docs/several-machines.md).
func HooksDir(home string) string { return filepath.Join(home, "runner-hooks") }

// hookNames are the hooks the runner's folder holds: core.hooksPath takes the place of the project's own, so each runs the project's
// first. A hook git runs on every ref or index write is left out, as running it would cost each of those a shell.
var hookNames = []string{"applypatch-msg", "pre-applypatch", "post-applypatch", "pre-commit", "pre-merge-commit", "prepare-commit-msg",
	"commit-msg", "post-commit", "pre-rebase", "post-checkout", "post-merge", "pre-push", "post-rewrite", "pre-auto-gc",
	"push-to-checkout", "sendemail-validate"}

// hookScript runs the project's own hook of its name (its hooks folder read without the worktree's own config, which points here),
// and after a commit tells the runner, which pushes the branch. Telling never fails the commit.
const hookScript = `#!/bin/sh
name=$(basename "$0")
d=$(git config --local --get core.hooksPath || git config --global --get core.hooksPath || git config --system --get core.hooksPath)
case $d in
'') d="$(git rev-parse --git-common-dir)/hooks" ;;
"~/"*) d="$HOME/${d#"~/"}" ;;
/*) ;;
*) d="$(git rev-parse --show-toplevel)/$d" ;;
esac
rc=0
if [ -x "$d/$name" ] && ! [ "$d/$name" -ef "$0" ]; then
	"$d/$name" "$@"
	rc=$?
fi
if [ "$name" = post-commit ]; then
	%s hook git-commit </dev/null >/dev/null 2>&1
fi
exit $rc
`

// writeHooks writes the hooks folder, calling hl at hl; each hook is executable before it is in place.
func writeHooks(home, hl string) error {
	dir := HooksDir(home)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	script := []byte(fmt.Sprintf(hookScript, shellQuote(hl)))
	for _, name := range hookNames {
		tmp, err := os.CreateTemp(dir, "."+name+"-")
		if err != nil {
			return err
		}
		_, werr := tmp.Write(script)
		cerr := tmp.Close()
		if err := errors.Join(werr, cerr, os.Chmod(tmp.Name(), 0o755)); err != nil {
			os.Remove(tmp.Name())
			return err
		}
		if err := os.Rename(tmp.Name(), filepath.Join(dir, name)); err != nil {
			os.Remove(tmp.Name())
			return err
		}
	}
	return nil
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// hookUp gives the worktree folder is in the runner's hooks, so each commit there is pushed (committed): a linked worktree only, by its
// own config (extensions.worktreeConfig), never the project's main checkout, where a person's own commits are theirs to push. A folder
// that is no git checkout is left as it is.
func (r *Runner) hookUp(folder string) error {
	gitDir, err := r.gitOut("-C", folder, "rev-parse", "--path-format=absolute", "--git-dir")
	if err != nil {
		return nil
	}
	common, err := r.gitOut("-C", folder, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil || gitDir == common {
		return nil
	}
	if err := r.git("-C", folder, "config", "extensions.worktreeConfig", "true"); err != nil {
		return err
	}
	return r.git("-C", folder, "config", "--worktree", "core.hooksPath", HooksDir(r.cfg.Home))
}

// committed is runner.committed on the local socket, from the post-commit hook: the calling agent's worktree is pushed. Only the
// folder the master opened that agent's session in is: no other folder, and no other agent's.
func (r *Runner) committed(c *rpc.Conn, p map[string]any) (any, error) {
	if c.Caller.Kind != "agent" {
		return nil, rpc.Refused("runner.committed is an agent's own hook", "agent", "")
	}
	folder, _ := p["folder"].(string)
	r.mu.Lock()
	s, ok := r.sessions[c.Caller.Key]
	r.mu.Unlock()
	if !ok || s.Folder == "" || !sameFolder(folder, s.Folder) {
		return nil, rpc.Refused(folder+" is not the folder of "+c.Caller.Key+"'s session here", "folder", "")
	}
	r.push(s.Folder)
	return map[string]any{"accepted": true}, nil
}

func sameFolder(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	ra, erra := filepath.EvalSymlinks(a)
	rb, errb := filepath.EvalSymlinks(b)
	return erra == nil && errb == nil && ra == rb
}

// pushWait is the longest wait between two tries of a push the remote does not take now; pushGiveUp is how long a push is tried.
const (
	pushWait   = time.Minute
	pushGiveUp = 30 * time.Minute
)

// pusher is one worktree's pushes: one runs at a time, and a commit made while it runs makes it push again once it is done.
type pusher struct{ again bool }

// push pushes folder's branch to origin, at once or after the push running there: the newest commit, again after a wait that grows to
// pushWait while the remote fails, for up to pushGiveUp. The agent's own rewrite (an amend, a rebase) goes over what it pushed before,
// never over a branch someone else moved (--force-with-lease against the last one fetched or pushed); a rejection is not tried again.
// A commit on no branch (a rebase under way) is not pushed: the next commit on the branch is. A repo with no origin is never pushed.
// The push runs as the GitHub of the session working in folder (pushEnv): its branch waits in the worktree while its person has not
// connected GitHub here.
func (r *Runner) push(folder string) {
	r.mu.Lock()
	if r.stopped {
		r.mu.Unlock()
		return
	}
	if p := r.pushers[folder]; p != nil {
		p.again = true
		r.mu.Unlock()
		return
	}
	r.pushers[folder] = &pusher{}
	r.wg.Add(1)
	r.mu.Unlock()
	go func() {
		defer r.wg.Done()
		defer func() {
			r.mu.Lock()
			delete(r.pushers, folder)
			r.mu.Unlock()
		}()
		wait, end := time.Second, time.Now().Add(pushGiveUp)
		for {
			if r.git("-C", folder, "symbolic-ref", "-q", "HEAD") != nil || r.origin(folder) == "" {
				return
			}
			env, ok := r.pushEnv(r.githubOf(folder))
			if !ok {
				r.cfg.Log("runner: %s is not pushed, as the person its session works for has not connected GitHub here", folder)
				r.pushed(folder, github.NotConnectedLine)
				return
			}
			out, err := r.gitIn(env, "-C", folder, "push", "--porcelain", "--force-with-lease", "-u", "origin", "HEAD")
			switch {
			case err == nil:
				wait, end = time.Second, time.Now().Add(pushGiveUp)
				r.pushed(folder, "")
			case rejected(out):
				r.cfg.Log("runner: the push of %s was rejected, so it is left: %s", folder, out)
				r.pushed(folder, pushReason(out))
			case time.Now().After(end):
				r.cfg.Log("runner: the push of %s failed for %s, so it is left until the next commit: %v: %s", folder, pushGiveUp, err, out)
				r.pushed(folder, pushReason(out))
				return
			default:
				r.cfg.Log("runner: the push of %s failed, again in %s: %v: %s", folder, wait, err, out)
				select {
				case <-r.stop:
					return
				case <-time.After(wait):
				}
				wait = min(2*wait, pushWait)
				continue
			}
			r.mu.Lock()
			p := r.pushers[folder]
			again := p.again
			p.again = false
			r.mu.Unlock()
			if !again {
				return
			}
		}
	}()
}

// githubOf is the GitHub folder the launch of the session working in folder named (session.GitHub).
func (r *Runner) githubOf(folder string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range r.sessions {
		if s.Folder == folder {
			return s.GitHub
		}
	}
	return ""
}

// pushEnv is the environment a push of a session's work runs in, gh being the GitHub folder its launch named: as its person
// (github.PushSeat), false while they have not connected GitHub here, so it never goes up as this machine's own git; with none, this
// machine's own (gitBase).
func (r *Runner) pushEnv(gh string) ([]string, bool) {
	if gh == "" {
		return gitBase(), true
	}
	seat, ok := github.PushSeat(r.cfg.Home, gh)
	if !ok {
		return nil, false
	}
	return seat.Environ(gitBase()), true
}

// pushed keeps how the last push of folder's repo ended for the heartbeat: why it failed, or "" for a push that went through. A change
// is sent up at once.
func (r *Runner) pushed(folder, why string) {
	url := r.origin(folder)
	if url == "" {
		return
	}
	repo := repoName(url)
	r.mu.Lock()
	was := r.pushFail[repo]
	if why == "" {
		delete(r.pushFail, repo)
	} else {
		r.pushFail[repo] = why
	}
	r.mu.Unlock()
	if was != why {
		r.beatSoon()
	}
}

// origin is the URL of folder's repo's origin, "" when it has none: a project needs no remote.
func (r *Runner) origin(folder string) string {
	url, err := r.gitOut("-C", folder, "remote", "get-url", "origin")
	if err != nil {
		return ""
	}
	return url
}

// repoName is a remote's repo as a person names it: the last part of its path, without .git.
func repoName(url string) string {
	url = strings.TrimSuffix(strings.TrimRight(url, "/"), ".git")
	if i := strings.LastIndexAny(url, "/:"); i >= 0 {
		url = url[i+1:]
	}
	return url
}

// credentials is the user and password part of a URL, which a reason never carries up.
var credentials = regexp.MustCompile(`://[^/@\s]+@`)

// pushReason is git's one-line reason a push failed: a refused ref's (the "!" line's last field), else its last fatal or error line,
// else its last line.
func pushReason(out string) string {
	var why, last string
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(l)
		switch {
		case l == "":
			continue
		case strings.HasPrefix(l, "!\t"):
			f := strings.Split(l, "\t")
			return clip(credentials.ReplaceAllString(f[len(f)-1], "://"))
		case strings.HasPrefix(l, "fatal: "), strings.HasPrefix(l, "error: "):
			why = strings.SplitN(l, ": ", 2)[1]
		}
		last = l
	}
	if why == "" {
		why = last
	}
	if why == "" {
		why = "git push failed"
	}
	return clip(credentials.ReplaceAllString(why, "://"))
}

func clip(s string) string {
	if r := []rune(s); len(r) > 200 {
		return string(r[:200]) + "…"
	}
	return s
}

// rejected is whether git push --porcelain says the remote refused a ref ("!"): the branch moved there, or the remote forbids it.
func rejected(porcelain string) bool {
	for _, l := range strings.Split(porcelain, "\n") {
		if strings.HasPrefix(l, "!\t") {
			return true
		}
	}
	return false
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
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = environ
	b, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(b)), err
}
