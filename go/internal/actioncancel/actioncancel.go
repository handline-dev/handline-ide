// Package actioncancel is action.cancel: one method that cancels any running, cancellable long action by its id. Each kind registers its
// own cancel, which stays the only thing that stops that kind; this method finds the action, refuses what cannot be cancelled and
// answers settled for one that ended.
package actioncancel

import (
	"database/sql"
	"errors"
	"strconv"
	"sync"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/protocol/rpc"
)

// Func cancels the running action row for the caller c as its kind's own cancel does, ending it cancelled; it answers as that cancel does
// (a write's Effect). It is called only for an action that runs and can be cancelled.
type Func func(c *rpc.Conn, row actions.Row) (any, error)

// Registry holds each kind's cancel. The zero value is ready; a kind without one cannot be cancelled.
type Registry struct{ fns sync.Map }

// Add sets kind's cancel; a later one for the same kind replaces it.
func (r *Registry) Add(kind string, f Func) { r.fns.Store(kind, f) }

func (r *Registry) of(kind string) Func {
	f, _ := r.fns.Load(kind)
	fn, _ := f.(Func)
	return fn
}

// Register adds action.cancel to s, reading actions from q and cancelling through r.
func Register(s *rpc.Server, q db.Q, r *Registry) {
	s.Register("action.cancel", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		id, ok := rpc.AsInt(p["id"])
		if !ok {
			return nil, rpc.BadParam("id is an action's id, as LastAction gives it", "id")
		}
		row, err := actions.Get(q, id)
		if errors.Is(err, sql.ErrNoRows) {
			e := rpc.NotFoundError("no such action: " + strconv.FormatInt(id, 10))
			e.Data = map[string]any{"what": "action", "name": strconv.FormatInt(id, 10)}
			return nil, e
		}
		if err != nil {
			return nil, err
		}
		if row.State != actions.Running {
			return nil, rpc.SettledRefusal(rpc.Settled{Outcome: row.State, Same: row.State == actions.Cancelled, At: row.EndedAt})
		}
		cancel := r.of(row.Kind)
		if !row.Cancellable || cancel == nil {
			return nil, rpc.Refused(notCancellable(row), "state", "")
		}
		return cancel(c, row)
	}})
}

func notCancellable(row actions.Row) string {
	if row.Kind == actions.KindMove {
		return "The move is past the point where it can be cancelled."
	}
	return "This cannot be cancelled now."
}
