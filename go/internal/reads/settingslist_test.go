package reads

import (
	"os"
	"slices"
	"testing"

	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/paths"
)

func TestEverySettingShownIsInTheRegistryAndListedWithItsDefault(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	var keys []string
	for _, d := range settingsreg.ConfigKeys() {
		keys = append(keys, d.ClusterKey())
	}
	for k := range settingsreg.ClusterValues(e.Home, e.DB) {
		if !slices.Contains(keys, k) {
			t.Errorf("settings.get shows %s, the registry does not list it", k)
		}
	}
	if err := os.WriteFile(paths.ConfigFile(e.Home), []byte("push_sound: false\ncost_ask_times: 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := e.settingsList(nil, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	byKey := map[string]map[string]any{}
	for _, s := range out.(map[string]any)["settings"].([]any) {
		m := s.(map[string]any)
		byKey[m["key"].(string)] = m
	}
	if m := byKey["push_sound"]; m["value"] != false || m["default"] != true || m["differs"] != true {
		t.Fatalf("a changed one: %v", m)
	}
	if m := byKey["cost_ask_times"]; m["differs"] != false || m["min"] != int64(0) {
		t.Fatalf("one set to its default: %v", m)
	}
	if _, err := e.settingsList(nil, map[string]any{"agent": "x", "workspace": "y"}); err == nil {
		t.Fatal("two scopes")
	}
}
