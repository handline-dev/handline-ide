package termchan

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/internal/inputhold"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/drops"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/requestref"
)

// terminal.attach, detach, history, resize and input; input.take, release and ask. They serve the IDE and the web UI, which no longer read terminals themselves; no hl command serves them.
//
// attach replies with the snapshot (the frame and one page of history) and then, once that reply is sent, the connection is pushed
// frame, resize, marker and holder notices until it detaches or hangs up. Many connections watch one terminal with one poller, which
// stops with the last of them. Who may resize is in hold.go; where the host cannot resize it says so (gate unsupported). A terminal account.login opened belongs to no agent: the owner can watch it, it has no holder, and is not resized.

const (
	DefaultHistory = 100
	MaxHistory     = 2000
)

// Env is what the terminal methods share.
type Env struct {
	runStart sync.Mutex // StartRun's, so a block's rows are read and written by one start at a time
	DB       *sql.DB
	Home     string
	Backend  func() term.Backend
	Now      func() time.Time

	Hub   *Hub
	Bytes *BytesHub
	// Holds is who holds each terminal's input; nil serves no input, no resize and no holder but the daemon.
	Holds *inputhold.Store
	// Relay reaches a runner's terminal (a <node>:<handle> handle) in the bytes format; nil: there are no runners.
	Relay Relay
	// RunnerTerminals lists the handles the runner's host confirmed over its link.
	RunnerTerminals func(node string) ([]string, error)
	// Missing is what tools.install may run, read at the call: each fix by its tool (reads.Env.Installable); nil serves no tools.install.
	Missing func() map[string]string
	// Drops is this machine's drops folder; nil takes no dropped file.
	Drops *drops.Store

	mu    sync.Mutex
	link  *ControlLink
	login map[string]bool // handles of the terminals account.login opened
	// restore is the size a terminal had before a holder resized it, given back when the holder leaves; unheld is the size before the
	// viewers' first resize while nobody held it, given back when the last attach goes and nobody holds it.
	restore, unheld map[string][2]int
	conns           map[*rpc.Conn]*attaches
}

// New is the terminal channel over db, reading the terminals of backend().
func New(db *sql.DB, home string, backend func() term.Backend) *Env {
	e := &Env{DB: db, Home: home, Backend: backend, Drops: drops.New(protected.RootFor(home)), login: map[string]bool{}, restore: map[string][2]int{}, unheld: map[string][2]int{}, conns: map[*rpc.Conn]*attaches{}, Bytes: NewBytesHub()}
	e.Hub = NewHub(e.host)
	return e
}

func (e *Env) host() Host { return Host{e.Backend()} }

func (e *Env) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

func (e *Env) controlLink() *ControlLink {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.link == nil {
		argv := []string{"tmux", "-C"}
		if s, ok := e.Backend().(term.ControlSpawner); ok && s.ControlCommand() != nil {
			argv = s.ControlCommand()
		}
		e.link = NewControlLink(SpawnCommand(argv), true)
	}
	return e.link
}

// Register adds the terminal methods.
func Register(s *rpc.Server, e *Env) {
	s.DeclareCapabilities(capabilities)
	s.Register("terminal.attach", rpc.Method{Verbatim: true, Handler: e.attach})
	s.Register("terminal.detach", rpc.Method{Handler: e.detach})
	s.Register("terminal.history", rpc.Method{Verbatim: true, Handler: e.history})
	s.Register("terminal.open", rpc.Method{Session: true, Handler: e.open})
	s.Register("shell.open", rpc.Method{Handler: e.shellOpen})
	s.Register("shell.close", rpc.Method{Handler: e.shellClose})
	if e.Missing != nil {
		s.Register("tools.install", rpc.Method{Handler: e.toolsInstall})
	}
	if e.Holds != nil {
		s.Register("terminal.input", rpc.Method{Handler: e.input})
		s.Register("terminal.resize", rpc.Method{Handler: e.resize})
	}
}

// capabilities is the formats the terminal channel serves, in all and by host (x-terminal-bytes).
func capabilities() map[string]any {
	return map[string]any{
		"terminal_format": []any{"text", "bytes", "styled"},
		"terminal_hosts":  map[string]any{"tmux": []any{"text", "bytes", "styled"}},
	}
}

