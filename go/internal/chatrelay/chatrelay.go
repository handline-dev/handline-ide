// Package chatrelay makes the holder of a Chat session on a runner look like one on the master (docs/several-machines.md): for each
// live holder a runner lists, the master serves the holder's own protocol at the socket the agent's holder would have here, and relays
// each read, write and acknowledgement over the runner's link. Everything that reads a Chat session (its port, its terminal, its rows)
// reads it the same way wherever it runs. While the link is down the relay stays up and its reader waits; once the link is back the
// reader goes on from the last record it was given, so no record is lost or given twice.
package chatrelay

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/handline/handline/go/agentctl/holder"
	"github.com/handline/handline/go/kit/paths"
)

// Runners is the master's way to its runners' links (go/internal/nodes.Registry).
type Runners interface {
	Linked() []string
	// SessionsOn is the agents whose sessions are on node, as the master opened each, mapped to its key.
	SessionsOn(node string) (map[string]string, error)
	Stream(node, method string, params map[string]any, on func(map[string]any), ended func()) (reply map[string]any, id string, stop func(), err error)
	Call(node, method string, params map[string]any) (map[string]any, error)
	ChatLineForRunner(node, line string) (string, error)
	// Quick is Call with a short wait, for a read made every tick.
	Quick(node, method string, params map[string]any) (map[string]any, error)
}

// Relays keeps a relay for each live holder on a linked runner.
type Relays struct {
	Home    string
	Runners Runners
	Log     func(format string, a ...any)
	// Retry is how long a relay whose link ended waits before it reads again; 0 is a second.
	Retry time.Duration

	mu     sync.Mutex
	relays map[string]*relay // by agent key
}

// Run keeps the relays every tick until ctx ends, then stops them.
func (m *Relays) Run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		m.Sync()
		select {
		case <-ctx.Done():
			m.mu.Lock()
			all := m.relays
			m.relays = nil
			m.mu.Unlock()
			for _, r := range all {
				r.stop()
			}
			return
		case <-t.C:
		}
	}
}

