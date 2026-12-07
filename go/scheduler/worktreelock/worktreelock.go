// Package worktreelock holds git's worktree lock on an agent's worktree while its session runs there, so nothing prunes or removes the
// worktree under it (`git worktree remove` and `prune` leave a locked one alone), and lets it go once that session's process is gone.
package worktreelock

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/peer"
)

var ours = regexp.MustCompile(`^handline: (\S+) runs here \(pid (\d+), started (\d+)\)$`)

// Running is whether process pid still runs and is the one that started at started (unix seconds): a pid given out again is another
// process, and its lock is a gone session's.
func Running(pid int, started int64) bool {
	t, ok := peer.Started(pid)
	return ok && t.Unix() == started
}

// holder is the session a lock reason of ours names: agent, pid, start; ok false for a lock that is not ours.
func holder(why string) (agent string, pid int, started int64, ok bool) {
	m := ours.FindStringSubmatch(why)
	if m == nil {
		return "", 0, 0, false
	}
	pid, _ = strconv.Atoi(m[2])
	started, _ = strconv.ParseInt(m[3], 10, 64)
	return m[1], pid, started, true
}

// On is the machine a repository is on: git there, a path's links resolved there, and whether a process there still runs.
type On interface {
	gitrun.Git
	// Real is p with its links resolved (macOS's /var is /private/var) as far as it exists: a worktree whose folder is gone still
	// compares equal to the path git lists for it.
	Real(p string) string
	Running(pid int, started int64) bool
}

// Here is this machine, with running for whether a process here still runs.
func Here(running func(int, int64) bool) On { return here{running} }

type here struct{ running func(int, int64) bool }

func (here) Git(dir string, limit time.Duration, args ...string) gitrun.Result {
	return gitrun.Local{}.Git(dir, limit, args...)
}
func (here) Real(p string) string                  { return Real(p) }
func (h here) Running(pid int, started int64) bool { return h.running(pid, started) }

// Real is p with its links resolved as far as it exists, on this machine.
func Real(p string) string {
	p = filepath.Clean(p)
	for cur, rest := p, ""; ; cur, rest = filepath.Dir(cur), filepath.Join(filepath.Base(cur), rest) {
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(real, rest)
		}
		if cur == filepath.Dir(cur) {
			return p
		}
	}
}

func reason(agent string, pid int, started int64) string {
	return fmt.Sprintf("handline: %s runs here (pid %d, started %d)", agent, pid, started)
}

// lockOf is the worktree dir is in: its top, whether it is a linked worktree (the main one cannot be locked, and a folder that is no
// checkout is none), and the lock reason it carries ("" with locked false for none).
func lockOf(on On, dir string) (top string, linked, locked bool, why string, err error) {
	r := run(on, dir, "rev-parse", "--show-toplevel")
	if r.RC != 0 {
		return "", false, false, "", nil
	}
	top = filepath.Clean(strings.TrimSpace(r.Stdout))
	linked, locked, why, err = entry(on, dir, top)
	return top, linked, locked, why, err
}

// entry is path's lock as repo lists its worktrees: read from the repository, so a worktree whose folder is gone still has one.
func entry(on On, repo, path string) (linked, locked bool, why string, err error) {
	list, err := listOf(on, repo)
	if err != nil {
		return false, false, "", err
	}
	for i, w := range list {
		if on.Real(w.path) == on.Real(path) {
			return i > 0, w.locked, w.why, nil
		}
	}
	return false, false, "", nil
}

// worktree is one entry of `git worktree list`: the main worktree first.
type worktree struct {
	path   string
	locked bool
	why    string
}

func listOf(on On, repo string) ([]worktree, error) {
	r := run(on, repo, "worktree", "list", "--porcelain")
	if r.RC != 0 {
		return nil, fmt.Errorf("git worktree list: %s", strings.TrimSpace(r.Stderr))
	}
	var out []worktree
	for _, e := range strings.Split(strings.TrimSpace(r.Stdout), "\n\n") {
		lines := strings.Split(e, "\n")
		w := worktree{}
		w.path, _ = strings.CutPrefix(lines[0], "worktree ")
		for _, l := range lines[1:] {
			if l == "locked" || strings.HasPrefix(l, "locked ") {
				w.locked, w.why = true, strings.TrimPrefix(strings.TrimPrefix(l, "locked"), " ")
			}
		}
		out = append(out, w)
	}
	return out, nil
}

// Hold locks the worktree dir is in for agent's session, process pid started at started. A lock another session still holds is left
// (and said); one a session that is gone left is taken over. The main worktree cannot be locked and is left as it is.
func Hold(dir, agent string, pid int, started int64, running func(int, int64) bool) error {
	on := here{running}
	top, linked, locked, why, err := lockOf(on, dir)
	if err != nil || !linked {
		return err
	}
	if locked {
		who, n, at, ok := holder(why)
		if !ok {
			return nil // a person's own lock: theirs to lift
		}
		if n != pid && running(n, at) {
			return fmt.Errorf("%s is locked for %s, which still runs (pid %d)", top, who, n)
		}
		if r := run(on, top, "worktree", "unlock", top); r.RC != 0 {
			return fmt.Errorf("git worktree unlock: %s", strings.TrimSpace(r.Stderr))
		}
	}
	if r := run(on, top, "worktree", "lock", "--reason", reason(agent, pid, started), top); r.RC != 0 {
		return fmt.Errorf("git worktree lock: %s", strings.TrimSpace(r.Stderr))
	}
	return nil
}

// Release unlocks repo's worktree at path on on, its folder there or gone, when its lock is a session's that is gone; any other lock is
// left. It says whether it unlocked.
func Release(on On, repo, path string) (bool, error) {
	linked, locked, why, err := entry(on, repo, path)
	if err != nil || !linked || !locked {
		return false, err
	}
	if _, n, at, ok := holder(why); !ok || on.Running(n, at) {
		return false, nil
	}
	if r := run(on, repo, "worktree", "unlock", path); r.RC != 0 {
		return false, fmt.Errorf("git worktree unlock: %s", strings.TrimSpace(r.Stderr))
	}
	return true, nil
}

// Held is the agent whose live session holds repo's worktree at path on on, "" for none.
func Held(on On, repo, path string) string {
	if _, locked, why, err := entry(on, repo, path); err == nil && locked {
		if agent, n, at, ok := holder(why); ok && on.Running(n, at) {
			return agent
		}
	}
	return ""
}

// Sweep lets go of every lock in repo's linked worktrees that a session that is gone left, from one listing, and answers every worktree
// listed, the main one too: a caller walking several folders of one repository lists it once.
func Sweep(on On, repo string) (listed []string) {
	list, err := listOf(on, repo)
	if err != nil {
		return nil
	}
	for i, w := range list {
		listed = append(listed, w.path)
		if i == 0 || !w.locked {
			continue
		}
		if _, n, at, ok := holder(w.why); ok && !on.Running(n, at) {
			_, _ = Release(on, repo, w.path) // read again first: a launch may have taken it over since; one that fails is tried next sweep
		}
	}
	return listed
}

// gitLimit is how long one git call here may take.
const gitLimit = 15 * time.Second

func run(on On, dir string, args ...string) gitrun.Result { return on.Git(dir, gitLimit, args...) }