func notFound(msg, what, name string) error {
	err := rpc.NotFoundError(msg)
	err.Data = map[string]any{"what": what, "name": name}
	return err
}

func intParam(params map[string]any, key string, lo, hi int64) (int, error) {
	v, ok := rpc.AsInt(params[key])
	if !ok || v < lo || v > hi {
		return 0, rpc.BadParam(fmt.Sprintf("%s is an integer from %d to %d", key, lo, hi), key)
	}
	return int(v), nil
}

func formatParam(params map[string]any) (string, error) {
	v, present := params["format"]
	if !present {
		return "text", nil
	}
	if f, _ := v.(string); f == "text" || f == "bytes" || f == "styled" {
		return f, nil
	}
	return "", rpc.BadParam("format is text, bytes or styled", "format")
}

// serves refuses a format the host of handle cannot give; a runner's is tmux, which gives them all.
func (e *Env) serves(handle, format string) error {
	if _, _, ok := e.onRunner(handle); ok {
		return nil
	}
	h := e.host()
	switch {
	case format == "bytes" && !h.ServesBytes():
		return rpc.Refused(fmt.Sprintf("the terminal host (%s) does not serve the bytes format: ask for text", h.Backend.Name()), "unsupported", "")
	case format == "styled" && !h.ServesStyled():
		return rpc.Refused(fmt.Sprintf("the terminal host (%s) does not serve the styled format: ask for text", h.Backend.Name()), "unsupported", "")
	}
	return nil
}

func (e *Env) terminalOf(agent string) (string, error) {
	var t sql.NullString
	err := e.DB.QueryRow("SELECT terminal FROM agent_state WHERE agent = ?", agent).Scan(&t)
	if err != nil && err != sql.ErrNoRows {
		return "", err
	}
	return t.String, nil
}

func (e *Env) handleOf(params map[string]any) (handle, agent string, err error) {
	return e.resolveHandle(params, func(handle string) error {
		if e.Backend().ListTerminals()[handle] {
			return nil
		}
		return notFound("no terminal "+handle, "terminal", handle)
	})
}

// resolveHandle resolves an agent or terminal, checking the host for a handle no agent has.
func (e *Env) resolveHandle(params map[string]any, check func(string) error) (handle, agent string, err error) {
	a, hasAgent := params["agent"]
	t, hasTerminal := params["terminal"]
	if a == nil {
		hasAgent = false
	}
	if t == nil {
		hasTerminal = false
	}
	if hasAgent == hasTerminal {
		return "", "", rpc.BadParam("give agent or terminal, not both", "agent")
	}
	if hasAgent {
		name, _ := a.(string)
		if name == "" {
			return "", "", rpc.BadParam("agent is a name", "agent")
		}
		if !has(paths.ListAgents(e.Home), name) {
			return "", "", notFound("no such agent: "+name, "agent", name)
		}
		h, err := e.terminalOf(name)
		if err != nil {
			return "", "", err
		}
		if h == "" {
			return "", "", notFound(addr.Ref(name)+" has no terminal", "terminal", name)
		}
		return h, name, nil
	}
	handle, _ = t.(string)
	if handle == "" {
		return "", "", rpc.BadParam("terminal is a handle", "terminal")
	}
	for _, name := range paths.ListAgents(e.Home) {
		if h, err := e.terminalOf(name); err != nil {
			return "", "", err
		} else if h == handle {
			return handle, name, nil
		}
	}
	e.mu.Lock()
	login := e.login[handle]
	e.mu.Unlock()
	// A pane no agent has (a login terminal, or one left behind after its agent moved on) can be watched, by the owner (watchRefusal),
	// while the host lists it; with no agent there is no input holder, so nothing can be typed into it.
	if !login {
		if err := check(handle); err != nil {
			return "", "", err
		}
	}
	return handle, "", nil
}

func (e *Env) checkAttachHandle(handle string) error {
	node, pane, remote := term.OnRunner(handle)
	if !remote {
		return e.checkLocalAttachHandle(handle)
	}
	// a run its device's removal ended has no host to ask: the tab keeps what it last heard
	last, err := lastRun(e.DB, handle)
	if err != nil {
		return err
	}
	if last != nil && last.RemovedDevice != nil {
		return notFound("no terminal "+handle, "terminal", handle)
	}
	if e.RunnerTerminals == nil {
		return rpc.Refused("the terminal host could not be reached", "state", "")
	}
	handles, err := e.RunnerTerminals(node)
	if err != nil {
		return rpc.Refused("the terminal host could not be reached", "state", "")
	}
	if has(handles, pane) {
		return nil
	}
	return notFound("no terminal "+handle, "terminal", handle)
}

