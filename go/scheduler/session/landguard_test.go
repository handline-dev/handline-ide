package session

import (
	"strings"
	"testing"
)

func TestLandGuardHoldsPushesToTheDefaultBranch(t *testing.T) {
	git := func(dir string, args ...string) string {
		switch strings.Join(args, " ") {
		case "symbolic-ref -q refs/remotes/origin/HEAD":
			return "refs/remotes/origin/main\n"
		case "rev-parse -q --verify refs/remotes/origin/main^{commit}":
			return "sha\n"
		case "rev-parse --abbrev-ref HEAD":
			if dir == "/on-main" {
				return "main\n"
			}
			return "feature\n"
		}
		return ""
	}
	var ran []string
	check := func(dir, command, _ string) (string, bool) {
		ran = append(ran, dir+": "+command)
		return "line\nFAIL it", command != "false"
	}
	by := Land{By: "a8"}
	both := Land{By: "a8", Check: "make check"}
	for _, c := range []struct {
		name, agent, cwd, command string
		rules                     Land
		deny                      string
	}{
		{"nobody's rule", "a1", "/r", "git push origin HEAD:main", Land{}, ""},
		{"another agent to main", "a1", "/r", "git push origin HEAD:main", by, "only a8 pushes to main"},
		{"the named agent", "a8", "/r", "git push origin HEAD:main", by, ""},
		{"a feature branch", "a1", "/r", "git push -u origin feature", by, ""},
		{"a forced refspec", "a1", "/r", "git push --force origin +HEAD:refs/heads/main", by, "only a8"},
		{"a bare push on main", "a1", "/on-main", "git push", by, "only a8"},
		{"a bare push on a feature", "a1", "/r", "git push origin", by, ""},
		{"a delete is not landing", "a1", "/r", "git push origin --delete main", by, ""},
		{"all branches", "a1", "/r", "git push --all", by, "only a8"},
		{"after a cd", "a1", "/r", "cd /on-main && git push", by, "only a8"},
		{"git -C", "a1", "/r", "git -C /on-main push origin", by, "only a8"},
		{"in a chain", "a1", "/r", "echo go; git push origin main && echo done", by, "only a8"},
		{"not a push", "a1", "/r", "git log main", by, ""},
		{"the check passes", "a8", "/r", "git push origin main", both, ""},
	} {
		if got := LandGuard("Bash", map[string]any{"command": c.command}, c.agent, c.cwd, c.rules, git, check); (c.deny == "") != (got == "") || !strings.Contains(got, c.deny) {
			t.Errorf("%s: %q", c.name, got)
		}
	}
	if LandGuard("Write", map[string]any{"command": "git push origin main"}, "a1", "/r", by, git, check) != "" {
		t.Error("only Bash pushes")
	}
	got := LandGuard("Bash", map[string]any{"command": "git push origin main"}, "a8", "/repo", Land{Check: "false"}, git, check)
	if !strings.Contains(got, "land_check `false` failed") || !strings.Contains(got, "FAIL it") || ran[len(ran)-1] != "/repo: false" {
		t.Errorf("a failing check: %q, ran %v", got, ran)
	}
}

func TestLandGuardReadsQuotedRefsAndWrappedPushes(t *testing.T) {
	git := func(dir string, args ...string) string {
		switch strings.Join(args, " ") {
		case "symbolic-ref -q refs/remotes/origin/HEAD":
			return "refs/remotes/origin/main\n"
		case "rev-parse -q --verify refs/remotes/origin/main^{commit}":
			return "sha\n"
		}
		return ""
	}
	n := 0
	check := func(string, string, string) (string, bool) { n++; return "", true }
	by := Land{By: "a8", Check: "c"}
	for command, deny := range map[string]bool{
		`git push origin 'main'`: true, `FOO=1 git push origin main`: true, `env git push origin main`: true,
		`git push --dry-run origin main`: false, `git push origin :main`: false,
	} {
		if got := LandGuard("Bash", map[string]any{"command": command}, "a1", "/r", by, git, check); (got != "") != deny {
			t.Errorf("%s: %q", command, got)
		}
	}
	LandGuard("Bash", map[string]any{"command": "git push origin main && git push origin main"}, "a8", "/r", by, git, check)
	if n != 1 {
		t.Errorf("the check ran %d times for one command", n)
	}
}

