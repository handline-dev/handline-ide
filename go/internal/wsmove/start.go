package wsmove

import (
	"errors"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
)

// Ended is how a move that Start began ended: what it said, or why it was refused.
type Ended struct {
	Said string
	Err  error
}

// Start begins the move of workspace ws (its key or name) to machine to and answers at once with its action, the move running on in the
// background; Ended answers on the returned channel once it has ended. A resend of requestID answers the action it began, with no channel.
// A refusal before the first stage is stored on an action of its own, which is answered with the refusal; a refusal that names no
// action (an unknown workspace or machine, a move under way already) answers no action.
func (m *Mover) Start(ws, to, requestID string) (actions.Row, <-chan Ended, error) {
	if requestID != "" {
		if row, found, err := actions.ByRequest(m.DB, kind, requestID); err != nil || found {
			return row, nil, err
		}
	}
	w, err := m.workspaceOf(ws)
	if err != nil {
		return actions.Row{}, nil, err
	}
	began, ended := make(chan actions.Row, 1), make(chan Ended, 1)
	go func() {
		said, err := m.move(w, to, start{requestID: requestID, began: func(row actions.Row) { began <- row }})
		ended <- Ended{said, err}
	}()
	select {
	case row := <-began:
		return row, ended, nil
	case end := <-ended:
		select {
		case row := <-began: // it began and ended before this looked
			ended <- end
			return row, ended, nil
		default:
		}
		row, stored := m.refused(w, to, requestID, end.Err)
		if !stored {
			return actions.Row{}, nil, end.Err
		}
		return row, nil, end.Err
	}
}

// refused stores a refusal before the first stage as an action that failed with what the refusal says; stored false when it names none
// (it is no refusal, or another move of the workspace runs).
func (m *Mover) refused(w team.MovingWorkspace, to, requestID string, why error) (actions.Row, bool) {
	var refusal *rpc.Error
	if !errors.As(why, &refusal) || refusal.Code != "refused" {
		return actions.Row{}, false
	}
	from := w.Machine
	row, created, err := actions.Begin(m.DB, kind, actor.Key(actor.Workspace, w.ID), requestID, "", facts{From: from, To: to}.asMap(), m.now().Unix())
	if err != nil || !created {
		return actions.Row{}, false
	}
	if _, err := actions.End(m.DB, row.ID, actions.Failed, refusal.Message, m.now().Unix()); err != nil {
		m.log("wsmove: a refused move's action not closed: %v", err)
		return actions.Row{}, false
	}
	row, err = actions.Get(m.DB, row.ID)
	return row, err == nil
}
