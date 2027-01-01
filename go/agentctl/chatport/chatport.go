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
	// SettleFailed records a failed operation durably; an error keeps the old binding so settling can be retried.
	SettleFailed func(agent, op, why string, written bool) error
	// WriteHeld records the attempt before a held message may reach the holder.
	WriteHeld func(agent, op string, write func() error) error
	// OnSession is told the session id the CLI runs under; OnTurnEnd that a turn ended. Either may be nil.
	OnSession   func(agent, id string)
	SaveSession func(agent, id, start string) error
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
	// WriteTo is Write to one holder instance only; nil is package holder.
	WriteTo func(socket, instance string, line []byte) error
	Open    func(ctx context.Context, socket string, from int64) (*holder.Reader, error)
	// Binding is the last identified holder and its physical node, kept before anything is sent.
	LoadBinding func(agent string) (string, error)
	SaveBinding func(agent, instance string) error
	Self        string
	Serves      func(agent, node, instance string) (bool, error)

	mu       sync.Mutex
	agents   map[string]*session
	wg       sync.WaitGroup
	ctx      context.Context
	stopping bool
	// waited, when set, is told each ask whose wait has ended and cleaned up after itself.
	waited func(request string)
}

type held struct{ op, text string }

type session struct {
	bound, reading, dialing, loaded, legacy, proven, settling, releasing bool
	instance, node                                                       string
	ready                                                                bool
	// active are the commands written or started and not yet finished, by uuid: a turn runs while any is.
	active        map[string]bool
	held          []held
	ops           map[string]string // uuid -> op written and not yet confirmed
	receipts      map[string]delivery.Receipt
	inflight      map[string]chan struct{}
	heldWrites    map[string]chan struct{}
	writes        uint64
	generation    uint64
	launchWaiting bool
	writeMu       sync.Mutex
	releaseMu     sync.Mutex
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
		s = &session{ops: map[string]string{}, receipts: map[string]delivery.Receipt{}, active: map[string]bool{}, asks: map[string]*pendingAsk{}, inflight: map[string]chan struct{}{}, heldWrites: map[string]chan struct{}{}}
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

// answerWrite gives the CLI an answer to an ask read from instance. A holder that told its instance takes it once, and only that
// instance: after an error that settles nothing the same call is made again, and a replacement session is told ErrReplaced. A holder
// from before instances (none told) has no such check.
func (p *Port) answerWrite(socket, instance string, line []byte) error {
	switch {
	case instance == "":
		return p.write(socket, line)
	case p.WriteTo != nil:
		return p.WriteTo(socket, instance, line)
	}
	return holder.WriteTo(socket, instance, line)
}

// Structured: a Chat agent is always delivered to through this port.
func (p *Port) Structured(a string) bool { return p.Chat(a) != nil || p.HasBinding(a) }

// Live says whether the agent's holder answers.
func (p *Port) Live(a string) bool {
	p.mu.Lock()
	s := p.state(a)
	bound, settling := s.bound, s.settling
	p.mu.Unlock()
	return settling || bound && p.Chat(a) != nil
}

// Send writes text under op's uuid: Now at once, Queue at once when no turn runs, else held until the turn ends. The same op twice
// writes once. An error means nothing was written.
func (p *Port) Send(a, op, text string, d delivery.Delivery) (delivery.Receipt, error) {
	p.mu.Lock()
	if receipt, ok := p.state(a).receipts[op]; ok {
		p.mu.Unlock()
		return receipt, nil
	}
	p.mu.Unlock()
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
	if !s.bound || !s.proven || s.legacy && !s.reading || p.stopping {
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
	writeDone := make(chan struct{})
	s.inflight[uuid] = writeDone
	p.wg.Add(1)
	instance, legacy, generation := s.instance, s.legacy, s.generation
	p.mu.Unlock()
	defer p.wg.Done()
	line := c.UserLine(uuid, text)
	var err error
	s.writeMu.Lock()
	p.mu.Lock()
	still := s.bound && s.proven && s.generation == generation && s.legacy == legacy && (!legacy || s.reading) && !p.stopping && (p.ctx == nil || p.ctx.Err() == nil)
	before := s.writes
	if still {
		s.writes++
	}
	p.mu.Unlock()
	if !still {
		err = holder.ErrReplaced
	} else if legacy {
		// A plain write may reach a replacement; only its echo confirms it, and an uncertain result is never retried.
		err = p.write(p.Socket(a), line)
	} else {
		err = p.answerWrite(p.Socket(a), instance, line)
	}
	s.writeMu.Unlock()
	p.mu.Lock()
	delete(s.inflight, uuid)
	close(writeDone)
	current, present := s.receipts[op]
	if present && current.State == delivery.Confirmed {
		p.mu.Unlock()
		return current, nil
	}
	stillBound := s.bound && s.generation == generation
	if err != nil && !errors.Is(err, holder.ErrUnsettled) {
		delete(s.ops, uuid)
		delete(s.receipts, op)
		delete(s.active, uuid)
		p.mu.Unlock()
		return delivery.Receipt{}, err
	}
	if !stillBound && s.ops[uuid] == op {
		p.mu.Unlock()
		return r, nil
	}
	p.mu.Unlock()
	if errors.Is(err, holder.ErrUnsettled) && !legacy && instance != "" {
		p.retry(a, op, uuid, instance, generation, before, line)
	}
	return r, nil
}

// Withdraw takes back a held message; ok is whether it was held (also on a repeat).
func (p *Port) Withdraw(a, op string) (delivery.Receipt, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.state(a)
	if s.settling || s.heldWrites[op] != nil {
		return s.receipts[op], false, agent.ErrWriting
	}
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
	if p.stopping {
		p.mu.Unlock()
		return delivery.Receipt{}, context.Canceled
	}
	if !s.bound || s.settling {
		p.mu.Unlock()
		return delivery.Receipt{}, errors.New("the Chat session is being settled")
	}
	var text string
	found := false
	var done chan struct{}
	for i, h := range s.held {
		if h.op == op {
			if s.heldWrites[op] != nil {
				p.mu.Unlock()
				return delivery.Receipt{}, errors.New("the held message is already being written")
			}
			text, found = h.text, true
			done = make(chan struct{})
			s.heldWrites[op] = done
			p.wg.Add(1)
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
	defer p.wg.Done()
	var got delivery.Receipt
	write := func() error {
		var err error
		got, err = p.Send(a, op, text, delivery.Now)
		return err
	}
	var err error
	if p.WriteHeld != nil {
		err = p.WriteHeld(a, op, write)
	} else {
		err = write()
	}
	if err != nil { // not written: it stays held
		p.mu.Lock()
		s.held = append([]held{{op, text}}, s.held...)
		s.receipts[op] = delivery.Receipt{Op: op, UUID: delivery.UUIDFor(op), State: delivery.Queued}
		p.mu.Unlock()
	}
	p.mu.Lock()
	delete(s.heldWrites, op)
	close(done)
	p.mu.Unlock()
	return got, err
}

// Interrupt stops the running turn.
func (p *Port) Interrupt(a string) error {
	c := p.Chat(a)
	if c == nil {
		return errors.New(a + " does not run in Chat mode")
	}
	return p.plainWrite(a, c.InterruptLine(fmt.Sprintf("hl_interrupt_%d", time.Now().UnixNano())))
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
			err = p.SaveSession(name, event.SessionID, event.Start)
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
		p.ask(a, c, ev, rec.Seq, rec.ID)
	case agent.EventCancel:
		p.mu.Lock()
		if ask, ok := p.state(a).asks[ev.Request]; ok {
			ask.cancel(nil)
		}
		p.mu.Unlock()
	case agent.EventRequest:
		_ = p.plainWrite(a, c.Unserved(ev))
	}
}

// ask waits for the answer to a tool ask apart from the reader, which goes on meanwhile, and writes it. An ask already waiting (read
// again after a reconnect) is left to the wait it has; an older one is stale and goes.
func (p *Port) ask(a string, c agent.Chat, ev agent.Event, seq int64, instance string) {
	p.mu.Lock()
	s := p.state(a)
	if p.stopping {
		p.mu.Unlock()
		return
	}
	if _, dup := s.asks[ev.Request]; dup {
		p.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	me := &pendingAsk{seq: seq, cancel: cancel}
	s.asks[ev.Request] = me
	p.wg.Add(1)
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
		defer p.wg.Done()
		defer cancel(nil)
		if p.waited != nil {
			defer p.waited(ev.Request)
		}
		answer, ok := agent.AskAnswer{Message: NoAnswer}, true
		if p.Ask != nil {
			answer, ok = p.Ask(ctx, a, ev)
		}
		if ctx.Err() != nil || !mine(false) { // the session went, or the CLI took the ask back: nothing to answer
			if mine(true) {
				p.ack(a)
			}
			return
		}
		if !ok {
			answer = agent.AskAnswer{Message: NoAnswer}
		}
		// Written before the entry goes, so nothing is acknowledged past the ask until its answer is on the stream.
		line := c.Answer(ev, answer)
		delay := 100 * time.Millisecond
		var before uint64
		first := true
		for {
			if ctx.Err() != nil || !mine(false) {
				if mine(true) {
					p.ack(a)
				}
				return
			}
			err := p.writeAskWithin(a, instance, line, &before, &first)
			if err == nil {
				break
			}
			p.mu.Lock()
			legacy := s.legacy
			p.mu.Unlock()
			if legacy && errors.Is(err, holder.ErrUnsettled) {
				<-ctx.Done() // an unbound retry could answer a replacement session
				if mine(true) {
					p.ack(a)
				}
				return
			}
			if errors.Is(err, holder.ErrReplaced) { // the CLI that asked is gone, and so is its ask
				mine(true)
				p.ack(a)
				return
			}
			if errors.Is(err, errRetryWindow) {
				<-ctx.Done() // the answer may have arrived; leave its ask unacknowledged until the CLI resolves it
				if mine(true) {
					p.ack(a)
				}
				return
			}
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				if mine(true) {
					p.ack(a)
				}
				return
			case <-timer.C:
			}
			delay = min(delay*2, 5*time.Second)
		}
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
	if p.stopping || p.ctx != nil && p.ctx.Err() != nil {
		p.mu.Unlock()
		return
	}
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
	p.mu.Unlock()
	s.releaseMu.Lock()
	defer s.releaseMu.Unlock()
	p.mu.Lock()
	if len(s.active) > 0 || !s.bound || !s.proven || s.legacy && !s.reading || p.stopping || p.ctx != nil && p.ctx.Err() != nil {
		p.mu.Unlock()
		return
	}
	next := append([]held(nil), s.held...)
	p.mu.Unlock()
	for _, h := range next {
		if _, err := p.Promote(a, h.op); err != nil {
			return
		}
	}
}

// Run watches each agent names lists whose holder is up, every tick, until ctx ends: a session just launched and one a restarted
// daemon finds are read the same way.
func (p *Port) Run(ctx context.Context, names func() []string, every time.Duration) {
	p.runContext(ctx)
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		for _, a := range names() {
			p.Watch(ctx, a)
		}
		select {
		case <-ctx.Done():
			p.stopReaders()
			return
		case <-t.C:
		}
	}
}

// Idle is whether agent's session is between turns, as its stream last said; known is false while it has not said.
func (p *Port) Idle(a string) (idle, known bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.peek(a)
	if s.launchWaiting {
		return false, false
	}
	st := s.state
	return st == "idle", st != ""
}

// NewLaunch hides the previous holder's state until a new holder is bound.
func (p *Port) NewLaunch(a string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.state(a)
	s.state, s.tasks, s.tasksKnown = "", nil, false
	s.launchWaiting = true
}

// peek is a's state without keeping one for an agent never seen.
func (p *Port) peek(a string) *session {
	if s := p.agents[a]; s != nil {
		return s
	}
	return &session{}
}

// Background is the work agent's session still runs behind its turn; known is false while its stream has not listed it.
func (p *Port) Background(a string) ([]agent.Task, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.peek(a)
	if s.launchWaiting {
		return nil, false
	}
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
	return p.plainWrite(a, line)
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
		if err := p.plainWrite(a, line); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
