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
	for k := range e.settingsValues() {
		if k != "token_prices" && !slices.Contains(keys, k) {
			t.Errorf("settings.get shows %s, the registry does not list it", k)
		}
	}
	os.WriteFile(paths.ConfigFile(e.Home), []byte("push_sound: false\nbg_grace_s: 300\n"), 0o644)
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
	if m := byKey["bg_grace_s"]; m["differs"] != false || m["min"] != int64(1) {
		t.Fatalf("one set to its default: %v", m)
	}
	if _, ok := byKey["undo_s"]; ok {
		t.Fatal("a device's setting listed for the cluster")
	}
	if _, err := e.settingsList(nil, map[string]any{"agent": "x", "device": ""}); err == nil {
		t.Fatal("two scopes")
	}
	dev, err := e.settingsList(nil, map[string]any{"device": ""})
	if err != nil || len(dev.(map[string]any)["settings"].([]any)) != 2 {
		t.Fatalf("this machine: %v %v", dev, err)
	}
}
