// Package screen serves screen.list, screen.shot, screen.history, screen.picture, screen.icon and the always list: an agent captures one
// window through the daemon, never from its own shell, and the daemon has the Handline Computer Use helper take it, so macOS asks for
// screen recording once, for that helper, and each capture is kept as an event. A capture of an app a person has not always allowed asks
// them first.
package screen

import (
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/computeruse"
	"github.com/handline/handline/go/protocol/rpc"
)

const (
	// Event is the kind of the event each capture leaves.
	Event = "screen.capture"
)

// Denied is what an agent reads when macOS refuses the capture to the helper. An ad hoc signed app gets a new signature with each update,
// so a grant made for an older build no longer matches while System Settings still shows it on.
const Denied = "macOS denied Handline Computer Use the access it needs: in System Settings > Privacy & Security, turn Handline Computer Use on under Accessibility and under Screen & System Audio Recording; if it is on already, remove it with - and add it again from /Applications/Handline.app/Contents/Resources/bin, since an update changes the app's signature"

// Window is one on-screen window. App is its app's name and Bundle its bundle id ("" for an app with none), both read from the window's
// process, never from the window. A copied bundle id is told apart by the process's signer (always.go).
type Window struct {
	ID     int64  `json:"id"`
	App    string `json:"app"`
	Bundle string `json:"bundle"`
	Title  string `json:"title"`
	// PID is the window's process, whose code signature says whether it is the app always allowed; never given out.
	PID int64 `json:"pid,omitempty"`
}

// Ask is an agent's ask to capture a window of one app: the app by its bundle id and its name, and why. Keep, which an Always allow runs
// before the capture goes on, keeps the app allowed for every agent; nil offers no Always allow (an app with no bundle id).
type Ask struct {
	// Kind is KindCapture or KindControl; "" asks for capture.
	Kind              string
	Bundle, Name, Why string
	Keep              func() error
}

// Answer is a person's answer to an Ask, with their note.
type Answer struct {
	Allow bool
	Note  string
}

// Helper is the computer-use helper: one call of its protocol, answering the result, or a stream of answers, a JSON line each, until
// closed.
type Helper interface {
	Call(method string, params map[string]any) (json.RawMessage, error)
	Stream(method string, params map[string]any) (io.ReadCloser, error)
}

// Env is what the methods need. Run runs a command and answers its combined output (exec by default); Helper reads and captures the
// windows.
type Env struct {
	DB     *sql.DB
	Home   string
	Helper Helper
	Run    func(name string, args ...string) ([]byte, error)
	Now    func() time.Time
	// Captured is told each window an agent captured; nil tells no one.
	Captured func(agent, app, title string)
	// Ask raises an agent's ask to capture an app that is not always allowed and waits for a person's answer, answered false when nobody
	// did; nil refuses every such capture.
	Ask func(ctx context.Context, agent, key string, a Ask) (Answer, bool, error)
	// Emit puts an event on a topic: screen.always_changed once the always list changes. Nil emits nothing.
	Emit func(topic, typ string, data map[string]any) error

	// Held is who holds agent's window against it now (a person's Take over), "" for none; nil is none. A held window is not driven.
	Held func(agent string) string
	// Acted is told each act of control with its target's box in window-picture pixels, nil for the whole window; nil tells no one.
	Acted func(agent, act string, box map[string]any)
	// Retry is how long after a watched window's stream ended it is asked for again; 0 is DefaultRetry.
	Retry time.Duration

	grants grants
	seen   seen
	acts   done
	window windowOf
}

func (e *Env) run(name string, args ...string) ([]byte, error) {
	if e.Run != nil {
		return e.Run(name, args...)
	}
	cmd := exec.Command(name, args...)
	var errs bytes.Buffer
	cmd.Stderr = &errs
	out, err := cmd.Output()
	if err != nil && errs.Len() > 0 {
		out = append(out, errs.Bytes()...)
	}
	return out, err
}

