package reads

import (
	"github.com/handline/handline/go/data/actions"
)

// withLastAction puts on row, as last_action, the newest action of kinds for subject that is not dismissed (see actions.LastOf): what a
// list gives its subject's row so a screen can say how the last long action ended after the window that showed it is closed.
func (e *Env) withLastAction(row map[string]any, subject string, kinds ...string) error {
	last, found, err := actions.LastOf(e.DB, subject, kinds...)
	if err != nil || !found {
		return err
	}
	row["last_action"] = last.Listed()
	return nil
}
