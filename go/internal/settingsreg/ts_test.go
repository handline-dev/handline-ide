package settingsreg

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tsPath is the app's copy of Defs, which the apps' setting.set calls are typed by.
var tsPath = filepath.Join("..", "..", "..", "contract", "settings.gen.ts")

// TestSettingsTSIsCurrent: contract/settings.gen.ts is Defs as TypeScript. HANDLINE_WRITE_SETTINGS=1 rewrites it instead of failing.
func TestSettingsTSIsCurrent(t *testing.T) {
	want := settingsTS(t)
	got, err := os.ReadFile(tsPath)
	if err == nil && string(got) == want {
		return
	}
	if os.Getenv("HANDLINE_WRITE_SETTINGS") == "1" {
		if err := os.WriteFile(tsPath, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Errorf("contract/settings.gen.ts differs from settingsreg.Defs; HANDLINE_WRITE_SETTINGS=1 go test ./internal/settingsreg -run TestSettingsTSIsCurrent rewrites it")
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
	b.WriteString(`// Generated from go/internal/settingsreg (Defs) by its TestSettingsTSIsCurrent; do not edit.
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
