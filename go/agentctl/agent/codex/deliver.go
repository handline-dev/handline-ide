package codex

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/delivery"
)

// Deliver types a message into the codex session's terminal (codex has no inbox) and confirms it once the session's transcript records
// it as a message from the person; one the transcript has not shown within the wait is settled as written, maybe not read. A message
// typed mid-turn is taken by codex as the turn goes on, and shows in the transcript then. Queue waits for the turn to end.
func (Driver) Deliver(env agent.DeliverEnv) agent.Port {
	return &Port{env: env, now: time.Now, poll: time.Second, wait: 10 * time.Minute,
		receipts: map[string]delivery.Receipt{}, typing: map[string]bool{}, queues: map[string][]held{}}
}

type held struct{ op, text string }

type Port struct {
	env        agent.DeliverEnv
	now        func() time.Time
	poll, wait time.Duration

	mu       sync.Mutex
	receipts map[string]delivery.Receipt // agent+"\x00"+op
	typing   map[string]bool             // ops being typed now
	queues   map[string][]held           // agent -> held messages in send order
}

func (*Port) Structured(string) bool { return true }

func (p *Port) Live(a string) bool {
	if p.env.Where == nil {
		return false
	}
	_, err := p.env.Where(a)
	return err == nil
}

// Send types Now immediately and holds Queue until the session is idle. An error means nothing was typed.
func (p *Port) Send(a, op, text string, mode delivery.Delivery) (delivery.Receipt, error) {
	idle := mode != delivery.Queue || p.env.TurnIdle == nil || p.env.TurnIdle(a)
	k := a + "\x00" + op
	p.mu.Lock()
	if r, ok := p.receipts[k]; ok {
		p.mu.Unlock()
		return r, nil
	}
	if p.typing[k] { // the first Send of op is typing it now
		p.mu.Unlock()
		return delivery.Receipt{Op: op, UUID: delivery.UUIDFor(op), State: delivery.Sent}, nil
	}
	queue, watching := p.queues[a]
	if mode == delivery.Queue && (!idle || len(queue) > 0) {
		r := delivery.Receipt{Op: op, UUID: delivery.UUIDFor(op), State: delivery.Queued}
		p.receipts[k] = r
		p.queues[a] = append(queue, held{op, text})
		p.mu.Unlock()
		if !watching {
			go p.release(a)
		}
		return r, nil
	}
	p.typing[k] = true
	p.mu.Unlock()
	r, err := p.typeIn(a, op, text)
	p.mu.Lock()
	delete(p.typing, k)
	if err == nil {
		p.receipts[k] = r
	}
	p.mu.Unlock()
	return r, err
}

func (p *Port) typeIn(a, op, text string) (delivery.Receipt, error) {
	if p.env.Where == nil || p.env.TypeIn == nil {
		return delivery.Receipt{}, errors.New(a + ": no terminal to type into")
	}
	pl, err := p.env.Where(a)
	if err != nil {
		return delivery.Receipt{}, err
	}
	file, _ := SessionFile(pl.Config, pl.Cwd, p.now())
	var from int64
	if fi, err := os.Stat(file); err == nil {
		from = fi.Size()
	}
	if err := p.env.TypeIn(a, text); err != nil {
		return delivery.Receipt{}, err
	}
	go p.confirm(a, op, strings.TrimSpace(text), file, from)
	return delivery.Receipt{Op: op, UUID: delivery.UUIDFor(op), State: delivery.Sent}, nil
}

// confirm watches the session's transcript from offset from for the typed text. The file is looked for again on every read: a session
// started since the typing has a newer one, read from its start. It gives up when the session ends.
func (p *Port) confirm(a, op, text, file string, from int64) {
	deadline := p.now().Add(p.wait)
	for p.now().Before(deadline) {
		pl, err := p.env.Where(a)
		if err != nil {
			break
		}
		if now, ok := SessionFile(pl.Config, pl.Cwd, p.now()); ok && now != file {
			file, from = now, 0
		}
		if file != "" {
			var seen bool
			if seen, from = shows(file, from, text); seen {
				if p.env.OnDelivered != nil {
					p.env.OnDelivered(a, op)
				}
				return
			}
		}
		time.Sleep(p.poll)
	}
	if p.env.OnFailed != nil {
		p.env.OnFailed(a, op, "codex's transcript did not show it", true)
	}
}

// shows is whether the whole lines of file after offset from record text as a message the person sent, and the offset read up to.
func shows(file string, from int64, text string) (bool, int64) {
	f, err := os.Open(file)
	if err != nil {
		return false, from
	}
	defer f.Close()
	if _, err := f.Seek(from, io.SeekStart); err != nil {
		return false, from
	}
	b, _ := io.ReadAll(f)
	end := bytes.LastIndexByte(b, '\n')
	if end < 0 {
		return false, from
	}
	for _, line := range bytes.Split(b[:end], []byte{'\n'}) {
		if got, ok := userText(line); ok && strings.TrimSpace(got) == text {
			return true, from + int64(end) + 1
		}
	}
	return false, from + int64(end) + 1
}

// Withdraw takes back a message that has yet to begin typing.
func (p *Port) Withdraw(a, op string) (delivery.Receipt, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	key := a + "\x00" + op
	r := p.receipts[key]
	if p.typing[key] {
		return r, false, agent.ErrWriting
	}
	if r.State == delivery.Queued {
		p.removeHeld(a, op)
		r.State = delivery.Withdrawn
		p.receipts[key] = r
	}
	return r, r.State == delivery.Withdrawn, nil
}

// Promote types a held message now. A failed write leaves it in the queue.
func (p *Port) Promote(a, op string) (delivery.Receipt, error) {
	p.mu.Lock()
	key := a + "\x00" + op
	r := p.receipts[key]
	if r.State != delivery.Queued || p.typing[key] {
		p.mu.Unlock()
		return r, nil
	}
	var text string
	for _, message := range p.queues[a] {
		if message.op == op {
			text = message.text
			break
		}
	}
	p.typing[key] = true
	p.mu.Unlock()

	r.State = delivery.Withdrawn // the ledger can retire the operation before a write starts
	write := func() error {
		var err error
		r, err = p.typeIn(a, op, text)
		return err
	}
	var err error
	if p.env.WriteHeld != nil {
		err = p.env.WriteHeld(a, op, write)
	} else {
		err = write()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.typing, key)
	if err == nil {
		p.removeHeld(a, op)
		p.receipts[key] = r
	}
	return r, err
}

func (p *Port) removeHeld(a, op string) {
	queue := p.queues[a]
	for index, message := range queue {
		if message.op == op {
			copy(queue[index:], queue[index+1:])
			queue[len(queue)-1] = held{}
			p.queues[a] = queue[:len(queue)-1]
			return
		}
	}
}

func (p *Port) release(a string) {
	ticker := time.NewTicker(p.poll)
	defer ticker.Stop()
	for range ticker.C {
		p.mu.Lock()
		queue := p.queues[a]
		if len(queue) == 0 {
			delete(p.queues, a)
			p.mu.Unlock()
			return
		}
		op := queue[0].op
		p.mu.Unlock()
		if p.env.TurnIdle(a) {
			_, _ = p.Promote(a, op) // a refused write stays queued for the next idle check
		}
	}
}
