package rpc

import (
	"bytes"
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/user"
	"runtime/debug"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/authority"
)

const (
	Protocol     = 1
	MinClient    = 1
	MaxLineBytes = 1 << 20
	// A message that has started must finish within RecvTimeout; a connection past its hello may wait
	// between calls up to IdleTimeout. Before hello it gets the short limit.
	RecvTimeout = 30 * time.Second
	IdleTimeout = time.Hour
)

// FitsMessage says whether params, sent as a call's or a notice's params, leave the message under MaxLineBytes. A longer message is
// not read by the other end, which closes the whole connection with it (websocket close 1009) and so every call that shared it; a
// sender of a payload it does not bound checks first and sends less.
func FitsMessage(params any) bool {
	b, err := json.Marshal(params)
	return err == nil && len(b) <= MaxLineBytes-messageMargin
}

// messageMargin is what the message around the params takes.
const messageMargin = 64 << 10

// Transport carries whole messages: a line on the local socket, a text frame on the network listener.
// ReadMessage returns the next one, or io.EOF at a clean end. A message past MaxLineBytes is a *Error.
type Transport interface {
	ReadMessage(timeout time.Duration) ([]byte, error)
	WriteMessage([]byte) error
	// Pending says whether bytes of a message already wait, so the long idle limit applies only between messages.
	Pending() bool
}

// Method is one entry of the method table. Role is the lowest role that may call it.
type Method struct {
	Role string
	// Callers, when set, is the only roles that may call it, whatever Role admits: a contract method's come from the spec (Register).
	Callers []string
	Handler func(c *Conn, params map[string]any) (any, error)
	// Waits marks a method that may hold its call for a long time: it runs beside the connection's other calls
	// and stops when the client hangs up (Conn.Done).
	Waits bool
	// Cancelable lets a link cancel a waiting call by its request ID.
	Cancelable bool
	// Read marks a method that only reads and keeps nothing on the connection: it runs beside the connection's other calls, up to
	// ReadsBeside at once, so a slow read does not hold up the calls sent after it.
	Read bool
	// Write marks a method that changes something: it takes a request_id and runs once per id (runWrite). Role and Write of a
	// contract method come from the spec (Register).
	// OwnEvent says it writes its own event, or none, so the generic rpc_write one is not added.
	Write, OwnEvent bool
	// Verbatim marks a method whose reply is content (a file, a terminal, a launch's argv): hl gets it as it is, not written out for
	// its reader (writeOut).
	Verbatim bool
	// Unkept marks a write whose reply is never kept for a retry: one that holds a secret given once (a pairing code, a device
	// token), or one too frequent to keep (doc.push, a keystroke). The retry runs again and is judged on its own.
	Unkept bool
	// Refresh, if set, rewrites a kept reply before a retry gets it: the reply for what the write is now, not frozen at its first answer.
	// An error is the retry's answer instead.
	Refresh func(c *Conn, reply map[string]any) error
	// Fresh, if set, adds to a write's reply what must never be kept (a link that carries a secret): it runs once the reply is kept,
	// and again on each retry after Refresh. An error is the answer, and a retry runs it again.
	Fresh func(c *Conn, reply map[string]any) error
	// Session marks a method that acts in its agent param's session: Server.SessionGate turns the param into the seat of the agent whose
	// session the caller works with.
	Session bool
}

// askedAgent keeps a Session method's agent param as the caller sent it, before it became the seat.
const askedAgent = "\x00asked_agent"

// AskedAgent is the agent a Session method's caller named: what its replies and notices call the seat it acts on, so a caller who knows
// the agent by its own key finds them under that key.
func AskedAgent(params map[string]any) string {
	if a, ok := params[askedAgent].(string); ok {
		return a
	}
	a, _ := params["agent"].(string)
	return a
}

// Server holds what every connection shares.
type Server struct {
	BringFinish func(context.Context, string, string, string, int64, int64, string) (string, error)
	Auth        authority.Authority
	Sha         string // the build's git sha, reported in hello
	Exe         string // the executable this process runs, reported in hello and daemon.status
	Schema      int
	Transport   string // "local" or "network"
	Log         func(format string, args ...any)
	DB          *sql.DB // the database the write methods keep their replies in
	Net         NetGate // the paired devices of a network server; nil on the local one
	// Founder is the person the founder key acts as, kept where no agent writes; nil is the first person.
	Founder func() string
	// Event, when set, keeps an event (its payload JSON) where the data layer keeps them: a write's generic one and each use of the
	// founder key. With none, no event is kept.
	Event func(ts int64, agent, kind, payload string) error
	// Note, when set on the local server, records what a hello's note says: a command's verb and the programs above it.
	Note func(agent, kind string, argv []string, chain string)
	// Names, when set, is the database who words resolve in (addr.Resolve): the home's. With none, they reach the handler as sent.
	Names *sql.DB
	// Fallback, when set, answers a method the server does not serve, after hello: a runner's forwarding, whose calls the master checks.
	Fallback func(c *Conn, name string, params map[string]any) (any, error)
	// Gate, when set, lets each write in or refuses it (a master handing over to another takes no writes), and counts those running.
	Gate *WriteGate
	// Tally, when set, counts each call this server answers.
	Tally *Tally
	// RecvLimit is how long a read waits before hello, or in the middle of a message; zero is RecvTimeout. Tests shrink it.
	RecvLimit time.Duration
	// SameNetworkOnly, when set, names the methods a connection through the relay is refused (live screens): only text crosses it.
	SameNetworkOnly func(method string) bool
	// SessionGate, when set, is the seat of agent whose session caller (its actor key) acts in, or why it may not: a Session method's
	// agent param becomes that seat.
	SessionGate func(caller, agent string) (string, error)
	// Ask keeps an agent's call of a method with x-asks for the owner to decide (why is the reason the agent gave, "" for none), params without request_id, and answers the agent
	// (the reply is {accepted: false, proposal, said}). nil refuses such a call as any call below the method's role.
	Ask          func(c *Conn, method, label, why string, params map[string]any) (any, error)
	askChecks    map[string]func(*Conn, map[string]any) error
	capabilities []func() map[string]any
	methods      map[string]Method
	order        []string
	founder      string
}

