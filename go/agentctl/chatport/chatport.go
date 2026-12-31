// Package chatport is the delivery port of agents whose sessions run in Chat mode, under a holder: every message is a line on the
// session's stream under the uuid of its operation, and the CLI's own receipts for that uuid confirm it. Now is written at once (the CLI
// takes it into the running turn); Queue is held until the turn ends. It also answers what the CLI asks of the host, so it never waits.
// The holder's socket is open to the user the daemon and the agents run as, like everything under the home.
package chatport

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/agentctl/holder"
)

// NoAnswer is the no to a tool ask nothing could answer.
const NoAnswer = "Nobody could answer this permission ask; work without this tool or ask the person in your reply."

// Port delivers to Chat agents.
type Port struct {
	// Chat is agent's Chat mode, nil when its sessions run in a terminal.
	Chat func(agent string) agent.Chat
	// Socket is where agent's holder serves.
	Socket func(agent string) string
	// OnDelivered: the CLI took op. OnFailed: it refused or dropped it (written), or it could not be written.
	OnDelivered func(agent, op string)
	OnFailed    func(agent, op, why string, written bool)
	// OnSession is told the session id the CLI runs under; OnTurnEnd that a turn ended. Either may be nil.
	OnSession   func(agent, id string)
	SaveSession func(agent, id string) error
	OnTurnEnd   func(agent string, failed bool)
	// OnRows persists a whole record before the holder is acknowledged.
	OnRows  func(agent, holder string, seq int64, rows []agent.Row) error
	OnUsage func(agent string, usage agent.Usage) error
	LogRows func(agent string, err error)
	// LogSkipped is told of a record dropped because its write failed for good.
	LogSkipped func(agent, holder string, seq int64, err error)
	// OnRead is told that a reader of agent's holder opened, so the asks the holder gives again are read from now. Nil tells nothing.
	OnRead func(agent string)
	// Ask is a person's answer to a tool ask, waited for until ctx ends (the session went, or the CLI took the ask back); ok false is no
	// answer. A ctx whose cause is agent.ErrAskHeld ended because the reader went while the CLI still waits. Nil answers every ask no.
	Ask func(ctx context.Context, agent string, ask agent.Event) (a agent.AskAnswer, ok bool)
	// Write and Open reach the holder; nil is package holder.
	Write func(socket string, line []byte) error
	Open  func(ctx context.Context, socket string, from int64) (*holder.Reader, error)

	mu     sync.Mutex
	agents map[string]*session
	// waited, when set, is told each ask whose wait has ended and cleaned up after itself.
	waited func(request string)
}

type held struct{ op, text string }

type session struct {
	watching bool
	dialing  bool
	ready    bool
	// active are the commands written or started and not yet finished, by uuid: a turn runs while any is.
	active   map[string]bool
	held     []held
	ops      map[string]string // uuid -> op written and not yet confirmed
	receipts map[string]delivery.Receipt
	// What the stream last said: the turn ("" before it said), the background work, and the usage limit.
	state      string
	tasks      []agent.Task
	tasksKnown bool
	limit      agent.Limit
	// asks are the tool asks waiting for an answer, by request id: the record that brought each is not acknowledged until it is answered,
	// so a daemon that restarts reads it again. The CLI asks one at a time, so a newer ask or a turn's end means an older one is stale.
	asks map[string]*pendingAsk
	// reader is the holder read now, and seen the last record it handled: an answer acknowledges up to it once written.
	reader *holder.Reader
	seen   int64
	// ackedFor is the last handled record an acknowledgement has been sent for.
	ackedFor int64
}

type pendingAsk struct {
	seq    int64
	cancel context.CancelCauseFunc
}

func (p *Port) state(a string) *session {
	if p.agents == nil {
		p.agents = map[string]*session{}
	}
	s := p.agents[a]
	if s == nil {
		s = &session{ops: map[string]string{}, receipts: map[string]delivery.Receipt{}, active: map[string]bool{}, asks: map[string]*pendingAsk{}}
		p.agents[a] = s
	}
	return s
}

func (p *Port) write(socket string, line []byte) error {
	if p.Write != nil {
		return p.Write(socket, line)
	}
	return holder.Write(socket, line)
}

// Structured: a Chat agent is always delivered to through this port.
func (p *Port) Structured(a string) bool { return p.Chat(a) != nil }

// Live says whether the agent's holder answers.
func (p *Port) Live(a string) bool {
	if p.Chat(a) == nil {
		return false
	}
	p.mu.Lock()
	s := p.state(a)
	watching := s.watching
	p.mu.Unlock()
	return watching
}

