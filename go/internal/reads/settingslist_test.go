package reads

import (
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/handline/handline/go/accounts/usage"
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
	if err := os.WriteFile(paths.ConfigFile(e.Home), []byte("push_sound: false\nusage_policy: pace\n"), 0o644); err != nil {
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
	if m := byKey["usage_policy"]; m["differs"] != false {
		t.Fatalf("one set to its default: %v", m)
	}
	if _, err := e.settingsList(nil, map[string]any{"agent": "x", "workspace": "y"}); err == nil {
		t.Fatal("two scopes")
	}
}

// settings.list publishes what a screen needs to offer only values the daemon takes: a number's bounds, the whole numbers an int takes,
// and what a change does to a running session.
func TestASettingIsListedWithItsBoundsChoicesAndEffect(t *testing.T) {
	t.Parallel()
	view := func(key string) map[string]any {
		d, _ := settingsreg.Lookup(key)
		return ItemView(settingsreg.Item{Def: d})
	}
	if m := view("plan_fee"); m["min"] != int64(0) || m["max"] != int64(usage.MaxFee) || m["effect"] != settingsreg.EffectNone {
		t.Errorf("plan_fee: %v", m)
	}
	if m := view("cpu_limit_pct"); !reflect.DeepEqual(m["choices"], []int64{25, 50, 75, 90}) {
		t.Errorf("cpu_limit_pct: %v", m)
	}
	if m := view("context_k"); m["min"] != int64(settingsreg.ContextKMin) || m["max"] != int64(settingsreg.ContextKMax) {
		t.Errorf("context_k: %v", m)
	}
	if m := view("review_required"); m["effect"] != settingsreg.EffectTold {
		t.Errorf("review_required: %v", m)
	}
	if m := view("model"); m["effect"] != settingsreg.EffectNextSession {
		t.Errorf("model: %v", m)
	}
}
