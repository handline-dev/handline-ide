// Package screen serves screen.list, screen.shot, screen.policy, screen.history and screen.picture: an agent captures one window through the daemon, never from its own
// shell, so macOS asks for screen recording once, for Handline, and each capture is kept as an event.
package screen

import (
	"bytes"
	"cmp"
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
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/shrink"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/settings"
)

const (
	// BlockKey is the setting that refuses every capture; it is also an agent's own setting, over the global one.
	BlockKey = "block_screen_capture"
	// ViaKey makes the PreToolUse hook refuse a shell screencapture and name the way through Handline.
	ViaKey = "screencapture_via_handline"
	// Event is the kind of the event each capture leaves.
	Event = "screen.capture"
)

// Denied is what an agent reads when macOS refuses the capture to Handline. An ad hoc signed app gets a new signature with each update,
// so a grant made for an older build no longer matches while System Settings still shows it on.
const Denied = "macOS denied screen recording for Handline: in System Settings > Privacy & Security > Screen & System Audio Recording, turn Handline on; if it is on already, remove it with - and add /Applications/Handline.app again, since an update changes the app's signature"

// Window is one on-screen window.
type Window struct {
	ID    int64  `json:"id"`
	App   string `json:"app"`
	Title string `json:"title"`
}

// Env is what the methods need. Run runs a command and answers its combined output (exec by default).
type Env struct {
	DB   *sql.DB
	Home string
	Run  func(name string, args ...string) ([]byte, error)
	Now  func() time.Time
	// Captured is told each window an agent captured; nil tells no one.
	Captured func(agent, app, title string)
}

// listScript lists the on-screen windows front to back (CoreGraphics through JXA, which every Mac has) and says whether screen recording
// is granted, in one JSON object. JXA does not bind CGPreflightScreenCaptureAccess on its own (macOS 27); access is null when the bind fails.
const listScript = `ObjC.import('CoreGraphics');
var access = null;
try { ObjC.bindFunction('CGPreflightScreenCaptureAccess', ['bool', []]); access = $.CGPreflightScreenCaptureAccess(); } catch (e) {}
var l = ObjC.deepUnwrap(ObjC.castRefToObject($.CGWindowListCopyWindowInfo(1|16, 0)));
JSON.stringify({access: access, windows: l.filter(function(w){return w.kCGWindowLayer===0}).map(function(w){
return {id: w.kCGWindowNumber, app: w.kCGWindowOwnerName, title: w.kCGWindowName||''}})})`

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

// Blocked is why agent may not capture: the setting that says so, or "".
func (e *Env) Blocked(agent string) string {
	if (&settings.Settings{Home: e.Home}).Flag(BlockKey, false) {
		return "Block screen capture is on for every agent (Settings)"
	}
	if cfg, err := team.NewRoster(e.Home).Read(agent); err == nil {
		if b, _ := cfg[BlockKey].(bool); b {
			return "Block screen capture is on for " + agent + " (its agent settings)"
		}
	}
	return ""
}

// Via is whether the shell screencapture is to be refused (the setting Send screenshot commands through Handline).
func (e *Env) Via() bool { return (&settings.Settings{Home: e.Home}).Flag(ViaKey, false) }

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func (e *Env) own(c *rpc.Conn, p map[string]any) (string, error) {
	agent, _ := p["agent"].(string)
	if agent == "" {
		return "", rpc.BadRequestError("agent is a name", "agent", rpc.InvalidParams)
	}
	return agent, c.RequireSelf(agent)
}

// Register adds the methods.
func (e *Env) Register(s *rpc.Server) {
	s.Register("screen.policy", rpc.Method{Read: true, Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		return map[string]any{"via": e.Via()}, nil
	}})
	s.Register("screen.list", rpc.Method{Read: true, Handler: e.list})
	s.Register("screen.shot", rpc.Method{Read: true, Handler: e.shot})
	s.Register("screen.history", rpc.Method{Read: true, Handler: e.history})
	s.Register("screen.picture", rpc.Method{Read: true, Handler: e.picture})
}

func (e *Env) list(c *rpc.Conn, p map[string]any) (any, error) {
	agent, err := e.own(c, p)
	if err != nil {
		return nil, err
	}
	if why := e.Blocked(agent); why != "" {
		return nil, rpc.Refused("hl screen is refused: "+why, "", "")
	}
	ws, access, err := e.Windows()
	if err != nil {
		return nil, err
	}
	if denied(access) {
		return nil, rpc.Refused(Denied, "", "")
	}
	return map[string]any{"windows": ws}, nil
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
	task := int64(0)
	if t, held, err := db.CurrentTask(e.DB, agent); err == nil && held {
		task = t
	}
	note := func(w Window, path, status, why string) {
		kv := []db.KV{{K: "agent", V: agent}, {K: "task", V: task}, {K: "app", V: w.App}, {K: "title", V: w.Title}, {K: "path", V: path}, {K: "ok", V: status == "ok"}, {K: "status", V: status}}
		if why != "" {
			kv = append(kv, db.KV{K: "reason", V: why})
		}
		db.AddEvent(e.DB, agent, Event, kv...)
	}
	if why := e.Blocked(agent); why != "" {
		note(Window{App: app}, "", "refused", why)
		return nil, rpc.Refused("hl screen is refused: "+why, "", "")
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
		if (want != 0 && ws[i].ID == want) || (want == 0 && strings.EqualFold(ws[i].App, app)) {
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
