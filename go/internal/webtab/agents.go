package webtab

import (
	"database/sql"
	"fmt"
	"net/url"
	"slices"
	"time"

	"github.com/handline/handline/go/internal/screenpipe"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// Hooks are what the tabs need of the rest of the daemon; a nil one does nothing.
type Hooks struct {
	// RelayPages is whether this master can currently serve web tabs over the relay.
	RelayPages func() bool
	// Runner is the node an agent runs on, "" for this machine, and whether its link can carry a page. A runner
	// with a link that cannot carry pages uses its own browser.
	Runner func(agent string) (node string, pages bool)
	// Hold pauses the agent's page for the person named. Continue gives the hold of the tab's use back once the password fields they
	// typed into on the page at endpoint are emptied; Unhold gives it back with nothing to empty, the agent having left the tab. use is TabUse of the tab they
	// paused it in; Unhold may run after the agent has another tab, whose hold it leaves.
	// These three are the hold of the web tab alone: a hold of the agent's own browser is another, which none of them ends.
	Hold     func(agent, name string, use uint64)
	Continue func(agent, endpoint string, use uint64) error
	Unhold   func(agent string)
	// Empty empties the password fields a person typed into on the page at endpoint: before an agent is given a page that was not its own.
	Empty func(endpoint string) error
	// Stopped is whether the owner stopped the agent's use of its web tab: its calls on a tab are refused until it opens a new one
	// (Reopened tells that it did).
	Stopped  func(agent string) bool
	Reopened func(agent string)
	// Gone is told an agent whose tab the app dropped, closed or not, or that assign gave another tab or none.
	// Moved is told instead when a person's Open here took its page to another tab.
	Gone  func(agent string)
	Moved func(agent string)
	// Held is the person who holds the agent's page, "" for none, the agent being turned away by it: it is given no endpoint then.
	Held func(agent string) string
	// Changed is told an agent whose web tab changed, so its view follows.
	Changed func(agent string)
	// Machine is the name of this machine, which its app's tabs are on.
	Machine func() string
	// Owner is the owner's key: only the owner's own devices serve tabs from another machine.
	Owner func() string
	// Seat says agent is a person's seat (another person's, never a temp): the app's tabs hold its owner's sign-ins, so they serve the
	// owner's agents only, and a seat is given none, as when no app serves tabs.
	Seat func(agent string) bool
	// Meter is told the size of each message a page's socket carries from (in) and to (out) the app on device, on another machine.
	Meter func(device string) (in, out func(n int))
	// Log writes one line to the daemon's log: why a page's socket was not joined to its app on another machine. nil writes none.
	Log func(format string, args ...any)
}

// DefaultWait is how long webtab.open and webtab.use wait for the app, for each of a new tab and its page served under a new token.
const DefaultWait = 20 * time.Second

func refusedState(msg string) error { return rpc.Refused(msg, "state", "") }

func notFound(tab string) error {
	nf := rpc.NotFoundError("no web tab " + tab)
	nf.Data = map[string]any{"what": "tab", "name": tab}
	return nf
}

// runsOn is the node agent runs on, "" for this machine; relayed says that runner cannot carry pages.
func (t *Tabs) runsOn(agent string) (node string, relayed bool) {
	if t.Hooks.Runner == nil {
		return "", false
	}
	node, pages := t.Hooks.Runner(agent)
	return node, node != "" && !pages
}

// own is the calling agent, refused for anyone else: these are an agent's own calls. A person's seat is refused as when no app serves tabs.
func (t *Tabs) own(c *rpc.Conn) (string, error) {
	if c.Caller.Kind != "agent" || c.Caller.Key == "" {
		return "", rpc.Refused("this is an agent's own call", "role", "")
	}
	if t.seat(c) {
		return "", refusedState("the app's web tabs are its owner's agents' only")
	}
	return c.Caller.Key, nil
}

// PersonSeats is Hooks.Seat read from db; a seat not read is given no tab.
func PersonSeats(db *sql.DB) func(agent string) bool {
	return func(agent string) bool {
		_, person, err := paths.PersonSeat(db, agent)
		return err != nil || person != ""
	}
}

// seat says the caller is a person's seat: the app's web tabs, and the sign-ins in them, are its owner's.
func (t *Tabs) seat(c *rpc.Conn) bool {
	return c.Caller.Kind == "agent" && t.Hooks.Seat != nil && t.Hooks.Seat(c.Caller.Key)
}

// ErrClosedGate is the gate of the refusal an agent hears after the person closed its web tab: hl says it, not its own browser.
const ErrClosedGate = "web_tab_closed"

// ErrAwayGate is the gate of the refusal an agent hears while the machine its page is on does not answer: hl says it, not its own browser.
const ErrAwayGate = "web_tab_away"

// reopen ends the refusal after the person closed agent's web tab: it opens, picks or lets go of one.
func (t *Tabs) reopen(agent string) {
	t.mu.Lock()
	delete(t.shut, agent)
	t.mu.Unlock()
}

// unheld is the calling agent, refused while a person holds its page: no endpoint reaches it until they Continue.
func (t *Tabs) unheld(c *rpc.Conn) (string, error) {
	agent, err := t.own(c)
	if err == nil {
		err = t.heldErr(agent)
	}
	return agent, err
}

func (t *Tabs) heldErr(agent string) error {
	if t.Hooks.Held != nil {
		if who := t.Hooks.Held(agent); who != "" {
			return rpc.Refused(addr.Ref(who)+" has the page", "input_holder", "")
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
	t.mu.Lock()
	defer t.mu.Unlock()
	out := map[string]any{"tab": tab, "endpoint": endpoint, "machine": t.tabs[tab].Machine}
	if to, ok := t.moved[agent]; ok { // told once, with the first answer since
		delete(t.moved, agent)
		out["moved"] = to
	}
	return out, nil
}

// given is answer for a tab the agent has already: one still being given to it (its page made new and emptied) has no endpoint yet.
func (t *Tabs) given(agent, tab, endpoint string) (any, error) {
	if err := t.givable(agent, tab); err != nil {
		return nil, err
	}
	return t.answer(agent, tab, endpoint)
}

// givable refuses a tab of agent's whose page it may not have now: a person holds it, its app is away, or it is still being given.
func (t *Tabs) givable(agent, tab string) error {
	t.mu.Lock()
	pending, cur := t.pending[tab], t.tabs[tab]
	t.mu.Unlock()
	if err := t.heldErr(agent); err != nil {
		return err
	}
	if cur.away {
		return rpc.Refused(cur.Machine+", where your page is, does not answer: hl browser open <url> opens the page elsewhere", ErrAwayGate, "")
	}
	if pending {
		return rpc.Refused("the web tab is still being given to you: try again", "input_holder", "")
	}
	return nil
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
		t.tellTab(tab, "webtab_close", map[string]any{"tab": tab})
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

func (t *Tabs) registerAgents(s *rpc.Server) {
	s.Register("webtab.view", rpc.Method{Unkept: true, OwnEvent: true, Handler: t.viewCall})
	s.Register("webtab.serve", rpc.Method{Unkept: true, OwnEvent: true, Handler: t.serve})
	s.Register("webtab.frame", rpc.Method{Unkept: true, OwnEvent: true, Handler: t.frame})
	s.Register("webtab.passkey", rpc.Method{Unkept: true, OwnEvent: true, Handler: t.passkey})
	s.Register("webtab.held", rpc.Method{Unkept: true, OwnEvent: true, Handler: t.held})
	s.Register("webtab.continue", rpc.Method{Unkept: true, OwnEvent: true, Handler: t.cont})
	s.Register("webtab.here", rpc.Method{Unkept: true, OwnEvent: true, Waits: true, Handler: t.here})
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
	return t.give(tab, agent, free, nil)
}

// give is assign; moved, when the agent's page goes with it to the tab, is told in place of Gone.
func (t *Tabs) give(tab, agent string, free bool, moved func(agent string)) (was, endpoint string, err error) {
	node := ""
	if agent != "" {
		node, _ = t.runsOn(agent)
	}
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
				t.tellTabLocked(id, "webtab_user", map[string]any{"tab": id, "agent": nil})
			}
		}
		t.users[tab], t.nodes[agent] = agent, node
	} else {
		delete(t.users, tab)
	}
	if was != agent {
		delete(t.pending, tab)
		delete(t.taken, tab)
		if agent != "" {
			t.pending[tab] = true
			t.useSeq++
			t.uses[tab] = t.useSeq
		}
		t.tellUserLocked(tab, agent)
	}
	t.broadcast()
	t.mu.Unlock()
	// A login wait is told first: the end of a hold left behind would else answer it done.
	switch {
	case was != agent && moved != nil:
		moved(agent)
	case len(dropped) > 0 && t.Hooks.Gone != nil:
		t.Hooks.Gone(agent)
	}
	if was != agent && was != "" && t.Hooks.Gone != nil {
		t.Hooks.Gone(was)
	}
	if len(dropped) > 0 && t.Hooks.Unhold != nil {
		t.Hooks.Unhold(agent) // a hold of the tab it left ends with it
	}
	if was != agent {
		t.left(was)
		t.changedAgent(agent)
	}
	return was, cur.endpoint, nil
}

// tellUserLocked tells the app of tab that agent uses it ("" for none), with the runner the agent runs on, whose localhost its pages
// load: under mu.
func (t *Tabs) tellUserLocked(tab, agent string) {
	told := map[string]any{"tab": tab, "agent": orNil(agent)}
	if node := t.nodes[agent]; node != "" {
		told["node"] = node
	}
	t.tellTabLocked(tab, "webtab_user", told)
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

// Page is the tab agent uses, as the app last told it; ok is false when it uses none.
func (t *Tabs) Page(agent string) (tab Tab, ok bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	id := t.mineLocked(agent)
	if id == "" {
		return Tab{}, false
	}
	return t.tabs[id], true
}

// TabUse numbers agent's present use of a tab, another for each tab it is given, 0 for none.
func (t *Tabs) TabUse(agent string) uint64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.uses[t.mineLocked(agent)]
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
	node, relayed := t.runsOn(agent)
	if relayed {
		return nil, refusedState("the app's web tabs are not reached over the relay")
	}
	address, _ := p["url"].(string)
	if u, err := url.Parse(address); err != nil || u.Scheme != "http" && u.Scheme != "https" { // a web tab opens no other: the page says so
		address = blank
	}
	t.reopen(agent)
	if t.Hooks.Reopened != nil {
		t.Hooks.Reopened(agent) // a new page is the agent's to use again
	}
	old, endpoint, has := t.Mine(agent)
	t.mu.Lock()
	cur, here := t.tabs[old], t.hereLocked()
	host := t.hosts[cur.conn]
	if has && !cur.away && t.appDoorCanServe(cur.conn) && (here == nil || here == cur.conn) { // where the person is, or nobody has said where that is
		t.mu.Unlock()
		if address == blank || host == nil || !host.readies {
			return t.given(agent, old, endpoint)
		}
		return t.goTo(c, agent, node, old, address)
	}
	cands := t.candidatesLocked()
	switch {
	case len(cands) == 0:
		t.mu.Unlock()
		return nil, refusedState("no app serves web tabs")
	case t.opening[agent]:
		t.mu.Unlock()
		return nil, refusedState("a web tab is already being opened for you")
	}
	t.opening[agent] = true
	asker, phoneView := t.usedPhoneLocked(cands) // the page starts at the size of the phone the person used last
	var view *screenpipe.View
	if asker != nil {
		view = &phoneView
	}
	t.mu.Unlock()
	defer func() {
		t.mu.Lock()
		delete(t.opening, agent)
		t.mu.Unlock()
	}()
	var tab string
	for i, conn := range cands { // an app that does not answer in time is passed over; the last has the whole wait
		wait := t.answerWait()
		if i == len(cands)-1 {
			wait = t.wait()
		}
		if tab, err = t.ask(c, conn, agent, node, address, wait, view); err == nil || isDone(c) {
			break
		}
	}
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
			t.letGo(old, agent)
			t.tellPhone(asker, agent, tab)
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
		t.tellTab(tab, "webtab_close", map[string]any{"tab": tab})
	}
	return nil, err
}

