package codex

import (
	"os"
	"path/filepath"
	"reflect"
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