func (e *Env) checkLocalAttachHandle(handle string) error {
	local := (&term.Term{Backend: e.Backend()}).LocalTerminals()
	if local == nil {
		return rpc.Refused("the terminal host could not be reached", "state", "")
	}
	if local[handle] {
		return nil
	}
	return notFound("no terminal "+handle, "terminal", handle)
}

// watchRefusal is why the caller of c may not watch terminal handle of agent ("" for none), nil when it may: an agent's terminal is its
// owner's (requestref.SessionRefusal), and one no agent has (a shell, a command window, a pane left behind) is the owner's, who alone
// opens one.
func (e *Env) watchRefusal(c *rpc.Conn, handle, agent string) error {
	if agent != "" {
		return requestref.SessionRefusal(e.DB, requestref.Viewer(c), agent)
	}
	if !c.Caller.Allows("owner") {
		return rpc.Refused("terminal "+handle+" is no agent's, which only the owner watches", "role", "")
	}
	return nil
}

// viewSeat is params with its agent turned into the seat of it the caller of c watches (requestref.ViewSeat): a person's own seat of
// another person's agent, which has no terminal while they have no seat of it yet.
func (e *Env) viewSeat(c *rpc.Conn, params map[string]any) (map[string]any, error) {
	agent, _ := params["agent"].(string)
	if agent == "" || params["terminal"] != nil { // handleOf refuses both
		return params, nil
	}
	seat, err := requestref.ViewSeat(e.DB, requestref.Viewer(c), agent)
	if err != nil {
		return nil, err
	}
	if seat == "" {
		return nil, notFound(addr.Ref(agent)+" has no terminal", "terminal", agent)
	}
	out := make(map[string]any, len(params))
	for k, v := range params {
		out[k] = v
	}
	out["agent"] = seat
	return out, nil
}

func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// attaches is what one connection watches: one attach a terminal and format, so a second attach replaces the first (its client
// leaves the channel at once, and is sent nothing after this reply). The other format is independent, and closing the connection ends
// them all.
type attaches struct {
	mu sync.Mutex
	m  map[[2]string]func()
}

// attached is whether c watches handle in any format.
func (e *Env) attached(c *rpc.Conn, handle string) bool {
	e.mu.Lock()
	a := e.conns[c]
	e.mu.Unlock()
	if a == nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for k := range a.m {
		if k[0] == handle {
			return true
		}
	}
	return false
}

func (e *Env) hold(c *rpc.Conn, handle, format string, leave func()) {
	e.mu.Lock()
	a := e.conns[c]
	if a == nil {
		a = &attaches{m: map[[2]string]func(){}}
		e.conns[c] = a
		c.OnClose(func() {
			e.mu.Lock()
			delete(e.conns, c)
			e.mu.Unlock()
			a.mu.Lock()
			all := a.m
			a.m = map[[2]string]func(){}
			a.mu.Unlock()
			for _, f := range all {
				f()
			}
		})
	}
	e.mu.Unlock()
	a.mu.Lock()
	old := a.m[[2]string{handle, format}]
	a.m[[2]string{handle, format}] = func() { leave(); e.lastLeft(handle) }
	a.mu.Unlock()
	if old != nil {
		old()
	}
}

func sender(c *rpc.Conn) func(map[string]any) bool {
	return func(m map[string]any) bool {
		b, err := json.Marshal(m)
		return err == nil && c.SendRaw(b)
	}
}

func (e *Env) holders(agent string) ([]map[string]any, error) {
	if agent == "" {
		return []map[string]any{}, nil
	}
	if e.Holds == nil {
		return []map[string]any{daemonHolder()}, nil
	}
	return e.Holds.View(agent)
}

func daemonHolder() map[string]any {
	return map[string]any{"kind": "daemon", "name": "daemon", "since": nil}
}

