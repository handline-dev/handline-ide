// Package hlclient is the hl command's way to the daemon: one
// JSON-RPC call on a fresh connection, hello first, as the founder when this terminal holds the founder key and as the
// agent when it runs in an agent's session (the daemon tells which from the process, not from anything said here).
package hlclient

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/internal/outcome"
	"github.com/handline/handline/go/kit/lock"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/protocol/pairsock"
	"github.com/handline/handline/go/protocol/rpc"
)

const (
	Name = "hl"
	// Timeout is the deadline of a call that starts, wakes or stops a session: it can take up to ~450s, and shorter would read one still
	// running as a daemon that is down.
	Timeout = 480 * time.Second
	// Quick is the deadline of every other call: a read or a write that only touches the daemon's own store.
	Quick = 60 * time.Second
	// Held is the deadline of a call that answers only once its effect ended, which the daemon waits for up to outcome.Limit: past
	// that limit the daemon answers why, so the caller must not hang up first.
	Held      = outcome.Limit + time.Minute
	founderNS = "founder-keys"
)

// DaemonDown is a daemon that is not there. Nothing was done.
type DaemonDown struct{ Why, Log string }

func (e *DaemonDown) Error() string {
	return fmt.Sprintf("the daemon is not running: %s (log: %s); nothing was done", e.Why, e.Log)
}

// ErrNoReply is a call whose connection the daemon closed before it replied: it stopped or restarted mid-call.
var ErrNoReply = errors.New("the daemon closed the connection before it replied")

// RPCError is the daemon's typed refusal.
type RPCError struct {
	Code    string
	Message string
	Data    map[string]any
}

func (e *RPCError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return e.Code
}

// Client reaches one home's daemon. Dial is the socket; tests give their own.
type Client struct {
	Home string
	Key  string
	Dial func() (net.Conn, error)
	// As is the name hello gives, Name when empty; Deadline a call's, DeadlineOf the method when zero.
	As       string
	Deadline time.Duration
	// OnHello, when set, is told the daemon's build from each call's hello.
	OnHello func(daemon string)
	// RestartWait bounds how long a call waits for a daemon that is restarting (the app starts its new build's after an update), and
	// how long a write the daemon dropped with no reply is asked again: its request_id makes the second ask repeat nothing. A call
	// without one is not asked again. Zero fails at once.
	RestartWait time.Duration
	// OnWait, when set, is told once that a call is waiting for a restarting daemon.
	OnWait func()
	// note is what the next hello carries for the daemon to record (NoteVerbChain); it goes once.
	note map[string]any
}

// RestartWait is New's: past a daemon's stop limit and its start, an app relaunch included.
const RestartWait = 2 * time.Minute

// restartPoll is how often a waiting call dials again; handover how long it still waits once nothing holds the daemon lock, the moment
// between one daemon's exit and the next one taking it.
const (
	restartPoll = 250 * time.Millisecond
	handover    = 3 * time.Second
)

// slow are the methods that start, wake or stop a session (or the daemon), or wait for git or another machine, before they answer.
var slow = set("session.start", "session.restart", "chats.continue", "session.stop", "session.park", "agent.move", "agent.switch_now",
	"say", "folder.clone", "node.promote", "device.update", "setting.set", "screen.need")

// held are the methods that wait up to outcome.Limit for their outcome before they answer. The rest are Quick.
var held = set("agent.create", "workspace.create", "agent.force_start", "agent.unstall", "agent.retire", "agent.rename",
	"workspace.delete", "proposal.decide", "proposal.apply_now", "chat.send", "chat.send_now")

// away are the methods, beside slow and held, whose answer waits on a person, a free slot, a page, another machine or a long read.
var away = set("inbox.queue", "workspace.move", "attachment.put", "agent.options", "permission.ask", "prompt.answer", "task.wait",
	"inbox.list", "request.read", "task.move", "agent.move_now", "agent.move_cancel", "proposal.withdraw", "chat.cancel", "node.agent_files",
	"lease.take", "lease.run", "device.ask_wait", "signin.status", "session.compact", "screen.see", "screen.control", "screen.shot",
	"webtab.here", "webtab.open", "webtab.use", "device.relay", "node.forward", "node.launch", "node.handover")

