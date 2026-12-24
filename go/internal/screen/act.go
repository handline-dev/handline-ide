package screen

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/protocol/rpc"
)

// ControlEvent is the kind of the event each act of control leaves.
const ControlEvent = "screen.control"

// diffKept is how many changed tree lines a result lists on each side.
const diffKept = 30

// seen keeps what each window was last read as for an agent: its picture scale (pixels per point), size in points and tree, so a point in
// picture pixels maps back to the window's points and stays inside it, and an act's tree diff has its before.
type seen struct {
	mu sync.Mutex
	by map[string]look
}

type look struct {
	scale         float64
	width, height int
	tree          string
}

func (s *seen) set(agent string, window int64, l look) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.by == nil {
		s.by = map[string]look{}
	}
	s.by[fmt.Sprint(agent, "/", window)] = l
}

func (s *seen) get(agent string, window int64) (look, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.by[fmt.Sprint(agent, "/", window)]
	l.scale = cmp.Or(l.scale, 1)
	return l, ok
}

// done keeps the reply of an act by agent and ask, so a call sent again after a lost reply is answered, not run twice.
type done struct {
	mu sync.Mutex
	by map[string]any
}

func (d *done) get(key string) (any, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	v, ok := d.by[key]
	return v, ok
}

func (d *done) put(key string, v any) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.by == nil || len(d.by) >= 256 {
		d.by = map[string]any{}
	}
	d.by[key] = v
}

// pictured is whether a read keeps the window's picture.
type pictured bool

const (
	withPicture pictured = true
	noPicture   pictured = false
)

// state is what the helper answers for a window read or an act on it.
type state struct {
	Snapshot struct {
		Window struct {
			ID     int64 `json:"id"`
			Title  string
			X      int `json:"x"`
			Y      int `json:"y"`
			Width  int `json:"width"`
			Height int `json:"height"`
		} `json:"window"`
		Tree     string `json:"treeText"`
		Elements int    `json:"elementCount"`
	} `json:"snapshot"`
	Screenshot *struct {
		Data  string  `json:"data"`
		Scale float64 `json:"scale"`
	} `json:"screenshot"`
	Status struct {
		State   string `json:"state"`
		Message string `json:"message"`
	} `json:"screenshotStatus"`
	Action struct {
		Delivery     string `json:"delivery"`
		ElementFrame *struct {
			X      float64 `json:"x"`
			Y      float64 `json:"y"`
			Width  float64 `json:"width"`
			Height float64 `json:"height"`
		} `json:"elementFrame"`
		Verification struct {
			State  string `json:"state"`
			Reason string `json:"reason"`
		} `json:"verification"`
	} `json:"action"`
}

// target is what an act of the agent is on, read from the call.
type target struct {
	agent, why, ask string
	app             string
	want            int64
	w               *Window
}

func (e *Env) target(c *rpc.Conn, p map[string]any) (*target, error) {
	agent, err := e.own(c, p)
	if err != nil {
		return nil, err
	}
	t := &target{agent: agent}
	t.app, _ = p["app"].(string)
	t.want, _ = rpc.AsInt(p["window"])
	if t.app == "" && t.want == 0 {
		return nil, rpc.BadRequestError("name an app or a window", "app", rpc.InvalidParams)
	}
	why, _ := p["why"].(string)
	if t.why = strings.TrimSpace(why); t.why == "" {
		return nil, rpc.BadRequestError("say what it is for: --why \"<what for>\"", "why", rpc.InvalidParams)
	}
	if t.ask, _ = p["ask"].(string); t.ask == "" {
		return nil, rpc.BadRequestError("ask is the key hl sends on each try of one call", "ask", rpc.InvalidParams)
	}
	return t, nil
}

// find is the on-screen window the target names.
func (e *Env) find(t *target) error {
	ws, err := e.Windows()
	if err != nil {
		return err
	}
	t.w, err = pick(ws, t.app, t.want)
	return err
}

func (e *Env) event(agent, kind string, kv ...db.KV) {
	task := int64(0)
	if t, held, err := db.CurrentTask(e.DB, agent); err == nil && held {
		task = t
	}
	_, _ = db.AddEvent(e.DB, agent, kind, append([]db.KV{{K: "agent", V: agent}, {K: "task", V: task}}, kv...)...)
}

// read is the helper's state of window w, its picture kept as a new file when asked for; path is "" without one.
func (e *Env) read(agent string, w Window, extra map[string]any, picture pictured) (s state, path string, err error) {
	params := map[string]any{"app": appOf(w.PID), "windowId": w.ID}
	for k, v := range extra {
		params[k] = v
	}
	if picture == noPicture {
		params["noScreenshot"] = true
	}
	return e.keep(agent, w, "getAppState", params, picture)
}

