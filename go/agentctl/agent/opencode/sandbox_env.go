package opencode

import (
	"encoding/json"
	"regexp"
	"strings"
)

// sandboxEnvNames are the variables a session keeps from the daemon's environment, besides OPENCODE_*, XDG_*, LC_* and the provider's key.
var sandboxEnvNames = map[string]bool{
	"HOME": true, "USER": true, "LOGNAME": true, "PATH": true, "SHELL": true, "TERM": true, "LANG": true, "TZ": true,
	"HANDLINE_AGENT": true, "HANDLINE_AGENT_KEY": true, "HANDLINE_HOME": true, "HANDLINE_TEST_ROOT": true, "HANDLINE_LAUNCH": true,
}

var envReference = regexp.MustCompile(`\{env:([A-Za-z_][A-Za-z0-9_]*)\}`)

// providerKeyNames are the variables that hold the key of the provider the session's opencode configuration uses: those it names with
// {env:NAME}, and the provider's conventional <PROVIDER>_API_KEY.
func providerKeyNames(config string) map[string]bool {
	names := map[string]bool{}
	for _, match := range envReference.FindAllStringSubmatch(config, -1) {
		names[match[1]] = true
	}
	var parsed struct {
		Model string `json:"model"`
	}
	if json.Unmarshal([]byte(config), &parsed) == nil {
		if provider, _, ok := strings.Cut(parsed.Model, "/"); ok && provider != "" {
			names[strings.ToUpper(strings.NewReplacer("-", "_", ".", "_").Replace(provider))+"_API_KEY"] = true
		}
	}
	return names
}

// sandboxEnviron is the part of environ a sandboxed session may see: nothing else of the daemon's, such as cloud or source-host
// credentials, reaches a program the model runs.
func sandboxEnviron(environ []string, config string) []string {
	keys := providerKeyNames(config)
	var kept []string
	for _, entry := range environ {
		name, _, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if sandboxEnvNames[name] || keys[name] || strings.HasPrefix(name, "OPENCODE_") || strings.HasPrefix(name, "XDG_") || strings.HasPrefix(name, "LC_") {
			kept = append(kept, entry)
		}
	}
	return kept
}
