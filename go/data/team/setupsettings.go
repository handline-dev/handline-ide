package team

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// pluginOn is an enabled plugin's value in settings.
const pluginOn = true

// ownClaudeSettings is the person's ~/.claude/settings.json, empty when it is not there or not an object.
func ownClaudeSettings(f *setupFiles) *jobj {
	o, err := readObjectFile(f.own(".claude", "settings.json"))
	if err != nil {
		return newJobj()
	}
	return o
}

// scanPlugins is the plugins the person enabled; one the shared settings name already, on or off, is Handline's choice and skipped.
func scanPlugins(f *setupFiles, own *jobj) []found {
	enabled, _ := own.vals["enabledPlugins"].(*jobj)
	if enabled == nil {
		return nil
	}
	ours, _ := f.settings.vals["enabledPlugins"].(*jobj)
	var out []found
	for _, name := range enabled.keys {
		if on, _ := enabled.vals[name].(bool); !on {
			continue
		}
		fd := newFound(SetupPlugins, "claude", name)
		if ours != nil && ours.vals[name] != nil {
			if ours.vals[name] != pluginOn {
				out = append(out, fd.sameName())
			}
			continue
		}
		fd.apply = func(f *setupFiles) error { return bringPlugin(f, own, name) }
		out = append(out, fd)
	}
	return out
}

// bringPlugin enables the plugin in the shared settings, with the marketplace it comes from when the person's settings declare it, the
// shared ones do not, and it holds no key.
func bringPlugin(f *setupFiles, own *jobj, name string) error {
	plugins := block(f.settings, "enabledPlugins")
	if plugins == nil {
		return errors.New("enabledPlugins in the shared settings is not an object")
	}
	if plugins.vals[name] != nil {
		return nil
	}
	plugins.set(name, pluginOn)
	_, market, _ := strings.Cut(name, "@")
	if theirs, _ := own.vals["extraKnownMarketplaces"].(*jobj); theirs != nil && market != "" && theirs.vals[market] != nil &&
		!hasKey(encodeCompact(theirs.vals[market])) {
		if markets := block(f.settings, "extraKnownMarketplaces"); markets != nil && markets.vals[market] == nil {
			markets.set(market, theirs.vals[market])
		}
	}
	f.settingsDirty = true
	return nil
}