// baseCapabilities is what hello reports under capabilities before any feature adds its own: one entry per line, in alphabetical order,
// so a port that adds one merges with the others instead of conflicting on a shared line.
func baseCapabilities() map[string]any {
	return map[string]any{
		"terminal_format": []any{},
	}
}

// DeclareCapabilities adds to what hello reports under capabilities: the feature that owns a capability declares it from its own Register
// (the terminal formats). A later declaration of the same name replaces the earlier one.
func (s *Server) DeclareCapabilities(fn func() map[string]any) {
	s.capabilities = append(s.capabilities, fn)
}

func NewServer(auth authority.Authority, sha string, schema int, transport string, log func(string, ...any)) *Server {
	s := &Server{Auth: auth, Sha: sha, Schema: schema, Transport: transport, Log: log, methods: map[string]Method{}}
	s.Exe, _ = os.Executable()
	if u, err := user.Current(); err == nil {
		s.founder = u.Username
	}
	s.Register("hello", Method{Handler: hello})
	s.Register("whoami", Method{Handler: whoami})
	return s
}

// SpecMethod is one method as contract/spec defines it (methods_gen.go). Callers is its x-callers: the only roles dispatch lets call it.
type SpecMethod struct {
	Name, Role string
	Write      bool
	Since      int
	Callers    []string
	Params     []SpecParam
	Result     string // the spec's schema of the result; "" when the spec writes it inline
	// Asks is the spec's x-asks: the label template of a write an agent's role may not make, which Server.Ask keeps for the owner.
	Asks string
}

// SpecParam is one param: Type is the Go value a handler gets for it (numbers as json.Number), any for a union. Who is a param that
// names a who, which Server.Who resolves before the handler runs.
type SpecParam struct {
	Name, Type string
	Required   bool
	Who        bool
}

var specByName = func() map[string]SpecMethod {
	out := make(map[string]SpecMethod, len(specMethods))
	for _, m := range specMethods {
		out[m.Name] = m
	}
	return out
}()

// Spec is the contract's entry for a method.
func Spec(name string) (SpecMethod, bool) { m, ok := specByName[name]; return m, ok }

// HasAskKey reports whether the method declares an ask key and the caller supplied one.
func HasAskKey(name string, params map[string]any) bool {
	key, _ := params["ask"].(string)
	if key == "" {
		return false
	}
	for _, param := range specByName[name].Params {
		if param.Name == "ask" && param.Type == "string" {
			return true
		}
	}
	return false
}

// Register adds a method by name: a method of the contract takes its Role, Callers and Write from it, so a registration gives the handler and
// the flags the spec does not hold. A Role or Write that disagrees with the spec panics. A name the spec lacks keeps the Role it gives
// (a test's method), and must give one; the conformance run fails a daemon that serves one.
func (s *Server) Register(name string, m Method) {
	if sp, ok := Spec(name); ok {
		if (m.Role != "" && m.Role != sp.Role) || (m.Write && !sp.Write) || (sp.Write && m.Read) {
			panic(fmt.Sprintf("rpc: %s is registered as role %q write %v read %v; contract/spec says role %q write %v", name, m.Role, m.Write, m.Read, sp.Role, sp.Write))
		}
		m.Role, m.Callers, m.Write = sp.Role, sp.Callers, sp.Write
	} else if m.Role == "" {
		panic("rpc: " + name + " is in no contract/spec and gives no Role, so anyone could call it")
	}
	if _, dup := s.methods[name]; !dup {
		s.order = append(s.order, name)
	}
	s.methods[name] = m
}

// Wrap replaces a registered method's handler with wrap's; a name not registered is left alone.
func (s *Server) Wrap(name string, wrap func(next func(*Conn, map[string]any) (any, error)) func(*Conn, map[string]any) (any, error)) {
	if m, ok := s.methods[name]; ok {
		m.Handler = wrap(m.Handler)
		s.methods[name] = m
	}
}

// Conn is one connection's state.
type Conn struct {
	srv       *Server
	tr        Transport
	Pid       int
	Caller    Caller
	saidHello atomic.Bool // set by hello on the worker, read by the reader to pick its wait
	// ended is closed when a request ends the connection: the reader stops. queued is the requests waiting for or in the worker.
	ended      chan struct{}
	endOnce    sync.Once
	queued     atomic.Int32
	running    atomic.Int32 // calls running beside the loop (Waits, Read): the client waits on them while it sends nothing
	buildNoted bool         // a client_build that differs from Sha has been logged on this connection
	// helloClient and helloKey are what the last hello said: its client name, and whether it carried the founder key, another key or none
	// (or came as a device). refusalNoted is the methods whose refusal was logged on this connection, once each.
	helloClient, helloKey string
	// cwd is the directory the last hello was sent from: where a person's agent names resolve (addr.Of).
	cwd          string
	refusalNoted map[string]bool
	// Remote is the peer's host on the network listener, "" elsewhere; Door is the IP of the listener's door it came through.
	Remote, Door string
	// PeerKey is the public key (base64url) the device at the other end of a relay connection proved in its handshake; "" elsewhere.
	PeerKey        string
	closeFn        func()
	deviceRevoked  atomic.Bool
	device         string // the paired device this connection hello'd with
	deviceName     string
	release        func()
	wmu            sync.Mutex
	done           <-chan struct{} // closed when the client is gone
	relayReadUntil atomic.Int64    // an authorized pre-hello relay exchange's deadline, unix nanoseconds
	callContext    context.Context
	cancelCalls    sync.Map // ID to context.CancelFunc, only for opted-in waiting calls
	forwarding     atomic.Int64
	waiting        sync.WaitGroup
	reads          chan struct{} // a slot per read running beside the loop
	// afterReply runs once the reply of the call in hand is sent, unsent when it could not be; onClose when the connection ends.
	afterReply, unsent, onClose []func()
	endWhy                      atomic.Value // the string the reading ended with (EndWhy)
	// callName and callRID name the write in hand while its handler runs (see Effect); calls on a plain connection run one at a time,
	// so if that ever changes they move into the call.
	callName, callRID string
	calls             outCalls                                   // the calls this end makes to the client (Call)
	notice            func(method string, params map[string]any) // the client's notifications, when they are not calls (OnNotice)
	root              *Conn                                      // the connection a call that runs beside the loop came on; nil on that connection itself
	pinging           sync.Once                                  // KeepAlive started
}

