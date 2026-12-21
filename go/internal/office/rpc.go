package office

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/attachments"
)

// Register adds office.get, office.offer, office.change, office.undo, office.reset, office.restore and office.changes; home keeps the files and
// pictures that hang, and ask raises the card of a hang its agent may not make (nil: it is refused).
func Register(s *rpc.Server, home string, ask Asker) {
	s.Register("office.get", rpc.Method{Read: true, Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		q := c.Server().DB
		ws, err := workspaceOf(q, c, p)
		if err != nil {
			return nil, err
		}
		return officeOf(q, c, ws)
	}})
	s.Register("office.changes", rpc.Method{Read: true, Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		q := c.Server().DB
		ws, err := workspaceOf(q, c, p)
		if err != nil {
			return nil, err
		}
		limit := 50
		if n, ok := rpc.AsInt(p["limit"]); ok && n >= 1 && n <= 200 {
			limit = int(n)
		}
		list, err := changes(q, ws.id, limit)
		return map[string]any{"changes": list}, err
	}})
	s.Register("office.offer", rpc.Method{Handler: offer})
	s.Register("office.change", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		return changeOffice(c, p, home, ask)
	}, OwnEvent: true})
	s.Register("office.undo", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		return undo(c, p, attachments.New(home))
	}})
	s.Register("office.reset", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
			ws, err := workspaceOf(tx, c, p)
			if err != nil {
				return nil, err
			}
			if _, _, err := commit(tx, ws.id, nil, record{by: c.Caller.Actor(), at: time.Now().Unix()}, aReset); err != nil {
				return nil, err
			}
			return map[string]any{"accepted": true, "said": "the office is drawn as the town would draw it"}, nil
		})
	}})
	s.Register("office.restore", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
			ws, err := workspaceOf(tx, c, p)
			if err != nil {
				return nil, err
			}
			r, err := load(tx, ws.id)
			if err != nil {
				return nil, err
			}
			switch {
			case r.aside == nil:
				return nil, rpc.Refused("no arrangement of this office is set aside", "state", "")
			case r.layout != nil:
				return nil, rpc.Refused("the office is arranged now: it was arranged again since the reset", "state", "")
			}
			if _, _, err := commit(tx, ws.id, nil, record{by: c.Caller.Actor(), at: time.Now().Unix()}, aRestore); err != nil {
				return nil, err
			}
			return map[string]any{"accepted": true, "said": "the office is arranged as it was"}, nil
		})
	}})
}

// site is a workspace an office call names, with what decides who may change its office.
type site struct {
	id      int64
	key     string
	arrange string // office_arrange: "" (the founder only), lead or team
	hang    bool
	lead    string // the lead agent's key, "" for none
	team    int
	newest  int64 // the agent of the team that joined last, 0 for none
}

// workspaceOf is the workspace p names: not_found for none, refused not_self for an agent of another.
func workspaceOf(q db.Q, c *rpc.Conn, p map[string]any) (site, error) {
	key, _ := p["workspace"].(string)
	k, id, ok := actor.Parse(key)
	if !ok || k != actor.Workspace {
		return site{}, rpc.BadRequestError("workspace is a workspace key, such as w1", "workspace", rpc.InvalidParams)
	}
	w, err := siteOf(q, id)
	if err != nil {
		return w, err
	}
	if c.Caller.Kind == "agent" {
		mine, _, err := team.AgentWorkspace(q, c.Caller.Key)
		if err != nil {
			return w, err
		}
		if mine != id {
			return w, rpc.Refused("an agent changes and reads only its own workspace's office", "not_self", "")
		}
	}
	return w, nil
}

