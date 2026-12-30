package taskwrites

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/watch"
)

// watchParam is task.new's watch {vendor, target, until?}: required with owner gate, refused with any other.
func watchParam(p map[string]any, owner string) (*db.Watch, error) {
	raw, given := p["watch"]
	switch {
	case owner == db.Gate && !given:
		return nil, rpc.BadParam("a gate watches something: watch {vendor, target, until}", "watch")
	case owner != db.Gate && given:
		return nil, rpc.BadParam("watch goes with owner gate", "watch")
	case !given:
		return nil, nil
	}
	w, err := parseWatch(raw)
	if err != nil {
		return nil, err
	}
	return w, watchReady(w)
}

// parseWatch is a watch param made whole by its vendor without reading anything (watch.Parse); every refusal is a bad watch.
func parseWatch(raw any) (*db.Watch, error) {
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, rpc.BadParam("watch is {vendor, target, until}", "watch")
	}
	vendor, _ := m["vendor"].(string)
	target, _ := m["target"].(string)
	until, isText := m["until"].(string)
	if m["until"] != nil && !isText {
		return nil, rpc.BadParam("watch.until is text", "watch")
	}
	w, err := watch.Parse(vendor, target, until)
	if err != nil {
		return nil, rpc.BadParam(err.Error(), "watch")
	}
	return &w, nil
}
