package opencode

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDiscoveryEnvironmentExcludesSecretsAndOverrides(t *testing.T) {
	env, config, err := discoveryEnv([]string{"HOME=/home/example", "PATH=/bin", "API_KEY=secret", "XDG_CONFIG_HOME=/config"}, "/scratch")
	if err != nil || config != "/config" {
		t.Fatalf("config %q: %v", config, err)
	}
	for _, required := range []string{"OPENCODE_DISABLE_PROJECT_CONFIG=1", "OPENCODE_DISABLE_CLAUDE_CODE=1", "OPENCODE_DISABLE_AUTOUPDATE=1", "XDG_DATA_HOME=/scratch/data"} {
		if !slices.Contains(env, required) {
			t.Fatalf("missing %s", required)
		}
	}
	if strings.Contains(strings.Join(env, "\n"), "secret") {
		t.Fatal("secret reached discovery")
	}
	if _, _, err := discoveryEnv([]string{"HOME=/home/example", "OPENCODE_CONFIG="}, "/scratch"); err == nil {
		t.Fatal("accepted config override")
	}
}

func TestDiscoverySourcesRejectsProjectAndSymlinkAliases(t *testing.T) {
	config := t.TempDir()
	global := filepath.Join(config, "opencode")
	if err := os.Mkdir(global, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(global, "opencode.json")
	if err := os.WriteFile(file, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := discoverySources([]byte(fmt.Sprintf(`[{"path":%q}]`, file)), config); err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(t.TempDir(), "project.json")
	if err := os.WriteFile(project, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(global, "alias.json")
	if err := os.Symlink(project, alias); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{project, alias, "relative"} {
		if err := discoverySources([]byte(fmt.Sprintf(`[{"path":%q}]`, source)), config); err == nil {
			t.Fatalf("accepted %q", source)
		}
	}
	if err := discoverySources([]byte(`[{"type":"document","info":{}}]`), config); err == nil {
		t.Fatal("accepted a source without a path")
	}
}

func TestDiscoveryRejectsConfigInsideWorktree(t *testing.T) {
	worktree := t.TempDir()
	config := filepath.Join(worktree, "settings")
	if err := os.MkdirAll(filepath.Join(config, "opencode"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := discoveryConfigLocation(config, worktree, ""); err == nil {
		t.Fatal("accepted worktree config")
	}
}
