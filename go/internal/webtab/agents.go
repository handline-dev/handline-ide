package webtab

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

// Hooks are what the tabs need of the rest of the daemon; a nil one does nothing.
type Hooks struct {
	// Remote says whether an agent runs on another machine, where the app's tabs are not.
	Remote func(agent string) bool
	// Hold pauses the agent's page for the person named. Continue gives it back once the password fields they typed into on the page
	// at endpoint are emptied; Unhold gives it back with nothing to empty, the agent having left the tab.
	// These three are the hold of the web tab alone: a hold of the agent's own browser is another, which none of them ends.
	Hold     func(agent, name string)
	Continue func(agent, endpoint string) error
	Unhold   func(agent string)
	// Empty empties the password fields a person typed into on the page at endpoint: before an agent is given a page that was not its own.
	Empty func(endpoint string) error
	// Held is the person who holds the agent's page, "" for none, the agent being turned away by it: it is given no endpoint then.
	Held func(agent string) string
	// Changed is told an agent whose web tab changed, so its view follows.
	Changed func(agent string)
	// Machine is the name of the machine the app and its tabs are on, which a refusal to a caller from elsewhere says.
	Machine func() string
}

// DefaultWait is how long webtab.open and webtab.use wait for the app, for each of a new tab and its page served under a new token.
const DefaultWait = 20 * time.Second

func refusedState(msg string) error { return rpc.Refused(msg, "state", "") }

func notFound(tab string) error {
	nf := rpc.NotFoundError("no web tab " + tab)
	nf.Data = map[string]any{"what": "tab", "name": tab}
	return nf
}

// own is the calling agent, refused for anyone else: these are an agent's own calls.
func own(c *rpc.Conn) (string, error) {
	if c.Caller.Kind != "agent" || c.Caller.Key == "" {
		return "", rpc.Refused("this is an agent's own call", "role", "")
	}
	return c.Caller.Key, nil
}

// ErrClosedGate is the gate of the refusal an agent hears after the person closed its web tab: hl says it, not its own browser.
const ErrClosedGate = "web_tab_closed"

// reopen ends the refusal after the person closed agent's web tab: it opens, picks or lets go of one.
func (t *Tabs) reopen(agent string) {
	t.mu.Lock()
	delete(t.shut, agent)
	t.mu.Unlock()
}

// unheld is the calling agent, refused while a person holds its page: no endpoint reaches it until they Continue.
func (t *Tabs) unheld(c *rpc.Conn) (string, error) {
	agent, err := own(c)
	if err == nil {
		err = t.heldErr(agent)
	}
	return agent, err
}

func (t *Tabs) heldErr(agent string) error {
	if t.Hooks.Held != nil {
		if who := t.Hooks.Held(agent); who != "" {
			return rpc.Refused(who+" has the page", "input_holder", "")
		}
	}
	return nil
}

// answer is the endpoint as agent's reply, unless a person took the page while it was got: the app says so (webtab.held) before it
// tells the endpoint it made then, so a look after the read is enough.
func (t *Tabs) answer(agent, tab, endpoint string) (any, error) {
	if err := t.heldErr(agent); err != nil {
		return nil, err
	}
	return map[string]any{"tab": tab, "endpoint": endpoint}, nil
}

// given is answer for a tab the agent has already: one still being given to it (its page made new and emptied) has no endpoint yet.
func (t *Tabs) given(agent, tab, endpoint string) (any, error) {
	t.mu.Lock()
	pending := t.pending[tab]
	t.mu.Unlock()
	if err := t.heldErr(agent); err != nil {
		return nil, err
	}
	if pending {
		return nil, rpc.Refused("the web tab is still being given to you: try again", "input_holder", "")
	}
	return t.answer(agent, tab, endpoint)
}