// OnNotice takes every notification the client sends from here on, on the connection's loop, in order with the answers to its Calls:
// a runner's link, whose notifications are its own. Set it from a call on the loop (hello).
func (c *Conn) OnNotice(f func(method string, params map[string]any)) { c.Root().notice = f }

// Root is the connection this call came on: c itself, or the one whose loop a call running beside it (Waits, Read) was read from.
func (c *Conn) Root() *Conn {
	if c.root != nil {
		return c.root
	}
	return c
}

// HelloClient is the client the connection's hello named.
func (c *Conn) HelloClient() string { return c.helloClient }

// RelayDoor is the Door of a connection that came through the relay (ServeNet): another device's stream, end to end encrypted.
const RelayDoor = "relay"

// DirectDoor is the Door of a connection that came on a direct path found through the relay (docs/relay.md, The direct path): it counts
// as one on the same network.
const DirectDoor = "direct"

// SameNetworkOnly is the refusal of what does not cross the relay.
const SameNetworkOnly = "same network only"

// NetGate is what a network server knows of paired devices: a call from a connection that no device token
// opened is refused before any method runs.
type NetGate interface {
	// Know says whether token is a paired device's; err is that the devices could not be read, which says nothing of the token.
	Know(token string) (bool, error)
	// Login binds a connection to the device token belongs to; client is what its hello named, kept on the device. closeConn is what
	// revoking the device calls; release unbinds it when the connection ends. err is that the devices could not be read.
	Login(token, client string, closeConn func()) (id, name, person string, release func(), ok bool, err error)
	// Live says whether the device still has its token.
	Live(id string) bool
	// Owner says whether person's owner role is proved where no agent can write it; a role the database says is not proof.
	Owner(person string) bool
}

// DeviceBound is a transport told the paired device a network connection's hello logged in as.
type DeviceBound interface{ BindDevice(id string) }

// Server is the server this connection belongs to.
func (c *Conn) Server() *Server { return c.srv }

// SendRaw writes one whole message, as the stream's notices are; false when the client is gone.
func (c *Conn) SendRaw(b []byte) bool {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	return c.tr.WriteMessage(b) == nil
}

// HangUp closes the connection from the daemon's side.
func (c *Conn) HangUp() {
	if cl, ok := c.tr.(interface{ Close() error }); ok {
		cl.Close()
	}
}

// OnClose runs f when the connection ends. Call it from a method's handler.
func (c *Conn) OnClose(f func()) { c.onClose = append(c.onClose, f) }

// AfterReply runs f once the reply to the call being handled is sent (not when it could not be): for what must not reach the client first.
// Not for a method that Waits.
func (c *Conn) AfterReply(f func()) { c.afterReply = append(c.afterReply, f) }

// IfUnsent runs f when the reply to the call being handled could not be sent, the client gone: for a call that changed what this end
// must still follow up without it.
func (c *Conn) IfUnsent(f func()) { c.unsent = append(c.unsent, f) }

// KeepAlive pings the client and hangs up once it has answered nothing for dead, once per connection: on a transport that cannot ping
// (the local socket) it does nothing.
func (c *Conn) KeepAlive(dead time.Duration) {
	root := c.Root()
	k, ok := root.tr.(interface {
		KeepAlive(dead time.Duration, done <-chan struct{})
	})
	if ok {
		root.pinging.Do(func() { go k.KeepAlive(dead, root.done) })
	}
}

// EndWhy is what ended the connection's reading (the client's hang-up, a message too long, a timeout), once it has ended; "" when it did
// not end that way.
func (c *Conn) EndWhy() string {
	why, _ := c.endWhy.Load().(string)
	return why
}

// Done is closed once the client has hung up: a call that waits stops then.
func (c *Conn) Done() <-chan struct{} { return c.done }

// DeviceRevoked reports that the connection's paired token was revoked or replaced while a call was running.
func (c *Conn) DeviceRevoked() bool { return c.Root().deviceRevoked.Load() }

// ExtendRelayRead lets a pre-hello relay exchange wait on this connection until its own deadline.
// Set it from its first handler on the connection loop.
func (c *Conn) ExtendRelayRead(until time.Time) {
	if c.Door == RelayDoor && !c.saidHello.Load() {
		c.relayReadUntil.Store(until.UnixNano())
	}
}

// Serve answers calls on tr until it ends. pid is the peer process on the local socket, 0 elsewhere.
func (s *Server) Serve(tr Transport, pid int) { s.serve(tr, pid, "", "", "", nil) }

// ServeNet serves a connection of the network listener: remote is the peer's host, door the IP of the door it came through, closeConn
// ends the connection.
func (s *Server) ServeNet(tr Transport, remote, door string, closeConn func()) {
	s.serve(tr, 0, remote, door, "", closeConn)
}

// ServeRelay serves a connection through the relay door: remote is the peer's relay id, peerKey the public key it proved.
func (s *Server) ServeRelay(tr Transport, remote, peerKey string, closeConn func()) {
	s.serve(tr, 0, remote, RelayDoor, peerKey, closeConn)
}

func (s *Server) serve(tr Transport, pid int, remote, door, peerKey string, closeConn func()) {
	done := make(chan struct{})
	c := &Conn{srv: s, tr: tr, Pid: pid, Remote: remote, Door: door, PeerKey: peerKey, closeFn: closeConn, done: done, reads: make(chan struct{}, ReadsBeside),
		calls: outCalls{prefix: "d"}, ended: make(chan struct{})}
	work, worked := make(chan []byte, queuedRequests), make(chan struct{})
	defer func() {
		c.calls.close() // no answer to a call of ours can come now
		close(work)
		<-worked // what the client sent before it hung up is still answered, as when the loop ran it
		close(done)
		c.waiting.Wait()
		for _, f := range c.onClose {
			f()
		}
		if c.release != nil {
			c.release()
		}
	}()
	c.Caller = identify(s.Auth, s.Transport == "local", pid, "", s.owner, s.founder)
	c.Caller = s.keyed(c.Caller)
	go func() {
		defer close(worked)
		c.work(work)
	}()
	for {
		select {
		case <-c.ended:
			return
		default:
		}
		timeout := RecvTimeout
		if s.RecvLimit > 0 {
			timeout = s.RecvLimit
		}
		if c.saidHello.Load() && !tr.Pending() {
			timeout = IdleTimeout
		} else if !c.saidHello.Load() {
			timeout = max(timeout, time.Until(time.Unix(0, c.relayReadUntil.Load())))
		}
		raw, err := tr.ReadMessage(timeout)
		if err != nil {
			var timedOut net.Error
			if s.Transport == "local" && timeout == IdleTimeout && !tr.Pending() && c.forwarding.Load() > 0 &&
				errors.As(err, &timedOut) && timedOut.Timeout() {
				continue // a forwarded call is still waiting on this socket
			}
			if (c.queued.Load() > 0 || c.running.Load() > 0) && errors.As(err, &timedOut) && timedOut.Timeout() {
				continue // a call is still being answered: the client is waiting on it, not idle
			}
			if e, ok := err.(*Error); ok {
				c.send(map[string]any{"jsonrpc": "2.0", "id": nil, "error": e.wire()})
			}
			c.endWhy.Store(err.Error())
			return // the rest of the stream cannot be framed, or the client is gone
		}
		if len(bytes.TrimSpace(raw)) == 0 {
			continue
		}
		if c.answersOwnCall(raw) {
			continue
		}
		c.queued.Add(1)
		select {
		case work <- raw:
		case <-c.ended:
			return
		}
	}
}

