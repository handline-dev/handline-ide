package handoff

import (
	"os"
	"path/filepath"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/paths"
)

// MigrateOpenNotes names a pre-update note by its still-open ask before runner links or the tick start.
func MigrateOpenNotes(q db.Q, home string) error {
	const migrated = "handoff_notes_by_ask"
	if value, _, err := db.Meta(q, migrated); err != nil || value == "done" {
		return err
	}
	asks, err := db.OpenHandoffAsks(q)
	if err != nil {
		return err
	}
	for _, ask := range asks {
		if ask.Agent == "" || ask.Agent == "." || ask.Agent == ".." || filepath.Base(ask.Agent) != ask.Agent {
			continue
		}
		dir := paths.AgentDir(home, ask.Agent)
		old := filepath.Join(dir, "handoff.md")
		current := paths.HandoffNoteFile(home, ask.Agent, ask.ID)
		if _, err := os.Lstat(current); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return err
		}
		if err := os.Rename(old, current); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return db.SetMeta(q, migrated, "done")
}
