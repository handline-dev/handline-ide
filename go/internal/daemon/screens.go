package daemon

import (
	"database/sql"
	"errors"
	"sync"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/internal/browser"
	"github.com/handline/handline/go/internal/screen"
	"github.com/handline/handline/go/internal/screenpipe"
	"github.com/handline/handline/go/internal/sim"
	"github.com/handline/handline/go/internal/webtab"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

// shutter closes an agent's browser, letting go of the app's web tab it drives (release), or its devices.
func shutter(home string, release func(agent string)) screenpipe.Shutter {
	shut := screenpipe.ShutByKind(map[string]screenpipe.Shutter{"browser": browser.Shutter(home), sim.Source: sim.Shutter(home)})
	return func(agent, source string) error {
		if source == "browser" {
			release(agent)
		}
		return shut(agent, source)
	}
}

// screenHub is the screen pipeline: the agents' browsers and devices on this machine, a runner's agent's over its link, and the agent told in its
// inbox when a person gives its page back.
func (d *Daemon) screenHub() *screenpipe.Hub {
	h := d.cfg.Screens
	if h == nil {
		h = &screenpipe.Hub{}
	}
	own := browser.Opener(d.cfg.Home)
	pages := func(agent, source string) (screenpipe.Source, error) { // the app's web tab when the agent drives one, else its own browser
		if _, _, ok := d.webtabs.Mine(agent); ok {
			return &tabSource{tabs: d.webtabs, agent: agent}, nil
		}
		if h.Node != nil && h.Node(agent) != "" { // a runner's agent that let go of its tab meanwhile: its own browser is there, not here
			return nil, screenpipe.ErrNotOpen
		}
		return own(agent, source)
	}
	windows := windowOpener(d.screenEnv())
	h.Open = screenpipe.ByKind(map[string]screenpipe.Opener{"browser": pages, sim.Source: sim.Opener(d.cfg.Home), screenpipe.Window: windows})
	h.Shut = shutter(d.cfg.Home, d.webtabs.Release)
	h.Own = screenpipe.ByKind(map[string]screenpipe.Opener{"browser": own, sim.Source: sim.Opener(d.cfg.Home), screenpipe.Window: windows})
	h.Revoke = func(agent string) { d.screenEnv().Revoke(agent) }
	h.WebTab = func(agent string) string { return d.webtabs.Tab(agent) }
	h.TabUse = func(agent string) uint64 { return d.webtabs.TabUse(agent) }
	h.WebTabOn = func(agent string) string { return d.webtabs.TabOn(agent) }
	h.About = d.screenAbout
	h.Look = func(agent, kind string, box any) {
		d.webtabs.Look(agent, kind, box)
		d.pokePage(agent)
	}
	h.TabHolder = func(agent, name string, view *screenpipe.View) { d.webtabs.Holder(agent, name, view) }
	h.StopTab, h.UnstopTab = d.webtabs.Stop, d.webtabs.Unstop
	h.Log = d.cfg.Log
	h.GaveBack = d.pageGivenBack
	if d.nodes != nil {
		h.Stream, h.Call, h.NodeName = d.nodes.Stream, d.nodes.Call, d.nodes.NodeName
		h.Node = func(agent string) string {
			var t sql.NullString
			if err := d.db.QueryRow("SELECT terminal FROM agent_state WHERE agent = ?", agent).Scan(&t); err != nil {
				return ""
			}
			node, _, _ := term.OnRunner(t.String)
			return node
		}
	}
	h.Tell = func(agent, text string) {
		e := d.env()
		rid, err := e.Notice(d.db, agent, text, "screen")
		if err != nil {
			d.cfg.Log("  screen: telling %s: %v", agent, err)
			return
		}
		e.After(rid, agent)
	}
	return h
}

// tabSource is the app's web tab an agent drives, as pictures: the app captures its page while it is watched, and gives a person's input
// to it as their own.
type tabSource struct {
	tabs    *webtab.Tabs
	agent   string
	passkey func(bool)

	mu   sync.Mutex
	stop func()
}

func (s *tabSource) Passkeys(pending func(bool)) { s.passkey = pending }

func (s *tabSource) Start(frame func(screenpipe.Frame), ended func()) error {
	stop, err := s.tabs.Watch(s.agent, frame, ended, s.passkey)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.stop = stop
	s.mu.Unlock()
	return nil
}

func (s *tabSource) Stop() {
	s.mu.Lock()
	stop := s.stop
	s.stop = nil
	s.mu.Unlock()
	if stop != nil {
		stop()
	}
}

func (s *tabSource) WebTab() {}

func (s *tabSource) Input(ev screenpipe.Input) error { return s.tabs.Input(s.agent, ev) }

// Typed is whether a password field the holder typed into on the tab's page still holds what they typed, not submitted.
func (s *tabSource) Typed() (bool, error) {
	if _, endpoint, ok := s.tabs.Mine(s.agent); ok {
		return browser.TypedAt(endpoint)
	}
	return false, nil
}

// Release empties the password fields the holder typed into on the page the agent's tab is served on now.
func (s *tabSource) Release() error {
	if _, endpoint, ok := s.tabs.Mine(s.agent); ok {
		return browser.EmptyTyped(endpoint)
	}
	return nil
}

// pages is the hub's open pages as the task writes ask them (taskwrites.Pages).
type pages func(agent string) bool

func (p pages) Open(agent string) bool { return p(agent) }

// pageGivenBack gives the agent the tasks it asked a person on with its page, now that their hold of it ended, saying where the page is.
func (d *Daemon) pageGivenBack(agent, name string) {
	line := name + " gave back the page"
	if url, _ := d.screenAbout(agent, "browser")["url"].(string); url != "" {
		line += " at " + url
	}
	if _, err := taskwrites.PageGivenBack(d.db, d.cfg.Home, d.teller(), agent, line); err != nil {
		d.cfg.Log("  screen: giving %s its page tasks back: %v", agent, err)
	}
}

// windowOpener is the native window an agent controls, as pictures; an agent that controls none has no window to watch.
func windowOpener(env *screen.Env) screenpipe.Opener {
	return func(agent, _ string) (screenpipe.Source, error) { return &windowSource{env: env, agent: agent}, nil }
}

// windowSource is an agent's controlled window (hl screen) as pictures. A person takes it over to end the agent's control of it, and
// types and clicks in the app itself: it takes no input here.
type windowSource struct {
	env   *screen.Env
	agent string

	mu   sync.Mutex
	stop func()
}

func (s *windowSource) Start(frame func(screenpipe.Frame), ended func()) error {
	stop, err := s.env.Watch(s.agent, func(jpeg []byte, width, height int) {
		frame(screenpipe.Frame{JPEG: jpeg, Width: width, Height: height})
	}, ended)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.stop = stop
	s.mu.Unlock()
	return nil
}

func (s *windowSource) Stop() {
	s.mu.Lock()
	stop := s.stop
	s.stop = nil
	s.mu.Unlock()
	if stop != nil {
		stop()
	}
}

func (s *windowSource) Input(screenpipe.Input) error { return errors.New("a window is used in its own app") }

func (s *windowSource) Release() error { return nil }
