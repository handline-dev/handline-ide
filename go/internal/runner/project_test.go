package runner

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/config"
)

// The master makes a project's folder here: past a taken one, a checkout with a first commit, read back as a checkout, and taken back.
func TestProjectMakesTheFolderOnThisMachine(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "none"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	home := t.TempDir()
	projects := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "config.yaml"), []byte(config.ProjectsFolder.Name+": "+projects+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := &Runner{cfg: Config{Home: home}, stop: make(chan struct{})}
	if _, err := r.project(map[string]any{"op": "check", "folder": projects}); err == nil {
		t.Fatal("a call naming no machine was served")
	}
	taken := filepath.Join(projects, "shop")
	got, err := r.project(map[string]any{"machine": "Studio", "op": "make", "name": "shop", "taken": []any{taken}})
	if err != nil {
		t.Fatal(err)
	}
	top := got.(map[string]any)["top"].(string)
	if top != taken+"-2" || got.(map[string]any)["made"] != true {
		t.Fatalf("made %v", got)
	}
	if _, err := r.project(map[string]any{"machine": "Studio", "op": "init", "path": top}); err != nil {
		t.Fatal(err)
	}
	got, err = r.project(map[string]any{"machine": "Studio", "op": "check", "folder": top})
	if err != nil || got.(map[string]any)["git"] != true {
		t.Fatalf("check %v %v", got, err)
	}
	if _, err := r.project(map[string]any{"machine": "Studio", "op": "undo", "path": top, "git_made": true, "folder_made": true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(top); !os.IsNotExist(err) {
		t.Fatal("undo takes the folder made back")
	}
	if _, err := r.project(map[string]any{"machine": "Studio", "op": "clone", "url": "ext::sh"}); err == nil {
		t.Fatal("a clone over ext:: is refused")
	}
}
