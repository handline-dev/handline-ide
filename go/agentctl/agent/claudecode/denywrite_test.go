package claudecode

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/handline/handline/go/agentctl/agent"
)

// DenyWrite's folders join NoWrite's files in the sandbox's denyWrite, and add no Edit rule.
func TestDenyWriteJoinsTheSandboxsDenyWrite(t *testing.T) {
	argv := (Driver{}).LaunchArgv("/bin/claude", agent.LaunchArgs{Effort: "high", Disallowed: "Task", NoWrite: []string{"/r/.git/refs/heads/main"},
		DenyWrite: []string{"/h/github/p3"}})
	i := slices.Index(argv, "--settings")
	if i < 0 {
		t.Fatalf("no settings: %q", argv)
	}
	var s struct {
		Sandbox     struct{ Filesystem struct{ DenyWrite []string } }
		Permissions struct{ Deny []string }
	}
	if err := json.Unmarshal([]byte(argv[i+1]), &s); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(s.Sandbox.Filesystem.DenyWrite, []string{"/r/.git/refs/heads/main", "/h/github/p3"}) {
		t.Fatalf("denyWrite %v", s.Sandbox.Filesystem.DenyWrite)
	}
	if slices.ContainsFunc(s.Permissions.Deny, func(r string) bool { return r == "Edit(//h/github/p3)" }) {
		t.Fatalf("an Edit rule for a folder: %v", s.Permissions.Deny)
	}
}

// NoWriteDirs' folders are denied to commands, in the sandbox's denyWrite after the files, and to the file tools, by an Edit rule for
// all under each.
func TestNoWriteDirsAreDeniedToCommandsAndFileTools(t *testing.T) {
	argv := (Driver{}).LaunchArgv("/bin/claude", agent.LaunchArgs{Effort: "high", Disallowed: "Task", NoWrite: []string{"/r/.git/config"},
		NoWriteDirs: []string{"/r/.git/hooks", "/h/network/"}, DenyWrite: []string{"/h/github/p3"}})
	i := slices.Index(argv, "--settings")
	if i < 0 {
		t.Fatalf("no settings: %q", argv)
	}
	var s struct {
		Sandbox     struct{ Filesystem struct{ DenyWrite []string } }
		Permissions struct{ Deny []string }
	}
	if err := json.Unmarshal([]byte(argv[i+1]), &s); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(s.Sandbox.Filesystem.DenyWrite, []string{"/r/.git/config", "/r/.git/hooks", "/h/network/", "/h/github/p3"}) {
		t.Fatalf("denyWrite %v", s.Sandbox.Filesystem.DenyWrite)
	}
	if !slices.Equal(s.Permissions.Deny, []string{"Bash(go clean:*)", "Edit(//r/.git/config)", "Edit(//r/.git/hooks/**)", "Edit(//h/network/**)"}) {
		t.Fatalf("deny %v", s.Permissions.Deny)
	}
}
