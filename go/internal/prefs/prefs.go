// Package prefs keeps each person's view preferences (contract Prefs): prefs.get, prefs.set, and the cleanup when an agent goes. A
// rename keeps the agent's key, which is what pins and order hold. The watcher's Prefs detector tells the prefs topic.
package prefs

import (
	"database/sql"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// Nav is NavPrefs.
type Nav struct {
	Pins       []string `json:"pins"`
	UnreadOnly bool     `json:"unread_only"`
	Hidden     []string `json:"hidden"`
	Layout     string   `json:"layout"`
	Order      []string `json:"order"`
	// Folded is the sections the list folds: a workspace's by its key, a group's as group:<id>.
	Folded []string `json:"folded"`
	// WorkspaceOrder is the workspaces' keys as the person placed them; one not in it comes after them.
	WorkspaceOrder []string `json:"workspace_order"`
	// Later is the For you items put off, by "kind:id".
	Later map[string]Later `json:"later,omitempty"`
}

// Later is one deferral (contract Later): the item returns at Until, or when task AfterTask is done or discarded. Exactly one is set. It
// stays once it is over, for as long as its item waits: it says when the item came back, and that its person's word stands over an
// agent's day.
type Later struct {
	Until     string `json:"until,omitempty"` // RFC 3339, as the contract's Timestamp
	AfterTask int64  `json:"after_task,omitempty"`
	At        string `json:"at,omitempty"` // when it was given, as Until: it holds only for an ask made by then
}

// laterKinds are the kinds of For you item that can wait: a prompt, a proposal or a macOS ask holds up a running agent.
var laterKinds = []string{"task", "comment", "machine", "offline_device"}

var (
	dots    = []string{"needs", "working", "waking", "idle", "sleeping"}
	layouts = []string{"tree", "flat"}
)

func defaults() Nav {
	return Nav{Pins: []string{}, Hidden: []string{}, Layout: "tree", Order: []string{}, Folded: []string{}, WorkspaceOrder: []string{}}
}

type querier interface {
	QueryRow(string, ...any) *sql.Row
}

// Of is the Prefs kept for person, the defaults when none are, as the contract has them: a deferral's At is the daemon's own.
func Of(q querier, person string) (map[string]any, error) {
	nav, err := navOf(q, person)
	if err != nil {
		return nil, err
	}
	for k, l := range nav.Later {
		l.At = ""
		nav.Later[k] = l
	}
	return map[string]any{"nav": nav}, nil
}

// navOf ignores a stored key Nav no longer has (collapsed); the next save drops it.
func navOf(q querier, person string) (Nav, error) {
	n := defaults()
	var raw string
	err := q.QueryRow("SELECT nav FROM prefs WHERE person = ?", person).Scan(&raw)
	if err == sql.ErrNoRows {
		return n, nil
	}
	if err != nil {
		return n, err
	}
	return n, json.Unmarshal([]byte(raw), &n)
}

func save(tx *sql.Tx, person string, n Nav) error {
	b, err := json.Marshal(n)
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT INTO prefs(person, nav, updated_at) VALUES(?, ?, ?) "+
		"ON CONFLICT(person) DO UPDATE SET nav = excluded.nav, updated_at = excluded.updated_at", person, string(b), time.Now().Unix())
	return err
}

// Register adds prefs.get and prefs.set. waiting is the For you items that wait on a person, put off or not, by "kind:id".
func Register(s *rpc.Server, home string, waiting func(person string) (map[string]bool, error)) {
	s.Register("prefs.get", rpc.Method{Handler: func(c *rpc.Conn, _ map[string]any) (any, error) {
		return Of(c.Server().DB, c.Caller.Actor())
	}})
	s.Register("prefs.set", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		changes, _ := p["changes"].(map[string]any)
		nav, ok := changes["nav"].(map[string]any)
		if !ok {
			return nil, rpc.BadParam("changes.nav is an object of NavPrefs keys", "changes.nav")
		}
		var waits map[string]bool
		if _, has := nav["later"]; has {
			var err error
			if waits, err = waiting(c.Caller.Actor()); err != nil {
				return nil, err
			}
		}
		return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
			n, err := navOf(tx, c.Caller.Actor())
			if err != nil {
				return nil, err
			}
			if err := apply(&n, nav, paths.ListAgents(home), waits); err != nil {
				return nil, err
			}
			if err := save(tx, c.Caller.Actor(), n); err != nil {
				return nil, err
			}
			return map[string]any{"accepted": true, "said": "prefs saved"}, nil
		})
	}})
}

