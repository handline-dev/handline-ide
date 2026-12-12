package browser

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image/jpeg"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/handline/handline/go/internal/screenpipe"
	"github.com/handline/handline/go/kit/paths"
)

// AgentDir is an agent's own browser under home: its profile and what runs, so two agents never share one.
func AgentDir(home, agent string) string {
	return filepath.Join(paths.AgentDir(home, agent), "browser")
}

// Cast is the agent's page as a screen source: its frames over one DevTools connection, a person's input and the release over another,
// so neither waits on the other's reads.
type Cast struct {
	b *Browser

	mu      sync.Mutex
	cast    *conn
	in      *conn
	stopped bool
	// lastFrame is when Chrome last sent a screencast frame, in unix nanoseconds.
	lastFrame atomic.Int64
	// answered is how many dialogs a person opened that the cast answered.
	answered atomic.Int64
	// passkey is told whether the page waits on a passkey request, and passkeys stops following that.
	passkey  func(bool)
	passkeys func()
}

func (s *Cast) Passkeys(pending func(bool)) { s.passkey = pending }

// OpenCast is the browser in dir as a source; screenpipe.ErrNotOpen when none runs.
func OpenCast(dir string) (*Cast, error) {
	b := Running(dir)
	if b == nil {
		return nil, screenpipe.ErrNotOpen
	}
	return &Cast{b: b}, nil
}

// The largest frame asked for, and its JPEG quality; Chrome sends only when the page changes.
const castWidth, castHeight, castQuality = 1280, 800, 70

func (s *Cast) Start(frame func(screenpipe.Frame), ended func()) error {
	c, err := s.b.dialPageOr(false)
	if err != nil {
		return err
	}
	if _, err := c.call("Page.enable", nil); err == nil {
		_, err = c.call("Page.startScreencast", map[string]any{"format": "jpeg", "quality": castQuality, "maxWidth": castWidth,
			"maxHeight": castHeight})
	}
	if err != nil {
		c.close()
		return err
	}
	s.mu.Lock()
	if s.stopped { // stopped while it started
		s.mu.Unlock()
		c.close()
		return screenpipe.ErrNotOpen
	}
	s.cast = c
	s.mu.Unlock()
	if passkeyNotes && s.passkey != nil {
		go s.followPasskeys() // off Start: it waits on the page's script, which a dialog only the cast's reader answers can hold
	}
	done := make(chan struct{})
	go func() { defer close(done); s.read(c, frame, ended) }()
	go s.stills(frame, done)
	return nil
}

// followPasskeys tells passkey what the page's passkey requests are until Stop; a page that cannot say is watched without it.
func (s *Cast) followPasskeys() {
	stop, err := s.b.FollowPasskeys(s.passkey)
	if err != nil {
		return
	}
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		stop()
		return
	}
	s.passkeys = stop
	s.mu.Unlock()
}

// stillEvery is how long the screencast may be silent before a screenshot stands in for it.
const stillEvery = time.Second

// stills sends a screenshot while the screencast is silent: a shown window that is minimized or behind others paints no frames, but
// still answers a screenshot. It ends with the cast (done closes when read ends), and sends a still only when the picture changed.
func (s *Cast) stills(frame func(screenpipe.Frame), done <-chan struct{}) {
	tick := time.NewTicker(stillEvery)
	defer tick.Stop()
	var c *conn
	defer func() {
		if c != nil {
			c.close()
		}
	}()
	var prev []byte
	for {
		select {
		case <-done:
			return
		case <-tick.C:
		}
		seen := s.lastFrame.Load()
		if time.Since(time.Unix(0, seen)) < stillEvery {
			continue
		}
		if c == nil {
			var err error
			if c, err = s.b.dialPageOr(false); err != nil {
				continue
			}
		}
		if seen != 0 && !hidden(c) { // a page in view paints only when it changes: the last frame is current
			continue
		}
		f, err := still(c)
		if err != nil {
			c.close()
			c = nil
			continue
		}
		s.mu.Lock()
		stale := s.stopped || s.lastFrame.Load() != seen || bytes.Equal(f.JPEG, prev)
		s.mu.Unlock()
		if !stale {
			frame(f)
		}
		prev = f.JPEG
	}
}

func hidden(c *conn) bool {
	raw, err := c.call("Runtime.evaluate", map[string]any{"expression": "document.visibilityState", "returnByValue": true})
	var r struct{ Result struct{ Value string } }
	return err == nil && json.Unmarshal(raw, &r) == nil && r.Result.Value == "hidden"
}