// interrupted is the refusal of a call giving agent the tab when a person took the page meanwhile. Taken in the tab it stays the agent's:
// Continue empties it and gives it. A hold of its own browser is no Continue of the tab: the tab is let go of.
func (t *Tabs) interrupted(agent, tab string) error {
	err := t.heldErr(agent)
	if err == nil {
		return nil
	}
	t.mu.Lock()
	stays := t.taken[tab]
	mine := t.users[tab] == agent
	by := t.byAgent[tab]
	t.mu.Unlock()
	if stays || !mine {
		return err
	}
	_, _, _ = t.assign(tab, "", false)
	if by == agent {
		t.tell("webtab_close", map[string]any{"tab": tab})
	}
	return err
}

// gave ends that wait: the tab's page is new and emptied.
func (t *Tabs) gave(agent, tab string) {
	t.mu.Lock()
	if t.users[tab] == agent {
		delete(t.pending, tab)
	}
	t.mu.Unlock()
}

// app refuses anyone but the app on this machine: an agent must not end its own pause.
func (t *Tabs) app(c *rpc.Conn) error {
	if err := t.local(c); err != nil {
		return err
	}
	if c.Caller.Kind == "agent" {
		return rpc.Refused("only the app's window calls this", "role", "")
	}
	return nil
}

func (t *Tabs) registerAgents(s *rpc.Server) {
	s.Register("webtab.serve", rpc.Method{Unkept: true, OwnEvent: true, Handler: t.serve})
	s.Register("webtab.frame", rpc.Method{Unkept: true, OwnEvent: true, Handler: t.frame})
	s.Register("webtab.passkey", rpc.Method{Unkept: true, OwnEvent: true, Handler: t.passkey})
	s.Register("webtab.held", rpc.Method{Unkept: true, OwnEvent: true, Handler: t.held})
	s.Register("webtab.continue", rpc.Method{Unkept: true, OwnEvent: true, Handler: t.cont})
	s.Register("webtab.open", rpc.Method{Unkept: true, OwnEvent: true, Waits: true, Handler: t.open})
	s.Register("webtab.use", rpc.Method{Unkept: true, OwnEvent: true, Waits: true, Handler: t.use})
	s.Register("webtab.mine", rpc.Method{Read: true, Handler: t.mine})
	s.Register("webtab.list", rpc.Method{Read: true, Handler: t.list})
	s.Register("webtab.release", rpc.Method{Unkept: true, OwnEvent: true, Handler: t.release})
	s.Register("webtab.close", rpc.Method{Unkept: true, OwnEvent: true, Handler: t.closeTab})
}

func (t *Tabs) wait() time.Duration {
	if t.Wait > 0 {
		return t.Wait
	}
	return DefaultWait
}

// broadcast wakes every call waiting on a change of the tabs, and ends the watches it ends; under mu.
func (t *Tabs) broadcast() {
	t.endWatchesLocked()
	close(t.changed)
	t.changed = make(chan struct{})
}

// tell sends the serving app one notice; with no app nothing.
func (t *Tabs) tell(method string, params map[string]any) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.tellLocked(method, params)
}

// tellLocked queues the notice under mu, so the app hears changes in the order they were made; one goroutine sends while any wait.
func (t *Tabs) tellLocked(method string, params map[string]any) {
	b, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
	if t.host == nil || err != nil {
		return
	}
	t.outbox = append(t.outbox, notice{t.host, b})
	if t.sending {
		return
	}
	t.sending = true
	go func() {
		for {
			t.mu.Lock()
			if len(t.outbox) == 0 {
				t.sending = false
				t.mu.Unlock()
				return
			}
			n := t.outbox[0]
			t.outbox = t.outbox[1:]
			t.mu.Unlock()
			n.to.SendRaw(n.body)
		}
	}()
}