// Send writes text under op's uuid: Now at once, Queue at once when no turn runs, else held until the turn ends. The same op twice
// writes once. An error means nothing was written.
func (p *Port) Send(a, op, text string, d delivery.Delivery) (delivery.Receipt, error) {
	c := p.Chat(a)
	if c == nil {
		return delivery.Receipt{}, errors.New(a + " does not run in Chat mode")
	}
	uuid := delivery.UUIDFor(op)
	p.mu.Lock()
	s := p.state(a)
	if r, ok := s.receipts[op]; ok {
		p.mu.Unlock()
		return r, nil
	}
	if !s.watching {
		p.mu.Unlock()
		return delivery.Receipt{}, errors.New(a + " has no live Chat session")
	}
	if d == delivery.Queue && len(s.active) > 0 {
		s.held = append(s.held, held{op, text})
		r := delivery.Receipt{Op: op, UUID: uuid, State: delivery.Queued}
		s.receipts[op] = r
		p.mu.Unlock()
		return r, nil
	}
	// Recorded before the write: the CLI's frames for it can come before the write returns, and a second Send of op finds it.
	r := delivery.Receipt{Op: op, UUID: uuid, State: delivery.Sent}
	s.ops[uuid], s.receipts[op], s.active[uuid] = op, r, true
	p.mu.Unlock()
	if err := p.write(p.Socket(a), c.UserLine(uuid, text)); err != nil {
		p.mu.Lock()
		delete(s.ops, uuid)
		delete(s.receipts, op)
		delete(s.active, uuid)
		p.mu.Unlock()
		p.release(a)
		return delivery.Receipt{}, err
	}
	return r, nil
}

// Withdraw takes back a held message; ok is whether it was held (also on a repeat).
func (p *Port) Withdraw(a, op string) (delivery.Receipt, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.state(a)
	for i, h := range s.held {
		if h.op == op {
			s.held = append(s.held[:i], s.held[i+1:]...)
			r := delivery.Receipt{Op: op, UUID: delivery.UUIDFor(op), State: delivery.Withdrawn}
			s.receipts[op] = r
			return r, true, nil
		}
	}
	r := s.receipts[op]
	return r, r.State == delivery.Withdrawn, nil
}

// Promote writes a held message now.
func (p *Port) Promote(a, op string) (delivery.Receipt, error) {
	p.mu.Lock()
	s := p.state(a)
	var text string
	found := false
	for i, h := range s.held {
		if h.op == op {
			text, found = h.text, true
			s.held = append(s.held[:i], s.held[i+1:]...)
			delete(s.receipts, op)
			break
		}
	}
	r := s.receipts[op]
	p.mu.Unlock()
	if !found {
		return r, nil
	}
	got, err := p.Send(a, op, text, delivery.Now)
	if err != nil { // not written: it stays held
		p.mu.Lock()
		s.held = append([]held{{op, text}}, s.held...)
		s.receipts[op] = delivery.Receipt{Op: op, UUID: delivery.UUIDFor(op), State: delivery.Queued}
		p.mu.Unlock()
	}
	return got, err
}

// Rewatch takes op, written by an earlier daemon, back into what the receipts confirm. False when agent is not a Chat agent.
func (p *Port) Rewatch(a, op string, _ time.Time) bool {
	if p.Chat(a) == nil { // Chat is nil once the holder is gone
		return false
	}
	p.mu.Lock()
	p.state(a).ops[delivery.UUIDFor(op)] = op
	p.mu.Unlock()
	return true
}

// Interrupt stops the running turn.
func (p *Port) Interrupt(a string) error {
	c := p.Chat(a)
	if c == nil {
		return errors.New(a + " does not run in Chat mode")
	}
	return p.write(p.Socket(a), c.InterruptLine(fmt.Sprintf("hl_interrupt_%d", time.Now().UnixNano())))
}

// Close ends the session's input: the CLI finishes its turn and exits.
func (p *Port) Close(a string) error {
	if p.Chat(a) == nil {
		return errors.New(a + " does not run in Chat mode")
	}
	return holder.CloseInput(p.Socket(a))
}

// Ready says the session has answered the line that opened it.
func (p *Port) Ready(a string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.state(a).ready
}