// still is one screenshot of the page, sized in CSS pixels as screencast frames are, so input lands where it is drawn.
func still(c *conn) (screenpipe.Frame, error) {
	raw, err := c.call("Page.captureScreenshot", map[string]any{"format": "jpeg", "quality": castQuality})
	if err != nil {
		return screenpipe.Frame{}, err
	}
	var shot struct{ Data string }
	if err := json.Unmarshal(raw, &shot); err != nil {
		return screenpipe.Frame{}, err
	}
	data, err := base64.StdEncoding.DecodeString(shot.Data)
	if err != nil {
		return screenpipe.Frame{}, err
	}
	f := screenpipe.Frame{JPEG: data}
	if raw, err := c.call("Page.getLayoutMetrics", nil); err == nil {
		var m struct {
			V struct{ ClientWidth, ClientHeight float64 } `json:"cssVisualViewport"`
		}
		if json.Unmarshal(raw, &m) == nil {
			f.Width, f.Height = int(m.V.ClientWidth), int(m.V.ClientHeight)
		}
	}
	if f.Width == 0 {
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return screenpipe.Frame{}, err
		}
		f.Width, f.Height = cfg.Width, cfg.Height
	}
	return f, nil
}

// read passes on each frame and acks it, which is what lets Chrome send the next: a slow watcher slows the source, nothing queues.
func (s *Cast) read(c *conn, frame func(screenpipe.Frame), ended func()) {
	for {
		_ = c.ws.SetReadDeadline(time.Time{})
		var m message
		if err := c.ws.ReadJSON(&m); err != nil {
			break
		}
		if m.Method == "Inspector.detached" || m.Method == "Inspector.targetCrashed" {
			break
		}
		if m.Method == "Page.javascriptDialogOpening" { // a person's click opened it; nothing else can answer it
			var d struct{ Type string }
			_ = json.Unmarshal(m.Params, &d)
			accept, reply := d.Type == "beforeunload", "" // a leave the agent asked for goes on
			if b := kept(s.b.Dir); b != nil {
				accept, reply = accept || b.Accept, b.Reply
			}
			answer(c, accept, reply)
			s.answered.Add(1)
			continue
		}
		if m.Method != "Page.screencastFrame" {
			continue
		}
		var f struct {
			Data     string `json:"data"`
			Session  int    `json:"sessionId"`
			Metadata struct {
				W float64 `json:"deviceWidth"`
				H float64 `json:"deviceHeight"`
			} `json:"metadata"`
		}
		if json.Unmarshal(m.Params, &f) != nil {
			continue
		}
		if data, err := base64.StdEncoding.DecodeString(f.Data); err == nil {
			s.lastFrame.Store(time.Now().UnixNano())
			frame(screenpipe.Frame{JPEG: data, Width: int(f.Metadata.W), Height: int(f.Metadata.H)})
		}
		c.next++
		_ = c.ws.SetWriteDeadline(time.Now().Add(callWithin)) // a call's deadline stays on the connection: each ack sets its own
		if c.ws.WriteJSON(map[string]any{"id": c.next, "method": "Page.screencastFrameAck", "params": map[string]any{"sessionId": f.Session}}) != nil {
			break
		}
	}
	c.close()
	s.mu.Lock()
	stopped := s.stopped
	s.mu.Unlock()
	if !stopped {
		ended()
	}
}

// Stop ends the cast: the screencast belongs to its connection, so closing it stops Chrome sending.
func (s *Cast) Stop() {
	s.mu.Lock()
	s.stopped = true
	c, in, passkeys := s.cast, s.in, s.passkeys
	s.cast, s.in, s.passkeys = nil, nil, nil
	s.mu.Unlock()
	if passkeys != nil {
		passkeys()
	}
	if c != nil {
		c.close()
	}
	if in != nil {
		in.close()
	}
}

// input is the connection a person's input and the release go over, dialled the first time; held under mu.
func (s *Cast) input() (*conn, error) {
	if s.stopped {
		return nil, errors.New("the cast has stopped")
	}
	if s.in == nil {
		c, err := s.b.dialPageOr(false)
		if err != nil {
			return nil, err
		}
		s.in = c
	}
	return s.in, nil
}

// typedSet is the page's own record of the password fields a person typed into, which a submit takes a field out of.
const typedSet = `window[Symbol.for("typedPasswords")]`

// markTyped puts the focused field in typedSet when it is a password field: a person's key is about to land in it.
const markTyped = `(() => {
	const el = document.activeElement;
	if (!el || el.tagName !== "INPUT" || el.type !== "password") return;
	const s = ` + typedSet + ` ||= new Set();
	if (s.has(el)) return;
	s.add(el);
	if (el.form) el.form.addEventListener("submit", () => s.delete(el), {once: true});
})()`

// emptyTyped empties each field in typedSet still on the page and holding a value, and forgets them.
const emptyTyped = `(() => {
	const s = ` + typedSet + `;
	if (!s) return 0;
	let n = 0;
	for (const el of s) {
		if (el.isConnected && el.type === "password" && el.value) {
			el.value = "";
			el.dispatchEvent(new Event("input", {bubbles: true}));
			n++;
		}
	}
	s.clear();
	return n;
})()`

