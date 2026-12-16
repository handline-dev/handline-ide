// Package screen serves screen.list, screen.shot, screen.history, screen.picture, screen.icon and the always list: an agent captures one
// window through the daemon, never from its own shell, so macOS asks for screen recording once, for Handline, and each capture is kept as
// an event. A capture of an app a person has not always allowed asks them first.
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
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/shrink"
	"github.com/handline/handline/go/protocol/rpc"
)

const (
	// Event is the kind of the event each capture leaves.
	Event = "screen.capture"
)

// Denied is what an agent reads when macOS refuses the capture to Handline. An ad hoc signed app gets a new signature with each update,
// so a grant made for an older build no longer matches while System Settings still shows it on.
const Denied = "macOS denied screen recording for Handline: in System Settings > Privacy & Security > Screen & System Audio Recording, turn Handline on; if it is on already, remove it with - and add /Applications/Handline.app again, since an update changes the app's signature"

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
	Bundle, Name, Why string
	Keep              func() error
}

// Answer is a person's answer to an Ask, with their note.
type Answer struct {
	Allow bool
	Note  string
}

// Env is what the methods need. Run runs a command and answers its combined output (exec by default).
type Env struct {
	DB   *sql.DB
	Home string
	Run  func(name string, args ...string) ([]byte, error)
	Now  func() time.Time
	// Captured is told each window an agent captured; nil tells no one.
	Captured func(agent, app, title string)
	// Ask raises an agent's ask to capture an app that is not always allowed and waits for a person's answer, answered false when nobody
	// did; nil refuses every such capture.
	Ask func(ctx context.Context, agent, key string, a Ask) (Answer, bool, error)
	// Emit puts an event on a topic: screen.always_changed once the always list changes. Nil emits nothing.
	Emit func(topic, typ string, data map[string]any) error
}

// listScript lists the on-screen windows front to back (CoreGraphics through JXA, which every Mac has), each with its process's app name
// and bundle id (AppKit), and says whether screen recording is granted, in one JSON object. JXA does not bind
// CGPreflightScreenCaptureAccess on its own (macOS 27); access is null when the bind fails.
const listScript = `ObjC.import('CoreGraphics'); ObjC.import('AppKit');
var access = null;
try { ObjC.bindFunction('CGPreflightScreenCaptureAccess', ['bool', []]); access = $.CGPreflightScreenCaptureAccess(); } catch (e) {}
var l = ObjC.deepUnwrap(ObjC.castRefToObject($.CGWindowListCopyWindowInfo(1|16, 0)));
JSON.stringify({access: access, windows: l.filter(function(w){return w.kCGWindowLayer===0}).map(function(w){
var a = $.NSRunningApplication.runningApplicationWithProcessIdentifier(w.kCGWindowOwnerPID);
var bundle = a.isNil() ? '' : (ObjC.unwrap(a.bundleIdentifier) || ''), name = a.isNil() ? '' : (ObjC.unwrap(a.localizedName) || '');
return {id: w.kCGWindowNumber, app: name || w.kCGWindowOwnerName, bundle: bundle, pid: w.kCGWindowOwnerPID, title: w.kCGWindowName||''}})})`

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

