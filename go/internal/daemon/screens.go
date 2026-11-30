package daemon

import (
	"database/sql"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/internal/browser"
	"github.com/handline/handline/go/internal/screenpipe"
	"github.com/handline/handline/go/internal/sim"
)

// screenHub is the screen pipeline: the agents' browsers and devices on this machine, a runner's agent's over its link, and the agent told in its
// inbox when a person gives its page back.
func (d *Daemon) screenHub() *screenpipe.Hub {
	h := d.cfg.Screens
	if h == nil {
		h = &screenpipe.Hub{}
	}
	own := browser.Opener(d.cfg.Home)
	pages := func(agent, source string) (screenpipe.Source, error) { // the app's web tab when the agent drives one, else its own browser
		if _, endpoint, ok := d.webtabs.Mine(agent); ok {
			return browser.OpenTab(endpoint), nil
		}
		return own(agent, source)
	}
	h.Open = screenpipe.ByKind(map[string]screenpipe.Opener{"browser": pages, sim.Source: sim.Opener(d.cfg.Home)})
	h.Own = screenpipe.ByKind(map[string]screenpipe.Opener{"browser": own, sim.Source: sim.Opener(d.cfg.Home)})
	h.WebTab = func(agent string) string { return d.webtabs.Tab(agent) }
	h.Look = func(agent, kind string, box any) { d.webtabs.Look(agent, kind, box) }
	h.Log = d.cfg.Log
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