// queuedRequests is how many requests of one connection wait for the worker before the reader waits too.
const queuedRequests = 1024

// answersOwnCall delivers raw when it is the answer to a call this daemon made on the connection, so that a handler waiting on that
// call is never held behind the handler that waits for it. Only an id of a call still waiting matches.
func (c *Conn) answersOwnCall(raw []byte) bool {
	if bytes.Contains(raw, []byte(`"method"`)) {
		return false
	}
	msg, err := decode(raw)
	if err != nil {
		return false
	}
	obj, ok := msg.(map[string]any)
	return ok && c.calls.deliver(obj)
}

// work answers the connection's requests one at a time, in the order they came: the reader only reads. It ends the connection when a
// request ends it.
func (c *Conn) work(in <-chan []byte) {
	for raw := range in {
		keep := c.handle(raw)
		c.queued.Add(-1)
		if !keep {
			c.end()
			for range in {
				c.queued.Add(-1)
			}
			return
		}
	}
}

// end stops the connection's reader: it is told, and a read it waits in is cut short by closing the transport.
func (c *Conn) end() {
	c.endOnce.Do(func() { close(c.ended) })
	if closer, ok := c.tr.(io.Closer); ok {
		closer.Close()
	}
}

// handle gates and answers one request; false when the connection is done.
func (c *Conn) handle(raw []byte) bool {
	if c.srv.Net != nil {
		admitted, refusal := c.admit(raw)
		switch admitted {
		case refuse:
			return c.send(unpairedReply(raw, refusal))
		case drop:
			c.send(unpairedReply(raw, refusal))
			return false
		case hangUp:
			return false
		}
	}
	return c.one(raw)
}

type admission int

const (
	let admission = iota
	refuse
	drop
	hangUp // the gate could not read the devices: no reply, since unpaired is final to a client and this is not; it dials again
)

// admit is the network gate, before the message is even parsed into a call: a connection no device token opened
// may redeem a pairing code, begin or finish a relay join, or say hello with a paired token.
// A paired connection stays only while its device does.
func (c *Conn) admit(raw []byte) (admission, *Error) {
	if c.device != "" {
		if c.srv.Net.Live(c.device) {
			return let, nil
		}
		return drop, UnpairedError()
	}
	if msg, err := decode(raw); err == nil {
		if obj, ok := msg.(map[string]any); ok && obj["jsonrpc"] == "2.0" {
			switch obj["method"] {
			case "device.redeem", "device.redeem_failed":
				return let, nil
			case "person.join", "device.ask", "device.ask_reveal", "device.ask_wait":
				if c.Door == RelayDoor {
					return let, nil
				}
			case "hello":
				p, _ := obj["params"].(map[string]any)
				return c.admitHello(p)
			}
		}
	}
	return refuse, UnpairedError()
}

// admitHello lets a hello whose token is a paired device's.
func (c *Conn) admitHello(p map[string]any) (admission, *Error) {
	tok, ok := p["token"].(string)
	if !ok {
		return refuse, UnpairedError()
	}
	known, err := c.srv.Net.Know(tok)
	if err != nil {
		c.srv.Log("  a hello's token could not be checked, so its connection is closed: %v", err)
		return hangUp, nil
	}
	if known {
		return let, nil
	}
	refusal := c.unpairedToken(tok)
	if refusal == errUnreadDevices {
		return drop, refusal
	}
	return refuse, refusal
}

// unpairedToken is the refusal a device gets when its exact token proves a recent removal.
func (c *Conn) unpairedToken(token string) *Error {
	if gate, ok := c.srv.Net.(interface{ UnpairedToken(string) (*Error, error) }); ok {
		refusal, err := gate.UnpairedToken(token)
		if err != nil {
			c.srv.Log("  a removed device could not be checked: %v", err)
			return errUnreadDevices
		}
		return refusal
	}
	return UnpairedError()
}

// UnpairedError is the bare refusal an unpaired network caller gets.
func UnpairedError() *Error {
	return &Error{RPCCode: RefusedCode, Code: "refused", Message: "refused", Data: map[string]any{"gate": "unpaired", "reason": "not paired"}}
}

// RefuseUnpaired answers the first call on a door whose device has been removed.
// The attributed refusal expires at until and is sent only to a hello carrying token.
func RefuseUnpaired(tr Transport, timeout time.Duration, token string, until time.Time, refusal *Error) {
	if raw, err := tr.ReadMessage(timeout); err == nil {
		reply := UnpairedError()
		if refusal != nil && token != "" {
			msg, _ := decode(raw)
			obj, _ := msg.(map[string]any)
			params, _ := obj["params"].(map[string]any)
			supplied, _ := params["token"].(string)
			if obj["jsonrpc"] == "2.0" && obj["method"] == "hello" &&
				subtle.ConstantTimeCompare([]byte(supplied), []byte(token)) == 1 && time.Now().Before(until) {
				reply = refusal
			}
		}
		sendOn(tr, new(sync.Mutex), unpairedReply(raw, reply))
	}
}