// apply sets each key of changes on n, checked. waits is the items that wait on the person, which later's entries are kept for.
func apply(n *Nav, changes map[string]any, agents []string, waits map[string]bool) error {
	for k, v := range changes {
		field := "changes.nav." + k
		switch k {
		case "pins", "order":
			names, ok := uniqueNames(v)
			if !ok {
				return rpc.BadParam(field+" is a list of agent names, none twice", field)
			}
			for _, name := range names {
				if !slices.Contains(agents, name) {
					return rpc.BadParam(field+" names "+name+", which is no agent", field)
				}
			}
			if k == "pins" {
				n.Pins = names
			} else {
				n.Order = names
			}
		case "folded":
			keys, ok := uniqueNames(v)
			if !ok {
				return rpc.BadParam(field+" is a list of workspace keys and group:<id>, none twice", field)
			}
			n.Folded = keys
		case "workspace_order":
			keys, ok := uniqueNames(v)
			if !ok {
				return rpc.BadParam(field+" is a list of workspace keys, none twice", field)
			}
			n.WorkspaceOrder = keys
		case "hidden":
			names, ok := uniqueNames(v)
			for _, d := range names {
				ok = ok && slices.Contains(dots, d)
			}
			if !ok {
				return rpc.BadParam(field+" is a list of needs, working, waking, idle and sleeping, none twice", field)
			}
			n.Hidden = names
		case "unread_only":
			b, ok := v.(bool)
			if !ok {
				return rpc.BadParam(field+" is true or false", field)
			}
			n.UnreadOnly = b
		case "layout":
			s, _ := v.(string)
			if !slices.Contains(layouts, s) {
				return rpc.BadParam(field+" is tree or flat", field)
			}
			n.Layout = s
		case "later":
			if err := applyLater(n, v, field, waits); err != nil {
				return err
			}
		default:
			return rpc.BadParam("changes.nav has no "+k, field)
		}
	}
	return nil
}

// applyLater merges v, an object of "kind:id" to a deferral or null, into n.Later, and drops the ended entries of items that wait no more. A
// time that has passed is now: the item is back, whatever day its agent gave it.
func applyLater(n *Nav, v any, field string, waits map[string]bool) error {
	entries, ok := v.(map[string]any)
	if !ok {
		return rpc.BadParam(field+" is an object of kind:id to a deferral or null", field)
	}
	next := maps.Clone(n.Later)
	if next == nil {
		next = map[string]Later{}
	}
	now := time.Now().UTC()
	for key, e := range entries {
		kind, id, _ := strings.Cut(key, ":")
		if !slices.Contains(laterKinds, kind) || id == "" {
			return rpc.BadParam(field+" key "+key+" is not kind:id of a For you item", field)
		}
		if e == nil {
			delete(next, key)
			continue
		}
		obj, _ := e.(map[string]any)
		until, hasUntil := obj["until"]
		after, hasAfter := obj["after_task"]
		if hasUntil == hasAfter || len(obj) != 1 {
			return rpc.BadParam(field+"."+key+" has exactly one of until and after_task", field+"."+key)
		}
		l := Later{At: now.Format(time.RFC3339)}
		if hasUntil {
			if t, ok := timeOf(until); ok {
				l.Until = l.At
				if t.After(now) {
					l.Until = t.UTC().Format(time.RFC3339)
				}
			}
		} else if n, ok := rpc.AsInt(after); ok {
			l.AfterTask = n
		}
		if l.Until == "" && l.AfterTask <= 0 {
			return rpc.BadParam(field+"."+key+" is a time (until) or a task number (after_task)", field+"."+key)
		}
		next[key] = l
	}
	maps.DeleteFunc(next, func(key string, l Later) bool {
		until, timed := l.UntilUnix()
		return !waits[key] && (!timed || until <= now.Unix()) // a time to come stays: a task parked as a draft waits again once queued
	})
	n.Later = next
	if len(next) == 0 {
		n.Later = nil
	}
	return nil
}

// timeOf is a Timestamp (RFC 3339).
func timeOf(v any) (time.Time, bool) {
	s, _ := v.(string)
	t, err := time.Parse(time.RFC3339, s)
	return t, err == nil
}

// UntilUnix is when a deferral to a time ends, 0 for a time that does not read; false for one to a task's end.
func (l Later) UntilUnix() (int64, bool) {
	if l.AfterTask > 0 {
		return 0, false
	}
	t, ok := timeOf(l.Until)
	if !ok {
		return 0, true
	}
	return t.Unix(), true
}

// LaterOf is the deferrals the person kept, by "kind:id".
func LaterOf(q querier, person string) (map[string]Later, error) {
	n, err := navOf(q, person)
	return n.Later, err
}

func uniqueNames(v any) ([]string, bool) {
	list, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := []string{}
	for _, x := range list {
		s, ok := x.(string)
		if !ok || s == "" || slices.Contains(out, s) {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

// Forget drops agent from every person's pins and order.
func Forget(tx *sql.Tx, agent string) error {
	return each(tx, func(names []string) []string {
		return slices.DeleteFunc(names, func(s string) bool { return s == agent })
	})
}

// each rewrites the pins and order of every person, storing only what changed.
func each(tx *sql.Tx, edit func([]string) []string) error {
	rows, err := tx.Query("SELECT person FROM prefs")
	if err != nil {
		return err
	}
	var people []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			rows.Close()
			return err
		}
		people = append(people, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, p := range people {
		n, err := navOf(tx, p)
		if err != nil {
			return err
		}
		pins, order := slices.Clone(n.Pins), slices.Clone(n.Order)
		n.Pins, n.Order = edit(n.Pins), edit(n.Order)
		if slices.Equal(pins, n.Pins) && slices.Equal(order, n.Order) {
			continue
		}
		if err := save(tx, p, n); err != nil {
			return err
		}
	}
	return nil
}
