package office

import (
	"database/sql"
	"errors"

	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/attachments"
)

func undo(c *rpc.Conn, p map[string]any, files *attachments.Store) (any, error) {
	id, ok := rpc.AsInt(p["change"])
	if !ok {
		return nil, rpc.BadRequestError("change is a change's id", "change", rpc.InvalidParams)
	}
	return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		w, err := workspaceOf(tx, c, p)
		if err != nil {
			return nil, err
		}
		m, err := kept(tx, w.id, id)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, rpc.NotFoundError("no change " + itoa(id) + " of this office")
		}
		if err != nil {
			return nil, err
		}
		if m.undone != 0 {
			return nil, rpc.Refused("change "+itoa(id)+" was undone by change "+itoa(m.undone), "state", "")
		}
		r, err := load(tx, w.id)
		if err != nil {
			return nil, err
		}
		if r.layout == nil || m.version <= r.reset {
			return nil, rpc.Refused("the office was reset since: nothing of that change stands", "state", "")
		}
		me := w.who(c)
		if r := mayUndo(me, m, r.layout); r != nil {
			return nil, refusal(r)
		}
		var deskUpto *int64
		if m.deskUpto != nil {
			me.Team = 0 // a desk nobody asked for may go, though the team then has fewer than its agents
			deskUpto = &w.newest
		}
		back, refused := Undo(r.layout, m.touched, me)
		if refused != nil {
			return nil, refusal(refused)
		}
		if err := claim(tx, files, back, nil, "change", c.Caller.Kind == "agent", itsChange); err != nil {
			return nil, err
		}
		undoes := id
		version, change, err := commit(tx, w.id, r.layout, record{by: me.Key, said: rpc.Said(p), at: me.Now, ops: []Op{}, touched: back, undoes: &undoes, deskUpto: deskUpto}, aChange)
		if err != nil {
			return nil, err
		}
		return map[string]any{"version": version, "change": change, "said": "the change is undone"}, nil
	})
}

// mayUndo is why me may not undo m on l: another's change, or one touching a piece since locked, is the founder's to undo.
func mayUndo(me Who, m made, l *Layout) *Refusal {
	if me.Founder {
		return nil
	}
	if m.by != me.Key {
		return refused("role", "only the owner undoes a change %s did not make", me.Key)
	}
	bare := func(p *Piece) *Piece {
		if p == nil {
			return nil
		}
		q := clonePiece(*p)
		q.Pins = nil
		return &q
	}
	for _, t := range m.touched {
		arranged := !t.stood() && !same(bare(t.Before), bare(t.After))
		if i := l.find(t.ID); arranged && i >= 0 && l.Pieces[i].Lock {
			return refused("state", "%s is locked: only the owner moves it", t.ID)
		}
		if !me.Arrange && arranged {
			return refused("role", "the office's rules no longer let %s arrange it, so only the owner undoes this change", me.Key)
		}
		if !me.Hang && !arranged && !same(t.Before, t.After) {
			return refused("role", "the office's rules no longer let %s hang things in it, so only the owner undoes this change", me.Key)
		}
	}
	return nil
}

// stood is whether t is a stand that came or went with what hangs on it.
func (t Touch) stood() bool {
	return t.Before == nil && t.After != nil && t.After.Stand || t.After == nil && t.Before != nil && t.Before.Stand
}
