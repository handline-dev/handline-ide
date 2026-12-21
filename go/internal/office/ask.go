package office

import (
	"database/sql"
	"errors"
	"path/filepath"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/attachments"
)

// Ask is a hang an agent may not make by the office's rules, for the owner to allow: the workspace's key, the op, and what the agent said.
type Ask struct {
	Workspace string
	Op        Op
	Said      string
}

// Asker puts a before the owner as a card, asked by c's agent, and answers its number and what the agent is told.
type Asker func(c *rpc.Conn, a Ask) (number int64, said string, err error)

func isAgent(key string) bool { return actor.KindOf(key) == actor.Agent }

// readFiles reads the local files the hangs of ops name by absolute path, and puts in ops the attachments they will be: nothing is kept
// until the change is known to fit. A file is read only for one who may hang or ask to: the owner, or an agent of the workspace from where
// its files may come.
func readFiles(c *rpc.Conn, p map[string]any, home string, ops []Op) ([]attachments.Local, error) {
	var files []attachments.Local
	for i := range ops {
		pin := ops[i].Pin
		if ops[i].Op != "hang" || pin == nil || pin.Kind != "file" && pin.Kind != "picture" || !filepath.IsAbs(pin.Ref) {
			continue
		}
		if len(files) == attachments.MaxPerMessage {
			return nil, rpc.BadRequestError("one change takes at most "+itoa(attachments.MaxPerMessage)+" local files", "ops", rpc.InvalidParams)
		}
		q, owner := c.Server().DB, c.Caller.Role == "owner"
		if _, err := workspaceOf(q, c, p); err != nil {
			return nil, err
		}
		if !owner && c.Caller.Kind != "agent" {
			return nil, refusal(refused("role", "the office's rules do not let %s hang things in it", c.Caller.Actor()))
		}
		f, err := attachments.ReadLocal(q, home, c.Caller.Actor(), owner, pin.Ref, pin.Kind == "picture", "ops")
		if err != nil {
			return nil, err
		}
		if pin.Title == "" {
			pin.Title = f.Name
		}
		pin.Ref = f.ID
		files = append(files, f)
	}
	return files, nil
}

func idsOf(files []attachments.Local) []string {
	ids := make([]string, len(files))
	for i, f := range files {
		ids[i] = f.ID
	}
	return ids
}

// askToHang puts op, which fits as t tried it, before the owner. Its file, read holding it when it is a local one, is kept as one a message
// names is, so it is there when they answer.
func askToHang(c *rpc.Conn, p map[string]any, files *attachments.Store, ask Asker, t tried, op Op, read []attachments.Local) (any, error) {
	drop, err := files.Keep(read)
	if err != nil {
		return nil, err
	}
	number, said, err := ask(c, Ask{Workspace: actor.Key(actor.Workspace, t.ws), Op: op, Said: rpc.Said(p)})
	if err != nil {
		drop()
		return nil, err
	}
	out := map[string]any{"version": t.version, "change": nil, "placed": []string{}, "proposal": number, "said": said}
	if _, err := c.Effect(func(*sql.Tx) (map[string]any, error) {
		if op.Pin.Kind == "file" || op.Pin.Kind == "picture" {
			if _, err := files.Claim([]string{op.Pin.Ref}); err != nil {
				return nil, err
			}
		}
		return out, nil
	}); err != nil {
		return nil, err
	}
	return out, c.RecordWrite("office.change", p["request_id"].(string))
}

// HangAllowed makes a, a hang the owner allowed, on its workspace's office as it is now, as agent by, who asked for it: why it cannot be
// made, or nil.
func HangAllowed(q db.Q, home string, a Ask, by string, now int64, place *HangPlace) (*Refusal, error) {
	_, id, _ := actor.Parse(a.Workspace)
	if mine, _, err := team.AgentWorkspace(q, by); err != nil {
		return nil, err
	} else if mine != id {
		return refused("state", "the agent that asked is no longer in this workspace"), nil
	}
	w, err := siteOf(q, id)
	if err != nil {
		return nil, err
	}
	r, err := load(q, id)
	if err != nil {
		return nil, err
	}
	if place != nil {
		matches := a.Op.Piece == place.Piece && place.Generation == r.hangGeneration()
		if place.Piece == "" {
			matches = a.Op.Piece == "" && a.Op.Pin != nil && standFor(a.Op.Pin.Kind) == place.Stand && place.At != nil
		}
		if !matches {
			return refused("state", "%s", HangPlaceChanged), nil
		}
		a.Op.hangPlace = place
	}
	ops := []Op{a.Op}
	var shown []string // the owner saw what hangs on the card
	if a.Op.Pin != nil {
		shown = []string{a.Op.Pin.Ref}
	}
	t, err := tryChange(q, w, Who{Key: by, Hang: true, Team: w.team, Now: now}, attachments.New(home), r.version, ops, shown, itsChange)
	var no *rpc.Error
	if errors.As(err, &no) {
		if place != nil && no.RPCCode == rpc.RefusedCode {
			return refused("state", "%s", HangPlaceChanged), nil
		}
		return refused("state", "%s", no.Message), nil
	}
	if err != nil {
		return nil, err
	}
	_, _, err = commit(q, t.ws, t.l, record{by: by, said: a.Said, at: now, ops: ops, touched: t.touched}, aChange)
	return nil, err
}
