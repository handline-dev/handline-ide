package reads

import (
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/protocol/rpc"
)

// SettingsSource is the registry's reader on this env.
func (e *Env) SettingsSource() settingsreg.Source {
	return settingsreg.Source{DB: e.DB, Home: e.Home, Apps: e.MacApps}
}

// settingsList is settings.list: every setting kept at one scope, with its value, default, last change and, for the cluster, who differs.
func (e *Env) settingsList(_ *rpc.Conn, params map[string]any) (any, error) {
	scope, name, err := settingsreg.ScopeParam(params)
	if err != nil {
		return nil, settingsreg.CallError(err)
	}
	src := e.SettingsSource()
	target, err := src.Target(scope, name)
	if err != nil {
		return nil, settingsreg.CallError(err)
	}
	items, err := src.Items(scope, target)
	if err != nil {
		return nil, err
	}
	out := make([]any, len(items))
	for i, it := range items {
		out[i] = ItemView(it)
	}
	return map[string]any{"scope": scope, "target": target, "settings": out}, nil
}

// ItemView is one setting as settings.list shows it.
func ItemView(it settingsreg.Item) map[string]any {
	m := map[string]any{"key": it.Key, "label": it.Label, "group": it.Group, "kind": it.Kind, "scopes": it.Scopes,
		"value": it.Value, "default": it.Default, "differs": it.Differs, "changed_by": nil, "changed_at": nil, "effect": it.Effect()}
	if it.Kind == settingsreg.Choice {
		m["choices"] = it.Choices
	}
	if len(it.Allowed) > 0 {
		m["choices"] = it.Allowed
	}
	if it.Kind == settingsreg.Int || it.Kind == settingsreg.Number {
		m["min"] = it.Min
		if it.Max != 0 {
			m["max"] = it.Max
		}
	}
	if it.Widens != "" {
		m["widens"] = it.Widens
	}
	if it.Surface {
		m["surface"] = true
	}
	if it.ChangedBy != "" {
		m["changed_by"], m["changed_at"] = it.ChangedBy, it.ChangedAt
	}
	if it.Scope == settingsreg.Cluster && it.Has(settingsreg.Agent) || it.Scope == settingsreg.Cluster && it.Has(settingsreg.Workspace) {
		differ := it.Differ
		if differ == nil {
			differ = []string{}
		}
		m["differ"] = differ
	}
	return m
}