// WaitsByDesign is whether how long method takes says nothing of how fast the daemon is: the slowness watch leaves it out.
func WaitsByDesign(method string) bool { return slow[method] || held[method] || away[method] }

func set(names ...string) map[string]bool {
	m := map[string]bool{}
	for _, name := range names {
		m[name] = true
	}
	return m
}

// DeadlineOf is how long a call to method may take: Held for the ones that wait for their outcome, Timeout for the ones that start,
// wake or stop a session, Quick for the rest.
func DeadlineOf(method string) time.Duration {
	if held[method] {
		return Held
	}
	if slow[method] {
		return Timeout
	}
	return Quick
}

// New is the client for this process's home, holding the founder key when this terminal may read it.
func New() *Client {
	home := paths.Home()
	var key string
	if !protected.InAgentSession() { // an agent's session the daemon cannot trace is anonymous, never the founder
		key, _ = protected.New(home).Get(founderNS, "key")
	}
	return &Client{
		Home:        home,
		Key:         strings.TrimSpace(key),
		Dial:        Dialer(home, 5*time.Second),
		RestartWait: RestartWait,
	}
}

// Dialer connects to home's daemon socket within timeout. Under a test root, HANDLINE_DAEMON_FD names an inherited
// unix socket (pairsocktest.Listener.Control) that each dial sends its connection over instead, so the rig binds no file.
func Dialer(home string, timeout time.Duration) func() (net.Conn, error) {
	if over := rigConn(); over != nil {
		return pairsock.DialOver(over)
	}
	sock := paths.SocketFile(home)
	return func() (net.Conn, error) { return net.DialTimeout("unix", sock, timeout) }
}

// rigConn is the inherited HANDLINE_DAEMON_FD socket, taken once a process: a second os.File on the fd would close it
// when collected.
var rigConn = sync.OnceValue(takeRigConn)

func takeRigConn() *net.UnixConn {
	root, _ := paths.Getenv("TEST_ROOT")
	v, _ := paths.Getenv("DAEMON_FD")
	fd, err := strconv.Atoi(v)
	if root == "" || err != nil {
		return nil
	}
	f := os.NewFile(uintptr(fd), "daemon-fd")
	defer f.Close()
	c, err := net.FileConn(f)
	uc, _ := c.(*net.UnixConn)
	if err != nil {
		return nil
	}
	return uc
}

// Connect is a connected socket, once a restarting daemon takes connections again. Nothing here starts a daemon: the Handline app is
// the only thing that runs the live home's.
func (c *Client) Connect() (net.Conn, error) {
	conn, err := c.Dial()
	if err == nil {
		return conn, nil
	}
	if conn := c.awaitRestart(time.Now().Add(c.RestartWait), false); conn != nil {
		return conn, nil
	}
	return nil, &DaemonDown{"open the Handline app to start it", filepath.Join(c.Home, "logs", "daemon.err.log")}
}

// awaitRestart dials again while the daemon restarts: while a live process holds the home's daemon lock but takes no connection (one
// stopping, or one starting), and for handover after none does, until end. Nil when no daemon holds it to begin with, unless dropped:
// a daemon that just dropped a call may already be gone and its successor not yet started.
func (c *Client) awaitRestart(end time.Time, dropped bool) net.Conn {
	if c.RestartWait <= 0 || c.Home == "" || (!dropped && lock.Holder(c.Home, "daemon") == 0) {
		return nil
	}
	if c.OnWait != nil {
		c.OnWait()
		c.OnWait = nil
	}
	held := time.Now()
	for time.Now().Before(end) && time.Since(held) < handover {
		time.Sleep(restartPoll)
		if conn, err := c.Dial(); err == nil {
			return conn
		}
		if lock.Holder(c.Home, "daemon") != 0 {
			held = time.Now()
		}
	}
	return nil
}