func (e *Env) attach(c *rpc.Conn, params map[string]any) (any, error) {
	history := DefaultHistory
	if _, ok := params["history"]; ok {
		var err error
		if history, err = intParam(params, "history", 0, MaxHistory); err != nil {
			return nil, err
		}
	}
	format, err := formatParam(params)
	if err != nil {
		return nil, err
	}
	params, err = e.viewSeat(c, params)
	if err != nil {
		return nil, err
	}
	handle, agent, err := e.resolveHandle(params, e.checkAttachHandle)
	if err != nil {
		return nil, err
	}
	if err := e.watchRefusal(c, handle, agent); err != nil {
		return nil, err
	}
	holders, err := e.holders(agent)
	if err != nil {
		return nil, err
	}
	if format == "bytes" {
		return e.attachBytes(c, handle, history, holders)
	}
	if format == "styled" {
		if err := e.serves(handle, "styled"); err != nil {
			return nil, err
		}
	}
	client := NewClient(sender(c), c.HangUp)
	ch := e.Hub.Attach(handle, client, format)
	c.AfterReply(func() { ch.Begin(client) })
	e.hold(c, handle, format, func() { ch.Detach(client) })
	if len(holders) == 0 {
		holders = []map[string]any{daemonHolder()}
	}
	return ch.Snapshot(history, holders), nil
}

func (e *Env) attachBytes(c *rpc.Conn, handle string, history int, holders []map[string]any) (any, error) {
	if err := e.serves(handle, "bytes"); err != nil {
		return nil, err
	}
	client := NewBytesClient(sender(c), c.HangUp)
	var ch *BytesChannel
	var out map[string]any
	if node, pane, ok := e.onRunner(handle); ok {
		ch = e.Bytes.relayChannel(handle, e.Relay, node, pane)
		reply, err := ch.attachRelayed(client, history)
		if err != nil {
			return nil, rpc.Refused("the terminal on "+node+" could not be attached: "+err.Error(), "state", "")
		}
		out = reply
	} else {
		link := e.controlLink()
		if !link.Start() {
			return nil, rpc.Refused("the terminal host could not be reached", "state", "")
		}
		ch = e.Bytes.Channel(handle, link)
		snap := ch.Attach(client, history)
		if snap == nil {
			return nil, rpc.Refused("the terminal's screen could not be read", "state", "")
		}
		out = snap.encode()
		out["history"] = snap.history()
	}
	// read once the client is owed the stream: a run that starts or ends from here on is a run notice too
	run, err := e.runOf(handle)
	if err != nil {
		ch.Detach(client)
		return nil, err
	}
	c.AfterReply(func() { ch.Begin(client) })
	e.hold(c, handle, "bytes", func() { ch.Detach(client) })
	out["run"] = run
	holder := daemonHolder()
	if len(holders) > 0 {
		holder = holders[0]
	}
	out["terminal"], out["format"], out["seq"] = handle, "bytes", client.Seq
	out["holder"], out["holders"] = holder, holders
	return out, nil
}

// onRunner is the runner and its own handle when handle is a runner's terminal and this daemon has runners.
func (e *Env) onRunner(handle string) (node, pane string, ok bool) {
	if e.Relay == nil {
		return "", "", false
	}
	return term.OnRunner(handle)
}

// open is where an agent's terminal is and how a person on this machine attaches to it, for the one button that opens it when the agent
// needs them. It types nothing and answers nothing. An agent with no terminal is not_found (terminal).
func (e *Env) open(c *rpc.Conn, params map[string]any) (any, error) {
	if name, _ := params["agent"].(string); name == "" {
		return nil, rpc.BadParam("agent is a name", "agent")
	}
	handle, agent, err := e.handleOf(map[string]any{"agent": params["agent"]})
	if err != nil {
		return nil, err
	}
	// A closed agent keeps the handle of the terminal it had, and a terminal the host no longer lists is gone: neither is somewhere to go.
	var closed sql.NullInt64
	if err := e.DB.QueryRow("SELECT closed_at FROM agent_state WHERE agent = ?", agent).Scan(&closed); err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	b := e.Backend()
	if live := b.ListTerminals(); (closed.Valid && closed.Int64 != 0) || (live != nil && !live[handle]) {
		return nil, notFound(addr.Ref(agent)+" has no terminal open", "terminal", agent)
	}
	var attach any
	focused := false
	if _, _, remote := term.OnRunner(handle); !remote { // a runner's terminal is attached in the app, through this daemon
		if a, ok := b.(term.Attacher); ok && a.AttachCommand() != nil {
			attach = map[string]any{"argv": a.AttachCommand()}
		}
		if f, ok := b.(term.Focuser); ok {
			focused = f.Focus(handle)
		}
	}
	return map[string]any{"agent": agent, "terminal": handle, "host": b.Name(), "attach": attach, "focused": focused, "local": c.Remote == ""}, nil
}