// blank is the address of a tab's page before its agent goes anywhere.
const blank = "about:blank"

// goTo readies the page of agent's tab for address and answers its endpoint. The app makes the page anew when address loads in another
// session than the page's (a loopback address loads in that of node, the runner agent runs on, "" for this machine), else leaves it as
// it is, and tells the tab with the ask's id either way. No refusal sends the agent to its own browser while the tab is still its own.
func (t *Tabs) goTo(c *rpc.Conn, agent, node, tab, address string) (any, error) {
	if err := t.givable(agent, tab); err != nil {
		return nil, err
	}
	t.mu.Lock()
	if t.opening[agent] {
		t.mu.Unlock()
		return nil, rpc.Refused("your web tab is going to another address: try again", "input_holder", "")
	}
	cur := t.tabs[tab]
	t.opening[agent], t.nodes[agent] = true, node
	t.opens++
	id, got := fmt.Sprintf("o%d", t.opens), make(chan string, 1)
	t.waiting[id] = waiting{asked: cur.conn, agent: agent, got: got}
	ask := map[string]any{"open": id, "tab": tab, "url": address}
	if node != "" {
		ask["node"] = node
	}
	t.tellTabLocked(tab, "webtab_go", ask)
	t.mu.Unlock()
	defer func() {
		t.mu.Lock()
		delete(t.opening, agent)
		delete(t.waiting, id)
		t.mu.Unlock()
	}()
	deadline := time.After(t.wait())
	for told := false; ; {
		t.mu.Lock()
		ch, mine, shut, endpoint := t.changed, t.users[tab] == agent, t.shut[agent], t.tabs[tab].endpoint
		t.mu.Unlock()
		switch {
		case shut:
			return nil, errShut()
		case !mine:
			return nil, rpc.Refused("your web tab changed meanwhile: try again", "input_holder", "")
		}
		if err := t.givable(agent, tab); err != nil {
			return nil, err
		}
		if told {
			return t.answer(agent, tab, endpoint)
		}
		select {
		case <-got:
			told = true // whose the tab is, is looked at again
		case <-ch:
		case <-c.Done():
			return nil, refusedState("the call ended")
		case <-deadline:
			return nil, rpc.Refused(cur.Machine+", where your page is, did not ready it for that address in time: try again", ErrAwayGate, "")
		}
	}
}