// Watch reads agent's holder until it ends, unless a reader already does. It returns at once.
func (p *Port) Watch(ctx context.Context, a string) {
	c := p.Chat(a)
	if c == nil {
		return
	}
	p.mu.Lock()
	s := p.state(a)
	if s.watching || s.dialing {
		p.mu.Unlock()
		return
	}
	s.dialing = true
	p.mu.Unlock()
	open := p.Open
	if open == nil {
		open = holder.Open
	}
	r, err := open(ctx, p.Socket(a), 0)
	p.mu.Lock()
	s.dialing = false
	s.watching = err == nil
	p.mu.Unlock()
	if err == nil {
		if p.OnRead != nil {
			p.OnRead(a)
		}
		go p.read(ctx, a, c, r)
	}
}

func (p *Port) read(ctx context.Context, a string, c agent.Chat, r *holder.Reader) {
	why := agent.ErrAskHeld // the CLI still waits on its asks unless the holder says it exited
	defer func() {
		r.Close()
		p.mu.Lock()
		s := p.state(a)
		s.watching, s.ready, s.active = false, false, map[string]bool{}
		s.state, s.tasks, s.tasksKnown, s.limit = "", nil, false, agent.Limit{}
		lost, unsent, asks := s.ops, s.held, s.asks
		s.ops, s.held, s.receipts, s.asks = map[string]string{}, nil, map[string]delivery.Receipt{}, map[string]*pendingAsk{}
		s.reader, s.seen, s.ackedFor = nil, 0, 0
		p.mu.Unlock()
		for _, ask := range asks {
			ask.cancel(why)
		}
		for _, op := range lost {
			p.failed(a, op, "the session ended before it took the message", true)
		}
		for _, h := range unsent {
			p.failed(a, h.op, "the session ended while the message waited for its turn", false)
		}
	}()
	p.mu.Lock()
	p.state(a).reader = r
	p.mu.Unlock()
	for {
		rec, err := r.Next()
		if err != nil {
			return
		}
		if rec.Holder == "exit" { // the CLI is gone, and with it every ask: all of it is read
			_ = r.Ack(rec.Seq)
			why = nil
			return
		}
		if !p.rows(ctx, a, c, rec) {
			return
		}
		p.handle(a, c, rec)
		p.mu.Lock()
		p.state(a).seen = rec.Seq
		p.mu.Unlock()
		p.ack(a)
	}
}

// canPass is whether a write error can end by itself: the database is busy or locked, or a deadline ran out.
func canPass(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	text := err.Error()
	return strings.Contains(text, "SQLITE_BUSY") || strings.Contains(text, "SQLITE_LOCKED") ||
		strings.Contains(text, "database is locked") || strings.Contains(text, "database table is locked")
}

func (p *Port) rows(ctx context.Context, name string, chat agent.Chat, rec holder.Record) bool {
	if len(rec.Line) == 0 {
		return true
	}
	var rows []agent.Row
	if reader, ok := chat.(agent.ChatRows); ok && p.OnRows != nil {
		rows = reader.Rows(rec.Line)
	}
	var usage agent.Usage
	hasUsage := false
	if reader, ok := chat.(agent.ChatUsage); ok && p.OnUsage != nil {
		usage, hasUsage = reader.Usage(rec.Line)
	}
	event := chat.Read(rec.Line)
	hasSession := p.SaveSession != nil && event.Kind == agent.EventInit && event.SessionID != ""
	if len(rows) == 0 && !hasUsage && !hasSession {
		return true
	}
	delay := 100 * time.Millisecond
	var lastLog time.Time
	failed := false
	for {
		var err error
		if hasSession {
			err = p.SaveSession(name, event.SessionID)
		}
		if err == nil && len(rows) > 0 {
			err = p.OnRows(name, rec.ID, rec.Seq, rows)
		}
		if err == nil && hasUsage {
			err = p.OnUsage(name, usage)
		}
		if err == nil {
			if failed && p.LogRows != nil {
				p.LogRows(name, nil)
			}
			return true
		}
		if !canPass(err) {
			// a bad row or a constraint fails the same way every time: one record must not stop the reader for good
			if p.LogSkipped != nil {
				p.LogSkipped(name, rec.ID, rec.Seq, err)
			}
			if failed && p.LogRows != nil {
				p.LogRows(name, nil)
			}
			return true
		}
		failed = true
		if p.LogRows != nil && (lastLog.IsZero() || time.Since(lastLog) >= time.Minute) {
			p.LogRows(name, err)
			lastLog = time.Now()
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return false
		case <-timer.C:
		}
		delay = min(delay*2, 5*time.Second)
	}
}

