package chats

import (
	"errors"
	"time"

	"github.com/handline/handline/go/internal/projectdir"
	"github.com/handline/handline/go/protocol/rpc"
)

// Methods are the chat reads, served on the machine that holds the chats.
var Methods = []string{"chats.list", "chats.read", "chats.search"}

// RemoteOp is the runner.project op that carries a chat read to the machine that holds the chats.
const RemoteOp = "chats"

// defaultDays is how far back a list or search looks when not told.
const defaultDays = 30

// Env is what the methods run on.
type Env struct {
	Roots func() Roots // this machine's chats
	Self  string       // this machine's node id
	// Machine is another machine of the cluster as it serves projects, or why it cannot be reached; nil reaches none.
	Machine func(node string) (projectdir.Remote, error)
	// May is why the caller may not read the chats kept on machine (a node id), nil when it may; a nil caller is the daemon's own read.
	// Unset, every caller reads every machine's.
	May func(c *rpc.Conn, machine string) error
	Now func() time.Time
}

// Handler is the method name as a handler: on this machine or, when machine names another, on that one.
func (e Env) Handler(name string) func(c *rpc.Conn, p map[string]any) (any, error) {
	return func(c *rpc.Conn, p map[string]any) (any, error) {
		machine, _ := p["machine"].(string)
		if machine == "" {
			machine = e.Self
		}
		if e.May != nil {
			if err := e.May(c, machine); err != nil {
				return nil, err
			}
		}
		if machine == e.Self {
			return Serve(name, p, e.Roots(), e.Now())
		}
		if e.Machine == nil {
			return nil, rpc.BadParam("machine "+machine+" is not one this daemon reaches", "machine")
		}
		on, err := e.Machine(machine)
		if err != nil {
			return nil, err
		}
		q := map[string]any{"method": name}
		for k, v := range p {
			if k != "machine" {
				q[k] = v
			}
		}
		got, err := on.Project(RemoteOp, q, time.Minute)
		if err != nil {
			return nil, err
		}
		return got, nil
	}
}

// Serve is method answered from roots: what the machine holding the chats does for the call on this machine or another one.
func Serve(method string, p map[string]any, roots Roots, now time.Time) (any, error) {
	days := int64(defaultDays)
	if v, has := p["since_days"]; has {
		n, ok := rpc.AsInt(v)
		if !ok || n < 1 || n > 3650 {
			return nil, rpc.BadParam("since_days is a whole number from 1 to 3650", "since_days")
		}
		days = n
	}
	since := now.Add(-time.Duration(days) * 24 * time.Hour)
	folder, _ := p["folder"].(string)
	var before time.Time
	if v, has := p["before"]; has {
		text, _ := v.(string)
		var err error
		if before, err = time.Parse(time.RFC3339Nano, text); err != nil {
			return nil, rpc.BadParam("before is a time, as a chat's last gives it", "before")
		}
	}
	beforeID, _ := p["before_id"].(string)
	switch method {
	case "chats.list":
		list := []map[string]any{}
		for _, c := range roots.List(folder, since, before, beforeID) {
			list = append(list, map[string]any{"id": c.ID, "tool": c.Tool, "folder": c.Folder, "title": c.Title,
				"last": c.Last.UTC().Format(time.RFC3339Nano), "messages": c.Messages, "branch": c.Branch})
		}
		return map[string]any{"chats": list}, nil
	case "chats.read":
		id, _ := p["id"].(string)
		number := int64(1)
		if v, has := p["page"]; has {
			n, ok := rpc.AsInt(v)
			if !ok || n < 1 {
				return nil, rpc.BadParam("page is a whole number from 1", "page")
			}
			number = n
		}
		got, err := roots.Read(id, int(number))
		if err != nil {
			field := "id"
			if errors.Is(err, ErrBadPage) {
				field = "page"
			}
			return nil, rpc.BadParam(err.Error(), field)
		}
		return map[string]any{"id": got.ID, "tool": got.Tool, "folder": got.Folder, "title": got.Title, "pages": got.Pages,
			"page": got.Number, "text": got.Text}, nil
	case "chats.search":
		raw, _ := p["words"].([]any)
		var words []string
		for _, w := range raw {
			s, ok := w.(string)
			if !ok || s == "" {
				return nil, rpc.BadParam("words are non-empty strings", "words")
			}
			words = append(words, s)
		}
		if len(words) == 0 {
			return nil, rpc.BadParam("words has at least one word", "words")
		}
		hits := []map[string]any{}
		for _, h := range roots.Search(words, folder, since) {
			hits = append(hits, map[string]any{"id": h.ID, "tool": h.Tool, "folder": h.Folder, "page": h.Page, "line": h.Line})
		}
		return map[string]any{"hits": hits}, nil
	}
	return nil, rpc.BadParam("not a chats method: "+method, "method")
}