// errUnreadDevices answers a hello whose device could not be read, and the connection is closed after it: not the unpaired refusal,
// which a client takes as final, so it dials again; and it says nothing of the token.
var errUnreadDevices = &Error{RPCCode: Internal, Code: "internal", Message: "the daemon could not read its devices; dial again"}

func unpairedReply(raw []byte, refusal *Error) map[string]any {
	var rid any
	if msg, err := decode(raw); err == nil {
		if obj, ok := msg.(map[string]any); ok {
			switch v := obj["id"].(type) {
			case json.Number, string:
				rid = v
			}
		}
	}
	return map[string]any{"jsonrpc": "2.0", "id": rid, "error": refusal.wire()}
}

func (c *Conn) send(obj map[string]any) bool { return sendOn(c.tr, &c.wmu, obj) }

// sendOn writes obj as one message on tr, one writer at a time; false when it cannot.
func sendOn(tr Transport, mu *sync.Mutex, obj map[string]any) bool {
	b, err := json.Marshal(obj)
	if err != nil {
		return false
	}
	mu.Lock()
	defer mu.Unlock()
	return tr.WriteMessage(b) == nil
}

func decode(raw []byte) (any, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return nil, err
	}
	if d.More() {
		return nil, fmt.Errorf("extra data after the first JSON value")
	}
	return v, nil
}

// one answers a message; false when the connection is done.
func (c *Conn) one(raw []byte) bool {
	msg, err := decode(raw)
	if err != nil {
		return c.send(map[string]any{"jsonrpc": "2.0", "id": nil,
			"error": BadRequestError("not JSON: "+err.Error(), "", ParseError).wire()})
	}
	obj, isObj := msg.(map[string]any)
	if isObj && c.calls.deliver(obj) {
		return true
	}
	if _, hasID := obj["id"]; isObj && !hasID && c.notice != nil {
		name, _ := obj["method"].(string)
		params, _ := obj["params"].(map[string]any)
		c.notice(name, params)
		return true
	}
	var rid any
	if isObj {
		switch v := obj["id"].(type) {
		case json.Number, string:
			rid = v
		}
	}
	call, err := c.route(msg)
	if err != nil {
		return c.fail(rid, err)
	}
	_, hasID := obj["id"]
	answer := func() bool {
		result, err := call.run()
		if err != nil {
			return c.fail(rid, err) && !errors.Is(err, errUnreadDevices) // the client dials again on a new connection
		}
		sent := true // a notification is never answered
		if hasID {
			sent = c.send(map[string]any{"jsonrpc": "2.0", "id": rid, "result": result})
		}
		on := c
		if call.waits && call.on != nil { // a waiting call runs beside the loop on a Conn of its own
			on = call.on
		}
		then := on.afterReply // what must follow the answer does not happen when it never left
		if !sent {
			then = on.unsent
		}
		for _, f := range then {
			f()
		}
		on.afterReply, on.unsent = nil, nil
		return sent
	}
	if call.waits && call.read {
		select {
		case c.reads <- struct{}{}:
		default:
			return answer() // every slot is taken: this read waits its turn on the loop
		}
	}
	if call.waits {
		finish := func() {}
		if id, ok := rid.(string); ok && call.cancelable && obj["cancelable"] == true {
			ctx, cancel := context.WithCancel(context.Background())
			if _, exists := c.cancelCalls.LoadOrStore(id, cancel); exists {
				cancel()
				return c.fail(rid, BadRequestError("request id already in use", "id", InvalidParams))
			}
			call.on.callContext = ctx
			finish = func() {
				c.cancelCalls.Delete(id)
				cancel()
			}
		}
		if call.forwarded {
			c.forwarding.Add(1)
		}
		c.waiting.Add(1)
		c.running.Add(1)
		go func() {
			defer c.waiting.Done()
			defer c.running.Add(-1)
			defer finish()
			if call.forwarded {
				defer c.forwarding.Add(-1)
			}
			answer()
			if call.read {
				<-c.reads
			}
		}()
		return true
	}
	return answer()
}

// CancelCall cancels the request with id on this connection, if it is still running.
func (c *Conn) CancelCall(id string) {
	if cancel, ok := c.Root().cancelCalls.Load(id); ok {
		cancel.(context.CancelFunc)()
	}
}

// ReadsBeside is how many Read calls of one connection run at once beside its loop.
const ReadsBeside = 8

func (c *Conn) fail(rid any, err error) bool {
	e, ok := err.(*Error)
	if !ok {
		c.srv.Log("  rpc: %v", err)
		e = &Error{RPCCode: Internal, Code: "internal", Message: "internal error"}
	}
	return c.send(map[string]any{"jsonrpc": "2.0", "id": rid, "error": e.wire()})
}

// routed is a call that passed every check before its handler: run it now, or beside the connection's other calls.
type routed struct {
	waits      bool // it runs beside the loop
	read       bool // a Read, which takes one of the connection's read slots to run beside it
	run        func() (any, error)
	on         *Conn // the Conn it runs on: a waiting call's own, whose AfterReply runs once its answer is sent
	cancelable bool
	forwarded  bool
}

func (c *Conn) beside() *Conn {
	b := &Conn{srv: c.srv, tr: c.tr, Pid: c.Pid, Remote: c.Remote, Door: c.Door, Caller: c.Caller, done: c.done,
		helloClient: c.helloClient, cwd: c.cwd, root: c.Root(), callContext: c.callContext}
	b.saidHello.Store(c.saidHello.Load())
	return b
}

