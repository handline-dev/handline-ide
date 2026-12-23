package opencode

import (
	"strings"
	"testing"
)

func TestSandboxProfileQuotesPathsAndDeniesPorts(t *testing.T) {
	profile, err := SandboxProfile(SandboxPaths{
		Worktree: `/workspace/a"b`, GitDir: "/repo/git", Cache: "/cache/agent", Socket: "/run/daemon.sock",
		ReadDirs: []string{"/config/opencode"}, WriteDirs: []string{"/data/opencode"}, DenyPorts: []int{7443, 17443},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`(subpath "/workspace/a\"b")`, `(subpath "/data/opencode")`, `(remote ip "localhost:7443")`, `(remote ip "localhost:17443")`, `(path-literal "/run/daemon.sock")`} {
		if !strings.Contains(profile, want) {
			t.Fatalf("profile missing %s: %s", want, profile)
		}
	}
	if strings.Index(profile, `(allow network-outbound (remote ip "localhost:*"))`) > strings.Index(profile, `(deny network-outbound (remote ip "localhost:7443"))`) {
		t.Fatal("deny must follow loopback allowance")
	}
}

func TestSandboxProfileRejectsUnsafePaths(t *testing.T) {
	for _, path := range []string{"", "/", "relative"} {
		_, err := SandboxProfile(SandboxPaths{Worktree: path, GitDir: "/repo/git", Cache: "/cache", Socket: "/run/socket"})
		if err == nil {
			t.Fatalf("accepted worktree %q", path)
		}
	}
}

func TestSandboxProfileDeniesMachExceptUsersAndLaunchers(t *testing.T) {
	profile, err := SandboxProfile(SandboxPaths{Worktree: "/w", GitDir: "/g", Cache: "/c", Socket: "/s"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"(deny mach-lookup)", `(allow mach-lookup (global-name "com.apple.system.opendirectoryd.libinfo"))`,
		`(literal "/usr/bin/security")`, `(literal "/usr/bin/open")`, `(literal "/usr/bin/osascript")`, `(subpath "/Applications/Handline.app/Contents/MacOS")`} {
		if !strings.Contains(profile, want) {
			t.Fatalf("profile missing %s", want)
		}
	}
	if strings.Contains(profile, "securityd") || strings.Contains(profile, "SecurityServer") {
		t.Fatal("the Keychain service is named in the profile")
	}
}

func TestSandboxProfileDeniesGitMetadataOfWorktreeAndRepository(t *testing.T) {
	profile, err := SandboxProfile(SandboxPaths{Worktree: "/w", GitDir: "/r/.git/worktrees/w", CommonDir: "/r/.git", Cache: "/c", Socket: "/s"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`(literal "/w/.git")`, `(literal "/r/.git/worktrees/w/config.worktree")`, `(literal "/r/.git/worktrees/w/commondir")`, `(literal "/r/.git/worktrees/w/gitdir")`,
		`(subpath "/r/.git/worktrees/w/hooks")`, `(subpath "/r/.git/worktrees/w/info")`, `(literal "/r/.git/config")`, `(subpath "/r/.git/hooks")`, `(subpath "/r/.git/info")`,
		`(regex #"^/r/[.]git/worktrees/[^/]+/(gitdir$|`, `(regex #"^/r/[.]git/modules/.*/(config$|hooks(/.*)?$)")`} {
		if !strings.Contains(profile, want) {
			t.Fatalf("profile missing %s", want)
		}
	}
}
