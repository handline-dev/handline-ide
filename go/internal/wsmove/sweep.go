package wsmove

import (
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/projectdir"
	"github.com/handline/handline/go/kit/actor"
)

// Sweep ends what a move left undone, each pass: a move with no mover (the daemon restarted under it, or it failed with something made
// on the target) has what it made on the target removed and is closed; and the old copy of each move done is removed from the
// machine it left, once the workspace is no longer on that machine. A machine offline is tried again at the next pass. A project
// deleted, or back on that machine, keeps its old copy.
func (m *Mover) Sweep() error {
	if err := m.rollBack(); err != nil {
		return err
	}
	if err := m.sweepOldCopies(""); err != nil {
		return err
	}
	m.reapTemps()
	return nil
}

// rollBack ends each move that has no mover (its daemon died under it) as failed at once, so the workspace may move again, and takes
// away what it made on its target: when the target can be reached and the project did not arrive there since. A move that failed with
// its mover alive has cleaned up as far as it could and is left as it ended.
func (m *Mover) rollBack() error {
	open, err := actions.Of(m.DB, kind, actions.Running, actions.Failed)
	if err != nil {
		return err
	}
	for _, row := range open {
		ws := workspaceOf(row)
		f := factsOf(row)
		if row.State == actions.Running {
			if m.isLive(ws) {
				continue
			}
			f.Cleanup = len(f.Made) > 0
			if err := actions.SetFacts(m.DB, row.ID, f.asMap()); err != nil {
				return err
			}
			if _, err := actions.End(m.DB, row.ID, actions.Failed, m.stoppedSaid(ws, f), m.now().Unix()); err != nil {
				return err
			}
		}
		if !f.Cleanup {
			continue
		}
		if err := m.takeAwayMade(row, ws, f); err != nil {
			return err
		}
	}
	return nil
}

// takeAwayMade removes what a dead move made on its target, unless the project is on that machine now (what stands there is it) or the
// workspace moves again at this moment (the next pass looks again).
func (m *Mover) takeAwayMade(row actions.Row, ws int64, f facts) error {
	if m.isLive(ws) {
		return nil
	}
	machine, found, err := team.WorkspaceMachine(m.DB, ws)
	if err != nil {
		return err
	}
	if found && machine != f.To {
		on, err := m.machine(f.To)
		if err != nil {
			return nil // the target is not reachable: the next pass tries again
		}
		if _, err := on.Project("remove", map[string]any{"paths": f.Made}, projectdir.PieceWait); err != nil {
			m.log("wsmove: what a move made on %s not removed yet: %v", f.To, err)
			return nil
		}
		m.log("wsmove: removed %s on %s, made by a move that did not end", strings.Join(f.Made, ", "), f.To)
	}
	f.Made, f.Cleanup = nil, false
	return actions.SetFacts(m.DB, row.ID, f.asMap())
}

// workspaceOf is the id of the workspace row's move is of.
func workspaceOf(row actions.Row) int64 {
	_, id, _ := actor.Parse(row.Subject)
	return id
}

// stoppedSaid is what a move says that ended with no mover: it stopped, and the project is where it was.
func (m *Mover) stoppedSaid(ws int64, f facts) string {
	name := actor.Key(actor.Workspace, ws)
	if w, found, err := team.WorkspaceToMove(m.DB, name); err == nil && found {
		name = w.Name
	}
	toName, _ := m.nodeName(f.To)
	fromName, _ := m.nodeName(f.From)
	return fmt.Sprintf("The move to %s stopped when the daemon restarted, so %s stays on %s.", toName, name, fromName)
}

// sweepFrom removes the old copies of moves that left machine from, before another move puts a project there.
func (m *Mover) sweepFrom(from string) {
	if err := m.sweepOldCopies(from); err != nil {
		m.log("wsmove: the old copies on %s not swept: %v", from, err)
	}
}

// sweepOldCopies removes the old copy of each move done that left machine from ("" for any).
func (m *Mover) sweepOldCopies(from string) error {
	done, err := actions.Of(m.DB, kind, actions.Done)
	if err != nil {
		return err
	}
	for _, row := range done {
		f := factsOf(row)
		if f.OldRemovedAt != 0 || (from != "" && f.From != from) {
			continue
		}
		ws := workspaceOf(row)
		machine, found, err := team.WorkspaceMachine(m.DB, ws)
		if err != nil {
			return err
		}
		if !found || machine == f.From || len(f.OldCopy) == 0 {
			if err := m.oldCopyGone(row, f); err != nil {
				return err
			}
			continue
		}
		on, err := m.machine(f.From)
		if err != nil {
			continue
		}
		if f.From == m.Self && m.PreserveCopies != nil {
			if err := m.PreserveCopies(f.OldCopy); err != nil {
				m.log("wsmove: claim copies not preserved yet: %v", err)
				continue
			}
		}
		if _, err := on.Project("remove", map[string]any{"paths": f.OldCopy, "keep": f.OldKeep}, projectdir.PieceWait); err != nil {
			m.log("wsmove: the old folders on %s not removed yet: %v", f.From, err)
			continue
		}
		m.log("wsmove: removed %s on %s", strings.Join(f.OldCopy, ", "), f.From)
		if err := m.oldCopyGone(row, f); err != nil {
			return err
		}
	}
	return nil
}

// oldCopyGone records that a move's old copy is gone, or was never to be removed.
func (m *Mover) oldCopyGone(row actions.Row, f facts) error {
	f.OldRemovedAt = m.now().Unix()
	return actions.SetFacts(m.DB, row.ID, f.asMap())
}