func (e *Env) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

// call is one call of the helper, its refusal worded for the agent: the missing grants as Denied.
func (e *Env) call(method string, params map[string]any, into any) error {
	if e.Helper == nil {
		return rpc.Refused("no computer-use helper is available here", "", "")
	}
	out, err := e.Helper.Call(method, params)
	if err == nil {
		return json.Unmarshal(out, into)
	}
	var re *computeruse.Error
	switch {
	case errors.As(err, &re) && re.Code == "permission_denied":
		return rpc.Refused(Denied, "", "")
	case errors.As(err, &re):
		return rpc.Refused(re.Message, "", "")
	}
	return rpc.Refused(err.Error(), "", "")
}

// Windows is the on-screen windows of the running apps, the front app's first. Its error is worded for the agent.
func (e *Env) Windows() ([]Window, error) {
	var apps struct {
		Apps []struct {
			Name   string `json:"name"`
			Bundle string `json:"bundleId"`
			PID    int64  `json:"pid"`
		} `json:"apps"`
	}
	if err := e.call("listApps", nil, &apps); err != nil {
		return nil, err
	}
	var out []Window
	for _, app := range apps.Apps {
		var got struct {
			Windows []struct {
				ID        int64  `json:"id"`
				Title     string `json:"title"`
				Minimized bool   `json:"isMinimized"`
				Offscreen bool   `json:"isOffscreen"`
			} `json:"windows"`
		}
		if err := e.call("listWindows", map[string]any{"app": appOf(app.PID)}, &got); err != nil {
			return nil, err
		}
		for _, w := range got.Windows {
			if !w.Minimized && !w.Offscreen {
				out = append(out, Window{ID: w.ID, App: app.Name, Bundle: app.Bundle, Title: w.Title, PID: app.PID})
			}
		}
	}
	return out, nil
}

// appOf names a running process to the helper.
func appOf(pid int64) string { return "pid:" + strconv.FormatInt(pid, 10) }

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func (e *Env) own(c *rpc.Conn, p map[string]any) (string, error) {
	agent, _ := p["agent"].(string)
	if agent == "" {
		return "", rpc.BadRequestError("agent is a name", "agent", rpc.InvalidParams)
	}
	if agent == "." || agent == ".." || strings.ContainsAny(agent, "/\\\x00") { // it names the agent's folder under shots
		return "", rpc.BadRequestError("agent is not a name this daemon keeps files for", "agent", rpc.InvalidParams)
	}
	return agent, c.RequireSelf(agent)
}

// Register adds the methods. screen.shot may wait an hour for a person's answer, so it holds up none of the connection's other calls.
func (e *Env) Register(s *rpc.Server) {
	s.Register("screen.list", rpc.Method{Read: true, Handler: e.list})
	s.Register("screen.see", rpc.Method{Read: true, Waits: true, Handler: e.see})
	s.Register("screen.control", rpc.Method{Read: true, Waits: true, Handler: e.control})
	s.Register("screen.shot", rpc.Method{Read: true, Waits: true, Handler: e.shot})
	s.Register("screen.history", rpc.Method{Read: true, Handler: e.history})
	s.Register("screen.picture", rpc.Method{Read: true, Handler: e.picture})
	s.Register("screen.icon", rpc.Method{Read: true, Handler: e.icon})
	s.Register("screen.always", rpc.Method{Read: true, Handler: e.always})
	s.Register("screen.always_remove", rpc.Method{Handler: e.alwaysRemove})
}

// list is the on-screen windows; a window's title only for an app always allowed, as a title can be a page's or a mail's.
func (e *Env) list(c *rpc.Conn, p map[string]any) (any, error) {
	if _, err := e.own(c, p); err != nil {
		return nil, err
	}
	ws, err := e.Windows()
	if err != nil {
		return nil, err
	}
	apps, _ := Always(e.Home)
	signed := map[int64]bool{} // one signature check per process per call
	for i := range ws {
		w := &ws[i]
		app, kept := alwaysOf(apps, w.Bundle)
		if _, checked := signed[w.PID]; kept && !checked {
			signed[w.PID] = e.satisfies(w.PID, app.Bundle, app.Signer)
		}
		if !kept || !signed[w.PID] {
			w.Title = ""
		}
		w.PID = 0
	}
	return map[string]any{"windows": ws}, nil
}

