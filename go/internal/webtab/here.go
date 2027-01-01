package webtab

import (
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/protocol/rpc"
)

// assign's free: refuse a tab another agent uses, or take it whoever does.
const unlessUsed, evenIfUsed = true, false

// here is webtab.here, a person's Open here: the app gives agent's page to a tab of its own it opened at the same address. That tab is the
// agent's from now on, the one it had (a tab on any machine, or a page of its own browser) is let go of, and its next call is told the
// page moved, so it reads the page again before it acts on what it read before.
func (t *Tabs) here(c *rpc.Conn, p map[string]any) (any, error) {
	if err := t.app(c); err != nil {
		return nil, err
	}
	agent, _ := p["agent"].(string)
	tab, _ := p["tab"].(string)
	switch {
	case agent == "":
		return nil, rpc.BadParam("agent is the agent whose page this is", "agent")
	case tab == "":
		return nil, rpc.BadParam("tab is the web tab's id", "tab")
	}
	t.mu.Lock()
	cur, ok := t.tabs[tab]
	t.mu.Unlock()
	if !ok || cur.away || cur.app != appKey(c) {
		return nil, notFound(tab)
	}
	if _, relayed := t.runsOn(agent); relayed {
		return nil, refusedState(addr.Ref(agent) + " runs on a machine linked over the relay, which no page crosses")
	}
	if t.Hooks.Seat != nil && t.Hooks.Seat(agent) {
		return nil, refusedState(addr.Ref(agent) + " is another person's seat: the app's web tabs are its owner's agents' only")
	}
	old, _, _ := t.Mine(agent)
	if old == tab {
		return map[string]any{"accepted": true, "said": "the page is here already"}, nil
	}
	t.reopen(agent)
	t.mu.Lock()
	by, had := t.byAgent[tab]
	t.byAgent[tab] = agent
	t.mu.Unlock()
	_, endpoint, err := t.give(tab, agent, unlessUsed, t.Hooks.Moved)
	if err != nil {
		t.mu.Lock()
		if had {
			t.byAgent[tab] = by
		} else {
			delete(t.byAgent, tab)
		}
		t.mu.Unlock()
		return nil, err
	}
	fresh, err := t.fresh(c, tab, agent, endpoint)
	if err == nil && t.Hooks.Empty != nil && t.Hooks.Empty(fresh) != nil {
		err = refusedState("the password fields typed into on this page could not be emptied: try again")
	}
	if err != nil {
		t.mu.Lock()
		still := t.users[tab] == agent
		t.mu.Unlock()
		if still {
			_, _, _ = t.assign(tab, "", evenIfUsed)
		}
		return nil, err
	}
	t.gave(agent, tab)
	t.letGo(old, agent)
	t.mu.Lock()
	t.moved[agent] = cur.Machine
	t.mu.Unlock()
	return map[string]any{"accepted": true, "said": "the agent's page is here"}, nil
}
