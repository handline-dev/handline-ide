package reads

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/handline/handline/go/data/team"
)

// projectRuleFiles are the files an agent's CLI reads as the project's rules from its working folder.
var projectRuleFiles = []string{"AGENTS.md", "CLAUDE.md"}

// mcpServers is the agent's own MCP servers as agent.get shows them: name, transport and target, never an argument, env or header.
func (e *Env) mcpServers(name string) []any {
	out := []any{}
	cfg, err := team.NewRoster(e.Home).Read(name)
	if err != nil {
		return out
	}
	for _, s := range team.MCPServers(cfg) {
		out = append(out, map[string]any{"name": s.Name, "transport": s.Transport, "target": s.Target})
	}
	return out
}

// projectRuleMax is the most of a rules file read to count its lines.
const projectRuleMax = 1 << 20

// projectRules is each project rules file in cwd with its line count; one that is a link to another listed is listed once. Only a
// regular file inside cwd is read, and at most projectRuleMax of it: the folder is the agent's to fill.
func projectRules(cwd string) []any {
	out := []any{}
	root, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		return out
	}
	seen := map[string]bool{}
	for _, f := range projectRuleFiles {
		p := filepath.Join(cwd, f)
		real, err := filepath.EvalSymlinks(p)
		if err != nil || seen[real] || !strings.HasPrefix(real, root+string(filepath.Separator)) {
			continue
		}
		if st, err := os.Stat(real); err != nil || !st.Mode().IsRegular() {
			continue
		}
		fh, err := os.Open(real)
		if err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(fh, projectRuleMax))
		fh.Close()
		if err != nil {
			continue
		}
		seen[real] = true
		lines := bytes.Count(b, []byte("\n"))
		if len(b) > 0 && b[len(b)-1] != '\n' {
			lines++
		}
		out = append(out, map[string]any{"name": f, "path": p, "lines": lines})
	}
	return out
}
