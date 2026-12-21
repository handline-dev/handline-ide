package team

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

var codexMCPName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// CodexMCPConfig converts the same configurations that Claude loads. An agent's
// own entry replaces the shared entry of the same name before conversion.
func CodexMCPConfig(shared, own string) (string, int) {
	servers := map[string]any{}
	for _, text := range []string{shared, own} {
		var source struct{ MCPServers map[string]any }
		if json.Unmarshal([]byte(text), &source) == nil {
			for name, config := range source.MCPServers {
				servers[name] = config
			}
		}
	}
	entries := map[string]map[string]any{}
	skipped := 0
	for _, name := range sortedKeys(servers) {
		raw, _ := json.Marshal(servers[name])
		parsed, _ := decodeOrdered(string(raw))
		config, ok := parsed.(*jobj)
		if !codexMCPName.MatchString(name) || !ok {
			skipped++
			continue
		}
		if value := claudeToCodex(name, config); value != nil {
			entries[name] = value
		} else {
			skipped++
		}
	}
	if len(entries) == 0 {
		return "", skipped
	}
	var profile bytes.Buffer
	if err := toml.NewEncoder(&profile).Encode(map[string]any{"mcp_servers": entries}); err != nil {
		return "", len(servers)
	}
	return profile.String(), skipped
}

// claudeToCodex converts the supported transports. A private profile holds the
// result because transport arguments can contain sensitive values.
func claudeToCodex(name string, config *jobj) map[string]any {
	kind, _ := config.vals["type"].(string)
	if kind == "sse" {
		return nil // Codex uses Streamable HTTP.
	}
	before := encodeCompact(config)
	stripKeys(name, config)
	if before != encodeCompact(config) {
		return nil
	}
	if address, _ := config.vals["url"].(string); address != "" {
		return codexHTTP(address, config.vals["headers"])
	}
	return codexStdio(config)
}

func codexHTTP(address string, headers any) map[string]any {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
		strings.Contains(address, "${") {
		return nil
	}
	fields := map[string]any{"url": address}
	references, literals := map[string]string{}, map[string]string{}
	entries, ok := headers.(*jobj)
	if !ok {
		return fields
	}
	for _, header := range entries.keys {
		value, ok := entries.vals[header].(string)
		if !ok {
			return nil
		}
		if token, ok := strings.CutPrefix(value, "Bearer "); ok && strings.EqualFold(header, "Authorization") {
			name := mcpEnvReference(token)
			if name == "" || fields["bearer_token_env_var"] != nil {
				return nil
			}
			fields["bearer_token_env_var"] = name
		} else if name := mcpEnvReference(value); name != "" {
			references[header] = name
		} else if strings.Contains(value, "${") {
			return nil
		} else {
			literals[header] = value
		}
	}
	if len(references) > 0 {
		fields["env_http_headers"] = references
	}
	if len(literals) > 0 {
		fields["http_headers"] = literals
	}
	return fields
}

func codexStdio(config *jobj) map[string]any {
	command, _ := config.vals["command"].(string)
	if strings.TrimSpace(command) == "" || strings.Contains(command, "${") {
		return nil
	}
	fields := map[string]any{"command": command}
	if list, ok := config.vals["args"].([]any); ok && len(list) > 0 {
		args := make([]string, 0, len(list))
		for _, arg := range list {
			value, ok := arg.(string)
			if !ok || strings.Contains(value, "${") {
				return nil
			}
			args = append(args, value)
		}
		fields["args"] = args
	}
	env, ok := config.vals["env"].(*jobj)
	if !ok {
		return fields
	}
	var names []string
	literals := map[string]string{}
	for _, name := range env.keys {
		value, ok := env.vals[name].(string)
		if !ok || name == "" {
			return nil
		}
		if mcpEnvReference(value) == name {
			names = append(names, name)
		} else if strings.Contains(value, "${") {
			return nil
		} else {
			literals[name] = value
		}
	}
	if len(names) > 0 {
		fields["env_vars"] = names
	}
	if len(literals) > 0 {
		fields["env"] = literals
	}
	return fields
}

func mcpEnvReference(value string) string {
	if name, ok := strings.CutPrefix(value, "${"); ok && strings.HasSuffix(name, "}") {
		name = strings.TrimSuffix(name, "}")
		if envVarName.MatchString(name) {
			return name
		}
	}
	return ""
}

func mcpTOMLString(value string) string {
	encoded, _ := json.Marshal(value)
	return strings.ReplaceAll(string(encoded), "\x7f", `\u007f`)
}

// mcpFound is one MCP server of the person's in Claude Code's shape, with its literal keys taken out, and the variables it then reads.
type mcpFound struct {
	from, name string
	cfg        *jobj
	keys       []string
}

// claudeMCPServers is the servers of the person's ~/.claude.json: its mcpServers alone, by allowlist, so no account value is read.
func claudeMCPServers(user string) []mcpFound {
	b, err := os.ReadFile(filepath.Join(user, ".claude.json"))
	if err != nil {
		return nil
	}
	var only struct {
		MCPServers json.RawMessage `json:"mcpServers"`
	}
	if json.Unmarshal(b, &only) != nil || len(only.MCPServers) == 0 {
		return nil
	}
	v, err := decodeOrdered(string(only.MCPServers))
	if err != nil {
		return nil
	}
	servers, _ := v.(*jobj)
	if servers == nil {
		return nil
	}
	var out []mcpFound
	for _, name := range servers.keys {
		if cfg, ok := servers.vals[name].(*jobj); ok {
			out = append(out, mcpFound{from: "claude", name: name, cfg: cfg, keys: stripKeys(name, cfg)})
		}
	}
	return out
}