// Sync starts a relay for each holder a linked runner lists, and stops each one whose agent's session is no longer on its runner, or
// whose linked runner no longer lists it. A runner not linked now keeps the relays of the sessions still on it.
func (m *Relays) Sync() {
	m.mu.Lock()
	nodes := map[string]bool{}
	for _, r := range m.relays {
		nodes[r.node] = false
	}
	m.mu.Unlock()
	for _, n := range m.Runners.Linked() {
		nodes[n] = true
	}
	type seen struct {
		on   map[string]string // the sessions on the node, nil when they could not be read
		live map[string]bool   // the holders it lists, nil when it was not asked or did not say
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	by := map[string]seen{}
	for node, linked := range nodes {
		wg.Add(1)
		go func() { // one runner slow to answer holds up no other
			defer wg.Done()
			var sn seen
			on, err := m.Runners.SessionsOn(node)
			if err != nil {
				m.log("chatrelay: the sessions on %s could not be read: %v", node, err)
			} else {
				sn.on = on
			}
			if linked && len(on) > 0 {
				if got, err := m.Runners.Quick(node, "runner.chat.list", nil); err == nil {
					sn.live = map[string]bool{}
					list, _ := got["holders"].([]any)
					for _, v := range list {
						if s, ok := v.(string); ok {
							sn.live[s] = true
						}
					}
				}
			}
			mu.Lock()
			by[node] = sn
			mu.Unlock()
		}()
	}
	wg.Wait()
	type want struct{ node, name string }
	wanted := map[string]want{} // by key: a session on node whose holder is listed, or that its node cannot say of now
	for node, sn := range by {
		for opened, key := range sn.on {
			name := filepath.Base(paths.ChatSocket("", opened))
			if sn.live == nil || sn.live[name] {
				wanted[key] = want{node, name}
			}
		}
	}
	m.mu.Lock()
	if m.relays == nil {
		m.relays = map[string]*relay{}
	}
	var gone []*relay
	for key, r := range m.relays {
		w, ok := wanted[key]
		if ok && w == (want{r.node, r.name}) || !ok && by[r.node].on == nil {
			continue
		}
		gone = append(gone, r)
		delete(m.relays, key)
	}
	for key, w := range wanted { // a session its node could not list is kept, not started
		if sn := by[w.node]; sn.live == nil && m.relays[key] == nil {
			delete(wanted, key)
		}
	}
	var start []string
	for key, w := range wanted {
		if m.relays[key] == nil {
			start = append(start, key)
			m.relays[key] = &relay{m: m, node: w.node, name: w.name, sock: paths.ChatSocket(m.Home, key)}
		}
	}
	m.mu.Unlock()
	for _, r := range gone {
		r.stop()
	}
	for _, key := range start {
		m.mu.Lock()
		r := m.relays[key]
		m.mu.Unlock()
		if r == nil {
			continue
		}
		if err := r.start(); err != nil {
			m.log("chatrelay: %s's holder on %s is not relayed: %v", key, r.node, err)
			m.mu.Lock()
			if m.relays[key] == r {
				delete(m.relays, key)
			}
			m.mu.Unlock()
		}
	}
}

func (m *Relays) log(format string, a ...any) {
	if m.Log != nil {
		m.Log(format, a...)
	}
}

func (m *Relays) retry() time.Duration {
	if m.Retry > 0 {
		return m.Retry
	}
	return time.Second
}

// relay is one runner holder served at sock.
type relay struct {
	m          *Relays
	node, name string
	sock       string

	ln      net.Listener
	mine    os.FileInfo
	mu      sync.Mutex
	writeMu sync.Mutex
	reader  net.Conn
	// unsettled is each line whose write may have been taken, as it was sent, by the name it is known by.
	unsettled map[string]preparedLine
	settled   []string
	done      chan struct{}
	once      sync.Once
}

func (r *relay) start() error {
	if holder.Alive(r.sock) {
		return errors.New("a holder already serves " + r.sock)
	}
	if err := os.MkdirAll(filepath.Dir(r.sock), 0o700); err != nil {
		return err
	}
	_ = os.Remove(r.sock)
	ln, err := net.Listen("unix", r.sock)
	if err != nil {
		return err
	}
	ln.(*net.UnixListener).SetUnlinkOnClose(false)
	r.ln, r.done = ln, make(chan struct{})
	if r.mine, err = os.Stat(r.sock); err != nil {
		ln.Close()
		return err
	}
	if err := os.WriteFile(holder.PidFile(r.sock), []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		ln.Close()
		os.Remove(r.sock)
		return err
	}
	go r.serve()
	return nil
}

// stop ends the relay: its reader sees its holder gone.
func (r *relay) stop() {
	r.once.Do(func() {
		if r.done == nil {
			return
		}
		close(r.done)
		r.ln.Close()
		r.mu.Lock()
		if r.reader != nil {
			r.reader.Close()
		}
		r.mu.Unlock()
		if now, err := os.Stat(r.sock); err == nil && r.mine != nil && os.SameFile(r.mine, now) {
			os.Remove(r.sock)
			os.Remove(holder.PidFile(r.sock))
		}
	})
}

func (r *relay) serve() {
	for {
		c, err := r.ln.Accept()
		if err != nil {
			return
		}
		go r.client(c)
	}
}

func (r *relay) client(c net.Conn) {
	br := bufio.NewReader(c)
	var req holder.Request
	line, err := br.ReadBytes('\n')
	if err != nil || json.Unmarshal(line, &req) != nil {
		c.Close()
		return
	}
	switch {
	case req.Read != nil:
		r.read(c, br, *req.Read, plainRead)
	case req.Attach != nil:
		r.read(c, br, *req.Attach, attachedRead)
	case req.Write != nil:
		key := fmt.Sprintf("%x", sha256.Sum256([]byte(*req.Write)))
		r.prepareWrite(c, br, *req.Write, "\x00"+key, func(line string) holder.Reply {
			return r.tell("runner.chat.write", map[string]any{"holder": r.name, "line": line})
		})
	case req.Close:
		answer(c, r.tell("runner.chat.close", map[string]any{"holder": r.name}))
	case req.Identify:
		answer(c, r.identify())
	case req.Bound != nil:
		write := *req.Bound
		key := fmt.Sprintf("%x", sha256.Sum256([]byte(write.Line)))
		r.prepareWrite(c, br, write.Line, write.Instance+"\x00"+key, func(line string) holder.Reply {
			write.Line = line
			return r.writeBound(write)
		})
	default:
		c.Close()
	}
}

// prepareWrite makes the line the runner is given and sends it. A line is made anew at each try and can differ (a file it names came
// or went), and the holder identifies a line by its bytes: so after a write that may have been taken, the
// line as it was sent is sent again, whatever Of the runner knows.
func (r *relay) prepareWrite(c net.Conn, br *bufio.Reader, line, of string, send func(string) holder.Reply) {
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		_, _ = br.ReadByte()
	}()
	prepared, err := r.m.Runners.ChatLineForRunner(r.node, line)
	if err != nil {
		answer(c, holder.Reply{Err: err.Error()})
		return
	}
	if previous, again := r.unsettledLine(of); again {
		prepared = previous
	}
	select {
	case <-gone:
		c.Close()
	default:
		rep := send(prepared)
		r.keepUnsettled(of, prepared, rep)
		answer(c, rep)
	}
}