func (t *Tabs) serve(c *rpc.Conn, p map[string]any) (any, error) {
	if err := t.app(c); err != nil {
		return nil, err
	}
	conn := c.Root()
	if stop, _ := p["stop"].(bool); stop {
		t.mu.Lock()
		if t.host == conn {
			t.host = nil
			t.broadcast()
		}
		t.mu.Unlock()
		return map[string]any{"accepted": true, "said": "no longer serving web tabs"}, nil
	}
	t.mu.Lock()
	t.host = conn
	for id, a := range t.users { // a window that came back is told who uses its tabs again, and which are watched
		t.tellLocked("webtab_user", map[string]any{"tab": id, "agent": a})
	}
	for id := range t.users {
		if t.taken[id] && t.holders[id] != "" {
			t.tellLocked("webtab_holder", map[string]any{"tab": id, "name": t.holders[id]})
		}
	}
	for _, w := range t.watches {
		t.tellLocked("webtab_watch", map[string]any{"tab": w.tab, "on": true})
	}
	t.mu.Unlock()
	conn.OnClose(func() {
		t.mu.Lock()
		if t.host == conn {
			t.host = nil
			t.broadcast()
		}
		t.mu.Unlock()
	})
	return map[string]any{"accepted": true, "said": "serving web tabs"}, nil
}

// fresh waits for tab's page to be served under an endpoint other than was: the app makes a new token when a tab's user changes.
func (t *Tabs) fresh(c *rpc.Conn, tab, agent, was string) (string, error) {
	deadline := time.After(t.wait())
	for {
		t.mu.Lock()
		cur, ok := t.tabs[tab]
		user := t.users[tab]
		ch := t.changed
		t.mu.Unlock()
		switch {
		case !ok:
			return "", refusedState("the web tab closed")
		case user != agent:
			return "", refusedState("the web tab was given to someone else meanwhile")
		case cur.endpoint != was:
			return cur.endpoint, nil
		}
		select {
		case <-ch:
		case <-c.Done():
			return "", refusedState("the call ended")
		case <-deadline:
			return "", refusedState("the app did not serve the web tab in time")
		}
	}
}

// assign makes agent (or "" for none) the tab's user, atomically: with free, a tab another agent uses is refused. The agent's other
// tab is let go of. It says the user the tab had and the endpoint it was served on. The app, the views and a hold left behind follow.
func (t *Tabs) assign(tab, agent string, free bool) (was, endpoint string, err error) {
	t.mu.Lock()
	cur, ok := t.tabs[tab]
	was = t.users[tab]
	switch {
	case !ok:
		t.mu.Unlock()
		return "", "", notFound(tab)
	case free && was != "" && was != agent:
		t.mu.Unlock()
		return was, "", refusedState(was + " is using this tab")
	}
	var dropped []string
	if agent != "" {
		for id, a := range t.users {
			if a == agent && id != tab {
				delete(t.users, id)
				delete(t.pending, id)
				delete(t.taken, id)
				dropped = append(dropped, id)
				t.tellLocked("webtab_user", map[string]any{"tab": id, "agent": nil})
			}
		}
		t.users[tab] = agent
	} else {
		delete(t.users, tab)
	}
	if was != agent {
		delete(t.pending, tab)
		delete(t.taken, tab)
		if agent != "" {
			t.pending[tab] = true
		}
		t.tellLocked("webtab_user", map[string]any{"tab": tab, "agent": orNil(agent)})
	}
	t.broadcast()
	t.mu.Unlock()
	if len(dropped) > 0 && t.Hooks.Unhold != nil {
		t.Hooks.Unhold(agent) // a hold of the tab it left ends with it
	}
	if was != agent {
		t.left(was)
		t.changedAgent(agent)
	}
	return was, cur.endpoint, nil
}

// left is an agent that no longer uses a tab: a person's hold of it ends, as there is no page left to give back.
func (t *Tabs) left(agent string) {
	if agent == "" {
		return
	}
	if t.Hooks.Unhold != nil {
		t.Hooks.Unhold(agent)
	}
	t.changedAgent(agent)
}

func (t *Tabs) changedAgent(agent string) {
	if agent != "" && t.Hooks.Changed != nil {
		t.Hooks.Changed(agent)
	}
}

// Page is the address and title of the tab agent uses; ok is false when it uses none.
func (t *Tabs) Page(agent string) (url, title string, ok bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	tab := t.mineLocked(agent)
	if tab == "" {
		return "", "", false
	}
	cur := t.tabs[tab]
	return cur.URL, cur.Title, true
}

