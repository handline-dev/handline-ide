package reads

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/internal/teamcatalogue"
)

// repo makes a folder holding files (a name ending in a slash is a folder) under dir/name.
func repo(t *testing.T, dir, name string, files map[string]string) string {
	t.Helper()
	root := filepath.Join(dir, name)
	for f, text := range files {
		p := filepath.Join(root, f)
		if strings.HasSuffix(f, "/") {
			if err := os.MkdirAll(p, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func suggestFor(folders []string, active func(string) int, review string) map[string]any {
	return suggestTeam(teamcatalogue.Shipped(), teamcatalogue.Markers(), folders, active, review)
}

func TestTeamSuggestPicksTheTemplateThatMakesWhatTheFoldersMake(t *testing.T) {
	dir := t.TempDir()
	all := func(string) int { return 1 }
	cases := []struct {
		name    string
		folders []string
		want    string
	}{
		{"an Expo phone app", []string{repo(t, dir, "phone", map[string]string{"package.json": `{"dependencies":{"expo":"1"}}`})}, "phone-app"},
		{"web and Go", []string{repo(t, dir, "web", map[string]string{"package.json": `{"dependencies":{"react":"1"}}`}), repo(t, dir, "api", map[string]string{"go.mod": "module x"})}, "web-product"},
		{"a docs site", []string{repo(t, dir, "docs", map[string]string{"mkdocs.yml": "site_name: x"})}, "content-site"},
		{"a dbt project with Go", []string{repo(t, dir, "dbt", map[string]string{"dbt_project.yml": "name: x", "go.mod": "module x"})}, "data-pipeline"},
		{"a published package", []string{repo(t, dir, "lib", map[string]string{"package.json": `{"exports":"./i.js"}`})}, "open-source-library"},
		{"nothing found", []string{repo(t, dir, "empty", map[string]string{"notes.txt": "x"})}, "solo-app"},
		{"a game with no template", []string{repo(t, dir, "game", map[string]string{"project.godot": ""})}, "solo-app"},
		{"a monorepo of web, desktop, phone and Go", []string{repo(t, dir, "mono", map[string]string{
			"apps/web/package.json":       `{"dependencies":{"react":"1"}}`,
			"apps/desktop/package.json":   `{"devDependencies":{"electron":"1"}}`,
			"apps/phone/package.json":     `{"dependencies":{"expo":"1","react-native":"1"}}`,
			"go/go.mod":                   "module x",
			"node_modules/x/package.json": `{"dependencies":{"vue":"1"}}`,
		})}, "product-company"},
	}
	for _, c := range cases {
		review := ""
		if strings.Contains(c.name, "monorepo") {
			review = "subagent" // a tie of two teams over the same tags goes to the one with a reviewer
		}
		got := suggestFor(c.folders, all, review)
		if got["template"] != c.want {
			t.Errorf("%s: %v, want %s", c.name, got, c.want)
		}
		if review != "" && suggestFor(c.folders, all, "")["template"] != "solo-app" {
			t.Errorf("%s: without a review the tie goes to the fewest agents", c.name)
		}
	}
}

func TestTeamSuggestCountsOnlyFoldersWithSessionsAndSaysWhy(t *testing.T) {
	dir := t.TempDir()
	web := repo(t, dir, "web", map[string]string{"package.json": `{"dependencies":{"react":"1"}}`})
	old := repo(t, dir, "old", map[string]string{"mkdocs.yml": "x"})
	got := suggestFor([]string{web, old}, func(f string) int {
		if f == web {
			return 3
		}
		return 0
	}, "subagent")
	if got["template"] != "content-site" { // web alone: it and web-product both lack one tag, both have a reviewer, both five agents; the key breaks it
		t.Fatal(got)
	}
	if got["why"] != "Web · you use a review subagent" || len(got["facts"].([]any)) != 1 {
		t.Errorf("%v", got)
	}
	if none := suggestFor(nil, func(string) int { return 0 }, ""); none["why"] != "Nothing in your folders points to a kind of app yet" || none["template"] != "solo-app" {
		t.Errorf("%v", none)
	}
}

func TestTeamSuggestMarkersNeedTheirTextAndAnAppIsNotAWebSite(t *testing.T) {
	dir := t.TempDir()
	tags := func(files map[string]string) []string {
		var out []string
		for _, f := range suggestFor([]string{repo(t, dir, strings.ReplaceAll(t.Name(), "/", "_")+string(rune('a'+len(files))), files)}, func(string) int { return 1 }, "")["facts"].([]any) {
			out = append(out, f.(map[string]any)["tag"].(string))
		}
		return out
	}
	if got := strings.Join(tags(map[string]string{"package.json": `{"dependencies":{"react":"1","react-native":"1"}}`, "a": ""}), ","); got != "android,ios" {
		t.Errorf("react native: %s", got)
	}
	if got := tags(map[string]string{"package.json": `{"private": true, "exports": "x"}`}); len(got) != 0 {
		t.Errorf("a private package is no library: %v", got)
	}
}