// WhyFlag is what a capture with no reason is refused with.
const WhyFlag = `say what the capture is for: hl screen shot --app <name> --why "<what for>"`

// allowed is whether agent may capture w: an app always allowed, or a person's answer to the ask raised for it, which ask keys. A refusal
// is worded for the agent, with the person's note when there is one.
func (e *Env) allowed(ctx context.Context, agent, ask, why, kind string, w Window) (asked bool, err error) {
	apps, _ := Always(e.Home)
	if app, kept := alwaysOf(apps, w.Bundle); kept && covers(app.Kind, kind) && e.satisfies(w.PID, app.Bundle, app.Signer) {
		return false, nil
	}
	what := cmp.Or(kind, KindCapture)
	if e.Ask == nil {
		return false, rpc.Refused("nobody can be asked to allow a "+what+" of "+w.App, "", "")
	}
	c := Ask{Kind: kind, Bundle: w.Bundle, Name: w.App, Why: why}
	if signer := e.signerOf(w.PID, w.Bundle); signer != "" {
		c.Keep = func() error {
			return e.keepAlways(AlwaysApp{Kind: kind, Bundle: w.Bundle, Name: w.App, Signer: signer, Since: e.now().Unix()})
		}
	}
	d, answered, err := e.Ask(ctx, agent, ask, c)
	switch {
	case err != nil:
		return true, err
	case !answered:
		return true, rpc.Refused("nobody answered the ask to "+what+" "+w.App+"; nothing was done", "", "")
	case !d.Allow:
		msg := "the " + what + " of " + w.App + " was not allowed"
		if d.Note != "" {
			msg += ": " + d.Note
		}
		return true, rpc.Refused(msg, "", "")
	}
	return true, nil
}

// keepAlways puts app on the always list and says so.
func (e *Env) keepAlways(app AlwaysApp) error {
	if err := allowAlways(e.Home, app); err != nil {
		return err
	}
	e.alwaysChanged()
	return nil
}

func (e *Env) alwaysChanged() {
	if e.Emit != nil {
		_ = e.Emit("agents", "screen.always_changed", map[string]any{})
	}
}

