package worktreepool

import (
	"fmt"
	"os"
	"time"

	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/scheduler/worktreelock"
	"github.com/handline/handline/go/scheduler/worktreesetup"
)

// Disk is the machine a project's folder is on: its git, the file facts the pool reads and the project's setup all run there. Local is
// this machine's; a runner's goes over its link (nodes.Runner).
type Disk interface {
	worktreelock.On
	// Path is whether p is there, whether it is a folder, and p with its links resolved as far as it exists; an error when the
	// machine did not answer.
	Path(p string) (PathInfo, error)
	MkdirAll(dir string) error
	// Node is the machine's node id, "" for this one: a project's setup is kept for its machine (worktreesetup.Key).
	Node() string
	Setup(repo, wt string, s worktreesetup.Setup, now time.Time, limit time.Duration) worktreesetup.Result
}

// Local is this machine.
type Local struct{}

func (Local) Git(dir string, limit time.Duration, args ...string) gitrun.Result {
	return gitrun.Local{}.Git(dir, limit, args...)
}

func (Local) Real(p string) string { return worktreelock.Real(p) }

func (Local) Running(pid int, started int64) bool { return worktreelock.Running(pid, started) }

func (Local) Path(p string) (PathInfo, error) {
	fi, err := os.Stat(p)
	return PathInfo{Exists: err == nil, Dir: err == nil && fi.IsDir(), Real: worktreelock.Real(p)}, nil
}

func (Local) MkdirAll(dir string) error { return os.MkdirAll(dir, 0o755) }

func (Local) Node() string { return "" }

func (Local) Setup(repo, wt string, s worktreesetup.Setup, now time.Time, limit time.Duration) worktreesetup.Result {
	return worktreesetup.Run(repo, wt, s, now, limit)
}

// PathInfo is what Disk.Path says of a path.
type PathInfo struct {
	Exists, Dir bool
	Real        string
}

// at is the pool's reads and writes of one project, on the machine it is on. failed keeps the first path read the machine did not
// answer: such a read says the path is there, so nothing is taken away or made over it, and the take or give back ends with it.
type at struct {
	d      Disk
	failed *error
}

func on(d Disk) at { return at{d, new(error)} }

func (w at) path(p string) PathInfo {
	info, err := w.d.Path(p)
	if err != nil {
		if *w.failed == nil {
			*w.failed = fmt.Errorf("the project's machine did not answer: %w", err)
		}
		return PathInfo{Exists: true, Dir: true, Real: p}
	}
	return info
}

// err is the first read of a path the machine did not answer, nil for none.
func (w at) err() error { return *w.failed }
