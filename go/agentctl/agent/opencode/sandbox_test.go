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