// StoppedGate is the gate of the refusal an agent hears for a web tab its owner stopped it using.
const StoppedGate = screenpipe.StoppedGate

func (t *Tabs) stoppedErr(agent string) error {
	if t.Hooks.Stopped != nil && t.Hooks.Stopped(agent) {
		return rpc.Refused("the owner stopped your use of this tab: hl browser open <url> opens a new one", StoppedGate, "")
	}
	return nil
}

// Stop ends agent's use of its web tab at its owner's word: the tab stays open and becomes the person's. Unstop gives it back.
func (t *Tabs) Stop(agent string) {
	t.mu.Lock()
	tab := t.mineLocked(agent)
	if tab != "" {
		t.stopTab[agent] = tab
	}
	t.mu.Unlock()
	if tab != "" {
		_, _, _ = t.assign(tab, "", evenIfUsed)
	}
}

// Unstop gives agent the tab Stop took from it, when it is still there and nobody uses it.
func (t *Tabs) Unstop(agent string) {
	t.mu.Lock()
	tab := t.stopTab[agent]
	delete(t.stopTab, agent)
	_, there := t.tabs[tab]
	free := there && t.users[tab] == ""
	t.mu.Unlock()
	if free {
		_, _, _ = t.assign(tab, agent, unlessUsed)
	}
}

