package adminwrites

import (
	"encoding/json"
	"testing"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/contracttest"
	"github.com/handline/handline/go/internal/settingsreg"
)

func TestAccountSplitTakesAutoOrManual(t *testing.T) {
	for _, m := range []string{usage.SplitAuto, usage.SplitManual} {
		if v, err := settingValue(usage.SplitKey, m); err != nil || v != m {
			t.Fatalf("%s: %v %v", m, v, err)
		}
	}
	for _, bad := range []any{"Manual", "", true} {
		if _, err := settingValue(usage.SplitKey, bad); err == nil {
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
	if v, err := settingValue(team.ProjectsKey, "/Volumes/Work/code/"); err != nil || v != "/Volumes/Work/code" {
		t.Errorf("an absolute path is kept, cleaned: %v %v", v, err)
	}
	for _, bad := range []any{"code", "", "/a\nb", 3} {
		if _, err := settingValue(team.ProjectsKey, bad); err == nil {
			t.Errorf("%q is refused", bad)
		}
	}
}
