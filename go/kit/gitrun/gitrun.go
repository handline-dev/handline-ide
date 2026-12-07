// Package gitrun runs git and hands back what it said, the same way for every caller.
package gitrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

// IntegrationBranch is the default branch of a repository made here, and the guess for one that names none. The branch a repository's
// work is branched from and merged into is asked of it: DefaultBranch.
const IntegrationBranch = "main"

// Result is what git said, untouched. RC is -1 when git could not be run at all (missing, or past the timeout) and Stderr says why.
type Result struct {
	RC             int
	Stdout, Stderr string
}

// runLimit is how long a git read may take.
const runLimit = 15 * time.Second

// Run runs git in cwd with a 15 second limit, on the machine cwd is on (Place).
func Run(cwd string, args ...string) Result { return RunTimeout(cwd, runLimit, args...) }

// Git runs git in a folder of one machine: Local is this one's, a runner's goes over its link.
type Git interface {
	Git(dir string, limit time.Duration, args ...string) Result
}

// Local runs git here.
type Local struct{}

func (Local) Git(dir string, limit time.Duration, args ...string) Result {
	return runHere(dir, limit, args...)
}

// RunTimeout is Run with its own limit. On a machine that cannot be reached now, RC is -1 and Stderr says why.
func RunTimeout(cwd string, limit time.Duration, args ...string) Result {
	m, err := On(cwd)
	switch {
	case err != nil:
		return Result{-1, "", err.Error()}
	case m != nil:
		return m.Git(cwd, limit, args...)
	}
	return runHere(cwd, limit, args...)
}

func runHere(cwd string, limit time.Duration, args ...string) Result {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = cwd
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return Result{0, out.String(), errb.String()}
	case errors.As(err, &exit) && ctx.Err() == nil:
		return Result{exit.ExitCode(), out.String(), errb.String()}
	case ctx.Err() != nil:
		return Result{-1, "", "git timed out"}
	}
	return Result{-1, "", err.Error()}
}

