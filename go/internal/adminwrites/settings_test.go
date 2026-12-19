package adminwrites

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/internal/contracttest"
	"github.com/handline/handline/go/internal/settingsreg"
)

// written is what SettingsSet keeps for key given v, or why it refuses it: the write itself, which checks through the registry.
func written(r *rig, key string, v any) (any, string) {
	r.t.Helper()
	b, _ := json.Marshal(map[string]any{"changes": map[string]any{key: v}, "request_id": fmt.Sprint(key, v)})
	m := r.one("config.set", string(b))
	if e, ok := m["error"].(map[string]any); ok {
		return nil, fmt.Sprint(e["message"])
	}
	return settingsreg.ClusterValues(r.home, nil)[key], ""
}

func TestAccountSplitTakesAutoOrManual(t *testing.T) {
	r := newRig(t)
	for _, m := range []string{config.SplitAuto, config.SplitManual} {
		if v, why := written(r, config.AccountSplit.Name, m); why != "" || v != m {
			t.Fatalf("%s: %v %v", m, v, why)
		}
	}
	for _, bad := range []any{"Manual", "", true} {
		if _, why := written(r, config.AccountSplit.Name, bad); why == "" {
			t.Fatalf("%v was taken", bad)
		}
	}
}

func TestSettingsChangesNamesEverySettingSettingsSetTakes(t *testing.T) {
	var spec struct {
		Components struct {
			Schemas map[string]struct {
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(contracttest.Spec(t), &spec); err != nil {
		t.Fatal(err)
	}
	changes := spec.Components.Schemas["SettingsChanges"].Properties
	values := spec.Components.Schemas["SettingsValues"].Properties
	for _, d := range settingsreg.ConfigKeys() {
		if key := d.ClusterKey(); changes[key] == nil {
			t.Errorf("SettingsSet takes %s, SettingsChanges does not name it", key)
		}
	}
	for key := range changes {
		if _, ok := settingOf(key); !ok {
			t.Errorf("SettingsChanges names %s, SettingsSet refuses it", key)
		}
		if _, ok := values[key]; !ok {
			t.Errorf("SettingsChanges names %s, SettingsValues has no value for it", key)
		}
	}
}

func TestProjectsFolderTakesOnlyAnAbsolutePath(t *testing.T) {
	r := newRig(t)
	if v, why := written(r, config.ProjectsFolder.Name, "/Volumes/Work/code/"); why != "" || v != "/Volumes/Work/code" {
		t.Errorf("an absolute path is kept, cleaned: %v %v", v, why)
	}
	for _, bad := range []any{"code", "", "/a\nb", 3} {
		if _, why := written(r, config.ProjectsFolder.Name, bad); why == "" {
			t.Errorf("%q is refused", bad)
		}
	}
}
