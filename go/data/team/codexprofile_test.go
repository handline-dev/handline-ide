package team

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCodexProfilePreservesNativeSetup(t *testing.T) {
	home := t.TempDir()
	account := filepath.Join(home, "account")
	project := filepath.Join(home, "project")
	shared := filepath.Join(home, "shared", ".claude", "agents")
	projectRoles := filepath.Join(project, ".claude", "agents")
	writeFile(t, filepath.Join(account, "config.toml"), "[mcp_servers.native]\nurl = 'https://example.test/mcp'\n")
	writeFile(t, filepath.Join(account, "agents", "different-filename.toml"), "name = 'native-review'\n")
	writeFile(t, filepath.Join(shared, "review.md"), "---\nname: review\ndescription: Local review\n---\nShared body\n")
	writeFile(t, filepath.Join(projectRoles, "review.md"), "---\nname: review\ndescription: Project review\n---\nProject body\n")
	writeFile(t, filepath.Join(projectRoles, "native.md"), "---\nname: native-review\ndescription: Duplicate\n---\nDuplicate body\n")
	writeFile(t, filepath.Join(projectRoles, "limited.md"), "---\nname: limited\ndescription: Limited\ntools: Read\n---\nLimited body\n")
	writeFile(t, filepath.Join(projectRoles, "reserved.md"), "---\nname: enabled\ndescription: Reserved\n---\nReserved body\n")
	mcp, _ := CodexMCPConfig(`{"mcpServers":{"native":{"command":"duplicate"},"extra":{"command":"true"}}}`, "")

	name, skipped, err := WriteCodexProfile(home, account, project, "test-agent", mcp)
	if err != nil || skipped != 2 {
		t.Fatalf("profile=%q, skipped=%d, error=%v", name, skipped, err)
	}
	path := filepath.Join(account, name+".config.toml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	profile := string(data)
	for _, value := range []string{"mcp_servers.extra", "agents.review", "Project review"} {
		if !strings.Contains(profile, value) {
			t.Fatalf("profile missing %q: %s", value, profile)
		}
	}
	for _, value := range []string{"native", "limited", "enabled"} {
		if strings.Contains(profile, value) {
			t.Fatalf("profile contains %q: %s", value, profile)
		}
	}
	role, err := os.ReadFile(filepath.Join(account, name+"-role-review.toml"))
	if err != nil || !strings.Contains(string(role), "Project body") {
		t.Fatalf("project role = %q (%v)", role, err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("profile file = %v (%v)", info, err)
	}
}
