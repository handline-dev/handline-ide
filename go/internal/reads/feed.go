package reads

import (
	"encoding/json"
	"strings"

	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/protocol/rpc"
)

const (
	feedDefault = 50
	feedMax     = 200
)

// jsonValue is a stored JSON text as a value, numbers kept as written; nil for none or garbage.
func jsonValue(s string) any {
	if s == "" {
		return nil
	}
	d := json.NewDecoder(strings.NewReader(s))
	d.UseNumber()
	var v any
	if d.Decode(&v) != nil {
		return nil
	}
	return v
}

func eventOf(ev *stream.Event) map[string]any {
	return map[string]any{"cursor": ev.Cursor, "topic": ev.Topic, "type": ev.Type, "at": ev.At, "actor": jsonValue(string(ev.Actor)),
		"agent": textOrNil(ev.Agent), "title": textOrNil(ev.Title), "target": jsonValue(string(ev.Target)), "data": jsonValue(string(ev.Data))}
}

func textOrNil(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

// eventsFeed is events.feed: the newest events of the topics, or the ones after a cursor, with the cursor to resume from
// and whether retention has dropped what the cursor asked for.
func (e *Env) eventsFeed(c *rpc.Conn, params map[string]any) (any, error) {
	topics := []string{"notifications"}
	if v, has := params["topics"]; has && v != nil {
		list, ok := v.([]any)
		if !ok || len(list) == 0 {
			return nil, badParam("topics is a list of topic names", "topics")
		}
		topics = topics[:0]
		for _, t := range list {
			s, ok := t.(string)
			if !ok {
				return nil, badParam("topics is a list of topic names", "topics")
			}
			topics = append(topics, s)
		}
		for _, t := range topics {
			if !stream.Daemon(t) {
				return nil, badParam("no such topic: "+t, "topics")
			}
		}
	}
	if err := stream.Allowed(c, topics...); err != nil {
		return nil, err
	}
	var since *int64
	if v, has := params["since"]; has && v != nil {
		n, ok := rpc.AsInt(v)
		if !ok || n < 0 {
			return nil, badParam("since is a cursor, a non-negative integer", "since")
		}
		since = &n
	}
	limit := int64(feedDefault)
	if v, has := params["limit"]; has {
		n, ok := rpc.AsInt(v)
		if !ok || n < 1 {
			return nil, badParam("limit is a positive integer", "limit")
		}
		limit = min(n, feedMax)
	}
	log := &stream.Log{DB: e.DB}
	newest, err := log.Newest()
	if err != nil {
		return nil, err
	}
	var rows []*stream.Event
	gap := false
	if since == nil {
		rows, err = log.Latest(topics, int(limit))
	} else {
		pruned, perr := log.PrunedThrough()
		if perr != nil {
			return nil, perr
		}
		gap = *since < pruned
		rows, err = log.Since(max(*since, pruned), topics, "", int(limit))
	}
	if err != nil {
		return nil, err
	}
	// the cursor below is where the log was read to, not the last event this caller may see
	read := stream.Reader(c, topics, e.EventFor, e.EventHidden, e.ShownAs)
	events := make([]any, 0, len(rows))
	for _, r := range rows {
		if mine := read(r); mine != nil {
			events = append(events, eventOf(mine))
		}
	}
	cursor := newest
	if since != nil {
		cursor = max(*since, cursor)
	}
	if len(rows) > 0 {
		cursor = rows[len(rows)-1].Cursor
	}
	return map[string]any{"events": events, "cursor": cursor, "gap": gap}, nil
}

// promptList is prompt.list: the agent's open prompt, if the screen watch has refreshed it lately.
func (e *Env) promptList(c *rpc.Conn, params map[string]any) (any, error) {
	name, err := e.named(params)
	if err != nil {
		return nil, err
	}
	p, err := e.openPrompt(name)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return map[string]any{"prompts": []any{}}, nil
	}
	return map[string]any{"prompts": []any{p}}, nil
}