func TestLandCheckIsToldTheCommitThePushSends(t *testing.T) {
	git := func(dir string, args ...string) string {
		switch a := strings.Join(args, " "); {
		case a == "symbolic-ref -q refs/remotes/origin/HEAD":
			return "refs/remotes/origin/main\n"
		case a == "rev-parse --abbrev-ref HEAD":
			return "main\n"
		case strings.HasPrefix(a, "rev-parse --verify --quiet --end-of-options "):
			return "sha-" + strings.TrimSuffix(args[len(args)-1], "^{commit}") + "\n"
		}
		return ""
	}
	var tips []string
	check := func(_, _, tip string) (string, bool) { tips = append(tips, tip); return "", true }
	for _, command := range []string{"git push origin ui:main", "git push origin +abc123:refs/heads/main", "git push", "git push origin main"} {
		LandGuard("Bash", map[string]any{"command": command}, "a8", "/r", Land{Check: "c"}, git, check)
	}
	if want := []string{"sha-ui", "sha-abc123", "sha-HEAD", "sha-main"}; strings.Join(tips, " ") != strings.Join(want, " ") {
		t.Fatalf("the check was told %v, want %v", tips, want)
	}
}

func TestAPushWhoseCommitCannotBeToldTellsTheCheckSo(t *testing.T) {
	git := func(_ string, args ...string) string {
		switch strings.Join(args, " ") {
		case "symbolic-ref -q refs/remotes/origin/HEAD":
			return "refs/remotes/origin/main\n"
		case "rev-parse -q --verify refs/remotes/origin/main^{commit}":
			return "sha\n"
		}
		return ""
	}
	var tip string
	check := func(_, _, t string) (string, bool) { tip = t; return "", true }
	LandGuard("Bash", map[string]any{"command": `git push origin "$SHA":main`}, "a8", "/r", Land{Check: "c"}, git, check)
	if tip != PushTipUnknown {
		t.Fatalf("the check was told %q, want %q", tip, PushTipUnknown)
	}
}

// Where land_by names two agents, each lands the repository of its own folder: a push in another repository is refused and names the
// right lander; a repository none of them holds is open to both.
func TestLandGuardLetsEachLanderPushItsOwnRepository(t *testing.T) {
	git := func(dir string, args ...string) string {
		switch strings.Join(args, " ") {
		case "symbolic-ref -q refs/remotes/origin/HEAD":
			return "refs/remotes/origin/main\n"
		case "rev-parse -q --verify refs/remotes/origin/main^{commit}":
			return "sha\n"
		case "rev-parse --path-format=absolute --git-common-dir":
			return strings.TrimSuffix(dir, "/wt") + "/.git\n"
		case "rev-parse --verify --quiet --end-of-options HEAD^{commit}":
			return "tip\n"
		}
		return ""
	}
	rules := Land{By: "a1,a2", Folders: map[string]string{"a1": "/app", "a2": "/server"}}
	for _, c := range []struct{ name, agent, cwd, deny string }{
		{"the app's lander in the app", "a1", "/app", ""},
		{"the app's lander in a worktree of the app", "a1", "/app/wt", ""},
		{"the server's lander in the server", "a2", "/server", ""},
		{"the app's lander in the server", "a1", "/server", "only a2 pushes"},
		{"the server's lander in the app", "a2", "/app", "only a1 pushes"},
		{"another agent in the server", "a3", "/server", "only a2 pushes"},
		{"either lander in a repository neither holds", "a2", "/other", ""},
		{"another agent in a repository neither holds", "a3", "/other", "only a1 or a2 pushes"},
	} {
		got := LandGuard("Bash", map[string]any{"command": "git push origin HEAD:main"}, c.agent, c.cwd, rules, git, nil)
		if (c.deny == "") != (got == "") || !strings.Contains(got, c.deny) {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}
