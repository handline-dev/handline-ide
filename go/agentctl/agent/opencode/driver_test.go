package opencode

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/agent"
)

func TestLaunchConfigKeepsPermissionsAndModel(t *testing.T) {
	driver := Driver{}
	argv := driver.LaunchArgv("/bin/opencode", agent.LaunchArgs{Model: "local/model", AlwaysAllow: []string{"Bash(npm install:*)"}, LandPush: "main"})
	var config map[string]any
	for _, argument := range argv {
		if encoded, ok := strings.CutPrefix(argument, "--config="); ok {
			if err := json.Unmarshal([]byte(encoded), &config); err != nil {
				t.Fatal(err)
			}
		}
	}
	permissions := objectField(config, "permission")
	bash := objectField(permissions, "bash")
	if config["model"] != "local/model" || bash["*"] != "ask" || bash["npm install *"] != "allow" || bash["git push origin HEAD:main"] != "allow" || permissions["question"] != "deny" || permissions["webfetch"] != "deny" {
		t.Fatalf("config: %+v", config)
	}
}

func TestLaunchCarriesSandboxInputs(t *testing.T) {
	driver := Driver{Host: agent.Host{Socket: "/run/daemon.sock"}}
	argv := driver.LaunchArgv("/bin/opencode", agent.LaunchArgs{Cwd: "/work", GitDir: "/git", CacheDir: "/cache", AllowDomains: []string{"registry.example"}})
	for _, argument := range argv {
		if encoded, ok := strings.CutPrefix(argument, "--sandbox="); ok {
			var sandbox SandboxLaunch
			if err := json.Unmarshal([]byte(encoded), &sandbox); err != nil || sandbox.Worktree != "/work" || sandbox.GitDir != "/git" || sandbox.Cache != "/cache" || sandbox.Socket != "/run/daemon.sock" || len(sandbox.AllowDomains) != 1 {
				t.Fatalf("sandbox %+v: %v", sandbox, err)
			}
			return
		}
	}
	t.Fatal("missing sandbox launch inputs")
}