// BrokenOff is whether a call ended because the daemon dropped its connection with no reply: closed early, or reset. A refusal, a daemon
// that is not there, the call's own deadline or a reply that cannot be read are not.
func BrokenOff(err error) bool {
	var netErr net.Error
	return errors.Is(err, ErrNoReply) || (errors.As(err, &netErr) && !netErr.Timeout())
}

// The ids of a call's two messages, and of an error the daemon sends about the connection itself (a line too long to read, say).
const (
	connID  = 0
	helloID = 1
	callID  = 2
)

type reply struct {
	ID     int             `json:"id"`
	Method string          `json:"method"` // a notice: no id, no answer
	Params map[string]any  `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Message string         `json:"message"`
		Data    map[string]any `json:"data"`
	} `json:"error"`
}

func (r *reply) err() error {
	if r.Error == nil {
		return nil
	}
	code, _ := r.Error.Data["code"].(string)
	if code == "" {
		code = "internal"
	}
	return &RPCError{Code: code, Message: r.Error.Message, Data: r.Error.Data}
}

// Call is the result of method; Call("hello", nil) is the hello's own. A *DaemonDown when the daemon is not there, an *RPCError when it
// refuses. A call the daemon dropped as it stopped is asked again of the daemon that comes back, within RestartWait; when none does,
// the drop is the error, as whether it was done is not known.
func (c *Client) Call(method string, params map[string]any) (map[string]any, error) {
	res, err := c.call(method, params, nil, nil)
	rid, _ := params["request_id"].(string)
	if err == nil || c.RestartWait <= 0 || rid == "" || !BrokenOff(err) {
		return res, err
	}
	dropped, end := err, time.Now().Add(c.RestartWait)
	for time.Now().Before(end) {
		conn := c.awaitRestart(end, true)
		if conn == nil {
			return nil, dropped
		}
		if res, err = c.call(method, params, conn, nil); err == nil || !BrokenOff(err) {
			return res, err
		}
	}
	return nil, dropped
}

// KeepEvery is how often a streaming call tells the daemon it is still there.
const KeepEvery = 10 * time.Minute

// CallNotified is Call once, with each notice the daemon sends before its answer passed to on, in order: a call whose answer comes
// after what it streams (lease.run). Its Deadline bounds the silence between two notices, not the call. Not asked again of a daemon
// that restarts, since it acts.
func (c *Client) CallNotified(method string, params map[string]any, on func(method string, params map[string]any)) (map[string]any, error) {
	return c.call(method, params, nil, on)
}

// writeOut writes out to conn and its error to wrote; with keep, an empty line follows every KeepEvery until ended, which keeps the
// daemon reading past its idle limit while the call streams.
func writeOut(conn net.Conn, out []byte, wrote chan<- error, ended <-chan struct{}, keep bool) {
	_, err := conn.Write(out)
	wrote <- err
	if !keep || err != nil {
		return
	}
	t := time.NewTicker(KeepEvery)
	defer t.Stop()
	for {
		select {
		case <-ended:
			return
		case <-t.C:
			if _, err := conn.Write([]byte("\n")); err != nil {
				return
			}
		}
	}
}

// call is one ask on conn, or on a fresh connection when conn is nil; on, when set, takes the notices.
func (c *Client) call(method string, params map[string]any, conn net.Conn, on func(string, map[string]any)) (map[string]any, error) {
	if conn == nil {
		var err error
		if conn, err = c.Connect(); err != nil {
			return nil, err
		}
	}
	defer conn.Close()
	deadline, as := c.Deadline, c.As
	if deadline == 0 {
		deadline = DeadlineOf(method)
	}
	if as == "" {
		as = Name
	}
	_ = conn.SetDeadline(time.Now().Add(deadline))
	hello := map[string]any{"client": as, "protocol": rpc.Protocol}
	if c.Key != "" {
		hello["key"] = c.Key
	}
	if helloCwd != "" {
		hello["cwd"] = helloCwd // where a person's agent names resolve
	}
	if c.note != nil {
		hello["note"], c.note = c.note, nil
	}
	if params == nil {
		params = map[string]any{}
	}
	msgs, want := []map[string]any{{"jsonrpc": "2.0", "id": helloID, "method": "hello", "params": hello}}, helloID
	if method != "hello" {
		msgs, want = append(msgs, map[string]any{"jsonrpc": "2.0", "id": callID, "method": method, "params": params}), callID
	}
	var out []byte
	for i, m := range msgs {
		b, err := json.Marshal(m)
		if err != nil {
			return nil, fmt.Errorf("message %d: %w", i+1, err)
		}
		out = append(append(out, b...), '\n')
	}
	// Written beside the reading: the daemon answers the hello before it reads the request, and a request and a hello reply each
	// bigger than the socket's buffer would otherwise leave both sides writing until the deadline.
	wrote, ended := make(chan error, 1), make(chan struct{})
	defer close(ended)
	go writeOut(conn, out, wrote, ended, on != nil)
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 0, 64<<10), 64<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var r reply
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			return nil, fmt.Errorf("the daemon sent what is not JSON: %w", err)
		}
		if r.Method != "" && on != nil {
			_ = conn.SetDeadline(time.Now().Add(deadline)) // a streaming call's deadline is how long it may go silent
			on(r.Method, r.Params)
			continue
		}
		// An error on the connection, the hello or the call ends the call: no answer follows it.
		if err := r.err(); err != nil && (r.ID == connID || r.ID == helloID || r.ID == callID) {
			return nil, err
		}
		if r.ID == helloID && c.OnHello != nil {
			var hi struct {
				Daemon string `json:"daemon"`
			}
			if json.Unmarshal(r.Result, &hi) == nil {
				c.OnHello(hi.Daemon)
			}
		}
		if r.ID == want {
			var res map[string]any
			if err := json.Unmarshal(r.Result, &res); err != nil {
				return nil, fmt.Errorf("the daemon's result is not an object: %w", err)
			}
			return res, nil
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if err := <-wrote; err != nil {
		return nil, err
	}
	return nil, ErrNoReply
}

// Write is a write under a fresh request_id: (true, what it said) or (false, why it was refused or not made).
func (c *Client) Write(method string, params map[string]any) (bool, string) {
	ok, said, _ := c.Written(method, params)
	return ok, said
}

// Written is Write, and the whole result beside the words (nil when refused or not made).
func (c *Client) Written(method string, params map[string]any) (bool, string, map[string]any) {
	ok, said, got, _ := c.WrittenOrUnanswered(method, params)
	return ok, said, got
}

// WrittenOrUnanswered is Written, and whether the daemon never answered, so the write may have been made: a caller that can read
// the write's end from a record follows it instead of reporting it not known.
func (c *Client) WrittenOrUnanswered(method string, params map[string]any) (ok bool, said string, got map[string]any, unanswered bool) {
	p := map[string]any{"request_id": newID()}
	for k, v := range params {
		p[k] = v
	}
	got, err := c.Call(method, p)
	var down *DaemonDown
	var refused *RPCError
	switch {
	case errors.As(err, &down):
		return false, "daemon not running, nothing done: " + down.Error(), nil, false
	case errors.As(err, &refused):
		return false, refused.Error(), nil, false
	case err != nil:
		return false, "the daemon did not answer, so it is not known whether this was done: " + err.Error(), nil, true
	}
	said, _ = got["said"].(string)
	return true, said, got, false
}

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// helloCwd is the folder this process started in, read once: hl never changes its folder, and a test reading it per call would key go
// test's cached result to the checkout it ran in.
var helloCwd, _ = os.Getwd()
