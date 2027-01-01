package handoff

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/kit/paths"
)

func TestOpenLegacyNoteMovesOnceToItsAsk(t *testing.T) {
	w := newWorld(t)
	w.agent("a", "IDLE", "alpha", "")
	w.telling.accept = true
	w.event("a", "Stop", "")
	if asked, err := w.Ask("a", "close"); err != nil || !asked {
		t.Fatalf("ask: %v %v", asked, err)
	}
	current := w.NotePath("a")
	legacy := filepath.Join(filepath.Dir(current), "handoff.md")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte("old note"), 0o600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := MigrateOpenNotes(w.DB, w.Home); err != nil {
			t.Fatal(err)
		}
	}
	if note, err := w.NoteText("a"); err != nil || note != "old note" {
		t.Fatalf("note=%q: %v", note, err)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("legacy file remains: %v", err)
	}
}

func TestLegacyOrphanIsNotMigratedOnALaterStart(t *testing.T) {
	w := newWorld(t)
	w.agent("a", "IDLE", "alpha", "")
	legacy := filepath.Join(paths.AgentDir(w.Home, "a"), "handoff.md")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte("old orphan"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := MigrateOpenNotes(w.DB, w.Home); err != nil {
		t.Fatal(err)
	}
	w.telling.accept = true
	w.event("a", "Stop", "")
	if asked, err := w.Ask("a", "close"); err != nil || !asked {
		t.Fatalf("ask: %v %v", asked, err)
	}
	if err := MigrateOpenNotes(w.DB, w.Home); err != nil {
		t.Fatal(err)
	}
	if note, err := w.NoteText("a"); err != nil || note != "" {
		t.Fatalf("old orphan became the new note %q: %v", note, err)
	}
}
