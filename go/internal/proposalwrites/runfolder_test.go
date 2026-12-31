package proposalwrites

import (
	"errors"
	"testing"

	"github.com/handline/handline/go/scheduler/worktreepool"
)

type pathsOnARunner struct {
	worktreepool.Disk
	dirs map[string]bool
	down bool
}

func (r pathsOnARunner) Path(p string) (worktreepool.PathInfo, error) {
	if r.down {
		return worktreepool.PathInfo{}, errors.New("no answer")
	}
	return worktreepool.PathInfo{Exists: r.dirs[p], Dir: r.dirs[p]}, nil
}

// A run's folder is looked at on the machine the agent runs on, not on this disk.
func TestARunsFolderIsLookedAtOnTheMachineTheAgentRunsOn(t *testing.T) {
	t.Parallel()
	here := t.TempDir()
	runner := pathsOnARunner{dirs: map[string]bool{"/only/on/runner": true}}
	e := &Env{Disk: func(agent string) (worktreepool.Disk, string) {
		switch agent {
		case "away":
			return runner, ""
		case "off":
			return nil, "its machine is offline"
		}
		return nil, ""
	}}
	for _, c := range []struct {
		agent, path string
		dir         bool
		why         string
	}{
		{"away", "/only/on/runner", true, ""},
		{"away", here, false, ""},
		{"off", here, false, "its machine is offline"},
		{"home", here, true, ""},
		{"home", "/only/on/runner", false, ""},
	} {
		if dir, why := e.isDir(c.agent, c.path); dir != c.dir || why != c.why {
			t.Errorf("%s %s: got %v %q, want %v %q", c.agent, c.path, dir, why, c.dir, c.why)
		}
	}
	runner.down = true
	e.Disk = func(string) (worktreepool.Disk, string) { return runner, "" }
	if _, why := e.isDir("away", "/only/on/runner"); why == "" {
		t.Error("a machine that did not answer is not a yes or a no")
	}
}
