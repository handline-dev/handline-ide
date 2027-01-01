package daemon

import "github.com/handline/handline/go/taskboard/handoff"

func (d *Daemon) migrateOpenNotes() error {
	return handoff.MigrateOpenNotes(d.db, d.cfg.Home)
}
