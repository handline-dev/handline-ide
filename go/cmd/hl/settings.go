package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/handline/handline/go/internal/hlclient"
)

var scopeOpts = []string{"--agent", "--workspace", "--device", "--account"}

// settingsCmd lists, sets and resets settings at one scope: `hl settings [--changed]`, `hl settings set <key> <value> [--comment <id>]`,
// `hl settings reset <key>`, each with at most one of --agent, --workspace, --device and --account (none: the cluster). A workspace's icon is an
// icon name or a picture's path, which goes as the app's upload does.
func settingsCmd(c *hlclient.Client, args []string) (int, bool) {
	sub, rest := "list", args
	if len(args) > 0 && (args[0] == "set" || args[0] == "reset" || args[0] == "list") {
		sub, rest = args[0], args[1:]
	}
	p, ok := parse(rest, append([]string{"--comment"}, scopeOpts...), []string{"--changed"}, nil)
	if !ok {
		return 0, false
	}
	scope := map[string]any{}
	for _, o := range scopeOpts {
		if v, given := p.opt(o); given {
			scope[strings.TrimPrefix(o, "--")] = v
		}
	}
	switch sub {
	case "list":
		if len(p.pos) != 0 {
			return 0, false
		}
		return settingsList(c, scope, p.flags["--changed"]), true
	case "set", "reset":
		if sub == "set" && len(p.pos) != 2 || sub == "reset" && len(p.pos) != 1 {
			return 0, false
		}
		params := map[string]any{"key": p.pos[0]}
		for k, v := range scope {
			params[k] = v
		}
		if sub == "reset" {
			params["reset"] = true
		} else {
			kind, found, err := settingKind(c, scope, p.pos[0])
			if err != nil {
				fmt.Fprintf(os.Stderr, "could not read the settings: %v\n", err)
				return 1, true
			}
			if !found && strings.HasPrefix(p.pos[0], "env.") {
				kind, found = "text", true // a variable not set yet
			}
			if !found {
				return wrongArgs("%s is not a setting here: hl settings lists them", p.pos[0])
			}
			v, ok := settingArg(kind, p.pos[1])
			if !ok {
				return wrongArgs("%s is a %s setting; %q is not one", p.pos[0], kind, p.pos[1])
			}
			if st, err := os.Stat(p.pos[1]); p.pos[0] == "icon" && !iconName.MatchString(p.pos[1]) && err == nil && st.Mode().IsRegular() {
				if v, err = iconFromFile(p.pos[1]); err != nil {
					fmt.Fprintf(os.Stderr, "icon: %v\n", err)
					return 1, true
				}
			}
			params["value"] = v
		}
		if v, given := p.opt("--comment"); given {
			n, ok := integer(v)
			if !ok {
				return wrongArgs("--comment is the founder's comment number")
			}
			params["comment"] = n
		}
		c.NoteVerbChain([]string{"settings", sub})
		return said(c.Write("setting.set", params)), true
	}
	return 0, false
}

func listSettings(c *hlclient.Client, scope map[string]any) ([]map[string]any, error) {
	got, err := c.Call("settings.list", scope)
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	for _, s := range anyList(got["settings"]) {
		if m, ok := s.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out, nil
}

// settingKind is key's kind at scope, as settings.list says.
func settingKind(c *hlclient.Client, scope map[string]any, key string) (string, bool, error) {
	items, err := listSettings(c, scope)
	if err != nil {
		return "", false, err
	}
	for _, m := range items {
		if m["key"] == key {
			k, _ := m["kind"].(string)
			return k, true, nil
		}
	}
	return "", false, nil
}

// settingArg is text as a value of kind: true/false (on/off) for a bool, a whole number, a comma list, else the text.
func settingArg(kind, text string) (any, bool) {
	switch kind {
	case "bool":
		switch text {
		case "true", "on":
			return true, true
		case "false", "off":
			return false, true
		}
		return nil, false
	case "int":
		n, err := strconv.ParseInt(text, 10, 64)
		return n, err == nil
	case "number":
		f, err := strconv.ParseFloat(text, 64)
		return f, err == nil
	case "list":
		out := []any{}
		for _, s := range strings.Split(text, ",") {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
		return out, true
	}
	return text, true
}

func settingsList(c *hlclient.Client, scope map[string]any, changed bool) int {
	items, err := listSettings(c, scope)
	if err != nil {
		fmt.Fprintf(os.Stderr, "could not read the settings: %v\n", err)
		return 1
	}
	group := ""
	for _, m := range items {
		if changed && m["differs"] != true {
			continue
		}
		if g, _ := m["group"].(string); g != group {
			group = g
			fmt.Printf("%s\n", g)
		}
		line := fmt.Sprintf("  %s = %s", m["key"], shown(m["value"]))
		if m["differs"] == true {
			line += fmt.Sprintf("  (default %s)", shown(m["default"]))
		}
		if by, _ := m["changed_by"].(string); by != "" {
			line += "  by " + by
		}
		if d := anyList(m["differ"]); len(d) > 0 {
			line += fmt.Sprintf("  %d differ", len(d))
		}
		if w, _ := m["widens"].(string); w != "" {
			line += "  [" + w + ": the founder's OK]"
		}
		fmt.Println(line)
	}
	return 0
}

func shown(v any) string {
	switch x := v.(type) {
	case nil:
		return "none"
	case string:
		if x == "" {
			return `""`
		}
		return strings.ReplaceAll(x, "\n", "; ")
	}
	b, _ := json.Marshal(v)
	return string(b)
}