func errShut() error {
	return rpc.Refused("the person closed your web tab: hl browser open <url> opens a new one", ErrClosedGate, "")
}

func isDone(c *rpc.Conn) bool {
	select {
	case <-c.Done():
		return true
	default:
		return false
	}
}

// letGo closes the tab old an agent had before, when it was opened for it and nobody uses it now: its page went where the person is.
func (t *Tabs) letGo(old, agent string) {
	if old == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.byAgent[old] == agent && t.users[old] == "" {
		delete(t.byAgent, old)
		t.tellTabLocked(old, "webtab_close", map[string]any{"tab": old})
	}
}

// ask has the app on conn open a tab for agent at address, and waits up to wait for it to tell the tab: its id. node is the runner the
// agent runs on, whose localhost the page loads, "" for this machine.
func (t *Tabs) ask(c, conn *rpc.Conn, agent, node, address string, wait time.Duration, view *screenpipe.View) (string, error) {
	t.mu.Lock()
	t.opens++
	id := fmt.Sprintf("o%d", t.opens)
	got := make(chan string, 1)
	t.waiting[id] = waiting{asked: conn, agent: agent, got: got}
	ask := map[string]any{"open": id, "agent": agent, "url": address}
	if node != "" {
		ask["node"] = node
	}
	if view != nil {
		ask["view"] = map[string]any{"width": view.Width, "height": view.Height, "touch": view.Touch}
	}
	t.tellToLocked(conn, "webtab_open", ask)
	t.mu.Unlock()
	defer func() {
		t.mu.Lock()
		delete(t.waiting, id)
		var late string
		select {
		case late = <-got: // told just as the ask gave up: nobody will use it
		default:
		}
		t.mu.Unlock()
		if late != "" {
			t.tellTab(late, "webtab_close", map[string]any{"tab": late})
		}
	}()
	return t.opened(c, conn, got, wait)
}

