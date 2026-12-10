package daemon

import (
	"os"
	"sync"
	"time"

	"github.com/handline/handline/go/internal/browser"
	"github.com/handline/handline/go/internal/sim"
)

// screenAbout is what an agent's source on this machine shows, as AgentView.screens names it: the page of the web tab it drives or of
// its own browser, or the device it booted last and the app it launched. A runner's agent's is not known here. It answers from memory.
func (d *Daemon) screenAbout(agent, source string) map[string]any {
	if d.screens.Node != nil && d.screens.Node(agent) != "" {
		return nil
	}
	switch source {
	case "browser":
		if tab, ok := d.webtabs.Page(agent); ok {
			out := page(tab.URL, tab.Title)
			if b := tab.Bar; b != nil {
				out["can_back"], out["can_forward"], out["loading"] = b.CanBack, b.CanForward, b.Loading
			}
			return out
		}
		return d.ownPage(agent)
	case sim.Source:
		b := (&sim.Env{Home: d.cfg.Home}).Cast(agent)
		if b == nil {
			return nil
		}
		out := map[string]any{"platform": b.Platform, "device": b.Name, "udid": b.ID}
		if b.App != "" {
			out["app"] = b.App
		}
		return out
	}
	return nil
}

func page(url, title string) map[string]any {
	out := map[string]any{"url": url}
	if title != "" {
		out["title"] = title
	}
	return out
}

// pageFollows is each agent's own browser followed for the page it is on, so a view names it without asking the browser.
type pageFollows struct {
	mu     sync.Mutex
	on     map[string]*pageFollow
	closed bool
}

// pageFollow is one browser followed: the page last read, and a poke that reads it again.
type pageFollow struct {
	page   map[string]any
	poke   chan struct{}
	done   chan struct{}
	failed bool      // the follow could not start: it is tried again once the state file changes, or the agent acts
	stamp  time.Time // the state file's time then

	mu    sync.Mutex
	stop  func()
	ended bool
}

func (pf *pageFollow) end() {
	pf.mu.Lock()
	if pf.ended {
		pf.mu.Unlock()
		return
	}
	pf.ended = true
	stop := pf.stop
	pf.mu.Unlock()
	close(pf.done)
	if stop != nil {
		stop()
	}
}

func stateTime(dir string) time.Time {
	st, err := os.Stat(browser.StateFile(dir))
	if err != nil {
		return time.Time{}
	}
	return st.ModTime()
}

// ownPage is the page the agent's own browser is on, as its follow last read it; the first ask starts the follow.
func (d *Daemon) ownPage(agent string) map[string]any {
	dir := browser.AgentDir(d.cfg.Home, agent)
	f := &d.pages
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return nil
	}
	if f.on == nil {
		f.on = map[string]*pageFollow{}
	}
	pf := f.on[agent]
	if pf != nil && (!pf.failed || pf.stamp.Equal(stateTime(dir))) {
		return pf.page
	}
	pf = &pageFollow{poke: make(chan struct{}, 1), done: make(chan struct{})}
	f.on[agent] = pf
	go d.followPage(agent, dir, pf)
	return nil
}

// pokePage has the agent's follow read its page again: the agent acted on it.
func (d *Daemon) pokePage(agent string) {
	d.pages.mu.Lock()
	pf := d.pages.on[agent]
	if pf != nil && pf.failed { // the next ask starts it again
		delete(d.pages.on, agent)
		pf = nil
	}
	d.pages.mu.Unlock()
	if pf != nil {
		select {
		case pf.poke <- struct{}{}:
		default:
		}
	}
}

// followPage reads the page each time the browser says one moved, or the agent acts, one read at a time, until the browser ends.
func (d *Daemon) followPage(agent, dir string, pf *pageFollow) {
	f := &d.pages
	poke := func() {
		select {
		case pf.poke <- struct{}{}:
		default:
		}
	}
	ended := func() {
		f.mu.Lock()
		if f.on[agent] == pf {
			delete(f.on, agent)
		}
		f.mu.Unlock()
		pf.end()
		d.screens.Refresh(agent, "browser") // the browser is gone: its page with it
	}
	following, err := browser.Follow(dir, poke, ended)
	f.mu.Lock()
	if err != nil {
		if f.on[agent] == pf {
			pf.failed, pf.stamp = true, stateTime(dir)
		}
		f.mu.Unlock()
		return
	}
	mine := f.on[agent] == pf && !f.closed
	f.mu.Unlock()
	pf.mu.Lock()
	gone := pf.ended
	pf.stop = following.Stop
	pf.mu.Unlock()
	if gone { // it ended while it started
		following.Stop()
		return
	}
	if !mine {
		pf.end()
		return
	}
	for {
		var now map[string]any
		if spot, ok := browser.Where(dir); ok {
			now = page(spot.URL, spot.Title)
			now["can_back"], now["can_forward"], now["loading"] = spot.CanBack, spot.CanForward, following.Loading(spot.ID)
		}
		f.mu.Lock()
		pf.page = now
		closed := f.closed
		f.mu.Unlock()
		if closed {
			return
		}
		d.screens.Refresh(agent, "browser")
		select {
		case <-pf.poke:
		case <-pf.done:
			return
		}
	}
}

// stopAll ends every follow: the daemon closes.
func (f *pageFollows) stopAll() {
	f.mu.Lock()
	f.closed = true
	on := f.on
	f.on = nil
	f.mu.Unlock()
	for _, pf := range on {
		pf.end()
	}
}