func (p *Port) handle(a string, c agent.Chat, rec holder.Record) {
	if rec.Holder == "ready" {
		p.mu.Lock()
		p.state(a).ready = true
		p.mu.Unlock()
		return
	}
	if len(rec.Line) == 0 {
		return
	}
	ev := c.Read(rec.Line)
	switch ev.Kind {
	case agent.EventInit:
		if p.OnSession != nil && ev.SessionID != "" {
			p.OnSession(a, ev.SessionID)
		}
	case agent.EventCommand:
		switch ev.State {
		case "queued", "started":
			p.setActive(a, ev.UUID, true)
			p.confirm(a, ev.UUID)
		case "completed":
			p.confirm(a, ev.UUID)
			p.finished(a, ev.UUID)
		case "cancelled", "discarded", "refused":
			if op := p.take(a, ev.UUID); op != "" {
				p.failed(a, op, "the session "+ev.State+" it", true)
			}
			p.finished(a, ev.UUID)
		}
	case agent.EventEcho:
		p.confirm(a, ev.UUID)
	case agent.EventResult:
		p.cancelAsks(a, "")
		if p.OnTurnEnd != nil {
			p.OnTurnEnd(a, ev.IsError)
		}
		p.release(a)
	case agent.EventState:
		p.mu.Lock()
		p.state(a).state = ev.State
		p.mu.Unlock()
	case agent.EventBackground:
		p.mu.Lock()
		s := p.state(a)
		s.tasks, s.tasksKnown = ev.Tasks, true
		p.mu.Unlock()
	case agent.EventLimit:
		p.mu.Lock()
		p.state(a).limit = ev.Limit
		p.mu.Unlock()
	case agent.EventAsk:
		p.ask(a, c, ev, rec.Seq)
	case agent.EventCancel:
		p.mu.Lock()
		if ask, ok := p.state(a).asks[ev.Request]; ok {
			ask.cancel(nil)
		}
		p.mu.Unlock()
	case agent.EventRequest:
		_ = p.write(p.Socket(a), c.Unserved(ev))
	}
}

// ask waits for the answer to a tool ask apart from the reader, which goes on meanwhile, and writes it. An ask already waiting (read
// again after a reconnect) is left to the wait it has; an older one is stale and goes.
func (p *Port) ask(a string, c agent.Chat, ev agent.Event, seq int64) {
	p.mu.Lock()
	s := p.state(a)
	if _, dup := s.asks[ev.Request]; dup {
		p.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	me := &pendingAsk{seq: seq, cancel: cancel}
	s.asks[ev.Request] = me
	p.mu.Unlock()
	p.cancelAsks(a, ev.Request)
	// mine is whether the entry for the request is still this wait's: a reader after this one may hold one of its own.
	mine := func(drop bool) bool {
		p.mu.Lock()
		defer p.mu.Unlock()
		ok := s.asks[ev.Request] == me
		if ok && drop {
			delete(s.asks, ev.Request)
		}
		return ok
	}
	go func() {
		defer cancel(nil)
		if p.waited != nil {
			defer p.waited(ev.Request)
		}
		answer, ok := agent.AskAnswer{Message: NoAnswer}, true
		if p.Ask != nil {
			answer, ok = p.Ask(ctx, a, ev)
		}
		if ctx.Err() != nil || !mine(false) { // the session went, or the CLI took the ask back: nothing to answer
			mine(true)
			return
		}
		if !ok {
			answer = agent.AskAnswer{Message: NoAnswer}
		}
		// Written before the entry goes, so nothing is acknowledged past the ask until its answer is on the stream.
		_ = p.write(p.Socket(a), c.Answer(ev, answer))
		mine(true)
		p.ack(a)
	}()
}

// cancelAsks ends the waits of a's asks other than keep.
func (p *Port) cancelAsks(a, keep string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for id, ask := range p.state(a).asks {
		if id != keep {
			ask.cancel(nil)
		}
	}
}

// ack acknowledges a's records up to the last one handled, short of the first ask still waiting.
func (p *Port) ack(a string) {
	p.mu.Lock()
	s := p.state(a)
	r, n := s.reader, s.seen
	p.mu.Unlock()
	if r == nil {
		return
	}
	_ = r.Ack(p.ackable(a, n))
	p.mu.Lock()
	if s.reader == r && n > s.ackedFor {
		s.ackedFor = n
	}
	p.mu.Unlock()
}

// ackable is how far a's records may be acknowledged once seq is handled: up to the first ask still waiting.
func (p *Port) ackable(a string, seq int64) int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, ask := range p.state(a).asks {
		if ask.seq <= seq {
			seq = ask.seq - 1
		}
	}
	return seq
}

