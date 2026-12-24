package screen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/protocol/rpc"
)

var directions = []string{"up", "down", "left", "right"}

// act is one validated act of control: the helper's method and params, and what the event keeps of it (never typed text).
type act struct {
	name, method string
	params       map[string]any
	kv           []db.KV
}

// actOf checks an act's params. A point is in window-picture pixels as the last picture of that window shows them: element first, a point
// as the fallback.
func (e *Env) actOf(p map[string]any, agent string, w Window) (*act, error) {
	name, _ := p["action"].(string)
	a := &act{name: name, params: map[string]any{}, kv: []db.KV{{K: "action", V: name}}}
	bad := func(msg, field string) (*act, error) { return nil, rpc.BadRequestError(msg, field, rpc.InvalidParams) }
	if el, ok := rpc.AsInt(p["element"]); ok {
		a.params["elementIndex"] = el
		a.kv = append(a.kv, db.KV{K: "element", V: el})
	} else if p["element"] != nil {
		return bad("element is a number from hl screen see", "element")
	}
	x, hasX := number(p["x"])
	y, hasY := number(p["y"])
	if hasX != hasY {
		return bad("a point needs both x and y", "x")
	}
	if hasX && a.params["elementIndex"] == nil {
		l, known := e.seen.get(agent, w.ID)
		if !known {
			return bad("read the window first (hl screen see), so a point has a picture to be in", "x")
		}
		px, py := x/l.scale, y/l.scale
		if !(px >= 0 && px <= float64(l.width) && py >= 0 && py <= float64(l.height)) {
			return bad(fmt.Sprintf("the point is outside the window, which is %dx%d points", l.width, l.height), "x")
		}
		a.params["x"], a.params["y"] = px, py
		a.kv = append(a.kv, db.KV{K: "x", V: x}, db.KV{K: "y", V: y})
	}
	pointed := a.params["elementIndex"] != nil || hasX
	switch name {
	case "click":
		a.method = "click"
		if !pointed {
			return bad("name an element or a point: --element <n> or --x <px> --y <px>", "element")
		}
		for _, f := range []string{"mouseButton", "clickCount"} {
			if v, ok := p[f]; ok {
				a.params[f] = v
			}
		}
	case "type":
		text, _ := p["text"].(string)
		if text == "" {
			return bad("text is what to type", "text")
		}
		a.method, a.params["text"] = "typeText", text
		a.kv = append(a.kv, db.KV{K: "text_length", V: len([]rune(text))})
	case "key":
		key, _ := p["key"].(string)
		if strings.TrimSpace(key) == "" {
			return bad("key is a key or a combination such as cmd+a", "key")
		}
		a.method, a.params["key"] = "pressKey", key
		if strings.ContainsAny(key, "+-") && len(key) > 1 {
			a.method = "hotkey"
		}
		a.kv = append(a.kv, db.KV{K: "key", V: key})
	case "scroll":
		dir, _ := p["direction"].(string)
		if !slices.Contains(directions, dir) {
			return bad(fmt.Sprintf("direction is one of %v", directions), "direction")
		}
		if !pointed {
			return bad("name an element or a point to scroll", "element")
		}
		a.method, a.params["direction"] = "scroll", dir
		if pages, ok := number(p["pages"]); ok && pages > 0 {
			a.params["pages"] = pages
		}
		a.kv = append(a.kv, db.KV{K: "direction", V: dir})
	default:
		return bad("action is one of click, type, key, scroll", "action")
	}
	return a, nil
}

// control is one act in an app's window: click, type, key or scroll. The app must be one an agent may drive, and its control allowed by an
// always entry, a grant that has not ended, or a person asked now.
func (e *Env) control(c *rpc.Conn, p map[string]any) (any, error) {
	t, err := e.target(c, p)
	if err != nil {
		return nil, err
	}
	record := func(w Window, a *act, extra ...db.KV) {
		kv := []db.KV{{K: "app", V: w.App}, {K: "bundle", V: w.Bundle}, {K: "window", V: w.ID}, {K: "why", V: t.why}}
		if a != nil {
			kv = append(kv, a.kv...)
		} else {
			kv = append(kv, db.KV{K: "action", V: fmt.Sprint(p["action"])[:min(len(fmt.Sprint(p["action"])), 16)]})
		}
		e.event(t.agent, ControlEvent, append(kv, extra...)...)
	}
	refused := func(w Window, a *act, err error) {
		record(w, a, db.KV{K: "ok", V: false}, db.KV{K: "reason", V: reason(err)})
	}
	if err := e.find(t); err != nil {
		refused(Window{App: t.app}, nil, err)
		return nil, err
	}
	if v, again := e.acts.get(t.agent + "/" + t.ask); again {
		return v, nil
	}
	w := *t.w
	a, err := e.actOf(p, t.agent, w)
	if err == nil && a.name == "key" {
		if why := RefuseKeys(fmt.Sprint(a.params["key"])); why != "" {
			err = rpc.Refused("the key "+fmt.Sprint(a.params["key"])+" is never pressed: "+why, "", "")
		}
	}
	if err == nil && e.Held != nil {
		if who := e.Held(t.agent); who != "" {
			err = rpc.Refused(who+" has the window: it is theirs until they give it back", "input_holder", "")
		}
	}
	if err == nil {
		ctx, cancel := c.WaitContext()
		defer cancel()
		err = e.AllowControl(ctx, t.agent, t.ask, t.why, w)
	}
	if err != nil {
		refused(w, a, err)
		return nil, err
	}
	e.drive(t.agent, w)
	if e.Captured != nil {
		e.Captured(t.agent, w.App, w.Title)
	}
	was, _ := e.seen.get(t.agent, w.ID) // the tree the agent's element numbers come from, never a fresh read that could renumber them
	a.params["app"], a.params["windowId"], a.params["screenshotScale"] = appOf(w.PID), w.ID, 1
	after, path, err := e.keep(t.agent, w, a.method, a.params, withPicture)
	if err != nil {
		refused(w, a, err)
		return nil, err
	}
	noop := after.Action.Verification.Reason == "suspected_noop"
	record(w, a, db.KV{K: "ok", V: true}, db.KV{K: "path", V: path}, db.KV{K: "suspected_noop", V: noop})
	out := map[string]any{"action": a.name, "window": frame(after, w), "diff": diffOf(was.tree, after.Snapshot.Tree),
		"suspected_noop": noop, "verification": after.Action.Verification.State, "path": path, "scale": e.scaleOf(t.agent, w.ID),
		"delivery": after.Action.Delivery}
	if el, ok := a.params["elementIndex"]; ok {
		out["element"] = el
	}
	if _, ok := a.params["x"]; ok {
		out["point"] = map[string]any{"x": p["x"], "y": p["y"]}
	}
	if e.Acted != nil {
		e.Acted(t.agent, a.name, actedBox(after, p, a))
	}
	e.acts.put(t.agent+"/"+t.ask, out)
	return out, nil
}

// actedBox is the box an act pointed at in the window picture: the element's frame, else a point as a box one pixel across; nil for an
// act with no target (typing, a key).
func actedBox(after state, p map[string]any, a *act) map[string]any {
	if f := after.Action.ElementFrame; f != nil {
		return map[string]any{"x": f.X, "y": f.Y, "width": f.Width, "height": f.Height}
	}
	if _, ok := a.params["x"]; ok {
		x, _ := number(p["x"])
		y, _ := number(p["y"])
		return map[string]any{"x": x, "y": y, "width": 1.0, "height": 1.0}
	}
	return nil
}
