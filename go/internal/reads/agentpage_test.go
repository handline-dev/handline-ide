package reads

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
)

func TestAgentGetShowsItsMCPServersWithoutArgumentsOrHeadersAndItsProjectRules(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	prAgent(t, e, "w", "")
	cfg := `{"mcpServers":{"pencil":{"command":"/opt/bin/pencil-mcp --key sk-arg","env":{"K":"sk-env"}},` +
		`"vercel":{"type":"http","url":"https://mcp.vercel.com/s/sk-path/x?token=sk-q","headers":{"Authorization":"sk-head"}}}}`
	teamtest.Set(t, e.Home, "w", "mcp_config", cfg)
	var dir string
	e.DB.QueryRow("SELECT worktree FROM agent_state WHERE agent = ?", teamtest.Key(t, e.Home, "w")).Scan(&dir)
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("a\nb\nc"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("AGENTS.md", filepath.Join(dir, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	got, err := e.agentGet(nil, map[string]any{"agent": teamtest.Key(t, e.Home, "w")})
	if err != nil {
		t.Fatal(err)
	}
	m := got.(map[string]any)
	b, _ := json.Marshal(m["mcp_servers"])
	if string(b) != `[{"name":"pencil","target":"pencil-mcp","transport":"stdio"},{"name":"vercel","target":"https://mcp.vercel.com","transport":"http"}]` {
		t.Fatalf("servers: %s", b)
	}
	all, _ := json.Marshal(m)
	if strings.Contains(string(all), "sk-") {
		t.Fatalf("a key shows: %s", all)
	}
	rules, _ := m["project_rules"].([]any)
	if len(rules) != 1 || rules[0].(map[string]any)["name"] != "AGENTS.md" || rules[0].(map[string]any)["lines"] != 3 {
		t.Fatalf("rules: %v", rules)
	}
}