// codexMCPServers is the servers of the person's ~/.codex/config.toml (mcp_servers), by name, turned into Claude Code's shape: a
// command's args and env, an address's headers, and each variable codex passes on by name as a ${VAR} reference. One turned off is
// left out.
func codexMCPServers(user string) []mcpFound {
	var conf struct {
		MCPServers map[string]map[string]any `toml:"mcp_servers"`
	}
	if _, err := toml.DecodeFile(filepath.Join(user, ".codex", "config.toml"), &conf); err != nil {
		return nil
	}
	names := make([]string, 0, len(conf.MCPServers))
	for n := range conf.MCPServers {
		names = append(names, n)
	}
	sort.Strings(names)
	var out []mcpFound
	for _, name := range names {
		s := conf.MCPServers[name]
		if on, set := s["enabled"].(bool); set && !on {
			continue
		}
		cfg, named := codexToClaude(s)
		if cfg == nil {
			continue
		}
		keys := stripKeys(name, cfg)
		for _, k := range named {
			if !contains(keys, k) {
				keys = append(keys, k)
			}
		}
		out = append(out, mcpFound{from: "codex", name: name, cfg: cfg, keys: keys})
	}
	return out
}

// codexToClaude is a codex server's config in Claude Code's shape, and the variables it names as a token's (bearer_token_env_var,
// env_http_headers); nil for one with neither a command nor an address.
func codexToClaude(s map[string]any) (*jobj, []string) {
	cfg := newJobj()
	var named []string
	if addr, _ := s["url"].(string); addr != "" {
		cfg.set("type", "http")
		cfg.set("url", addr)
		headers := newJobj()
		for _, h := range sortedKeys(s["http_headers"]) {
			headers.set(h, fmt.Sprint(s["http_headers"].(map[string]any)[h]))
		}
		if v, _ := s["bearer_token_env_var"].(string); v != "" {
			headers.set("Authorization", "Bearer ${"+v+"}")
			named = append(named, v)
		}
		for _, h := range sortedKeys(s["env_http_headers"]) {
			v := fmt.Sprint(s["env_http_headers"].(map[string]any)[h])
			headers.set(h, "${"+v+"}")
			named = append(named, v)
		}
		if len(headers.keys) > 0 {
			cfg.set("headers", headers)
		}
		return cfg, named
	}
	command, _ := s["command"].(string)
	if strings.TrimSpace(command) == "" {
		return nil, nil
	}
	cfg.set("command", command)
	if list, ok := s["args"].([]any); ok && len(list) > 0 {
		args := []any{}
		for _, a := range list {
			args = append(args, fmt.Sprint(a))
		}
		cfg.set("args", args)
	}
	env := newJobj()
	for _, k := range sortedKeys(s["env"]) {
		env.set(k, fmt.Sprint(s["env"].(map[string]any)[k]))
	}
	if list, ok := s["env_vars"].([]any); ok {
		for _, v := range list {
			if n, ok := v.(string); ok && envVarName.MatchString(n) && env.vals[n] == nil {
				env.set(n, "${"+n+"}")
			}
		}
	}
	if len(env.keys) > 0 {
		cfg.set("env", env)
	}
	return cfg, named
}

func sortedKeys(v any) []string {
	m, _ := v.(map[string]any)
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// mcpTarget is what a server runs or reaches, as MCPServers shows it: the command without its arguments, or the address's scheme and host.
func mcpTarget(cfg *jobj) string {
	if addr, _ := cfg.vals["url"].(string); addr != "" {
		if u, err := url.Parse(addr); err == nil {
			return (&url.URL{Scheme: u.Scheme, Host: u.Host}).String()
		}
		return ""
	}
	if cmd, _ := cfg.vals["command"].(string); strings.TrimSpace(cmd) != "" {
		return filepath.Base(strings.Fields(cmd)[0])
	}
	return ""
}

// scanMCPServers is the person's MCP servers, Claude Code's first, each brought into the shared mcp.json every Claude agent's launch
// passes. One with a key is unticked and NeedsKey. A name the shared file holds with the same config is left out, with another
// config skipped as SameName; a name two tools share is offered once.
func scanMCPServers(f *setupFiles) []found {
	ours, _ := f.mcp.vals["mcpServers"].(*jobj)
	var out []found
	offered := map[string]string{}
	for _, s := range append(claudeMCPServers(f.user), codexMCPServers(f.user)...) {
		fd := newFound(SetupMCPServers, s.from, s.name)
		fd.item.Detail = mcpTarget(s.cfg)
		if len(s.keys) > 0 {
			fd.item.NeedsKey, fd.item.Keys, fd.item.Ticked = true, s.keys, false
		}
		text := encodeCompact(s.cfg)
		if first, dup := offered[s.name]; dup {
			if first != text {
				out = append(out, fd.sameName())
			}
			continue
		}
		if ours != nil && ours.vals[s.name] != nil {
			if encodeCompact(ours.vals[s.name]) != text {
				out = append(out, fd.sameName())
			}
			continue
		}
		offered[s.name] = text
		name, cfg := s.name, s.cfg
		fd.apply = func(f *setupFiles) error {
			servers := block(f.mcp, "mcpServers")
			if servers == nil {
				return errors.New("mcpServers in the shared mcp.json is not an object")
			}
			if servers.vals[name] == nil {
				servers.set(name, cfg)
				f.mcpDirty = true
			}
			return nil
		}
		out = append(out, fd)
	}
	return out
}