// Mine is the tab agent uses and its endpoint; ok is false when it uses none.
func (t *Tabs) Mine(agent string) (tab, endpoint string, ok bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for id, a := range t.users {
		if a == agent {
			if cur, has := t.tabs[id]; has {
				return id, cur.endpoint, true
			}
		}
	}
	return "", "", false
}

func orNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (t *Tabs) open(c *rpc.Conn, p map[string]any) (any, error) {
	agent, err := t.unheld(c)
	if err != nil {
		return nil, err
	}
	if t.Hooks.Remote != nil && t.Hooks.Remote(agent) {
		return nil, refusedState("the app's web tabs are on another machine")
	}
	address, _ := p["url"].(string)
	if address == "" {
		address = "about:blank"
	}
	t.reopen(agent)
	if tab, endpoint, ok := t.Mine(agent); ok {
		return t.given(agent, tab, endpoint)
	}
	t.mu.Lock()
	switch {
	case t.host == nil:
		t.mu.Unlock()
		return nil, refusedState("no app serves web tabs")
	case t.opening[agent]:
		t.mu.Unlock()
		return nil, refusedState("a web tab is already being opened for you")
	}
	t.opening[agent] = true
	t.opens++
	id := fmt.Sprintf("o%d", t.opens)
	got := make(chan string, 1)
	t.waiting[id] = waiting{agent: agent, got: got}
	t.mu.Unlock()
	defer func() {
		t.mu.Lock()
		delete(t.waiting, id)
		delete(t.opening, agent)
		var late string
		select {
		case late = <-got: // told just as the ask gave up: nobody will use it
		default:
		}
		t.mu.Unlock()
		if late != "" {
			t.tell("webtab_close", map[string]any{"tab": late})
		}
	}()
	t.tell("webtab_open", map[string]any{"open": id, "agent": agent, "url": address})
	tab, err := t.opened(c, got)
	if err != nil {
		return nil, err
	}
	t.mu.Lock()
	t.byAgent[tab] = agent
	t.mu.Unlock()
	_, was, err := t.assign(tab, agent, true)
	if err == nil {
		var endpoint string
		if endpoint, err = t.fresh(c, tab, agent, was); err == nil {
			if err := t.interrupted(agent, tab); err != nil { // the person's until they Continue, which empties it and gives it
				return nil, err
			}
			t.gave(agent, tab)
			return t.answer(agent, tab, endpoint)
		}
	}
	if held := t.interrupted(agent, tab); held != nil { // a person took it meanwhile: it stays the agent's, theirs until they Continue
		return nil, held
	}
	t.mu.Lock()
	delete(t.byAgent, tab)
	t.mu.Unlock()
	if user, _, _ := t.assign(tab, "", false); user == agent || user == "" {
		t.tell("webtab_close", map[string]any{"tab": tab})
	}
	return nil, err
}

// opened waits for the app to tell the tab it opened for an ask: its id.
func (t *Tabs) opened(c *rpc.Conn, got chan string) (string, error) {
	deadline := time.After(t.wait())
	for {
		t.mu.Lock()
		ch, served := t.changed, t.host != nil
		t.mu.Unlock()
		if !served {
			return "", refusedState("the app stopped serving web tabs")
		}
		select {
		case tab := <-got:
			return tab, nil
		case <-ch:
		case <-c.Done():
			return "", refusedState("the call ended")
		case <-deadline:
			return "", refusedState("the app did not open a web tab in time")
		}
	}
}