// Windows is the on-screen windows, front to back, and whether macOS lets Handline record the screen (nil: not known). Its error is
// worded for the agent.
func (e *Env) Windows() ([]Window, *bool, error) {
	out, err := e.run("osascript", "-l", "JavaScript", "-e", listScript)
	if err != nil {
		return nil, nil, rpc.Refused("could not list the windows: "+cmp.Or(strings.TrimSpace(string(out)), err.Error()), "", "")
	}
	var got struct {
		Access  *bool    `json:"access"`
		Windows []Window `json:"windows"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(out))), &got); err != nil {
		return nil, nil, rpc.Refused("could not read the window list: "+err.Error(), "", "")
	}
	return got.Windows, got.Access, nil
}

func denied(access *bool) bool { return access != nil && !*access }

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func (e *Env) own(c *rpc.Conn, p map[string]any) (string, error) {
	agent, _ := p["agent"].(string)
	if agent == "" {
		return "", rpc.BadRequestError("agent is a name", "agent", rpc.InvalidParams)
	}
	return agent, c.RequireSelf(agent)
}

// Register adds the methods. screen.shot may wait an hour for a person's answer, so it holds up none of the connection's other calls.
func (e *Env) Register(s *rpc.Server) {
	s.Register("screen.list", rpc.Method{Read: true, Handler: e.list})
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
	ws, access, err := e.Windows()
	if err != nil {
		return nil, err
	}
	if denied(access) {
		return nil, rpc.Refused(Denied, "", "")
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
func (e *Env) allowed(ctx context.Context, agent, ask, why string, w Window) error {
	apps, _ := Always(e.Home)
	if app, kept := alwaysOf(apps, w.Bundle); kept && e.satisfies(w.PID, app.Bundle, app.Signer) {
		return nil
	}
	if e.Ask == nil {
		return rpc.Refused("nobody can be asked to allow a capture of "+w.App, "", "")
	}
	c := Ask{Bundle: w.Bundle, Name: w.App, Why: why}
	if signer := e.signerOf(w.PID, w.Bundle); signer != "" {
		c.Keep = func() error {
			return e.keepAlways(AlwaysApp{Bundle: w.Bundle, Name: w.App, Signer: signer, Since: e.now().Unix()})
		}
	}
	d, answered, err := e.Ask(ctx, agent, ask, c)
	switch {
	case err != nil:
		return err
	case !answered:
		return rpc.Refused("nobody answered the ask to capture "+w.App+"; nothing was captured", "", "")
	case !d.Allow:
		msg := "the capture of " + w.App + " was not allowed"
		if d.Note != "" {
			msg += ": " + d.Note
		}
		return rpc.Refused(msg, "", "")
	}
	return nil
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

// callCtx is a context that ends when c's connection closes, with its cancel.
func callCtx(c *rpc.Conn) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		select {
		case <-c.Done():
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx, cancel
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
	ws, _, err := e.Windows()
	if err != nil {
		why := err.Error()
		var re *rpc.Error
		if errors.As(err, &re) {
			why = re.Message
		}
		note(Window{App: app}, "", "failed", why)
		return nil, err
	}
	var w *Window
	for i := range ws {
		if (want != 0 && ws[i].ID == want) || (want == 0 && (strings.EqualFold(ws[i].App, app) || ws[i].Bundle == app)) {
			w = &ws[i]
			break
		}
	}
	if w == nil {
		what := app
		if want != 0 {
			what = fmt.Sprintf("window %d", want)
		}
		note(Window{App: app}, "", "failed", "no on-screen window for "+what)
		return nil, rpc.NotFoundError("no on-screen window for " + what)
	}
	ctx, cancel := callCtx(c)
	defer cancel()
	if err := e.allowed(ctx, agent, ask, why, *w); err != nil {
		var re *rpc.Error
		reason := err.Error()
		if errors.As(err, &re) {
			reason = re.Message
		}
		note(Window{App: w.App, Bundle: w.Bundle}, "", "refused", reason)
		return nil, err
	}
	dir := filepath.Join(e.Home, "shots", agent)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		note(*w, "", "failed", err.Error())
		return nil, rpc.Refused("could not make the shots folder: "+err.Error(), "", "")
	}
	stem := filepath.Join(dir, fmt.Sprintf("%s-%s", e.now().Format("20060102-150405"), strings.Trim(unsafeName.ReplaceAllString(w.App, "-"), "-")))
	path := stem + ".png"
	for n := 2; ; n++ {
		if _, err := os.Stat(path); err != nil {
			break
		}
		path = fmt.Sprintf("%s-%d.png", stem, n)
	}
	out, runErr := e.run("screencapture", "-l", fmt.Sprint(w.ID), "-x", path)
	_, statErr := os.Stat(path)
	_, access, _ := e.Windows() // unknown access: judged by the capture itself
	if denied(access) || runErr != nil || statErr != nil {
		os.Remove(path)
		why := strings.TrimSpace(string(out))
		if denied(access) {
			why = Denied
		}
		if why == "" {
			why = "the capture failed"
		}
		note(*w, "", "failed", why)
		return nil, rpc.Refused(why, "", "")
	}
	if full, _ := p["full"].(bool); !full {
		shrinkToPoints(path)
	}
	note(*w, path, "ok", "")
	if e.Captured != nil {
		e.Captured(agent, w.App, w.Title)
	}
	return map[string]any{"path": path, "app": w.App, "title": w.Title, "window": w.ID}, nil
}

// shrinkToPoints scales a capture down to one pixel per point by the resolution screencapture declares in it (144 dpi on a Retina
// screen). A capture it cannot read stays at device pixels: the picture is still worth more than nothing.
func shrinkToPoints(path string) {
	if raw, err := os.ReadFile(path); err == nil {
		_ = shrink.File(path, shrink.Density(raw))
	}
}

const maxPicture = 8 << 20

type capture struct {
	ID         int64  `json:"id"`
	At         string `json:"at"`
	Agent      string `json:"agent"`
	Task       int64  `json:"task"`
	App        string `json:"app"`
	Title      string `json:"title"`
	OK         bool   `json:"ok"`
	Status     string `json:"status"`
	Reason     string `json:"reason"`
	HasPicture bool   `json:"has_picture"`
}

func (e *Env) history(c *rpc.Conn, p map[string]any) (any, error) {
	limit := 100
	if n, ok := rpc.AsInt(p["limit"]); ok && n > 0 {
		limit = min(int(n), 500)
	}
	rows, err := e.DB.Query(`SELECT id, ts, agent, COALESCE(payload, '{}') FROM events WHERE kind = ? ORDER BY id DESC LIMIT ?`, Event, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []capture{}
	for rows.Next() {
		var (
			ts       int64
			agent, s string
			cp       capture
		)
		if err := rows.Scan(&cp.ID, &ts, &agent, &s); err != nil {
			return nil, err
		}
		var v struct {
			Agent  string `json:"agent"`
			Task   int64  `json:"task"`
			App    string `json:"app"`
			Title  string `json:"title"`
			Path   string `json:"path"`
			OK     bool   `json:"ok"`
			Status string `json:"status"`
			Reason string `json:"reason"`
		}
		if json.Unmarshal([]byte(s), &v) != nil {
			continue
		}
		cp.At, cp.Agent = time.Unix(ts, 0).UTC().Format(time.RFC3339), cmp.Or(v.Agent, agent)
		cp.Task, cp.App, cp.Title, cp.OK, cp.Status, cp.Reason = v.Task, v.App, v.Title, v.OK, v.Status, v.Reason
		_, serr := os.Stat(e.shotPath(v.Path))
		cp.HasPicture = v.OK && v.Path != "" && serr == nil
		out = append(out, cp)
	}
	return map[string]any{"captures": out}, rows.Err()
}

// shotPath is the file a recorded path names when it lies under the shots folder, else "".
func (e *Env) shotPath(path string) string {
	root := filepath.Join(e.Home, "shots") + string(filepath.Separator)
	if path == "" || !strings.HasPrefix(filepath.Clean(path), root) {
		return ""
	}
	return filepath.Clean(path)
}

func (e *Env) picture(c *rpc.Conn, p map[string]any) (any, error) {
	id, ok := rpc.AsInt(p["id"])
	if !ok {
		return nil, rpc.BadRequestError("id is a capture id", "id", rpc.InvalidParams)
	}
	var s string
	if err := e.DB.QueryRow(`SELECT COALESCE(payload, '{}') FROM events WHERE id = ? AND kind = ?`, id, Event).Scan(&s); err != nil {
		return nil, rpc.NotFoundError("no such capture")
	}
	var v struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal([]byte(s), &v)
	path := e.shotPath(v.Path)
	if path == "" {
		return nil, rpc.NotFoundError("that capture left no picture")
	}
	if st, err := os.Stat(path); err != nil {
		return nil, rpc.NotFoundError("the picture is gone")
	} else if st.Size() > maxPicture {
		return nil, rpc.Refused("the picture is larger than 8 MiB", "", "")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, rpc.NotFoundError("the picture is gone")
	}
	return map[string]any{"mime": "image/png", "data": base64.StdEncoding.EncodeToString(b)}, nil
}
