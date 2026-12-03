package settingsreg

import (
	"maps"
	"slices"

	"github.com/handline/handline/go/data/team"
)

const storeEnv = "env" // env_values, its value at each scope

// EnvGroup is the group the environment variables are listed under.
const EnvGroup = "Environment"

var envScopes = []string{Cluster, Workspace, Agent}

// envDef is the setting of the environment variable key names (env.<NAME>).
func envDef(key string) (Def, bool) {
	name := team.EnvName(key)
	if name == "" {
		return Def{}, false
	}
	// Any change widens: a variable steers the CLI and the tools under it (a proxy, NODE_OPTIONS, PATH), outside the sandbox's reach.
	return Def{Key: key, Label: name, Group: EnvGroup, Scopes: envScopes, Kind: Text, Widens: Any, store: storeEnv}, true
}

// envLayers are the variables at scope's target and each wider scope, widest first.
func (a *at) envLayers(scope, target string) ([]map[string]string, error) {
	switch scope {
	case Agent:
		return team.EnvLayers(a.s.DB, target)
	case Workspace:
		c, err := team.EnvAt(a.s.DB, Cluster, "")
		if err != nil {
			return nil, err
		}
		w, err := team.EnvAt(a.s.DB, Workspace, target)
		return []map[string]string{c, w}, err
	}
	c, err := team.EnvAt(a.s.DB, Cluster, "")
	return []map[string]string{c}, err
}

// envDefs is a Def for each variable in force at scope's target, by name.
func (a *at) envDefs(scope, target string) ([]Def, error) {
	layers, err := a.envLayers(scope, target)
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, m := range layers {
		for k := range m {
			names[k] = true
		}
	}
	var out []Def
	for _, n := range slices.Sorted(maps.Keys(names)) {
		if d, ok := envDef(team.EnvPrefix + n); ok {
			out = append(out, d)
		}
	}
	return out, nil
}

// envValue is the narrowest value of the variable, its default the narrowest of the scopes wider than this one.
func (a *at) envValue(it *Item) error {
	layers, err := a.envLayers(it.Scope, it.Target)
	if err != nil {
		return err
	}
	name := it.Label
	for i, m := range layers {
		v, ok := m[name]
		if !ok {
			continue
		}
		if i == len(layers)-1 {
			it.Value, it.Differs = v, true
		} else {
			it.Default, it.Value = v, v
		}
	}
	return nil
}