// NoPrompts is the environment of a git run with no one at it: neither git nor ssh asks for anything, so what needs a password or a
// new host key fails at once; and git uses no transport but protocols, the submodules' and redirects' too.
func NoPrompts(protocols []string) []string {
	env := []string{"GIT_ALLOW_PROTOCOL=" + strings.Join(protocols, ":"), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never", "GIT_ASKPASS=", "SSH_ASKPASS="}
	if os.Getenv("GIT_SSH_COMMAND") == "" && Run("", "config", "--get", "core.sshCommand").RC != 0 {
		env = append(env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
	}
	return env
}

// PlainBranch is whether b can be a branch's name as git itself would take one (check-ref-format). Only such a name is a default
// branch: the answer is handed to git as an argument and joined into a path under refs/heads, and both places it is read from, a ref
// file and the main worktree's HEAD, can be written by hand with a name that starts like an option ("-d") or climbs out of the folder.
func PlainBranch(b string) bool {
	if b == "" || b[0] == '-' || b[0] == '.' || b[0] == '/' || strings.HasSuffix(b, "/") || strings.HasSuffix(b, ".") || strings.HasSuffix(b, ".lock") {
		return false
	}
	for _, bad := range []string{"..", "//", "/.", "@{"} {
		if strings.Contains(b, bad) {
			return false
		}
	}
	return !strings.ContainsFunc(b, func(r rune) bool { return r <= ' ' || r == 0x7f || strings.ContainsRune(`~^:?*[\`, r) })
}

// DefaultBranch is the branch the repository at repo merges into: origin's HEAD when it names a branch origin has, else main or master
// when it has one, else the branch its main worktree has checked out, else IntegrationBranch. repo may be any of its worktrees. The
// answer is always a plain branch name (PlainBranch): a name that is not is passed over.
func DefaultBranch(repo string) string { return DefaultBranchOn(placed{}, repo) }

// DefaultBranchOn is DefaultBranch of the repository at repo on g's machine.
func DefaultBranchOn(g Git, repo string) string {
	run := func(args ...string) Result { return g.Git(repo, runLimit, args...) }
	if b := originHead(run); b != "" {
		return b
	}
	for _, b := range []string{IntegrationBranch, "master"} {
		for _, ref := range []string{"refs/heads/", "refs/remotes/origin/"} {
			if run("rev-parse", "-q", "--verify", ref+b).RC == 0 {
				return b
			}
		}
	}
	// the main worktree is listed first; a linked worktree's own HEAD is the work, not what it merges into
	if r := run("worktree", "list", "--porcelain"); r.RC == 0 {
		first, _, _ := strings.Cut(r.Stdout, "\n\n")
		for _, l := range strings.Split(first, "\n") {
			if b, ok := strings.CutPrefix(l, "branch refs/heads/"); ok && PlainBranch(b) {
				return b
			}
		}
	}
	return IntegrationBranch
}

// originHead is the branch origin/HEAD names, "" when it names none, or one origin no longer has: the remote dropped or renamed it and a
// prune took its ref, while git keeps the name.
func originHead(run func(args ...string) Result) string {
	r := run("symbolic-ref", "-q", "refs/remotes/origin/HEAD")
	b, ok := strings.CutPrefix(strings.TrimSpace(r.Stdout), "refs/remotes/origin/")
	if r.RC != 0 || !ok || !PlainBranch(b) || run("rev-parse", "-q", "--verify", "refs/remotes/origin/"+b+"^{commit}").RC != 0 {
		return ""
	}
	return b
}

// NameOriginHead gives origin/HEAD a branch when it names none that origin has: the repository's default branch (DefaultBranch), which
// a session then reads from it as the branch work merges into. One that names a branch of origin is left as it is, whichever branch
// that is: it is the remote's own word, or the person's. True when it was set; false when it was left, or origin has no such branch.
// The name given to git is a plain branch name and origin is checked to have it, so git reads it as a branch and never as one of
// set-head's options, which ask the remote or delete origin/HEAD.
func NameOriginHead(cwd string) bool {
	if originHead(func(args ...string) Result { return Run(cwd, args...) }) != "" {
		return false
	}
	b := DefaultBranch(cwd)
	if !PlainBranch(b) || Run(cwd, "rev-parse", "-q", "--verify", "refs/remotes/origin/"+b+"^{commit}").RC != 0 {
		return false
	}
	return Run(cwd, "remote", "set-head", "origin", b).RC == 0
}

// Base is where a repository's landed work is. Branch is its default branch, and Refs are the refs of it the repository has: origin's
// copy first ("origin/<branch>"), then the local branch. What has landed is what the first of them reaches (Ref): origin's copy when
// the clone has one, since a push moves it and nothing but a fetch into it moves the clone's own branch, so a commit on the local
// branch alone has not landed; else the local branch, as in a repository with no remote.
type Base struct {
	Branch string
	Refs   []string
}

// BaseOf is the Base of the repository at repo, which may be any of its worktrees.
func BaseOf(repo string) Base {
	b := Base{Branch: DefaultBranch(repo)}
	for _, ref := range []string{"origin/" + b.Branch, b.Branch} {
		if Run(repo, "rev-parse", "--verify", "--quiet", b.full(ref)+"^{commit}").RC == 0 {
			b.Refs = append(b.Refs, ref)
		}
	}
	return b
}

// full is one of Refs by its whole name, which no tag or other ref of the same short name can stand in for.
func (b Base) full(ref string) string {
	if ref == b.Branch {
		return "refs/heads/" + ref
	}
	return "refs/remotes/" + ref
}

// Ref is the ref landed work is measured against: origin's copy of the default branch, else the local one; "" when there is neither.
func (b Base) Ref() string {
	if len(b.Refs) == 0 {
		return ""
	}
	return b.Refs[0]
}

// Reaches is whether rev has landed: Ref has it as an ancestor, or is it. why is what git said when it does not and git said
// anything; a rev that is simply not merged leaves it "".
func (b Base) Reaches(repo, rev string) (ok bool, why string) {
	if len(b.Refs) == 0 {
		return false, "this repo has no " + b.Branch + " branch"
	}
	r := Run(repo, "merge-base", "--is-ancestor", rev, b.full(b.Refs[0]))
	if r.RC == 0 {
		return true, ""
	}
	return false, strings.TrimSpace(r.Stderr + r.Stdout)
}

// NotIn are the commits of tip that have not landed, as the revisions to hand git log or rev-list: tip, less what Ref has. ok is
// false when the base has no ref, and so nothing to measure tip against.
func (b Base) NotIn(tip string) (revs []string, ok bool) {
	if len(b.Refs) == 0 {
		return nil, false
	}
	return []string{tip, "--not", b.full(b.Refs[0])}, true
}

// HasOrigin is whether the repository at repo names a remote origin: only then can a commit have landed there and not be known here
// yet. Nothing in this package fetches: origin's copy of a branch is as the clone last heard it, from its own fetch or push.
func HasOrigin(repo string) bool {
	return Run(repo, "config", "--get", "remote.origin.url").RC == 0
}

// NamedTasks are the tasks subject's last parenthesis names, as Names reads them.
func NamedTasks(subject string) []int64 {
	open := strings.LastIndex(subject, "(")
	end := strings.Index(subject[max(open, 0):], ")")
	if open < 0 || end < 0 {
		return nil
	}
	var out []int64
	for _, part := range strings.Split(subject[open+1:open+end], ",") {
		digits, ok := strings.CutPrefix(strings.TrimSpace(part), "T")
		if !ok || digits == "" || strings.Trim(digits, "0123456789") != "" {
			continue
		}
		if n, err := strconv.ParseInt(digits, 10, 64); err == nil && n > 0 {
			out = append(out, n)
		}
	}
	return out
}

// Names is whether subject's last parenthesis names task tid as a whole token: "(T9201)" or "(T9139, T9140)".
func Names(subject string, tid int64) bool {
	open := strings.LastIndex(subject, "(")
	if open < 0 {
		return false
	}
	end := strings.Index(subject[open:], ")")
	if end < 0 {
		return false
	}
	want := "T" + strconv.FormatInt(tid, 10)
	for _, part := range strings.Split(subject[open+1:open+end], ",") {
		if strings.TrimSpace(part) == want {
			return true
		}
	}
	return false
}

// TaskFile is one file the commits naming a task changed, and whether each of them that touched it deleted it.
type TaskFile struct {
	Path    string
	Deleted bool
}

// FilesNamed are the text files called name anywhere in commit rev of repo, by path, read in one git call; none is an empty map.
func FilesNamed(repo, rev, name string) (map[string]string, error) {
	r := Run(repo, "--no-optional-locks", "-c", "core.quotePath=false", "grep", "-z", "--full-name", "--no-line-number", "--no-column", "-I", "-e", "", rev, "--",
		name, ":(glob)**/"+name)
	out := map[string]string{}
	switch r.RC {
	case 1: // no such file
		return out, nil
	case 0:
	default:
		return nil, fmt.Errorf("git grep in %s: %s", repo, strings.TrimSpace(r.Stderr))
	}
	for _, l := range strings.SplitAfter(r.Stdout, "\n") {
		where, line, ok := strings.Cut(l, "\x00")
		if !ok {
			continue
		}
		p := strings.TrimPrefix(where, rev+":")
		out[p] += line
	}
	return out, nil
}

// TaskFiles are the files changed by repo's commits that name task tid (Names), landed on its default branch or on any local branch,
// sorted by path.
func TaskFiles(repo string, tid int64) ([]TaskFile, error) {
	revs := []string{"--branches"}
	if b := BaseOf(repo); b.Ref() != "" && b.Ref() != b.Branch {
		revs = append(revs, b.Ref())
	}
	r := RunTimeout(repo, 20*time.Second, append([]string{"--no-optional-locks", "-c", "core.quotePath=false", "log", "--no-merges", "-F", "--grep=T" + strconv.FormatInt(tid, 10),
		"--format=%x1e%s", "--name-status", "--no-renames"}, revs...)...)
	if r.RC != 0 {
		return nil, fmt.Errorf("git log in %s: %s", repo, strings.TrimSpace(r.Stderr))
	}
	deleted := map[string]bool{}
	for _, c := range strings.Split(r.Stdout, "\x1e")[1:] {
		subject, files, _ := strings.Cut(c, "\n")
		if !Names(subject, tid) {
			continue
		}
		for _, l := range strings.Split(files, "\n") {
			status, p, ok := strings.Cut(l, "\t")
			if !ok {
				continue
			}
			d, seen := deleted[p]
			deleted[p] = (d || !seen) && status == "D"
		}
	}
	out := make([]TaskFile, 0, len(deleted))
	for p, d := range deleted {
		out = append(out, TaskFile{p, d})
	}
	slices.SortFunc(out, func(a, b TaskFile) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}