func (e *Env) detach(c *rpc.Conn, params map[string]any) (any, error) {
	handle, _ := params["terminal"].(string)
	if handle == "" {
		return nil, rpc.BadParam("terminal is a handle", "terminal")
	}
	format := ""
	if v, ok := params["format"]; ok && v != nil {
		if format, _ = v.(string); format != "text" && format != "bytes" && format != "styled" {
			return nil, rpc.BadParam("format is text, bytes or styled", "format")
		}
	}
	if _, _, err := e.handleOf(map[string]any{"terminal": handle}); err != nil { // not_found for a handle that does not exist; nothing to end is not an error
		return nil, err
	}
	e.mu.Lock()
	a := e.conns[c]
	e.mu.Unlock()
	if a != nil {
		a.mu.Lock()
		var leave []func()
		for k, f := range a.m {
			if k[0] == handle && (format == "" || format == k[1]) {
				leave = append(leave, f)
				delete(a.m, k)
			}
		}
		a.mu.Unlock()
		for _, f := range leave {
			f()
		}
	}
	return map[string]any{}, nil
}

func (e *Env) history(c *rpc.Conn, params map[string]any) (any, error) {
	before, err := intParam(params, "before", 0, 1<<40)
	if err != nil {
		return nil, err
	}
	limit, err := intParam(params, "limit", 1, MaxHistory)
	if err != nil {
		return nil, err
	}
	format, err := formatParam(params)
	if err != nil {
		return nil, err
	}
	handle, agent, err := e.handleOf(map[string]any{"terminal": params["terminal"]})
	if err != nil {
		return nil, err
	}
	if err := e.watchRefusal(c, handle, agent); err != nil {
		return nil, err
	}
	if format == "bytes" {
		if err := e.serves(handle, "bytes"); err != nil {
			return nil, err
		}
		if node, pane, ok := e.onRunner(handle); ok {
			page, err := e.Relay.Call(node, "runner.history", map[string]any{"handle": pane, "before": before, "limit": limit})
			if err != nil {
				return nil, rpc.Refused("the scrollback on "+node+" could not be read: "+err.Error(), "state", "")
			}
			return page, nil
		}
		link := e.controlLink()
		if !link.Start() {
			return nil, rpc.Refused("the terminal host could not be reached", "state", "")
		}
		page := HistoryPage(link, handle, before, limit)
		if page == nil {
			return nil, rpc.Refused("the terminal's scrollback could not be read", "state", "")
		}
		return page, nil
	}
	if format == "styled" {
		if err := e.serves(handle, "styled"); err != nil {
			return nil, err
		}
	}
	if ch := e.Hub.OpenFor(handle, format); ch != nil { // scrollback is kept while someone watches: none for a terminal nobody does
		return ch.HistoryPage(before, limit), nil
	}
	return map[string]any{"first": 0, "lines": []any{}, "more": false}, nil
}

// Marker tells whoever watches agent's terminal that the daemon typed (daemon_typed) or a control call happened (control).
func (e *Env) Marker(agent, kind string, actor map[string]any, text string) {
	handle, err := e.terminalOf(agent)
	if err != nil || handle == "" {
		return
	}
	at := time.Unix(e.now().Unix(), 0).UTC().Format("2006-01-02T15:04:05Z")
	for _, ch := range e.Hub.OpenAll(handle) {
		p := map[string]any{"at": at, "kind": kind, "actor": actor, "format": ch.Fmt}
		if text != "" {
			p["text"] = text
		}
		ch.Notify("marker", p)
	}
	p := map[string]any{"at": at, "kind": kind, "actor": actor}
	if text != "" {
		p["text"] = text
	}
	e.Bytes.Notify(handle, "marker", p)
}
