package settingsreg

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/config"
)

// The files written from Defs: the app's copy, which the apps' setting.set calls are typed by; the contract's schemas of the values
// config.yaml and the board keep; and the table of the config.yaml settings in the docs.
var (
	root     = filepath.Join("..", "..", "..")
	tsPath   = filepath.Join(root, "contract", "settings.gen.ts")
	specPath = filepath.Join(root, "contract", "spec", "core.settings.json")
	docsPath = filepath.Join(root, "docs", "configuration.md")
)

const (
	docsBegin = "<!-- settings:begin, generated from go/internal/settingsreg (Defs); do not edit -->\n"
	docsEnd   = "<!-- settings:end -->\n"
	// cleared ends what the contract says of a change that may be null.
	cleared = " null removes the key (back to the default)."
)

// TestSettingsFilesAreCurrent: each generated file is what Defs says. HANDLINE_WRITE_SETTINGS=1 rewrites them instead of failing.
func TestSettingsFilesAreCurrent(t *testing.T) {
	docs, err := os.ReadFile(docsPath)
	if err != nil {
		t.Fatal(err)
	}
	before, rest, begun := strings.Cut(string(docs), docsBegin)
	_, after, ended := strings.Cut(rest, docsEnd)
	if !begun || !ended {
		t.Fatalf("docs/configuration.md has no %q ... %q", docsBegin, docsEnd)
	}
	for path, want := range map[string]string{tsPath: settingsTS(t), specPath: settingsSpec(t), docsPath: before + docsBegin + settingsTable() + docsEnd + after} {
		got, err := os.ReadFile(path)
		if err == nil && string(got) == want {
			continue
		}
		if os.Getenv("HANDLINE_WRITE_SETTINGS") != "1" {
			t.Errorf("%s differs from settingsreg.Defs; in go/, HANDLINE_WRITE_SETTINGS=1 go test ./internal/settingsreg -run TestSettingsFilesAreCurrent rewrites it, then python3 contract/generate.py", path)
		} else if err := os.WriteFile(path, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// settingsSpec is the contract's SettingsValues (what each value reads as) and SettingsChanges (what setting.set takes for it).
func settingsSpec(t *testing.T) string {
	values, changes := map[string]any{}, map[string]any{}
	for _, d := range ConfigKeys() {
		if d.Says == "" {
			t.Fatalf("%s: the contract and the docs need what it says", d.Key)
		}
		base := map[string]any{"type": "string"}
		switch d.Kind {
		case Bool:
			base["type"] = "boolean"
		case Choice:
			base["enum"] = d.Choices
		case List:
			base["type"], base["items"] = "array", map[string]any{"type": "string"}
		}
		switch d.valueCheck {
		case config.ModelName:
			base["maxLength"] = config.ModelMax
		case clusterNameCheck:
			base["minLength"], base["maxLength"] = 1, ClusterNameMax
		}
		value, change := maps.Clone(base), maps.Clone(base)
		if d.valueCheck == config.HostNames {
			change["maxItems"], change["uniqueItems"] = HostsMax, true
		}
		if d.Default != nil {
			value["default"] = d.Default
		}
		// A list is null when unset, and the team's channel before an app gave one; every other value always reads as something.
		if d.Kind == List || d.Key == UpdateChannelKey {
			value = map[string]any{"oneOf": []any{value, map[string]any{"type": "null"}}}
			if d.Kind == List {
				value["default"] = nil
			}
		}
		says := d.Says
		// What the board keeps has no default to go back to.
		if d.store != storeMeta {
			change = map[string]any{"oneOf": []any{change, map[string]any{"type": "null"}}}
			says += cleared
		}
		value["description"], change["description"] = d.Says, says
		values[d.ClusterKey()], changes[d.ClusterKey()] = value, change
	}
	schema := func(says string, properties map[string]any) map[string]any {
		return map[string]any{"type": "object", "additionalProperties": false, "properties": properties, "description": says}
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	err := enc.Encode(map[string]any{"x-generated": "From go/internal/settingsreg (Defs) by its TestSettingsFilesAreCurrent; do not edit.",
		"methods": []any{}, // every spec file has the list, which readers join
		"components": map[string]any{"schemas": map[string]any{
			"SettingsValues":  schema("Every global setting by its config.yaml name, with its default; every one is the founder's to set. Per-account keys (label, usage recovery, cycle) are setting.set at the account; per-agent keys are setting.set at the agent and schedule.*; a key marked Per agent is also set at an agent.", values),
			"SettingsChanges": schema("The config.yaml settings setting.set writes, by key: any of SettingsValues' keys; null removes one.", changes),
		}}})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// settingsTable is every setting config.yaml keeps, as docs/configuration.md lists them.
func settingsTable() string {
	var b strings.Builder
	b.WriteString("\n| Key | Default | What it does |\n| --- | --- | --- |\n")
	for _, d := range ConfigKeys() {
		if d.store == storeMeta {
			continue
		}
		key := "`" + d.ClusterKey() + "`"
		if d.Has(Agent) {
			key += " (per agent)"
		}
		def := "unset"
		switch v := d.Default.(type) {
		case bool:
			def = map[bool]string{true: "on", false: "off"}[v]
		case string:
			if v != "" {
				def = v
			}
		}
		b.WriteString("| " + key + " | " + def + " | " + strings.ReplaceAll(d.Says, "|", "\\|") + " |\n")
	}
	b.WriteString("\n")
	return b.String()
}

func settingsTS(t *testing.T) string {
	js := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	var b strings.Builder
	b.WriteString(`// Generated from go/internal/settingsreg (Defs) by its TestSettingsFilesAreCurrent; do not edit.
/* eslint-disable */

/** One setting of the registry; default is its built-in value. */
export type SettingDef = {
  label: string;
  group: string;
  scopes: readonly ("cluster" | "workspace" | "agent" | "device" | "account" | "person")[];
  kind: "bool" | "int" | "number" | "choice" | "text" | "list";
  choices?: readonly (string | number)[];
  min?: number;
  max?: number;
  default: unknown;
  surface?: true;
  /** The config.yaml key of the cluster value, for a setting that file or the board keeps. */
  config?: string;
  effect: "next_session" | "told" | "none";
};

/** Every setting of the registry by key, in the order the screens list them. */
export const SETTINGS = {
`)
	for _, d := range Defs {
		f := []string{"label: " + js(d.Label), "group: " + js(d.Group), "scopes: " + js(d.Scopes), "kind: " + js(d.Kind)}
		if d.Kind == Choice {
			f = append(f, "choices: "+js(d.Choices))
		}
		if len(d.Allowed) > 0 {
			f = append(f, "choices: "+js(d.Allowed))
		}
		if d.Kind == Int || d.Kind == Number {
			f = append(f, "min: "+js(d.Min))
			if d.Max != 0 {
				f = append(f, "max: "+js(d.Max))
			}
		}
		f = append(f, "default: "+js(d.Default))
		if d.Surface {
			f = append(f, "surface: true")
		}
		f = append(f, "effect: "+js(d.Effect()))
		if slices.ContainsFunc(ConfigKeys(), func(k Def) bool { return k.Key == d.Key }) {
			f = append(f, "config: "+js(d.ClusterKey()))
		}
		b.WriteString("  " + js(d.Key) + ": { " + strings.Join(f, ", ") + " },\n")
	}
	env, _ := envDef("env.NAME")
	b.WriteString(`} as const satisfies Record<string, SettingDef>;

/** What every environment variable (env.<NAME>) is in the registry; its label is its name and it has no default of its own. */
export const ENV_SETTING = { group: ` + js(env.Group) + `, scopes: ` + js(env.Scopes) + `, kind: ` + js(env.Kind) + `, effect: ` + js(env.Effect()) + ` } as const;

type Defs = typeof SETTINGS;
/** A key of the registry. */
export type RegistryKey = keyof Defs;
/** A key setting.set takes: the registry's, or env.<NAME> for an environment variable. */
export type SettingKey = RegistryKey | ` + "`env.${string}`" + `;
type ValueOf<D> = D extends { kind: 'bool' } ? boolean
  : D extends { kind: 'int' | 'number' } ? number
  : D extends { kind: 'list' } ? string[]
  : D extends { choices: readonly (infer C)[] } ? C
  : string;
/** The value setting.set takes for key. */
export type SettingValue<K extends SettingKey> = K extends RegistryKey ? ValueOf<Defs[K]> : string;

/** Whether key is one setting.set takes. */
export const isSettingKey = (key: string): key is SettingKey => Object.hasOwn(SETTINGS, key) || /^env\.[A-Za-z_][A-Za-z0-9_]*$/.test(key);
`)
	return b.String()
}