// siteOf is workspace id: not_found for none.
func siteOf(q db.Q, id int64) (site, error) {
	w := site{id: id, key: actor.Key(actor.Workspace, id)}
	var lead sql.NullInt64
	err := q.QueryRow("SELECT lead FROM workspaces WHERE id = ?", id).Scan(&lead)
	if errors.Is(err, sql.ErrNoRows) {
		return w, rpc.NotFoundError("no workspace " + w.key)
	}
	if err != nil {
		return w, err
	}
	agents, err := team.DeskAgents(q, id)
	if err != nil {
		return w, err
	}
	if w.team = len(agents); w.team > 0 {
		w.newest = agents[w.team-1].ID
	}
	if lead.Valid {
		w.lead = actor.Key(actor.Agent, lead.Int64)
	}
	rules, err := team.KeptRules(q, id)
	if err != nil {
		return w, err
	}
	for _, r := range rules {
		switch r.Key {
		case team.RuleOfficeArrange:
			w.arrange, _ = r.Value.(string)
		case team.RuleOfficeHang:
			w.hang, _ = r.Value.(bool)
		}
	}
	return w, nil
}

// who is the caller as the office's rules see it: the founder does anything; an agent arranges as office_arrange says and hangs
// when it arranges or office_hang is on; another person only looks.
func (w site) who(c *rpc.Conn) Who {
	me := Who{Key: c.Caller.Actor(), Founder: c.Caller.Role == "owner", Team: w.team, Now: time.Now().Unix()}
	if me.Founder {
		me.Arrange, me.Hang = true, true
	} else if c.Caller.Kind == "agent" {
		me.Arrange = w.arrange == "team" || w.arrange == "lead" && me.Key == w.lead
		me.Hang = me.Arrange || w.hang
	}
	return me
}

func officeOf(q db.Q, c *rpc.Conn, w site) (map[string]any, error) {
	r, err := load(q, w.id)
	if err != nil {
		return nil, err
	}
	var layout any
	switch {
	case r.layout != nil:
		layout = r.layout
	case r.offered != nil:
		layout = r.offered
	}
	arrange := w.arrange
	if arrange == "" {
		arrange = "me"
	}
	me := w.who(c)
	return map[string]any{"workspace": w.key, "version": r.version, "arranged": r.layout != nil, "layout": layout, "aside": r.aside != nil,
		"settings": map[string]any{"arrange": arrange, "hang": w.hang}, "may": map[string]any{"arrange": me.Arrange, "hang": me.Hang}}, nil
}

func offer(c *rpc.Conn, p map[string]any) (any, error) {
	raw, err := json.Marshal(p["layout"])
	if err != nil {
		return nil, err
	}
	var l Layout
	if err := json.Unmarshal(raw, &l); err != nil {
		return nil, rpc.BadRequestError("layout is an OfficeLayout: "+err.Error(), "layout", rpc.InvalidParams)
	}
	if why := valid(&l); why != "" {
		return nil, rpc.BadRequestError(why, "layout", rpc.InvalidParams)
	}
	return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		w, err := workspaceOf(tx, c, p)
		if err != nil {
			return nil, err
		}
		r, err := load(tx, w.id)
		if err != nil {
			return nil, err
		}
		if r.layout != nil {
			return map[string]any{"accepted": true, "said": "the office is kept as arranged"}, nil
		}
		if r.offered != nil && same(r.offered, &l) {
			return map[string]any{"accepted": true, "said": "the office is kept as drawn"}, nil
		}
		return map[string]any{"accepted": true, "said": "the office is kept as drawn"}, saveOffer(tx, w.id, &l, c.Caller.Actor(), time.Now().Unix())
	})
}

func refusal(r *Refusal) error { return rpc.Refused(r.Reason, r.Gate, "") }

