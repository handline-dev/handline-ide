package runner

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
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
	r.push(s.Folder, s.as(), overOwn)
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

// pusher is one worktree's pushes, as whom its newest ran: one runs at a time, and a commit made while it runs makes it push again once
// it is done.
type pusher struct {
	again bool
	as    seatRef
	over  overwrite
}

// overwrite is what a push may replace on the remote, as git push's option.
type overwrite string

const (
	overOwn overwrite = "--force-with-lease"    // what the agent pushed before
	onTop   overwrite = "--no-force-with-lease" // nothing: the branch may have gone on elsewhere since
)

// seatRef is whose GitHub a session's work is pushed as: the GitHub folder its launch named (session.GitHub) and the person it works
// for (session.Person).
type seatRef struct{ dir, person string }

func (s session) as() seatRef { return seatRef{dir: s.GitHub, person: s.Person} }

// push pushes folder's branch to origin, at once or after the push running there: the newest commit, again after a wait that grows to
// pushWait while the remote fails, for up to pushGiveUp. The agent's own rewrite (an amend, a rebase) goes over what it pushed before,
// never over a branch someone else moved (--force-with-lease against the last one fetched or pushed); a rejection is not tried again.
// A commit on no branch (a rebase under way) is not pushed: the next commit on the branch is. A repo with no origin is never pushed.
// The push runs as the GitHub of as (pushEnv): its branch waits in the worktree while its person has not connected GitHub here.
func (r *Runner) push(folder string, as seatRef, over overwrite) {
	r.mu.Lock()
	if r.stopped {
		r.mu.Unlock()
		return
	}
	if p := r.pushers[folder]; p != nil {
		p.again, p.as, p.over = true, as, over
		r.mu.Unlock()
		return
	}
	r.pushers[folder] = &pusher{as: as, over: over}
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
			r.mu.Lock()
			as, over := r.pushers[folder].as, r.pushers[folder].over
			r.mu.Unlock()
			env, ran := r.pushEnv(as)
			if ran == asNoOne {
				r.cfg.Log("runner: %s is not pushed, as the person its session works for has not connected GitHub here", folder)
				r.pushFailed(folder, as, ran, github.NotConnectedLine)
				return
			}
			out, err := r.gitIn(env, "-C", folder, "push", "--porcelain", string(over), "-u", "origin", "HEAD")
			switch {
			case err == nil:
				wait, end = time.Second, time.Now().Add(pushGiveUp)
				r.pushWent(folder, as)
			case rejected(out):
				r.cfg.Log("runner: the push of %s was rejected, so it is left: %s", folder, out)
				r.pushFailed(folder, as, ran, out)
			case time.Now().After(end):
				r.cfg.Log("runner: the push of %s failed for %s, so it is left until the next commit: %v: %s", folder, pushGiveUp, err, out)
				r.pushFailed(folder, as, ran, out)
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

// ranAs is whose git a push runs as.
type ranAs int

const (
	asMachine ranAs = iota // this machine's own git
	asPerson               // the session's person, connected to GitHub here
	asNoOne                // no push is made: its person has not connected GitHub here
)

// pushEnv is the environment a push of as's work runs in: its person's (github.PushSeat) once they have connected GitHub here, after
// the launch too; else this machine's own (gitBase) when the launch named no GitHub folder, and asNoOne when it named one, so the work
// never goes up as this machine's own git.
func (r *Runner) pushEnv(as seatRef) ([]string, ranAs) {
	for _, dir := range []string{github.Dir(r.cfg.Home, as.person), as.dir} {
		if dir == "" {
			continue
		}
		if seat, ok := github.PushSeat(r.cfg.Home, dir); ok {
			return seat.Environ(gitBase()), asPerson
		}
	}
	if as.dir != "" {
		return nil, asNoOne
	}
	return gitBase(), asMachine
}

// pushFailure is a worktree's push that failed, until one of its repo goes through.
type pushFailure struct {
	PushFailure
	as seatRef
	at time.Time
}

// pushFailed keeps why the last push of folder, as's work run as ran, failed for the heartbeat, out being what git said. A change is
// sent up at once.
func (r *Runner) pushFailed(folder string, as seatRef, ran ranAs, out string) {
	url := r.origin(folder)
	if url == "" {
		return
	}
	f := pushFailure{PushFailure{Repo: repoName(url), Reason: pushReason(out), ConnectGitHub: r.connectClears(folder, as, ran, out)}, as, time.Now()}
	r.mu.Lock()
	was := r.pushFail[folder]
	r.pushFail[folder] = f
	r.mu.Unlock()
	if was.PushFailure != f.PushFailure {
		r.beatSoon()
	}
}

// pushWent forgets the failed pushes of folder's repo, as one of as's work to it went through: not those that wait for another person's
// GitHub, which are still to be made.
func (r *Runner) pushWent(folder string, as seatRef) {
	repo := repoName(r.origin(folder))
	r.mu.Lock()
	had := len(r.pushFail)
	maps.DeleteFunc(r.pushFail, func(at string, f pushFailure) bool {
		return at == folder || f.Repo == repo && (f.ConnectGitHub == "" || f.as == as)
	})
	went := len(r.pushFail) != had
	r.mu.Unlock()
	if went {
		r.beatSoon()
	}
}

// connectClears is the person whose GitHub, once connected here, a push of folder that failed with out would go through as: one not
// made as they had not connected it, or one GitHub refused this machine's ssh key for, where a connected seat reaches every remote it
// pushes to over https. "" when connecting changes nothing for it.
func (r *Runner) connectClears(folder string, as seatRef, ran ranAs, out string) string {
	if ran == asNoOne {
		return as.person
	}
	if ran == asPerson || as.person == "" || !strings.Contains(out, "Permission denied (publickey") {
		return ""
	}
	urls, err := r.gitIn(github.OverHTTPS(gitBase()), "-C", folder, "remote", "get-url", "--push", "--all", "origin")
	if err != nil {
		return ""
	}
	for _, url := range strings.Split(urls, "\n") {
		if !strings.HasPrefix(url, "https://github.com/") {
			return ""
		}
	}
	return as.person
}

// pushConnected pushes again each worktree whose push waited for a person's GitHub that is connected here now, its failure forgotten:
// one that fails again is kept anew. A worktree no session works in now is pushed only on top of what the remote has, and one whose
// session is not launched yet, or whose push is under way, is left for a later heartbeat.
func (r *Runner) pushConnected() {
	type retry struct {
		as   seatRef
		over overwrite
	}
	again := map[string]retry{}
	r.mu.Lock()
	open := map[string]session{}
	for _, s := range r.sessions {
		open[s.Folder] = s
	}
	for folder, f := range r.pushFail {
		if f.ConnectGitHub == "" || r.pushers[folder] != nil {
			continue
		}
		if _, ok := github.Connected(r.cfg.Home, f.ConnectGitHub); !ok {
			continue
		}
		to := retry{f.as, onTop}
		if s, ok := open[folder]; ok {
			if s.Agent == "" {
				continue
			}
			to = retry{s.as(), overOwn}
		}
		again[folder] = to
		delete(r.pushFail, folder)
	}
	r.mu.Unlock()
	for folder, to := range again {
		r.push(folder, to.as, to.over)
	}
}

// failedPushes is the failed push of each repo, by its name: the newest, one that a person's GitHub would clear before any other.
func (r *Runner) failedPushes() []PushFailure {
	r.mu.Lock()
	defer r.mu.Unlock()
	told := map[string]pushFailure{}
	for _, f := range r.pushFail {
		was, ok := told[f.Repo]
		waits, waited := f.ConnectGitHub != "", was.ConnectGitHub != ""
		if !ok || waits && !waited || waits == waited && f.at.After(was.at) {
			told[f.Repo] = f
		}
	}
	var out []PushFailure
	for _, repo := range slices.Sorted(maps.Keys(told)) {
		out = append(out, told[repo].PushFailure)
	}
	return out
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

// unread is git's last word when ssh gave it no repo: the cause is the line ssh or the remote said before it.
const unread = "fatal: Could not read from remote repository."

// pushReason is git's one-line reason a push failed: a refused ref's (the "!" line's last field), else its last fatal or error line,
// the line before it when that is unread, else its last line.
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
		case l == unread && last != "":
			return clip(credentials.ReplaceAllString(last, "://"))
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