// holdsTyped is whether a field in typedSet is still on the page and holds a value: typed into and not submitted.
const holdsTyped = `(() => {
	const s = ` + typedSet + `;
	if (!s) return false;
	for (const el of s) {
		if (el.isConnected && el.type === "password" && el.value) return true;
	}
	return false;
})()`

// typedIn is holdsTyped's answer on c's page.
func typedIn(c *conn) (bool, error) {
	raw, err := c.call("Runtime.evaluate", map[string]any{"expression": holdsTyped, "returnByValue": true})
	if err != nil {
		return false, err
	}
	var r struct{ Result struct{ Value bool } }
	if err := json.Unmarshal(raw, &r); err != nil {
		return false, err
	}
	return r.Result.Value, nil
}

var mouseTypes = map[string]string{"move": "mouseMoved", "down": "mousePressed", "up": "mouseReleased"}

func (s *Cast) Input(ev screenpipe.Input) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.input()
	if err != nil {
		return err
	}
	switch ev.Kind {
	case "mouse":
		p := map[string]any{"type": mouseTypes[ev.Action], "x": ev.X, "y": ev.Y, "modifiers": ev.Modifiers}
		if ev.Action != "move" {
			p["button"], p["clickCount"] = ev.Button, max(ev.Clicks, 1)
		}
		_, err = c.call("Input.dispatchMouseEvent", p)
	case "wheel":
		_, err = c.call("Input.dispatchMouseEvent", map[string]any{"type": "mouseWheel", "x": ev.X, "y": ev.Y, "deltaX": ev.DX,
			"deltaY": ev.DY, "modifiers": ev.Modifiers})
	case "key", "text":
		if ev.Kind == "text" || ev.Action == "down" {
			if _, err := c.call("Runtime.evaluate", map[string]any{"expression": markTyped}); err != nil {
				return err
			}
		}
		if ev.Kind == "text" {
			_, err = c.call("Input.insertText", map[string]any{"text": ev.Text})
			break
		}
		p := map[string]any{"type": "keyUp", "key": ev.Key, "code": ev.Code, "modifiers": ev.Modifiers}
		if ev.Action == "down" {
			p["type"] = "rawKeyDown"
			if ev.Text != "" {
				p["type"], p["text"] = "keyDown", ev.Text
			}
		}
		_, err = c.call("Input.dispatchKeyEvent", p)
	case "nav":
		err = move(c, ev.Go, ev.URL)
	}
	return err
}

// move moves c's page as a browser's bar does, without waiting for the page to load: a Stop pressed meanwhile is not held behind it.
func move(c *conn, how, url string) error {
	var err error
	switch how {
	case "back":
		_, _, err = goTo(c, -1)
	case "forward":
		_, _, err = goTo(c, 1)
	case "reload":
		_, err = c.call("Page.reload", nil)
	case "stop":
		_, err = c.call("Page.stopLoading", nil)
	case "open": // answered once the server does: the answer is left unread, and a failure shows as the browser's own error page
		c.next++
		_ = c.ws.SetWriteDeadline(time.Now().Add(callWithin))
		err = c.ws.WriteJSON(map[string]any{"id": c.next, "method": "Page.navigate", "params": map[string]any{"url": url}})
	}
	return err
}

func (s *Cast) Release() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.input()
	if err != nil {
		return err
	}
	_, err = c.call("Runtime.evaluate", map[string]any{"expression": emptyTyped})
	return err
}

// Opener is the agents' browsers under home as screen sources.
func Opener(home string) screenpipe.Opener {
	return func(agent, source string) (screenpipe.Source, error) {
		if source != "browser" {
			return nil, screenpipe.ErrNotOpen
		}
		return OpenCast(AgentDir(home, agent))
	}
}

// Shutter closes the agent's browser under home (screen.close).
func Shutter(home string) screenpipe.Shutter {
	return func(agent, _ string) error {
		Close(AgentDir(home, agent))
		return nil
	}
}

// Typed is whether a password field the person typed into still holds what they typed, not submitted.
func (s *Cast) Typed() (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.input()
	if err != nil {
		return false, err
	}
	return typedIn(c)
}

// TypedAt is Typed of the app's web tab served at endpoint.
func TypedAt(endpoint string) (bool, error) {
	c, err := AtTab(endpoint).dialPageOr(false)
	if err != nil {
		return false, err
	}
	defer c.close()
	return typedIn(c)
}

// EmptyTyped empties the password fields a person typed into and did not submit on the app's web tab served at endpoint.
func EmptyTyped(endpoint string) error {
	c, err := AtTab(endpoint).dialPageOr(false)
	if err != nil {
		return err
	}
	defer c.close()
	_, err = c.call("Runtime.evaluate", map[string]any{"expression": emptyTyped})
	return err
}
