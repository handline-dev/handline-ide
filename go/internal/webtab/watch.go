package webtab

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"

	"github.com/handline/handline/go/internal/screenpipe"
	"github.com/handline/handline/go/protocol/rpc"
)

// watch is a person watching the web tab an agent uses (its browser as pictures): the app sends the tab's frames while it lasts.
type watch struct {
	tab     string
	frame   func(screenpipe.Frame)
	ended   func()
	passkey func(bool) // nil: not told
}

// maxFrame is the largest frame taken, in base64: the app keeps a picture under it, and a call's whole line under rpc.MaxLineBytes.
const maxFrame = 900 << 10

// Watch starts the pictures of the web tab agent uses: the app captures its page only while watched, and the watch ends (ended) when
// the tab is no longer the agent's, closes, or its app stops serving. passkey, when not nil, is told what the app says of the page's
// passkey requests (webtab.passkey). screenpipe.ErrNotOpen when the agent uses no tab.
func (t *Tabs) Watch(agent string, frame func(screenpipe.Frame), ended func(), passkey func(bool)) (stop func(), err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	tab := t.mineLocked(agent)
	if tab == "" || !t.screenServedLocked(tab) {
		return nil, screenpipe.ErrNotOpen
	}
	if old := t.watches[agent]; old != nil {
		go old.ended()
	}
	w := &watch{tab: tab, frame: frame, ended: ended, passkey: passkey}
	t.watches[agent] = w
	t.tellTabLocked(tab, "webtab_watch", map[string]any{"tab": tab, "on": true})
	return func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		if t.watches[agent] == w {
			delete(t.watches, agent)
			t.tellTabLocked(tab, "webtab_watch", map[string]any{"tab": tab, "on": false})
		}
	}, nil
}

// endWatchesLocked ends each watch whose tab is no longer its agent's or whose app is gone; under mu, the ends told off it.
func (t *Tabs) endWatchesLocked() {
	for agent, w := range t.watches {
		if t.screenServedLocked(w.tab) && t.users[w.tab] == agent {
			continue
		}
		delete(t.watches, agent)
		if _, ok := t.tabs[w.tab]; ok {
			t.tellTabLocked(w.tab, "webtab_watch", map[string]any{"tab": w.tab, "on": false})
		}
		go w.ended()
	}
}

// mineLocked is the tab agent uses, "" for none; under mu.
func (t *Tabs) mineLocked(agent string) string {
	for id, a := range t.users {
		if _, has := t.tabs[id]; has && a == agent {
			return id
		}
	}
	return ""
}

// Input sends a person's input to the web tab agent uses, through the app, which gives it to the page as the person's own. A bar's move
// the tab cannot make is an error: back or forward with nothing there, or an address a web tab does not load.
func (t *Tabs) Input(agent string, ev screenpipe.Input) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	tab := t.mineLocked(agent)
	if tab == "" || !t.screenServedLocked(tab) {
		return screenpipe.ErrNotOpen
	}
	if err := canMove(t.tabs[tab], ev); err != nil {
		return err
	}
	t.tellTabLocked(tab, "webtab_input", map[string]any{"tab": tab, "event": ev.Wire()})
	return nil
}

func canMove(tab Tab, ev screenpipe.Input) error {
	if ev.Kind != "nav" {
		return nil
	}
	switch {
	case ev.Go == "back" && tab.Bar != nil && !tab.Bar.CanBack:
		return errors.New("there is no page to go back to")
	case ev.Go == "forward" && tab.Bar != nil && !tab.Bar.CanForward:
		return errors.New("there is no page to go forward to")
	case ev.Go == "open":
		u, err := url.Parse(ev.URL)
		if err != nil || ev.URL != "about:blank" && u.Scheme != "http" && u.Scheme != "https" {
			return errors.New("a web tab opens an http or https address")
		}
	}
	return nil
}

// Holder is told who holds agent's page now, "" for nobody: the app pauses the tab and shows the same holder. A hold that ends here
// ends as webtab.continue's does.
func (t *Tabs) Holder(agent, name string, view *screenpipe.View) {
	t.mu.Lock()
	defer t.mu.Unlock()
	tab := t.mineLocked(agent)
	if tab == "" {
		return
	}
	if name != "" {
		t.taken[tab] = true
		t.holders[tab] = name
		delete(t.views, tab)
		if view != nil {
			t.views[tab] = *view
		}
	} else if t.taken[tab] {
		delete(t.taken, tab)
		delete(t.pending, tab)
		delete(t.views, tab)
	}
	t.tellTabLocked(tab, "webtab_holder", holderTold(tab, name, view))
}

// frame is webtab.frame: the app's picture of a watched tab, passed to its watch. One for a tab nobody watches now is dropped.
func (t *Tabs) frame(c *rpc.Conn, p map[string]any) (any, error) {
	if err := t.app(c); err != nil {
		return nil, err
	}
	tab, _ := p["tab"].(string)
	data, _ := p["data"].(string)
	width, _ := num(p["width"])
	height, _ := num(p["height"])
	switch {
	case tab == "":
		return nil, rpc.BadParam("tab is the web tab's id", "tab")
	case data == "" || len(data) > maxFrame:
		return nil, rpc.BadParam("data is a JPEG in base64", "data")
	case width < 1 || height < 1:
		return nil, rpc.BadParam("width and height are the page's size", "width")
	}
	jpeg, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil, rpc.BadParam("data is a JPEG in base64", "data")
	}
	if !t.ownTab(c, tab) {
		return map[string]any{"accepted": true, "said": "frame"}, nil
	}
	t.mu.Lock()
	var to func(screenpipe.Frame)
	for agent, w := range t.watches {
		if w.tab == tab && t.users[tab] == agent {
			to = w.frame
		}
	}
	t.mu.Unlock()
	if to != nil {
		to(screenpipe.Frame{JPEG: jpeg, Width: int(width), Height: int(height)})
	}
	return map[string]any{"accepted": true, "said": "frame"}, nil
}

// passkey is webtab.passkey: whether a watched tab's page waits on a passkey request, passed to its watch. One for a tab nobody watches
// now is dropped.
func (t *Tabs) passkey(c *rpc.Conn, p map[string]any) (any, error) {
	if err := t.app(c); err != nil {
		return nil, err
	}
	tab, _ := p["tab"].(string)
	pending, ok := p["pending"].(bool)
	switch {
	case tab == "":
		return nil, rpc.BadParam("tab is the web tab's id", "tab")
	case !ok:
		return nil, rpc.BadParam("pending is true or false", "pending")
	}
	if !t.ownTab(c, tab) {
		return map[string]any{"accepted": true, "said": "passkey"}, nil
	}
	t.mu.Lock()
	var to func(bool)
	for agent, w := range t.watches {
		if w.tab == tab && t.users[tab] == agent {
			to = w.passkey
		}
	}
	t.mu.Unlock()
	if to != nil {
		to(pending)
	}
	return map[string]any{"accepted": true, "said": "passkey"}, nil
}

// num is a JSON number as it comes off a connection, or as Go wrote it.
func num(v any) (float64, bool) {
	switch n := v.(type) {
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case float64:
		return n, true
	case int:
		return float64(n), true
	}
	return 0, false
}
