package team

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/handline/handline/go/kit/atomicfile"
	"gopkg.in/yaml.v3"
)

func codexProfile(agent string) string {
	sum := sha256.Sum256([]byte(agent))
	return fmt.Sprintf("handline-%x", sum[:12])
}

// WithCodexProfile adds the prepared profile to the launch line when there
// are settings to carry over. Errors are warnings so the session can start.
func WithCodexProfile(argv []string, home, dir, cwd, agent, mcp string, warn func(string)) []string {
	profile, skipped, err := WriteCodexProfile(home, dir, cwd, agent, mcp)
	if err != nil {
		warn(fmt.Sprintf("warning: Codex launch profile could not be written (%v)", err))
	}
	if skipped > 0 {
		warn(fmt.Sprintf("warning: %d Claude sub-agent definition(s) cannot be translated to Codex", skipped))
	}
	if profile != "" {
		return slices.Insert(argv, 1, "--profile", profile)
	}
	return argv
}

// WriteCodexProfile installs a private launch profile on the machine that will
// run Codex. The command line carries only the profile name.
func WriteCodexProfile(home, dir, cwd, agent, mcp string) (string, int, error) {
	project := cwd
	if root, _, err := Folder(cwd); err == nil {
		project = root
	}
	roots := []string{dir, filepath.Join(project, ".codex")}
	if relative, err := filepath.Rel(project, cwd); err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		for folder := filepath.Clean(cwd); folder != project; folder = filepath.Dir(folder) {
			roots = append(roots, filepath.Join(folder, ".codex"))
		}
	}
	nativeRoles, nativeMCP := nativeCodexSetup(roots)
	roles, skipped := codexRoles(home, project, nativeRoles)
	var config struct {
		Servers map[string]map[string]any `toml:"mcp_servers,omitempty"`
	}
	if _, err := toml.Decode(mcp, &config); err != nil {
		return "", skipped, fmt.Errorf("cannot load the generated Codex MCP configuration")
	}
	for name := range nativeMCP {
		delete(config.Servers, name)
	}
	if len(roles) == 0 && len(config.Servers) == 0 {
		return "", skipped, nil
	}
	if !filepath.IsAbs(dir) {
		return "", skipped, fmt.Errorf("cannot write a Codex launch profile without an account directory")
	}
	profile := codexProfile(agent)
	var contents bytes.Buffer
	if err := toml.NewEncoder(&contents).Encode(config); err != nil {
		return "", skipped, fmt.Errorf("cannot encode the Codex MCP configuration")
	}
	names := make([]string, 0, len(roles))
	for name := range roles {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		config := roles[name]
		file := profile + "-role-" + name + ".toml"
		if err := atomicfile.Write(filepath.Join(dir, file), config.text); err != nil {
			return "", skipped, err
		}
		fmt.Fprintf(&contents, "\n[agents.%s]\ndescription=%s\nconfig_file=%s\n",
			name, mcpTOMLString(config.description), mcpTOMLString(file))
	}
	if err := atomicfile.Write(filepath.Join(dir, profile+".config.toml"), contents.String()); err != nil {
		return "", skipped, err
	}
	return profile, skipped, nil
}

type codexRole struct {
	text, description string
}

func nativeCodexSetup(roots []string) (roles, servers map[string]bool) {
	roles, servers = map[string]bool{}, map[string]bool{}
	for _, root := range roots {
		var config struct {
			Agents     map[string]any
			MCPServers map[string]any `toml:"mcp_servers"`
		}
		if _, err := toml.DecodeFile(filepath.Join(root, "config.toml"), &config); err == nil {
			for name := range config.Agents {
				roles[name] = true
			}
			for name := range config.MCPServers {
				servers[name] = true
			}
		}
		entries, _ := os.ReadDir(filepath.Join(root, "agents"))
		for _, entry := range entries {
			if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".toml") {
				continue
			}
			var role struct{ Name string }
			if _, err := toml.DecodeFile(filepath.Join(root, "agents", entry.Name()), &role); err == nil && role.Name != "" {
				roles[role.Name] = true
			}
		}
	}
	return roles, servers
}

func codexRoles(home, cwd string, native map[string]bool) (map[string]codexRole, int) {
	roles := map[string]codexRole{}
	skipped := 0
	for _, root := range []string{filepath.Join(home, "shared", ".claude"), filepath.Join(cwd, ".claude")} {
		folder := filepath.Join(root, "agents")
		entries, _ := os.ReadDir(folder)
		for _, entry := range entries {
			if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".md") {
				continue
			}
			path := filepath.Join(folder, entry.Name())
			text, err := os.ReadFile(path)
			name, config := claudeRole(text)
			if err != nil || name == "" {
				skipped++
				continue
			}
			if !native[name] {
				roles[name] = config
			}
		}
	}
	return roles, skipped
}

func claudeRole(text []byte) (string, codexRole) {
	text = bytes.ReplaceAll(text, []byte("\r\n"), []byte("\n"))
	front, ok := bytes.CutPrefix(text, []byte("---\n"))
	if !ok {
		return "", codexRole{}
	}
	meta, body, ok := bytes.Cut(front, []byte("\n---\n"))
	var fields map[string]any
	if !ok || yaml.Unmarshal(meta, &fields) != nil {
		return "", codexRole{}
	}
	// Codex roles inherit the parent session's access. A role asking Claude
	// to change its tools or permissions cannot safely carry over.
	for key := range fields {
		switch key {
		case "name", "description", "model", "color":
		default:
			return "", codexRole{}
		}
	}
	name, _ := fields["name"].(string)
	switch name {
	case "enabled", "max_concurrent_threads_per_session", "max_threads", "max_depth", "default_subagent_model",
		"default_subagent_reasoning_effort", "job_max_runtime_seconds", "interrupt_message":
		return "", codexRole{}
	}
	description, _ := fields["description"].(string)
	instructions := strings.TrimSpace(string(body))
	if !codexMCPName.MatchString(name) || description == "" || instructions == "" {
		return "", codexRole{}
	}
	var config bytes.Buffer
	if toml.NewEncoder(&config).Encode(map[string]string{"developer_instructions": instructions}) != nil {
		return "", codexRole{}
	}
	return name, codexRole{text: config.String(), description: description}
}