func (c *Conn) route(msg any) (routed, error) {
	if _, batch := msg.([]any); batch {
		return routed{}, BadRequestError("batches are not accepted", "", BadRequest)
	}
	obj, ok := msg.(map[string]any)
	if !ok || obj["jsonrpc"] != "2.0" {
		return routed{}, BadRequestError("a request is a JSON-RPC 2.0 object", "", BadRequest)
	}
	if id, has := obj["id"]; has {
		switch id.(type) {
		case json.Number, string:
		default:
			return routed{}, BadRequestError("id is an integer or a string", "id", BadRequest)
		}
	}
	name, isStr := obj["method"].(string)
	if !isStr {
		return routed{}, BadRequestError("method is a string", "method", BadRequest)
	}
	params := map[string]any{}
	if p, has := obj["params"]; has {
		pm, isMap := p.(map[string]any)
		if !isMap {
			return routed{}, BadRequestError("params go by name, as an object", "params", InvalidParams)
		}
		params = pm
	}
	if !c.saidHello.Load() && !preHello(name) {
		return routed{}, BadRequestError("the first call is hello", "method", BadRequest)
	}
	m, found := c.srv.methods[name]
	if !found && c.srv.Fallback != nil {
		at := c.beside()
		return routed{waits: true, forwarded: true, on: at, run: func() (any, error) { return at.srv.Fallback(at, name, params) }}, nil
	}
	if !found {
		return routed{}, BadRequestError("no such method: "+name, "method", NoSuchMethod)
	}
	asks, askWhy := "", ""
	if !c.Caller.Allows(m.Role) {
		sp, _ := Spec(name)
		if sp.Asks == "" || c.Caller.Role != "agent" || !m.Write || c.srv.Ask == nil {
			c.logRefusal(name, m.Role)
			return routed{}, Refused(fmt.Sprintf("%s is for a %s or above; this caller is %s", name, m.Role, c.Caller.Role), "role", "")
		}
		askWhy = takeWhy(params) // the reason is no param of the method: every ask may carry one
		if err := checkAsked(sp, params); err != nil {
			return routed{}, err
		}
		if check := c.srv.askChecks[name]; check != nil {
			if err := check(c, params); err != nil {
				return routed{}, err
			}
		}
		asks = askLabel(sp.Asks, params) // in the agent's own words, before they become keys
	}
	if asks == "" && !m.calledBy(c.Caller.Role) { // an ask is made later, as the owner, and judged then
		return routed{}, Refused(fmt.Sprintf("%s is for %s only; this caller is %s", name, strings.Join(m.Callers, " or "), c.Caller.Role), "role", "")
	}
	if c.Door == RelayDoor && c.srv.SameNetworkOnly != nil && c.srv.SameNetworkOnly(name) {
		return routed{}, Refused(SameNetworkOnly, "relay", "")
	}
	sentKey := ""
	if m.Write {
		sentKey = paramsKey(params)
	}
	if err := c.resolveWho(name, params); err != nil {
		return routed{}, err
	}
	delete(params, askedAgent)
	if asks != "" {
		m = c.srv.asked(name, asks, askWhy, m)
	}
	if agent, _ := params["agent"].(string); m.Session && c.srv.SessionGate != nil && agent != "" {
		seat, err := c.srv.SessionGate(c.Caller.Actor(), agent)
		if err != nil {
			return routed{}, err
		}
		params["agent"], params[askedAgent] = seat, agent
	}
	// A call that waits runs on its own goroutine while a later hello may replace c.Caller: it gets the caller as
	// it was when routed, on a Conn of its own that shares only what stays fixed.
	beside := m.Waits || m.Read
	at := c
	if beside {
		at = c.beside()
	}
	return routed{waits: beside, read: m.Read && !m.Waits, on: at, cancelable: m.Cancelable, run: func() (result any, err error) {
		defer func(began time.Time) { at.srv.Tally.add(name, at.helloClient, time.Since(began), err) }(time.Now())
		// A handler's own bug fails its call, never the daemon, which every agent's session depends on.
		defer func() {
			if p := recover(); p != nil {
				at.srv.Log("  rpc: %s panicked: %v\n%s", name, p, debug.Stack())
				result, err = nil, &Error{RPCCode: Internal, Code: "internal", Message: "internal error"}
			}
		}()
		var held error
		gate := at.srv.Gate
		if m.Write && gate != nil {
			held = gate.Enter()
		}
		switch {
		case held != nil:
			err = held
		case m.Write:
			result, err = at.gatedWrite(gate, name, m, params, sentKey)
		default:
			result, err = m.Handler(at, params)
		}
		if at.Typed() && at.srv.Names != nil && name != "hello" && !m.Verbatim {
			task, _ := AsInt(params["task"])
			result, err = at.writeOut(task, result, err)
		}
		if err != nil {
			return nil, err
		}
		if name == "hello" {
			c.saidHello.Store(true)
		}
		return result, nil
	}}, nil
}

// calledBy is whether role is one of the method's Callers; a method with none takes any role its Role admits.
func (m Method) calledBy(role string) bool {
	return m.Callers == nil || slices.Contains(m.Callers, role)
}

func preHello(name string) bool {
	switch name {
	case "hello", "device.redeem", "device.redeem_failed", "person.join", "device.ask", "device.ask_reveal", "device.ask_wait":
		return true
	default:
		return false
	}
}

// gatedWrite is runWrite counted by gate while it runs (nil counts nothing), so a drain waits for it to commit.
func (c *Conn) gatedWrite(gate *WriteGate, name string, m Method, params map[string]any, sentKey string) (any, error) {
	if gate != nil {
		defer gate.Leave()
	}
	return c.runWrite(name, m, params, sentKey)
}

// keyed is c with an agent caller named by its key: a caller that says its name (a runner's session names it as HANDLINE_AGENT does)
// is the agent that word names.
func (s *Server) keyed(c Caller) Caller {
	if c.Kind == "agent" && s.Names != nil {
		if k, err := paths.AgentKeyIn(s.Names, c.Key); err == nil && k != "" {
			c.Key = k
		}
		c.Info["name"] = c.Key
	}
	return c
}

// owner is the person the founder key acts as: Founder's, else the first person.
func (s *Server) owner() string {
	if s.Founder == nil {
		return actor.OwnerKey
	}
	return s.Founder()
}

// deviceCaller is the paired device id acting as its person, an owner only when Net proves it. A device with no person is the owner's;
// one whose person was removed (person.remove, which also revokes it) is no one's.
func (s *Server) deviceCaller(id, name, person string) (Caller, error) {
	role := "owner"
	if person == "" {
		person = s.owner()
	} else {
		k, n, ok := actor.Parse(person)
		err := sql.ErrNoRows
		if ok && k == actor.Person && s.DB != nil {
			err = s.DB.QueryRowContext(context.Background(), "SELECT id FROM people WHERE id = ? AND removed_at IS NULL", n).Scan(&n)
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			s.Log("  device %s (%s): its person %q could not be read: %v", name, id, person, err)
			return Caller{}, errUnreadDevices
		}
		if err != nil {
			s.Log("  device %s (%s): its person %q is no one: refused as unpaired", name, id, person)
			return Caller{}, UnpairedError()
		}
		if s.Net == nil || !s.Net.Owner(person) {
			role = "member"
		}
	}
	return Caller{Kind: "device", Key: person, Person: person, Role: role, Info: map[string]any{"kind": "device", "key": person, "device": id, "name": name}}, nil
}