// opened waits for the app on conn to tell the tab it opened for an ask: its id.
func (t *Tabs) opened(c, conn *rpc.Conn, got chan string, wait time.Duration) (string, error) {
	deadline := time.After(wait)
	for {
		t.mu.Lock()
		ch, served := t.changed, t.hosts[conn] != nil && t.appDoorCanServe(conn)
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
	if err == nil {
		err = t.stoppedErr(agent)
	}
	if err != nil {
		return nil, err
	}
	tab, _ := p["tab"].(string)
	if tab == "" {
		return nil, rpc.BadParam("tab is the web tab's id", "tab")
	}
	if _, relayed := t.runsOn(agent); relayed {
		return nil, refusedState("the app's web tabs are not reached over the relay")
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
	if err == nil {
		err = t.stoppedErr(agent)
	}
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
		return nil, errShut()
	}
	return map[string]any{"tab": nil, "endpoint": nil}, nil
}

func (t *Tabs) list(c *rpc.Conn, _ map[string]any) (any, error) {
	if t.seat(c) {
		return map[string]any{"served": false, "tabs": []any{}}, nil
	}
	agent, err := t.own(c)
	if err != nil {
		return nil, err
	}
	t.mu.Lock()
	served := len(t.hosts) > 0
	t.mu.Unlock()
	var mineFirst, rest []any
	for _, tab := range t.List() {
		t.mu.Lock()
		user, by := t.users[tab.ID], t.byAgent[tab.ID]
		t.mu.Unlock()
		row := map[string]any{"tab": tab.ID, "url": tab.URL, "title": tab.Title, "user": orNil(user), "opened_by": orNil(by),
			"machine": tab.Machine}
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
		t.tellTab(tab, "webtab_close", map[string]any{"tab": tab})
	}
}

// Gone lets go of a retired agent's tab, and of its name on the tabs opened for it. One opened for it closes, unless a person holds or
// watches its page: then it stays open, nobody's.
func (t *Tabs) Gone(agent string) {
	t.mu.Lock()
	delete(t.shut, agent)
	delete(t.stopTab, agent)
	delete(t.moved, agent)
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
	t.tellTabLocked(tab, "webtab_user", map[string]any{"tab": tab, "agent": nil})
	if shut {
		t.tellTabLocked(tab, "webtab_close", map[string]any{"tab": tab})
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
		t.tellTabLocked(id, "webtab_user", map[string]any{"tab": id, "agent": nil})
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
	t.tellTab(tab, "webtab_close", map[string]any{"tab": tab})
	return map[string]any{"accepted": true, "said": "closing the web tab"}, nil
}

func (t *Tabs) held(c *rpc.Conn, p map[string]any) (any, error) {
	if err := t.app(c); err != nil {
		return nil, err
	}
	tab, _ := p["tab"].(string)
	if tab == "" {
		return nil, rpc.BadParam("tab is the web tab's id", "tab")
	}
	if !t.ownTab(c, tab) {
		return map[string]any{"accepted": true, "said": "held"}, nil
	}
	name, _ := c.Caller.Info["name"].(string)
	t.mu.Lock()
	user, use := t.users[tab], t.uses[tab]
	if user != "" {
		t.taken[tab] = true
		delete(t.views, tab) // a hold from the app lays nothing out
	}
	t.mu.Unlock()
	if user != "" && t.Hooks.Hold != nil {
		// outside mu (the hub calls back into the tabs); it holds nothing if the user changed meanwhile, and left ends one made before
		t.Hooks.Hold(user, name, use)
	}
	return map[string]any{"accepted": true, "said": "held"}, nil
}

func (t *Tabs) cont(c *rpc.Conn, p map[string]any) (any, error) {
	if err := t.app(c); err != nil {
		return nil, err
	}
	tab, _ := p["tab"].(string)
	if tab == "" {
		return nil, rpc.BadParam("tab is the web tab's id", "tab")
	}
	if !t.ownTab(c, tab) {
		return map[string]any{"accepted": true, "said": "given back"}, nil
	}
	t.mu.Lock()
	user, cur, use := t.users[tab], t.tabs[tab], t.uses[tab]
	t.mu.Unlock()
	// The tab's marks are Holder's to clear, as the hub ends the hold: a newer pause made meanwhile keeps them.
	if user != "" && t.Hooks.Continue != nil {
		if err := t.Hooks.Continue(user, cur.endpoint, use); err != nil {
			return nil, refusedState("the password fields typed into could not be emptied; the page is still yours: try again")
		}
		t.noticesSent(c) // the end of the hold reaches the app before this reply does
	}
	return map[string]any{"accepted": true, "said": "given back"}, nil
}

// Look tells the app where the agent using a tab acts or looks: the act, and the target's box or nil for the whole page.
func (t *Tabs) Look(agent, kind string, box any) {
	if tab, _, ok := t.Mine(agent); ok {
		t.tellTab(tab, "webtab_look", map[string]any{"tab": tab, "act": kind, "box": box})
	}
}

// TabOn is the name of the machine the tab agent uses is on, "" for none.
func (t *Tabs) TabOn(agent string) string {
	tab, _, ok := t.Mine(agent)
	if !ok {
		return ""
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.tabs[tab].Machine
}

// Tab is the id of the tab agent uses, "" for none.
func (t *Tabs) Tab(agent string) string {
	tab, _, _ := t.Mine(agent)
	return tab
}
