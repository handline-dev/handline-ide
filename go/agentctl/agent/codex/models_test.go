package codex

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestModelsAreTheListedOnesInPriorityOrderWithTheNewestOfEachFamilyShort(t *testing.T) {
	dir := t.TempDir()
	cache := `{"fetched_at":"2026-12-14T00:23:30Z","models":[
	{"slug":"gpt-5.6-luna","display_name":"GPT-5.6-Luna","visibility":"list","priority":4,"default_reasoning_level":"medium","supported_reasoning_levels":[{"effort":"low"},{"effort":"max"}]},
	{"slug":"gpt-reserve","display_name":"GPT-Reserve","visibility":"hide","priority":1},
	{"slug":"gpt-6-luna","display_name":"GPT-6-Luna","visibility":"list","priority":2,"default_reasoning_level":"high","supported_reasoning_levels":[{"effort":"high"}]}]}`
	if err := os.WriteFile(filepath.Join(dir, "models_cache.json"), []byte(cache), 0o644); err != nil {
		t.Fatal(err)
	}
	c, ok := Account{}.Models(dir)
	if !ok || c.Fetched.IsZero() {
		t.Fatalf("no catalog read: %v %v", ok, c.Fetched)
	}
	var got [][]any
	for _, m := range c.Models {
		got = append(got, []any{m.ID, m.Family, m.Version, m.Efforts, m.DefaultEffort, m.Short})
	}
	want := [][]any{{"gpt-6-luna", "luna", "6", []string{"high"}, "high", true}, {"gpt-5.6-luna", "luna", "5.6", []string{"low", "max"}, "medium", false}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("models %v, want %v", got, want)
	}
	if _, ok := (Account{}).Models(t.TempDir()); ok {
		t.Fatal("a home with no model list read as one")
	}
}

// Sessions opened before an update keep writing the model list with the old binary: only the installed version's list counts.
func TestAModelListOfAnotherVersionIsNotTheInstalledOnes(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "codex"), nil, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	was := versionOf
	t.Cleanup(func() { versionOf = was })
	versionOf = func(string) ([3]int, bool) { return [3]int{0, 180, 0}, true }

	dir := t.TempDir()
	writes := 0
	write := func(by, slug string) {
		writes++ // another size each time, so no write passes for the one before
		cache := `{"client_version":"` + by + `","pad":"` + strings.Repeat("x", writes) + `","models":[{"slug":"` + slug + `","visibility":"list"}]}`
		if err := os.WriteFile(filepath.Join(dir, "models_cache.json"), []byte(cache), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(held, menu string) {
		t.Helper()
		ids, ok := Account{}.HeldModels(dir)
		if got := strings.Join(ids, ","); got != held || ok != (held != "") {
			t.Fatalf("held %q %v, want %q", got, ok, held)
		}
		c, ok := Account{}.Models(dir)
		if !ok || len(c.Models) != 1 || c.Models[0].ID != menu {
			t.Fatalf("menu %v %v, want %q", c.Models, ok, menu)
		}
	}
	write("0.157.1", "old")
	read("", "old") // nothing of the installed version read yet: placement holds nothing back, the menu is not emptied
	write("0.180.0", "new")
	read("new", "new")
	write("0.157.1", "old")
	read("new", "new")
	// Either method's read of the installed version's list serves the other.
	write("0.180.0", "newer")
	Account{}.HeldModels(dir)
	write("0.157.1", "old")
	read("newer", "newer")
	write("", "unsaid")
	read("unsaid", "unsaid")
	versionOf = func(string) ([3]int, bool) { return [3]int{}, false }
	if err := os.WriteFile(filepath.Join(bin, "codex"), []byte("unreadable"), 0o755); err != nil {
		t.Fatal(err)
	}
	write("0.157.1", "old")
	read("old", "old")
}
