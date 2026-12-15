package config

import (
	"os"
	"reflect"
	"testing"

	"github.com/handline/handline/go/kit/paths"
)

func TestASettingOutsideItsValuesReadsAsItsDefault(t *testing.T) {
	for _, c := range []struct {
		w    Word
		v    any
		want string
	}{
		{KeepAwake, nil, AwakeOff}, {KeepAwake, "working", AwakeWorking}, {KeepAwake, "always", AwakeOff}, {KeepAwake, true, AwakeOff},
		{ReapOrphans, nil, OrphansDry}, {ReapOrphans, "off", OrphansOff}, {ReapOrphans, "yes", OrphansDry}, {ReapOrphans, 3, OrphansDry},
		{UsagePolicy, "fast", PolicyFast}, {UsagePolicy, "slow", PolicyPace},
		{NewModel["claude"], "opus", "opus"}, {NewModel["claude"], "--x", BuiltinModel}, {NewModel["codex"], "a b", ""},
		{NewEffort["codex"], "high", "high"}, {NewEffort["codex"], "bogus", BuiltinEffort},
		{ProjectsFolder, "/Volumes/Work/code/", "/Volumes/Work/code"},
		{ProjectsFolder, "relative", paths.Projects()}, {ProjectsFolder, "/a\nb", paths.Projects()}, {ProjectsFolder, nil, paths.Projects()},
	} {
		if got := c.w.In(map[string]any{c.w.Name: c.v}); got != c.want {
			t.Errorf("%s %v: %q, want %q", c.w.Name, c.v, got, c.want)
		}
	}
	if !PushDone.In(nil) || !PushDone.In(map[string]any{"push_done": "no"}) || PushDone.In(map[string]any{"push_done": false}) || DevMode.In(nil) {
		t.Error("a switch is its default until set")
	}
}

func TestAnAgentsOwnValueBeatsTheClusters(t *testing.T) {
	k := CompactAtTaskEnd.Key
	cfg := map[string]any{k.Name: true}
	if k.For(map[string]any{k.Name: false}, cfg) != false || k.For(map[string]any{k.Name: "no"}, cfg) != true || k.For(nil, nil) != false {
		t.Error("the row's own, then config.yaml's, then the default")
	}
}

func TestLoadTellsAMissingFileFromOneItCannotRead(t *testing.T) {
	home := t.TempDir()
	if cfg, ok := Load(home); !ok || cfg == nil || len(cfg) != 0 {
		t.Errorf("missing: %v %v", cfg, ok)
	}
	for text, want := range map[string]bool{"a: 1\n": true, "": true, "a: [1\n": false, "- a\n": false} {
		if err := os.WriteFile(paths.ConfigFile(home), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if cfg, ok := Load(home); ok != want || cfg == nil {
			t.Errorf("%q: %v %v", text, cfg, ok)
		}
	}
}

// No hosts named is not the same as none to serve.
func TestNetworkAddressesUnsetIsNotEmpty(t *testing.T) {
	for text, want := range map[string][]string{"": nil, "network_addresses: []\n": {}, "network_addresses: [\"\"]\n": {}, "network_addresses: [10.0.0.1]\n": {"10.0.0.1"}, "network_addresses: 3\n": nil} {
		home := t.TempDir()
		if err := os.WriteFile(paths.ConfigFile(home), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := NetworkAddresses.Of(home); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %#v, want %#v", text, got, want)
		}
	}
}