func (t *Tabs) use(c *rpc.Conn, p map[string]any) (any, error) {
	agent, err := t.unheld(c)
	if err != nil {
		return nil, err
	}
	tab, _ := p["tab"].(string)
	if tab == "" {
		return nil, bad("tab is the web tab's id", "tab")
	}
	t.reopen(agent)
	was, endpoint, err := t.assign(tab, agent, true)
	if err != nil {
		return nil, err
	}
	if was == agent {
		return t.given(agent, tab, endpoint)
	}
	fresh, err := t.fresh(c, tab, agent, endpoint)
	if held := t.interrupted(agent, tab); held != nil { // it stays the agent's, and the page the person's until they Continue
		return nil, held
	}
	if err == nil && t.Hooks.Empty != nil && t.Hooks.Empty(fresh) != nil {
		err = refusedState("the password fields a person typed into on that page could not be emptied: try again")
	}
	if held := t.interrupted(agent, tab); held != nil {
		return nil, held
	}
	if err != nil {
		t.mu.Lock()
		still := t.users[tab] == agent
		t.mu.Unlock()
		if still {
			_, _, _ = t.assign(tab, "", false)
		}
		return nil, err
	}
	t.gave(agent, tab)
	return t.answer(agent, tab, fresh)
}

func (t *Tabs) mine(c *rpc.Conn, _ map[string]any) (any, error) {
	agent, err := t.unheld(c)
	if err != nil {
		return nil, err
	}
	if tab, endpoint, ok := t.Mine(agent); ok {
		return t.given(agent, tab, endpoint)
	}
	t.mu.Lock()
	shut := t.shut[agent]
	t.mu.Unlock()
	if shut {
		return nil, rpc.Refused("the person closed your web tab: hl browser open <url> opens a new one", ErrClosedGate, "")
	}
	return map[string]any{"tab": nil, "endpoint": nil}, nil
}

func (t *Tabs) list(c *rpc.Conn, _ map[string]any) (any, error) {
	agent, err := own(c)
	if err != nil {
		return nil, err
	}
	t.mu.Lock()
	served := t.host != nil
	t.mu.Unlock()
	var mineFirst, rest []any
	for _, tab := range t.List() {
		t.mu.Lock()
		user, by := t.users[tab.ID], t.byAgent[tab.ID]
		t.mu.Unlock()
		row := map[string]any{"tab": tab.ID, "url": tab.URL, "title": tab.Title, "user": orNil(user), "opened_by": orNil(by)}
		if user == agent || by == agent {
			mineFirst = append(mineFirst, row)
		} else {
			rest = append(rest, row)
		}
	}
	return map[string]any{"served": served, "tabs": append(append([]any{}, mineFirst...), rest...)}, nil
}

// Release lets go of agent's tab, closing it when it was opened for the agent: its hl browser close.
func (t *Tabs) Release(agent string) {
	t.reopen(agent)
	tab, _, ok := t.Mine(agent)
	if !ok {
		return
	}
	t.mu.Lock()
	by := t.byAgent[tab]
	t.mu.Unlock()
	_, _, _ = t.assign(tab, "", false)
	if by == agent {
		t.tell("webtab_close", map[string]any{"tab": tab})
	}
}

// Gone lets go of a retired agent's tab, and of its name on the tabs opened for it. One opened for it closes, unless a person holds or
// watches its page: then it stays open, nobody's.
func (t *Tabs) Gone(agent string) {
	t.mu.Lock()
	delete(t.shut, agent)
	for id, a := range t.byAgent {
		if a == agent && t.users[id] != agent {
			delete(t.byAgent, id)
		}
	}
	tab := t.mineLocked(agent)
	if tab == "" {
		t.mu.Unlock()
		return
	}
	shut := t.byAgent[tab] == agent && !t.taken[tab] && t.watches[agent] == nil
	delete(t.byAgent, tab)
	delete(t.users, tab)
	delete(t.pending, tab)
	delete(t.taken, tab)
	t.tellLocked("webtab_user", map[string]any{"tab": tab, "agent": nil})
	if shut {
		t.tellLocked("webtab_close", map[string]any{"tab": tab})
	}
	t.broadcast()
	t.mu.Unlock()
	t.left(agent)
}

