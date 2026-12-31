package lifecycle

import (
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/workrefs"
)

// taskMoveNote repeats the move's own account of its edits at the first start.
func (m *Manager) taskMoveNote(pin workrefs.Pin, failed bool) string {
	claim := pin.Claim - 1
	ref := pin.EditsRef
	if name, ok := strings.CutPrefix(pin.Ref, workrefs.Prefix); ok {
		ref = workrefs.EditsPrefix + name
	}
	if _, original, ok := workrefs.ParseEditsRef(ref); ok {
		claim = original
	}
	move, found, err := actions.TaskMoveForClaim(m.Q, pin.Task, claim)
	check(err)
	if !found {
		return ""
	}
	said := move.Said
	if pin.Edits == "" && strings.Contains(said, "Uncommitted edits came along") {
		note := fmt.Sprintf("Uncommitted edits were not carried from %s.", m.moveNodeName(move.Facts["from"]))
		m.noteTaskMove(pin.Task, note)
		return note
	}
	if failed {
		said = fmt.Sprintf("Uncommitted edits stayed on %s.", m.moveNodeName(move.Facts["from"]))
		m.noteTaskMove(pin.Task, said)
		return said
	}
	for _, prefix := range []string{"Uncommitted edits", "There were no uncommitted edits"} {
		if index := strings.Index(said, prefix); index >= 0 {
			note := said[index:]
			last, err := db.LastCommentBy(m.Q, pin.Task, "daemon")
			check(err)
			if last != nil && strings.HasPrefix(last.Body, "Uncommitted edits stayed on ") {
				_, err = db.AddComment(m.Q, pin.Task, "daemon", note)
				check(err)
			}
			return note
		}
	}
	return ""
}

func (m *Manager) noteTaskMove(task int64, note string) {
	last, err := db.LastCommentBy(m.Q, task, "daemon")
	check(err)
	if last == nil || last.Body != note {
		_, err = db.AddComment(m.Q, task, "daemon", note)
		check(err)
	}
}