// Whether a reader is told the instance before its records.
const (
	plainRead    = false
	attachedRead = true
)

// read serves the holder's records after from to c, reading them from the runner, until c or the relay ends. A new reader takes the
// place of the one before. A link that ends is read again from the last record c was given. With attach, c is told the holder's
// instance before any record, or an empty one for a holder the runner knows to be from before Attach, or ends when the runner cannot
// say it now.
func (r *relay) read(c net.Conn, br *bufio.Reader, from int64, attach bool) {
	r.mu.Lock()
	if r.reader != nil {
		r.reader.Close()
	}
	r.reader = c
	r.mu.Unlock()
	defer c.Close()
	over := make(chan struct{})
	defer close(over)
	q := &queue{wake: make(chan struct{}, 1)}
	a := &acks{r: r, now: make(chan struct{}, 1)}
	gone := make(chan struct{})
	go a.take(c, br, gone)
	go a.forward(over)
	if !attach {
		go q.drain(c, over)
	}
	sent := from
	var pid int64 // the runner holder's process: another one at its name is a new holder, whose records start over
	for {
		ended := make(chan struct{})
		var endOnce sync.Once
		on := func(p map[string]any) {
			if m, _ := p["method"].(string); m == "ended" {
				endOnce.Do(func() { close(ended) })
				return
			}
			s, _ := p["record"].(string)
			var rec holder.Record
			if json.Unmarshal([]byte(s), &rec) != nil {
				return
			}
			if !q.is(rec.ID) {
				c.Close() // another instance's records are never given: this reader's holder is gone
				return
			}
			q.push(rec)
		}
		reply, id, stop, err := r.m.Runners.Stream(r.node, "runner.chat.read", map[string]any{"holder": r.name, "from": q.last(sent)}, on,
			func() { endOnce.Do(func() { close(ended) }) })
		if err == nil {
			said, told := reply["instance"]
			instance, _ := said.(string)
			legacy := !told || reply["legacy"] == true // a runner from before instances, or its proof of an old holder
			got := asInt(reply["pid"])
			if !q.is(instance) || pid != 0 && got != pid || attach && instance == "" && !legacy {
				stop()
				return // c ends, as a holder's reader does when its holder goes
			}
			pid = got
			if attach {
				attach = false
				if legacy {
					instance = ""
				}
				if _, err := c.Write(holder.Hello(instance, r.node)); err != nil {
					stop()
					return
				}
				go q.drain(c, over)
			}
			a.on(id)
			select {
			case <-ended:
			case <-gone:
			case <-r.done:
			}
			select {
			case <-gone: // the reader's last ack (an exit's) goes before the stream ends, so the holder can end
				a.tell(id)
			default:
			}
			stop()
			a.on("")
		}
		if attach {
			return
		}
		select {
		case <-gone:
			return
		case <-r.done:
			return
		case <-time.After(r.m.retry()):
		}
		sent = q.last(sent)
	}
}

func asInt(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	case json.Number:
		i, _ := n.Int64()
		return i
	}
	return 0
}