func (e *Env) shot(c *rpc.Conn, p map[string]any) (any, error) {
	agent, err := e.own(c, p)
	if err != nil {
		return nil, err
	}
	app, _ := p["app"].(string)
	want, _ := rpc.AsInt(p["window"])
	if app == "" && want == 0 {
		return nil, rpc.BadRequestError("name an app or a window", "app", rpc.InvalidParams)
	}
	why, _ := p["why"].(string)
	if why = strings.TrimSpace(why); why == "" {
		return nil, rpc.BadRequestError(WhyFlag, "why", rpc.InvalidParams)
	}
	ask, _ := p["ask"].(string)
	if ask == "" {
		return nil, rpc.BadRequestError("ask is the key hl sends on each try of one capture", "ask", rpc.InvalidParams)
	}
	task := int64(0)
	if t, held, err := db.CurrentTask(e.DB, agent); err == nil && held {
		task = t
	}
	note := func(w Window, path, status, why string) {
		kv := []db.KV{{K: "agent", V: agent}, {K: "task", V: task}, {K: "app", V: w.App}, {K: "bundle", V: w.Bundle}, {K: "title", V: w.Title},
			{K: "path", V: path}, {K: "ok", V: status == "ok"}, {K: "status", V: status}}
		if why != "" {
			kv = append(kv, db.KV{K: "reason", V: why})
		}
		db.AddEvent(e.DB, agent, Event, kv...)
	}
	ws, err := e.Windows()
	if err != nil {
		why := err.Error()
		var re *rpc.Error
		if errors.As(err, &re) {
			why = re.Message
		}
		note(Window{App: app}, "", "failed", why)
		return nil, err
	}
	w, err := pick(ws, app, want)
	if err != nil {
		note(Window{App: app}, "", "failed", "no on-screen window for "+windowName(app, want))
		return nil, err
	}
	ctx, cancel := c.WaitContext()
	defer cancel()
	if _, err := e.allowed(ctx, agent, ask, why, KindCapture, *w); err != nil {
		var re *rpc.Error
		reason := err.Error()
		if errors.As(err, &re) {
			reason = re.Message
		}
		note(Window{App: w.App, Bundle: w.Bundle}, "", "refused", reason)
		return nil, err
	}
	path, err := e.newShotPath(agent, w.App)
	if err != nil {
		note(*w, "", "failed", err.Error())
		return nil, rpc.Refused("could not make the shots folder: "+err.Error(), "", "")
	}
	params := map[string]any{"app": appOf(w.PID), "windowId": w.ID}
	if full, _ := p["full"].(bool); !full {
		params["screenshotScale"] = 1 // one pixel per point
	}
	var state struct {
		Screenshot *struct {
			Data   string `json:"data"`
			Format string `json:"format"`
		} `json:"screenshot"`
		Status struct {
			State   string `json:"state"`
			Message string `json:"message"`
		} `json:"screenshotStatus"`
	}
	err = e.call("getAppState", params, &state)
	var picture []byte
	if err == nil {
		switch {
		case state.Screenshot == nil || state.Status.State != "captured":
			err = rpc.Refused(cmp.Or(captureFailure(state.Status.Message), "the capture failed"), "", "")
		default:
			if picture, err = base64.StdEncoding.DecodeString(state.Screenshot.Data); err != nil {
				err = rpc.Refused("the helper's picture cannot be read", "", "")
			}
		}
	}
	if err == nil {
		err = os.WriteFile(path, picture, 0o644)
	}
	if err != nil {
		var re *rpc.Error
		why := err.Error()
		if errors.As(err, &re) {
			why = re.Message
		}
		note(*w, "", "failed", why)
		return nil, err
	}
	note(*w, path, "ok", "")
	if e.Captured != nil {
		e.Captured(agent, w.App, w.Title)
	}
	return map[string]any{"path": path, "app": w.App, "title": w.Title, "window": w.ID}, nil
}

// newShotPath is a new PNG path under the agent's shots folder, made if need be.
func (e *Env) newShotPath(agent, app string) (string, error) {
	dir := filepath.Join(e.Home, "shots", agent)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	stem := filepath.Join(dir, fmt.Sprintf("%s-%s", e.now().Format("20060102-150405"), strings.Trim(unsafeName.ReplaceAllString(app, "-"), "-")))
	path := stem + ".png"
	for n := 2; ; n++ {
		if _, err := os.Stat(path); err != nil {
			return path, nil
		}
		path = fmt.Sprintf("%s-%d.png", stem, n)
	}
}

// windowName names the window asked for.
func windowName(app string, want int64) string {
	if want != 0 {
		return fmt.Sprintf("window %d", want)
	}
	return app
}

// pick is the window asked for: the one with id want, else the app's first by name or bundle id.
func pick(ws []Window, app string, want int64) (*Window, error) {
	for i := range ws {
		if (want != 0 && ws[i].ID == want) || (want == 0 && (strings.EqualFold(ws[i].App, app) || ws[i].Bundle == app)) {
			return &ws[i], nil
		}
	}
	return nil, rpc.NotFoundError("no on-screen window for " + windowName(app, want))
}

// captureFailure is what a failed capture of the helper says to an agent: the missing grant as Denied.
func captureFailure(message string) string {
	if strings.Contains(message, "Screen Recording permission") {
		return Denied
	}
	return message
}
