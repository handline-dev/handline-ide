package browser

import (
	"encoding/json"
	"os"
	"sync"
	"time"

	"github.com/handline/handline/go/internal/screenpipe"
)

// whereWithin is how long the browser has to list its pages when a view asks where it is.
const whereWithin = time.Second

// Spot is where the page the agent works in is: its address and title, and whether its history goes back or forward from there.
type Spot struct {
	ID, URL, Title      string
	CanBack, CanForward bool
}

// Where is the spot of the page the agent works in, in the browser in dir; ok is false when none runs or it has no page. A page that
// does not say its history is named without it.
func Where(dir string) (spot Spot, ok bool) {
	data, err := os.ReadFile(stateFile(dir)) // no process check: a view asks often, and a browser gone does not answer
	if err != nil {
		return Spot{}, false
	}
	b := &Browser{Dir: dir}
	if json.Unmarshal(data, b) != nil || b.Port == 0 {
		return Spot{}, false
	}
	list, err := b.pagesWithin(whereWithin)
	if err != nil || len(list) == 0 {
		return Spot{}, false
	}
	pick := list[0]
	for _, t := range list {
		if t.ID == b.PageID {
			pick = t
			break
		}
	}
	spot = Spot{ID: pick.ID, URL: pick.URL, Title: pick.Title}
	if pick.WS == "" {
		return spot, true
	}
	c, err := dialWithin(pick.WS, whereWithin)
	if err != nil {
		return spot, true
	}
	defer c.close()
	if h, err := historyOf(c); err == nil {
		spot.CanBack, spot.CanForward = h.can(-1), h.can(1)
	}
	return spot, true
}

// Following is a browser followed: which of its pages load now.
type Following struct {
	stop    func()
	mu      sync.Mutex
	loading map[string]bool // by page id: its own frame has the page's id
}

// Loading is whether page id loads now, as a browser shows Stop for Reload.
func (f *Following) Loading(id string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.loading[id]
}

// Stop ends the follow; once is enough, more do nothing.
func (f *Following) Stop() { f.stop() }

// Follow tells changed each time a page of the browser in dir opens, closes, moves, retitles, or starts or stops loading, until Stop or
// the browser ends, when it tells ended. changed runs on the reader: it must not wait. screenpipe.ErrNotOpen when none runs.
func Follow(dir string, changed, ended func()) (*Following, error) {
	b := kept(dir)
	if b == nil {
		return nil, screenpipe.ErrNotOpen
	}
	c, err := b.dialBrowser()
	if err != nil {
		return nil, err
	}
	c.within = answerWithin // a busy browser is slow, not gone
	f := &Following{loading: map[string]bool{}}
	pages := map[string]string{} // page id by its session
	c.on = func(m message) {
		switch m.Method {
		case "Target.targetDestroyed": // names no type: a page may have gone
			var e struct {
				ID string `json:"targetId"`
			}
			_ = json.Unmarshal(m.Params, &e)
			f.mu.Lock()
			delete(f.loading, e.ID)
			f.mu.Unlock()
			changed()
		case "Target.targetCreated", "Target.targetInfoChanged":
			var e struct {
				TargetInfo struct{ Type string } `json:"targetInfo"`
			}
			if json.Unmarshal(m.Params, &e) == nil && e.TargetInfo.Type == "page" {
				changed()
			}
		case "Target.attachedToTarget": // its loads are told on its session once the page domain is on there
			var e struct {
				Session    string                          `json:"sessionId"`
				TargetInfo struct{ TargetID, Type string } `json:"targetInfo"`
			}
			if json.Unmarshal(m.Params, &e) == nil && e.TargetInfo.Type == "page" {
				pages[e.Session] = e.TargetInfo.TargetID
				c.next++ // the one writer: the setup calls, then the reader, never both at once
				_ = c.ws.SetWriteDeadline(time.Now().Add(callWithin))
				_ = c.ws.WriteJSON(map[string]any{"id": c.next, "method": "Page.enable", "sessionId": e.Session, "params": struct{}{}})
			}
		case "Target.detachedFromTarget":
			var e struct {
				Session string `json:"sessionId"`
			}
			_ = json.Unmarshal(m.Params, &e)
			delete(pages, e.Session)
		case "Page.frameStartedLoading", "Page.frameStoppedLoading", "Page.navigatedWithinDocument":
			var e struct{ FrameID string }
			id, ok := pages[m.SessionID]
			if !ok || json.Unmarshal(m.Params, &e) != nil || e.FrameID != id {
				return
			}
			if m.Method != "Page.navigatedWithinDocument" {
				f.mu.Lock()
				f.loading[id] = m.Method == "Page.frameStartedLoading"
				f.mu.Unlock()
			}
			changed()
		}
	}
	_, err = c.call("Target.setDiscoverTargets", map[string]any{"discover": true})
	if err == nil { // pages only: an attached service worker would be kept alive
		_, err = c.call("Target.setAutoAttach", map[string]any{"autoAttach": true, "waitForDebuggerOnStart": false, "flatten": true,
			"filter": []map[string]any{{"type": "page"}}})
	}
	if err != nil {
		c.close()
		return nil, err
	}
	stopped := make(chan struct{})
	go func() {
		for {
			_ = c.ws.SetReadDeadline(time.Time{})
			var m message
			if err := c.ws.ReadJSON(&m); err != nil {
				break
			}
			c.on(m)
		}
		select {
		case <-stopped:
		default:
			ended()
		}
	}()
	var once sync.Once
	f.stop = func() {
		once.Do(func() {
			close(stopped)
			c.close()
		})
	}
	return f, nil
}
