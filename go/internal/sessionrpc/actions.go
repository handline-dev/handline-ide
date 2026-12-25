package sessionrpc

import (
	"github.com/handline/handline/go/data/actions"
)

// beginAction starts an action of kind for subject, kept so a list can say how it ended; 0 when it could not be recorded or the kind
// already runs for the subject, which is then left to that one. A record that cannot be made never stops the work it describes.
func (e *Env) beginAction(kind, subject, stage string) int64 {
	row, created, err := actions.Begin(e.DB, kind, subject, "", stage, nil, e.now().Unix())
	if err != nil || !created {
		return 0
	}
	return row.ID
}

// endAction closes the action beginAction returned as state with what is said of it; a 0 is none.
func (e *Env) endAction(id int64, state, said string) {
	if id != 0 {
		_, _ = actions.End(e.DB, id, state, said, e.now().Unix())
	}
}