func stringList(v any) []string {
	list, _ := v.([]any)
	var out []string
	for _, e := range list {
		if s, ok := e.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// scanPermissions is the person's allow and deny rules (nothing else of their settings). One the shared settings hold on the other
// list is skipped; one with a key in it (an exact command allowed once) is never brought nor shown.
func scanPermissions(f *setupFiles, own *jobj) []found {
	theirs, _ := own.vals["permissions"].(*jobj)
	if theirs == nil {
		return nil
	}
	ours, _ := f.settings.vals["permissions"].(*jobj)
	if ours == nil {
		ours = newJobj()
	}
	var out []found
	for _, list := range []string{"allow", "deny"} {
		other := map[string]string{"allow": "deny", "deny": "allow"}[list]
		for _, rule := range stringList(theirs.vals[list]) {
			if contains(stringList(ours.vals[list]), rule) || hasKey(rule) {
				continue
			}
			fd := newFound(SetupPermissions, "claude", rule)
			fd.item.ID = setupID(SetupPermissions, "claude", list+" "+rule)
			fd.item.Detail = list
			if contains(stringList(ours.vals[other]), rule) {
				out = append(out, fd.sameName())
				continue
			}
			fd.apply = func(f *setupFiles) error { return bringRule(f, list, rule) }
			out = append(out, fd)
		}
	}
	return out
}

func bringRule(f *setupFiles, list, rule string) error {
	perms := block(f.settings, "permissions")
	if perms == nil {
		return errors.New("permissions in the shared settings is not an object")
	}
	cur, ok := perms.vals[list].([]any)
	if !ok && perms.vals[list] != nil {
		return fmt.Errorf("permissions.%s in the shared settings is not a list", list)
	}
	if contains(stringList(cur), rule) {
		return nil
	}
	perms.set(list, append(cur, rule))
	f.settingsDirty = true
	return nil
}

// scanHooks is the person's hooks, one item per command; they run on every agent's turn, so none is ticked. One the shared settings
// hold under the same event and matcher already is left out.
func scanHooks(f *setupFiles, own *jobj) []found {
	theirs, _ := own.vals["hooks"].(*jobj)
	if theirs == nil {
		return nil
	}
	ours, _ := f.settings.vals["hooks"].(*jobj)
	var out []found
	for _, event := range theirs.keys {
		groups, _ := theirs.vals[event].([]any)
		for _, g := range groups {
			group, _ := g.(*jobj)
			if group == nil {
				continue
			}
			matcher, _ := group.vals["matcher"].(string)
			entries, _ := group.vals["hooks"].([]any)
			for _, e := range entries {
				entry, _ := e.(*jobj)
				if entry == nil {
					continue
				}
				if command, _ := entry.vals["command"].(string); strings.TrimSpace(command) != "" {
					if fd, brought := hookFound(event, matcher, entry, command); !hasHook(ours, event, matcher, brought) {
						out = append(out, fd)
					}
				}
			}
		}
	}
	return out
}

// hookFound is the item for one hook command, named by its program, and the command as it is brought: each key it held as text
// replaced by a reference, the rest as written.
func hookFound(event, matcher string, entry *jobj, command string) (found, string) {
	ks := &keyStripper{server: "hook_" + event}
	command = ks.scrub(command, "key")
	name := "hook"
	for _, w := range strings.Fields(command) {
		if !strings.Contains(w, "=") {
			name = filepath.Base(strings.Trim(w, `"'`))
			break
		}
	}
	fd := newFound(SetupHooks, "claude", name)
	sum := sha256.Sum256([]byte(matcher + "\x00" + command))
	fd.item.ID = setupID(SetupHooks, "claude", event+" "+hex.EncodeToString(sum[:6]))
	fd.item.Detail, fd.item.Ticked = event, false
	if len(ks.keys) > 0 {
		fd.item.NeedsKey, fd.item.Keys = true, ks.keys
	}
	copied := newJobj()
	for _, k := range entry.keys {
		copied.set(k, entry.vals[k])
	}
	copied.set("command", command)
	fd.apply = func(f *setupFiles) error { return bringHook(f, event, matcher, copied) }
	return fd, command
}

func bringHook(f *setupFiles, event, matcher string, entry *jobj) error {
	hooks := block(f.settings, "hooks")
	if hooks == nil {
		return errors.New("hooks in the shared settings is not an object")
	}
	cur, ok := hooks.vals[event].([]any)
	if !ok && hooks.vals[event] != nil {
		return fmt.Errorf("hooks.%s in the shared settings is not a list", event)
	}
	command, _ := entry.vals["command"].(string)
	if hasHook(hooks, event, matcher, command) {
		return nil
	}
	group := newJobj()
	if matcher != "" {
		group.set("matcher", matcher)
	}
	group.set("hooks", []any{entry})
	hooks.set(event, append(cur, group))
	f.settingsDirty = true
	return nil
}

// hasHook is whether hooks hold command under event with the same matcher.
func hasHook(hooks *jobj, event, matcher, command string) bool {
	if hooks == nil {
		return false
	}
	groups, _ := hooks.vals[event].([]any)
	for _, g := range groups {
		group, _ := g.(*jobj)
		if group == nil {
			continue
		}
		if m, _ := group.vals["matcher"].(string); m != matcher {
			continue
		}
		entries, _ := group.vals["hooks"].([]any)
		for _, e := range entries {
			if entry, _ := e.(*jobj); entry != nil && entry.vals["command"] == command {
				return true
			}
		}
	}
	return false
}