// Ended lets go of the tabs of an agent whose session ended: the one it uses and those opened for it that nobody uses. The app is told
// each is nobody's and decides what closes, as only it knows whether a person has the tab open in a window.
func (t *Tabs) Ended(agent string) {
	t.mu.Lock()
	delete(t.shut, agent)
	tab := t.mineLocked(agent)
	var freed []string
	for id, a := range t.byAgent {
		if a != agent {
			continue
		}
		if user := t.users[id]; user == "" || user == agent {
			freed = append(freed, id)
		}
		delete(t.byAgent, id)
	}
	if tab != "" && !slices.Contains(freed, tab) {
		freed = append(freed, tab)
	}
	slices.Sort(freed)
	if len(freed) == 0 {
		t.mu.Unlock()
		return
	}
	for _, id := range freed {
		delete(t.users, id)
		delete(t.pending, id)
		delete(t.taken, id)
		t.tellLocked("webtab_user", map[string]any{"tab": id, "agent": nil})
	}
	t.broadcast()
	t.mu.Unlock()
	if tab != "" {
		t.left(agent)
	}
}

func (t *Tabs) release(c *rpc.Conn, _ map[string]any) (any, error) {
	agent, err := t.unheld(c)
	if err != nil {
		return nil, err
	}
	t.Release(agent)
	return map[string]any{"accepted": true, "said": "let go of the web tab"}, nil
}

func (t *Tabs) closeTab(c *rpc.Conn, p map[string]any) (any, error) {
	agent, err := t.unheld(c)
	if err != nil {
		return nil, err
	}
	tab, _ := p["tab"].(string)
	t.mu.Lock()
	_, ok := t.tabs[tab]
	by := t.byAgent[tab]
	t.mu.Unlock()
	if !ok {
		return nil, notFound(tab)
	}
	if by != agent {
		return nil, refusedState("only a web tab opened for you can be closed")
	}
	_, _, _ = t.assign(tab, "", false)
	t.tell("webtab_close", map[string]any{"tab": tab})
	return map[string]any{"accepted": true, "said": "closing the web tab"}, nil
}

func (t *Tabs) held(c *rpc.Conn, p map[string]any) (any, error) {
	if err := t.app(c); err != nil {
		return nil, err
	}
	tab, _ := p["tab"].(string)
	if tab == "" {
		return nil, bad("tab is the web tab's id", "tab")
	}
	name, _ := c.Caller.Info["name"].(string)
	t.mu.Lock()
	user := t.users[tab]
	if user != "" {
		t.taken[tab] = true
	}
	t.mu.Unlock()
	if user != "" && t.Hooks.Hold != nil {
		// outside mu (the hub calls back into the tabs); a user change that comes between ends the hold again (left)
		t.Hooks.Hold(user, name)
		t.mu.Lock()
		still := t.users[tab] == user
		t.mu.Unlock()
		if !still && t.Hooks.Unhold != nil {
			t.Hooks.Unhold(user)
		}
	}
	return map[string]any{"accepted": true, "said": "held"}, nil
}

func (t *Tabs) cont(c *rpc.Conn, p map[string]any) (any, error) {
	if err := t.app(c); err != nil {
		return nil, err
	}
	tab, _ := p["tab"].(string)
	if tab == "" {
		return nil, bad("tab is the web tab's id", "tab")
	}
	t.mu.Lock()
	user, cur := t.users[tab], t.tabs[tab]
	t.mu.Unlock()
	if user != "" && t.Hooks.Continue != nil {
		if err := t.Hooks.Continue(user, cur.endpoint); err != nil {
			return nil, refusedState("the password fields typed into could not be emptied; the page is still yours: try again")
		}
		t.mu.Lock()
		if t.taken[tab] && t.users[tab] == user { // a hold of it ended, its page emptied just now
			delete(t.taken, tab)
			delete(t.pending, tab)
		}
		t.mu.Unlock()
	}
	return map[string]any{"accepted": true, "said": "given back"}, nil
}

// Look tells the app where the agent using a tab acts or looks: the act, and the target's box or nil for the whole page.
func (t *Tabs) Look(agent, kind string, box any) {
	if tab, _, ok := t.Mine(agent); ok {
		t.tell("webtab_look", map[string]any{"tab": tab, "act": kind, "box": box})
	}
}

// Tab is the id of the tab agent uses, "" for none.
func (t *Tabs) Tab(agent string) string {
	tab, _, _ := t.Mine(agent)
	return tab
}