// Typed is whether the caller is hl (not its hooks, which send their agent back), whose who words are typed and whose replies are read as text, by an agent or a person. A word that
// names no one is refused with the names to use, and the reply is written out for the reader (writeOut). Every other client gets
// keys, as the contract says, and writes names out itself.
func (c *Conn) Typed() bool { return c.helloClient == "hl" }

// Cwd is the directory the caller's hello was sent from, "" when it said none.
func (c *Conn) Cwd() string { return c.cwd }

// Reader is the caller as addr resolves its words and writes text out for it.
func (c *Conn) Reader() (addr.Who, error) {
	if c.srv.Names == nil {
		return addr.Who{Key: c.Caller.Key}, nil
	}
	return addr.Of(c.srv.Names, c.Caller.Key, c.cwd)
}

// keyTyped is the methods hl may name an agent in by its key: the daemon itself types `hl launch <key>`.
var keyTyped = map[string]bool{"session.launch_prepare": true}

// resolveWho puts the key in place of each who param's word (SpecParam.Who), so a handler sees keys only.
// A word addr.Resolve refuses is refused here for a Typed caller; for another it goes on as sent, for the handler to refuse.
// A Typed caller names another agent by its name, not its key (keyTyped aside).
func (c *Conn) resolveWho(method string, params map[string]any) error {
	names := c.srv.Names
	sp, ok := Spec(method)
	if !ok || names == nil {
		return nil
	}
	r, err := c.Reader()
	if err != nil {
		return err
	}
	task, _ := AsInt(params["task"])
	var failed error
	key := func(param, w string) string {
		if failed != nil || w == "" || w == c.Caller.Key { // the caller naming itself, whether or not it has a row
			return w
		}
		r := r
		if param != "owner" && param != "reporter" { // human on a task is its person, except where it says whose the task is
			r.Task = task
		}
		k, err := addr.Resolve(names, r, w)
		var refused *addr.Refusal
		switch {
		case err == nil:
			if c.Typed() && k == w && actor.KindOf(w) == actor.Agent && !keyTyped[method] {
				e := NotFoundError(fmt.Sprintf("name the agent (%s), not its key (%s)", addr.Name(names, r, k), k))
				e.Data = map[string]any{"what": "who", "name": w, "field": param}
				failed = e
				return w
			}
			return k
		case !errors.As(err, &refused):
			failed = err
		case c.Typed():
			e := NotFoundError(refused.Msg)
			e.Data = map[string]any{"what": "who", "name": w, "field": param}
			failed = e
		}
		return w
	}
	for _, p := range sp.Params {
		if !p.Who {
			continue
		}
		switch v := params[p.Name].(type) {
		case string:
			params[p.Name] = key(p.Name, v)
		case []any:
			for i, w := range v {
				if w, ok := w.(string); ok {
					v[i] = key(p.Name, w)
				}
			}
		}
	}
	return failed
}

// ResolvedParams is a copy of params with each param that names an agent or device (a who param) given as its key, as the call of
// method sees them, or why a name does not resolve for this caller.
func (c *Conn) ResolvedParams(method string, params map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(params))
	for k, v := range params {
		out[k] = v
	}
	return out, c.resolveWho(method, out)
}

// Mentions is text as it is stored for this caller: each @word that resolves for it as <@key> (addr.Mentions).
func (c *Conn) Mentions(text string) (string, error) { return c.MentionsOn(0, text) }

// MentionsOn is Mentions in a comment on task (0 for none), where @human is the task's person.
func (c *Conn) MentionsOn(task int64, text string) (string, error) {
	if c.srv.Names == nil {
		return text, nil
	}
	r, err := c.Reader()
	if err != nil {
		return text, err
	}
	r.Task = task
	return addr.Mentions(c.srv.Names, r, text)
}

// writeOut is a reply as a Typed caller reads it, about task (0 for none): each <@key> in its text written out as @ and the name the caller would use
// (addr.Render), and a key held by a who field (whoFields) or used as a map's key as that name. Other values stay as they are.
func (c *Conn) writeOut(task int64, result any, err error) (any, error) {
	r, rerr := c.Reader()
	if rerr != nil {
		return result, err
	}
	r.Task = task                // a reply about a task names its person human, as a word typed on it would
	names := map[string]string{} // one lookup per key in a reply
	name := func(k string) string {
		n, ok := names[k]
		if !ok {
			n = addr.Name(c.srv.Names, r, k)
			names[k] = n
		}
		return n
	}
	var walk func(v any, who bool) any
	walk = func(v any, who bool) any {
		switch v := v.(type) {
		case string:
			if _, _, ok := actor.Parse(v); ok && who {
				return name(v)
			}
			return addr.Render(c.srv.Names, r, v)
		case map[string]any:
			out := make(map[string]any, len(v))
			for k, x := range v {
				x = walk(x, whoFields[k])
				if kind := actor.KindOf(k); kind == actor.Agent || kind == actor.Person { // a map by who, as spend.by_agent
					if n := name(k); v[n] == nil && out[n] == nil { // two whos one name would lose one: that one keeps its key
						k = n
					}
				}
				out[k] = x
			}
			return out
		case []any:
			for i, x := range v {
				v[i] = walk(x, who)
			}
		}
		return v
	}
	if e := (*Error)(nil); errors.As(err, &e) {
		out := *e
		out.Message = addr.Render(c.srv.Names, r, e.Message)
		out.Data, _ = walk(generic(e.Data), false).(map[string]any)
		err = rewrap(err, e, &out)
	}
	return walk(generic(result), false), err
}

// whoFields are the reply fields that hold a who's key, as the contract names them; holder, last_agent and pinned_to are a desk's (desks.list).
var whoFields = func() map[string]bool {
	set := map[string]bool{}
	for _, f := range strings.Fields(`acting agent agents asker assignee author by discarded_by edited_by from opened_by owner pushed_by
		reporter requested_by requester target to who holder last_agent pinned_to person`) {
		set[f] = true
	}
	return set
}()

