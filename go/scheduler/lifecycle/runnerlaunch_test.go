package lifecycle

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/gitrun"
)

func TestRunnerLaunchUsesItsOwnCLIAndCodexVersion(t *testing.T) {
	const sandboxEnabled = true
	const resuming = false
	rig := newLaunchRig(t)
	teamtest.Set(t, rig.l.Home, "ann", "vendor", codex.Vendor, "sandbox", sandboxEnabled)
	site := rig.site()
	site.Node, site.NodeName = "box", "Build Mac"
	site.Cwd = t.TempDir()
	runnerPath := filepath.Join(t.TempDir(), "runner-bin", "codex")
	for _, check := range []struct {
		name, masterVersion, runnerVersion string
		runnerReports                      bool
		profile                            bool
	}{
		{name: "new runner", masterVersion: "0.157.0", runnerVersion: "0.179.0", runnerReports: true, profile: true},
		{name: "old CLI on runner", masterVersion: "0.179.0", runnerVersion: "0.157.0", runnerReports: true},
		{name: "unknown runner version", masterVersion: "0.179.0", runnerReports: true},
		{name: "older runner daemon", masterVersion: "0.179.0", profile: true},
	} {
		t.Run(check.name, func(t *testing.T) {
			site.Binary = filepath.Join(t.TempDir(), "codex")
			script := "#!/bin/sh\necho 'codex-cli " + check.masterVersion + "'\n"
			if err := os.WriteFile(site.Binary, []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			wantPath := site.Binary
			site.RunnerCLIs = nil
			if check.runnerReports {
				site.RunnerCLIs = map[string]RunnerCLI{codex.Vendor: {Path: runnerPath, Version: check.runnerVersion}}
				wantPath = runnerPath
			}
			argv, _, err := rig.l.launchArgs(site, machine{}, rolloutDriver{}, "ann", nil, resuming)
			if err != nil {
				t.Fatal(err)
			}
			if argv[0] != wantPath || slices.Contains(argv, `default_permissions="handline"`) != check.profile ||
				slices.Contains(argv, "workspace-write") == check.profile {
				t.Fatalf("path or sandbox for %s: %q", check.name, argv)
			}
		})
	}
	claudePath := filepath.Join(filepath.Dir(runnerPath), "claude")
	site.RunnerCLIs = map[string]RunnerCLI{"claude": {Path: claudePath}}
	argv, _, err := rig.l.launchArgs(site, machine{}, fakeDriver{vendor: "claude"}, "ann", nil, resuming)
	if err != nil || len(argv) == 0 || argv[0] != claudePath {
		t.Fatalf("Claude path: %q, %v", argv, err)
	}
	if _, _, err := rig.l.launchArgs(site, machine{}, rolloutDriver{}, "ann", nil, resuming); err == nil ||
		!strings.Contains(err.Error(), "codex") || !strings.Contains(err.Error(), site.NodeName) {
		t.Fatalf("missing CLI: %v", err)
	}
}

func TestRunnerLaunchUsesItsLinkedWorktreeGitDir(t *testing.T) {
	const resuming = false
	const sandboxEnabled = true
	const originHeadNamed = true
	rig := newLaunchRig(t)
	teamtest.Set(t, rig.l.Home, "ann", "vendor", codex.Vendor, "sandbox", sandboxEnabled)
	repo := cloneOf(t, originHeadNamed, "main")
	linked := filepath.Join(filepath.Dir(repo), "linked")
	if result := gitrun.Run(repo, "worktree", "add", "-q", "-b", "feature", linked); result.RC != 0 {
		t.Fatalf("git worktree add: %+v", result)
	}
	machineGit := &runnerLaunchGit{worktree: linked}
	site := rig.site()
	site.Node, site.Cwd = "box", filepath.Join(t.TempDir(), "runner-only")
	site.RunnerCLIs = map[string]RunnerCLI{codex.Vendor: {Path: "/runner/bin/codex", Version: "0.179.0"}}
	defer gitrun.Place(func(dir string) (gitrun.Machine, error) {
		if dir == site.Cwd {
			return machineGit, nil
		}
		return nil, nil
	})()
	argv, confined, err := rig.l.launchArgs(site, machine{}, rolloutDriver{}, "ann", nil, resuming)
	if err != nil {
		t.Fatal(err)
	}
	roots := strings.Split(strings.TrimSpace(gitrun.Run(linked, "rev-parse", "--path-format=absolute", "--git-common-dir", "--git-dir").Stdout), "\n")
	added := slices.Index(argv, roots[1])
	if added < 1 || argv[added-1] != "--add-dir" || !slices.Contains(confined.NoWrite, filepath.Join(roots[0], "refs", "heads", "main")) {
		t.Fatalf("linked worktree git directory or main ref missing: %q", argv)
	}
	if machineGit.dirQueries != 1 {
		t.Fatalf("asked the runner for git directories %d times", machineGit.dirQueries)
	}
}

type runnerLaunchGit struct {
	gitrun.Local
	worktree   string
	dirQueries int
}

func (runner *runnerLaunchGit) Git(_ string, limit time.Duration, args ...string) gitrun.Result {
	if slices.Contains(args, "--git-common-dir") || slices.Contains(args, "--git-dir") {
		runner.dirQueries++
	}
	return runner.Local.Git(runner.worktree, limit, args...)
}