func (p *Port) setActive(a, uuid string, on bool) {
	if uuid == "" {
		return
	}
	p.mu.Lock()
	if on {
		p.state(a).active[uuid] = true
	} else {
		delete(p.state(a).active, uuid)
	}
	p.mu.Unlock()
}

// finished is a command's end: once none is left running, the held messages go.
func (p *Port) finished(a, uuid string) {
	p.setActive(a, uuid, false)
	p.release(a)
}

func (p *Port) take(a, uuid string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.state(a)
	op := s.ops[uuid]
	delete(s.ops, uuid)
	if op != "" {
		r := s.receipts[op]
		r.State = delivery.Confirmed
		s.receipts[op] = r
	}
	return op
}

func (p *Port) confirm(a, uuid string) {
	if op := p.take(a, uuid); op != "" && p.OnDelivered != nil {
		p.OnDelivered(a, op)
	}
}

func (p *Port) failed(a, op, why string, written bool) {
	if p.OnFailed != nil {
		p.OnFailed(a, op, why, written)
	}
}

// release lets the held messages go, in order, once no command runs: the first starts the next turn, and those after it wait in the
// CLI's own queue behind it. A result with commands still running (one that joined the turn finishes later) releases nothing.
func (p *Port) release(a string) {
	p.mu.Lock()
	s := p.state(a)
	if len(s.active) > 0 {
		p.mu.Unlock()
		return
	}
	next := s.held
	s.held = nil
	for _, h := range next {
		delete(s.receipts, h.op)
	}
	p.mu.Unlock()
	for _, h := range next {
		if _, err := p.Send(a, h.op, h.text, delivery.Now); err != nil {
			const written = false
			go p.failed(a, h.op, err.Error(), written)
		}
	}
}

// Run watches each agent names lists whose holder is up, every tick, until ctx ends: a session just launched and one a restarted
// daemon finds are read the same way.
func (p *Port) Run(ctx context.Context, names func() []string, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		for _, a := range names() {
			if !p.Live(a) {
				p.Watch(ctx, a)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Idle is whether agent's session is between turns, as its stream last said; known is false while it has not said.
func (p *Port) Idle(a string) (idle, known bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	st := p.peek(a).state
	return st == "idle", st != ""
}

// peek is a's state without keeping one for an agent never seen.
func (p *Port) peek(a string) session {
	if s := p.agents[a]; s != nil {
		return *s
	}
	return session{}
}

// Background is the work agent's session still runs behind its turn; known is false while its stream has not listed it.
func (p *Port) Background(a string) ([]agent.Task, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.peek(a)
	return slices.Clone(s.tasks), s.tasksKnown
}

// Limit is the usage limit agent's session last heard of.
func (p *Port) Limit(a string) agent.Limit {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.peek(a).limit
}

// StopTask asks the session to stop the one piece of background work id; an error when its stream lists work and not that.
func (p *Port) StopTask(a, id string) error {
	c := p.Chat(a)
	if c == nil {
		return errors.New(a + " does not run in Chat mode")
	}
	if tasks, known := p.Background(a); known && !slices.ContainsFunc(tasks, func(t agent.Task) bool { return t.ID == id }) {
		return errors.New("its stream does not list " + id + " (it may have ended)")
	}
	line := c.StopTaskLine(fmt.Sprintf("hl_stop_%d", time.Now().UnixNano()), id)
	if len(line) == 0 {
		return errors.New("this session cannot stop one piece of its background work")
	}
	return p.write(p.Socket(a), line)
}

// StopBackground asks the session to stop each piece of background work it listed, or while it has listed none, each of ids; n is how
// many were asked.
func (p *Port) StopBackground(a string, ids []string) (n int, err error) {
	c := p.Chat(a)
	if c == nil {
		return 0, errors.New(a + " does not run in Chat mode")
	}
	if tasks, known := p.Background(a); known {
		ids = ids[:0:0]
		for _, t := range tasks {
			ids = append(ids, t.ID)
		}
	}
	stamp := time.Now().UnixNano()
	for i, id := range ids {
		line := c.StopTaskLine(fmt.Sprintf("hl_stop_%d_%d", stamp, i), id)
		if len(line) == 0 {
			continue
		}
		if err := p.write(p.Socket(a), line); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
