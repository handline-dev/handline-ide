package claudecode

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestModelsAreTheNewestCatalogsWithItsMainSectionShort(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cache", "model-catalog")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("old-cc.json", `{"fetchedAt":1,"catalog":{"config":{"models":[{"id":"claude-opus-4-8","section":"main","runtime":{"family":"opus"}}]}}}`)
	write("new-cc.json", `{"fetchedAt":2,"catalog":{"config":{"models":[
	{"id":"claude-opus-5-5","name":"Opus 5.5","section":"main","runtime":{"family":"opus","effort_levels":["low","max"],"default_effort":"medium"}},
	{"id":"claude-opus-5","name":"Opus 5","section":"overflow","runtime":{"family":"opus","effort_levels":["high"],"default_effort":"high"}},
	{"id":"claude-haiku-4-5-20251001","name":"Haiku 4.5","short_name":"Haiku","section":"overflow","runtime":{}}]}}}`)
	write("published-floor.json", `{"version":1}`)
	c, ok := Driver{}.Models(filepath.Dir(filepath.Dir(dir)))
	if !ok {
		t.Fatal("no catalog read")
	}
	var got [][]any
	for _, m := range c.Models {
		got = append(got, []any{m.ID, m.Family, m.Version, m.Efforts, m.Short})
	}
	want := [][]any{{"claude-opus-5-5", "opus", "5.5", []string{"low", "max"}, true}, {"claude-opus-5", "opus", "5", []string{"high"}, false},
		{"claude-haiku-4-5-20251001", "haiku", "4.5", []string{}, false}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("models %v, want %v", got, want)
	}
}
