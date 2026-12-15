package reads

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/paths"
)

func TestIsOurHookRecognisesTheCommandWhateverPathItWasWrittenWith(t *testing.T) {
	t.Parallel()
	for command, want := range map[string]bool{
		"/usr/local/bin/hl hook Stop": true, "/x/handline hook Stop": true,
		"hl hook SessionStart": false, "echo hook Stop": false, "hl Stop": false, "hook Stop": false,
	} {
		if got := isOurHook(command, "Stop"); got != want {
			t.Errorf("%q: %v", command, got)
		}
	}
	if isOurHook(42, "Stop") {
		t.Error("a command that is not text is not ours")
	}
}

func TestHooksInstalledNeedsOneOfOursForEveryWantedEvent(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	e := &Env{Home: home}
	if e.hooksInstalled() {
		t.Fatal("no settings file: not installed")
	}
	write := func(events []string) {
		hooks := []string{}
		for _, ev := range events {
			hooks = append(hooks, `"`+ev+`": [{"hooks": [{"type": "command", "command": "/p/hl hook `+ev+`"}]}]`)
		}
		dir := filepath.Join(home, "shared", ".claude")
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"hooks": {`+strings.Join(hooks, ",")+`}}`), 0o644)
	}
	write(hooksWanted[1:])
	if e.hooksInstalled() {
		t.Fatal("one event missing: not installed")
	}
	var noNotification []string
	for _, ev := range hooksWanted {
		if ev != "Notification" {
			noNotification = append(noNotification, ev)
		}
	}
	write(noNotification)
	if e.hooksInstalled() {
		t.Fatal("no Notification hook: not installed, or no needs-you card comes from it")
	}
	write(hooksWanted)
	if !e.hooksInstalled() {
		t.Fatal("every event has our entry: installed")
	}
	os.WriteFile(filepath.Join(home, "shared", ".claude", "settings.json"), []byte("{not json"), 0o644)
	if e.hooksInstalled() {
		t.Fatal("a file that cannot be read is not installed")
	}
}

func TestNoticesPlayASoundByDefault(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	out, err := e.settingsGet(nil, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	v := out.(map[string]any)["values"].(map[string]any)
	if v["push_sound"] != true {
		t.Fatalf("push_sound %v", v["push_sound"])
	}
	if err := os.WriteFile(paths.ConfigFile(e.Home), []byte("push_sound: false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _ = e.settingsGet(nil, map[string]any{})
	v = out.(map[string]any)["values"].(map[string]any)
	if v["push_sound"] != false {
		t.Fatalf("set: push_sound %v", v["push_sound"])
	}
}

func TestANumberShowsItsDefaultOrWhatIsSetAndAnOldLimitIsNoSetting(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	e := &Env{Home: home}
	v := settingsreg.ClusterValues(e.Home, e.DB)
	if _, ok := v["browser_max"]; ok || v["cost_ask_times"] != int64(0) {
		t.Fatalf("defaults: %v %v", v["browser_max"], v["cost_ask_times"])
	}
	if err := os.WriteFile(filepath.Join(home, "config.yaml"), []byte("load_per_core_pct: 150\nbrowser_max: 1\ncost_ask_times: 9\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	v = settingsreg.ClusterValues(e.Home, e.DB)
	if _, ok := v["load_per_core_pct"]; ok || v["browser_max"] != nil || v["cost_ask_times"] != int64(9) {
		t.Fatalf("set: %v %v %v", v["load_per_core_pct"], v["browser_max"], v["cost_ask_times"])
	}
}

func TestTheDefaultModelAndEffortShowTheBuiltInsAndWhatIsSet(t *testing.T) {
	t.Parallel()
	e := &Env{Home: t.TempDir()}
	v := settingsreg.ClusterValues(e.Home, e.DB)
	if v["default_model_claude"] != "sonnet" || v["default_effort_claude"] != "medium" || v["default_model_codex"] != "" ||
		v["default_effort_codex"] != "medium" {
		t.Fatalf("%v", v)
	}
	os.WriteFile(paths.ConfigFile(e.Home), []byte("default_model_codex: gpt-5.1-codex\ndefault_effort_claude: max\n"), 0o644)
	if v := settingsreg.ClusterValues(e.Home, e.DB); v["default_model_codex"] != "gpt-5.1-codex" || v["default_effort_claude"] != "max" {
		t.Fatalf("%v", v)
	}
}