// rewrap is err with inner, which it wraps, replaced by out: a wrapper the handler gave (CommitThen) stays around the written-out error.
func rewrap(err error, inner, out *Error) error {
	if err == error(inner) {
		return out
	}
	if ct, ok := err.(*CommitThen); ok && ct.Err == error(inner) {
		c := *ct
		c.Err = out
		return &c
	}
	return out
}

// generic is v as JSON decodes it: a copy in maps and slices, so writing out a reply changes no value a handler keeps.
func generic(v any) any {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return v
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var out any
	if d.Decode(&out) != nil {
		return v
	}
	return out
}

// RequireSelf is for the methods that act as the caller's own session: an agent that is not the caller is refused.
func (c *Conn) RequireSelf(agent string) error {
	if c.Caller.Kind == "agent" && agent != c.Caller.Key {
		return Refused(fmt.Sprintf("%q is not this session's agent", agent), "not_self", "")
	}
	return nil
}

func (c *Conn) methodList() []map[string]any {
	out := make([]map[string]any, 0, len(c.srv.order))
	own := append([]string(nil), c.srv.order...)
	sort.Strings(own) // by name, so the list does not depend on the order the features registered in
	for _, n := range own {
		m := c.srv.methods[n]
		out = append(out, map[string]any{"name": n, "since": 1, "role": m.Role, "allowed": c.Caller.Allows(m.Role) && m.calledBy(c.Caller.Role)})
	}
	return out
}

// AsInt is a JSON number that is a whole one.
func AsInt(v any) (int64, bool) {
	n, ok := v.(json.Number)
	if !ok || strings.ContainsAny(string(n), ".eE") {
		return 0, false
	}
	i, err := n.Int64()
	return i, err == nil
}

func hello(c *Conn, params map[string]any) (any, error) {
	if client, ok := params["client"].(string); !ok || client == "" {
		return nil, BadRequestError("hello needs client, the name/version of the caller", "client", InvalidParams)
	}
	protocol, ok := AsInt(params["protocol"])
	if !ok {
		return nil, BadRequestError("hello needs protocol, an integer", "protocol", InvalidParams)
	}
	if protocol < MinClient {
		return nil, Refused(fmt.Sprintf("this daemon serves clients of protocol %d or newer; yours speaks %d", MinClient, protocol),
			"protocol", "Open the Handline app.")
	}
	key, _ := params["key"].(string)
	c.helloClient, _ = params["client"].(string)
	c.cwd, _ = params["cwd"].(string)
	c.helloKey = "a device token" // the network listener's; a local hello says below
	if c.srv.Net != nil {
		tok, _ := params["token"].(string)
		// The earlier login goes first: Login counts this device's connections, and at its cap it would close the oldest, which can be this one.
		if c.release != nil {
			c.release()
			c.device, c.deviceName, c.release = "", "", nil
			c.Caller = anonymous()
		}
		id, name, person, release, ok, err := c.srv.Net.Login(tok, c.helloClient, func() {
			c.deviceRevoked.Store(true)
			if c.closeFn != nil {
				c.closeFn()
			}
		})
		if err != nil {
			c.srv.Log("  a hello's device could not be read: %v", err)
			return nil, errUnreadDevices
		}
		if !ok {
			return nil, c.unpairedToken(tok)
		}
		c.device, c.deviceName, c.release = id, name, release
		caller, err := c.srv.deviceCaller(id, name, person)
		if err != nil {
			release()
			c.device, c.deviceName, c.release = "", "", nil
			if IsUnpaired(err) {
				return nil, c.unpairedToken(tok)
			}
			return nil, err
		}
		c.Caller = caller
		if b, ok := c.tr.(DeviceBound); ok {
			b.BindDevice(id)
		}
	} else {
		c.Caller = identify(c.srv.Auth, c.srv.Transport == "local", c.Pid, key, c.srv.owner, c.srv.founder)
		c.Caller = c.srv.keyed(c.Caller)
		switch {
		case key == "":
			c.helloKey = "no key"
		case c.Caller.Role == "owner":
			c.helloKey = "the owner key"
			c.srv.noteFounderKey(c.Pid, c.helloClient)
		default:
			c.helloKey = "a key that is not the owner's"
		}
	}
	if note, ok := params["note"].(map[string]any); ok && c.srv.Note != nil && c.srv.Transport == "local" {
		c.noteVerb(note)
	}
	// Logged once the caller is known, and quoted: an unproven caller's words do not shape the log.
	if build, _ := params["client_build"].(string); build != "" && build != c.srv.Sha && !c.buildNoted && c.Caller.Role != "anonymous" {
		c.buildNoted = true
		client, _ := params["client"].(string)
		c.srv.Log("  hello: %q is build %q, this daemon is %s", client, build, c.srv.Sha)
	}
	caps, methods := baseCapabilities(), c.methodList()
	for _, declared := range c.srv.capabilities {
		for k, v := range declared() {
			caps[k] = v
		}
	}
	return map[string]any{
		"protocol": Protocol, "min_client": MinClient, "daemon": c.srv.Sha, "version": c.srv.Sha, "exe": c.srv.Exe,
		"schema": c.srv.Schema,
		"role":   c.Caller.Role, "caller": c.Caller.Info,
		"capabilities": caps,
		"transport":    c.srv.Transport,
		"methods":      methods,
	}, nil
}

func whoami(c *Conn, _ map[string]any) (any, error) {
	return map[string]any{"caller": c.Caller.Info, "role": c.Caller.Role, "methods": c.methodList()}, nil
}

// noteVerb hands a hello's note to Note: a record of a command's verb or of a refused nested session, kept only for the proven caller
// itself. A note from anyone else, or naming another agent, is dropped.
func (c *Conn) noteVerb(note map[string]any) {
	agent, _ := note["agent"].(string)
	kind, _ := note["kind"].(string)
	chain, _ := note["chain"].(string)
	if c.Caller.Kind != "agent" || agent == "" || len(agent) > 64 || (kind != "verb_chain" && kind != "nested_claude_refused") ||
		c.srv.AgentCaller(agent).Key != c.Caller.Key {
		return
	}
	var argv []string
	list, _ := note["argv"].([]any)
	for i, a := range list {
		if i == 3 {
			break
		}
		if t, ok := a.(string); ok {
			argv = append(argv, t)
		}
	}
	if len(chain) > 400 {
		chain = chain[:400]
	}
	c.srv.Note(c.Caller.Key, kind, argv, chain)
}