func changeOffice(c *rpc.Conn, p map[string]any, home string, ask Asker) (any, error) {
	files := attachments.New(home)
	raw, err := json.Marshal(p["ops"])
	if err != nil {
		return nil, err
	}
	var ops []Op
	if err := json.Unmarshal(raw, &ops); err != nil || len(ops) == 0 {
		return nil, rpc.BadRequestError("ops is a list of OfficeOp", "ops", rpc.InvalidParams)
	}
	base, ok := rpc.AsInt(p["base"])
	if !ok {
		return nil, rpc.BadRequestError("base is the version the change was made from", "base", rpc.InvalidParams)
	}
	read, err := readFiles(c, p, home, ops)
	if err != nil {
		return nil, err
	}
	dry, _ := p["dry_run"].(bool)
	w, err := workspaceOf(c.Server().DB, c, p)
	if err != nil {
		return nil, err
	}
	me := w.who(c)
	asks := ask != nil && c.Caller.Kind == "agent" && !me.Hang && len(ops) == 1 && ops[0].Op == "hang"
	if asks {
		me.Hang = true // the owner may allow it
	}
	if asks || dry || len(read) > 0 { // tried first, so a refused change keeps no file
		t, err := tryChange(c.Server().DB, w, me, files, base, ops, idsOf(read), aDryRun)
		switch {
		case err != nil:
			return nil, err
		case dry && asks:
			return map[string]any{"version": t.version, "change": nil, "placed": []string{}, "said": "it fits; the owner is asked before it hangs"}, nil
		case dry:
			return map[string]any{"version": t.version, "change": nil, "placed": t.placed, "said": "the change fits"}, nil
		case asks:
			return askToHang(c, p, files, ask, t, ops[0], read)
		}
	}
	drop, err := files.Keep(read)
	if err != nil {
		return nil, err
	}
	out, err := c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		w, err := workspaceOf(tx, c, p)
		if err != nil {
			return nil, err
		}
		t, err := tryChange(tx, w, w.who(c), files, base, ops, idsOf(read), itsChange)
		if err != nil {
			return nil, err
		}
		version, id, err := commit(tx, t.ws, t.l, record{by: t.by, said: rpc.Said(p), at: t.at, ops: ops, touched: t.touched}, aChange)
		if err != nil {
			return nil, err
		}
		return map[string]any{"version": version, "change": id, "placed": t.placed, "said": "the office is changed"}, nil
	})
	if err != nil {
		drop()
		return nil, err
	}
	return out, c.RecordWrite("office.change", p["request_id"].(string))
}

// tried is a change made on the office as it is kept, not yet kept itself.
type tried struct {
	ws, version, at int64
	by              string
	l               *Layout
	placed          []string
	touched         []Touch
}

// What tryChange's and claim's dry says.
const (
	aDryRun   = true
	itsChange = false
)

// tryChange makes ops on w's office as me, from version base. read is the attachments the change itself put in, which nothing names yet.
func tryChange(q db.Q, w site, me Who, files *attachments.Store, base int64, ops []Op, read []string, dry bool) (tried, error) {
	r, err := load(q, w.id)
	if err != nil {
		return tried{}, err
	}
	if base != r.version {
		return tried{}, rpc.Refused("the office changed since: it is at version "+itoa(r.version)+"; read it again", "state", "")
	}
	l := r.layout
	if l == nil {
		if l = r.offered; l == nil {
			return tried{}, rpc.Refused("nobody has drawn this office yet: the owner opens it in the town once", "state", "")
		}
	}
	placed, touched, refused := Apply(l, ops, me)
	if refused != nil {
		return tried{}, refusal(refused)
	}
	if placed == nil {
		placed = []string{}
	}
	if err := claim(q, files, touched, read, "ops", isAgent(me.Key), dry); err != nil {
		return tried{}, err
	}
	return tried{ws: w.id, version: r.version, at: me.Now, by: me.Key, l: l, placed: placed, touched: touched}, nil
}

// claim keeps each file or picture a change hangs as long as it hangs: it must be an upload that finished and is still kept, and for
// an agent one a task or a message already shows, as for any text that names one, or one in read, which it just put in. A dry run only
// checks.
func claim(q db.Q, files *attachments.Store, touched []Touch, read []string, field string, agent, dry bool) error {
	var ids []string
	for _, t := range touched {
		if t.After == nil {
			continue
		}
		for _, pin := range t.After.Pins {
			if (pin.Kind == "file" || pin.Kind == "picture") && (t.Before == nil || !slices.Contains(t.Before.Pins, pin)) {
				ids = append(ids, pin.Ref)
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	named := slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return slices.Contains(read, id) })
	if err := files.Usable(q, named, field, agent); err != nil || dry {
		return err
	}
	_, err := files.Claim(ids)
	return err
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