// keep runs method on the helper and keeps the picture it answers with.
func (e *Env) keep(agent string, w Window, method string, params map[string]any, picture pictured) (s state, path string, err error) {
	if err = e.call(method, params, &s); err != nil {
		return s, "", err
	}
	if picture == noPicture {
		return s, "", nil
	}
	if s.Screenshot == nil || s.Status.State != "captured" {
		return s, "", rpc.Refused(cmp.Or(captureFailure(s.Status.Message), "the capture failed"), "", "")
	}
	data, err := base64.StdEncoding.DecodeString(s.Screenshot.Data)
	if err != nil {
		return s, "", rpc.Refused("the helper's picture cannot be read", "", "")
	}
	if path, err = e.newShotPath(agent, w.App); err != nil {
		return s, "", rpc.Refused("could not make the shots folder: "+err.Error(), "", "")
	}
	if err = os.WriteFile(path, data, 0o644); err != nil {
		return s, "", rpc.Refused("could not keep the picture: "+err.Error(), "", "")
	}
	e.seen.set(agent, w.ID, look{scale: cmp.Or(s.Screenshot.Scale, 1), width: s.Snapshot.Window.Width, height: s.Snapshot.Window.Height, tree: s.Snapshot.Tree})
	e.pushPicture(agent, w, data)
	return s, path, nil
}

func frame(s state, w Window) map[string]any {
	f := s.Snapshot.Window
	return map[string]any{"id": cmp.Or(f.ID, w.ID), "x": f.X, "y": f.Y, "width": f.Width, "height": f.Height}
}

// see reads one window: its picture and the tree of its elements, whose numbers the acts name. An app not allowed is asked of a person.
func (e *Env) see(c *rpc.Conn, p map[string]any) (any, error) {
	t, err := e.target(c, p)
	if err != nil {
		return nil, err
	}
	fail := func(err error) (any, error) {
		e.event(t.agent, ControlEvent, db.KV{K: "action", V: "see"}, db.KV{K: "app", V: t.app}, db.KV{K: "why", V: t.why},
			db.KV{K: "ok", V: false}, db.KV{K: "reason", V: reason(err)})
		return nil, err
	}
	if err := e.find(t); err != nil {
		return fail(err)
	}
	ctx, cancel := c.WaitContext()
	defer cancel()
	if _, err := e.allowed(ctx, t.agent, t.ask, t.why, KindCapture, *t.w); err != nil {
		return fail(err)
	}
	extra := map[string]any{}
	if full, _ := p["full"].(bool); !full {
		extra["screenshotScale"] = 1
	}
	s, path, err := e.read(t.agent, *t.w, extra, withPicture)
	if err != nil {
		return fail(err)
	}
	e.event(t.agent, ControlEvent, db.KV{K: "action", V: "see"}, db.KV{K: "app", V: t.w.App}, db.KV{K: "bundle", V: t.w.Bundle},
		db.KV{K: "window", V: t.w.ID}, db.KV{K: "path", V: path}, db.KV{K: "why", V: t.why}, db.KV{K: "ok", V: true})
	if e.Captured != nil {
		e.Captured(t.agent, t.w.App, t.w.Title)
	}
	return map[string]any{"path": path, "app": t.w.App, "title": t.w.Title, "window": frame(s, *t.w), "scale": e.scaleOf(t.agent, t.w.ID),
		"tree": s.Snapshot.Tree, "elements": s.Snapshot.Elements}, nil
}

func reason(err error) string {
	var re *rpc.Error
	if errors.As(err, &re) {
		return re.Message
	}
	return err.Error()
}

// diffOf is the tree lines that are only after, and only before, ignoring each line's element number.
func diffOf(before, after string) map[string]any {
	lines := func(tree string) map[string]string {
		out := map[string]string{}
		for _, l := range strings.Split(tree, "\n") {
			if l = strings.TrimSpace(l); l != "" {
				_, rest, _ := strings.Cut(l, " ")
				out[rest] = l
			}
		}
		return out
	}
	was, now := lines(before), lines(after)
	only := func(from, other map[string]string, order string) ([]string, int) {
		var out []string
		n := 0
		for _, l := range strings.Split(order, "\n") {
			if l = strings.TrimSpace(l); l == "" {
				continue
			}
			_, rest, _ := strings.Cut(l, " ")
			if _, both := other[rest]; !both && from[rest] != "" {
				n++
				if len(out) < diffKept {
					out = append(out, l)
				}
			}
		}
		return out, n
	}
	added, na := only(now, was, after)
	removed, nr := only(was, now, before)
	return map[string]any{"added": added, "removed": removed, "added_count": na, "removed_count": nr}
}

// number is a JSON number param as a float.
func number(v any) (float64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	f, err := n.Float64()
	return f, err == nil
}

func (e *Env) scaleOf(agent string, window int64) float64 {
	l, _ := e.seen.get(agent, window)
	return l.scale
}
