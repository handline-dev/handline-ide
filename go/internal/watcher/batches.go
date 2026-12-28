package watcher

import (
	"database/sql"
	"sync"
	"time"

	"github.com/handline/handline/go/internal/push"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/protocol/devices"
)

// putGrace is how long a batch put for a phone stands in for the time it has been told up to: the note is sent and that time kept by
// the sender, and a scan between must not put the same batch again. A note lost with the queue is put again after it.
const putGrace = 2 * 60

// Batches tells each phone that holds its notices (a period, quiet days or quiet hours) what it held, as one notice that replaces the one
// before. Nothing is queued: what a phone has still to be told is read from the database each time, the open items of its person and the
// tasks done since the time it was told up to (told_until), so a daemon that was down loses nothing. It puts no event on the stream.
type Batches struct {
	Reads   *reads.Env
	Devices devices.Store
	Owner   func() (string, error) // the install's owner, whose a device with no person is
	Put     func(push.Note)
	Now     func() int64 // unix seconds; nil is the clock
	// Still is when the agents went still, 0 while one is busy; nil is busy always. A phone that gathers its notices (a period) is
	// told what it holds SettleAfter seconds after that, not only at its next slot.
	Still func() int64
	calm  int64      // calmAt as the last scan took it
	due   int64      // when the next held notice is shown; 0 when none is held
	mu    sync.Mutex // guards put, which devices.list reads from another goroutine
	put   map[string]putBatch
}

type putBatch struct{ until, at int64 }

// ScanAfterOthers: the first look runs it after the detectors that stand alone.
func (*Batches) ScanAfterOthers() {}

func (*Batches) Name() string { return "batches" }

func (*Batches) Tables() []string {
	return []string{"agent_state", "agents", "cursors", "devices", "events", "macos_ask_items", "macos_asks", "meta", "people", "prefs", "prompt_blocks",
		"requests", "task_blocks", "task_comments", "task_requests", "task_tags", "task_turns", "tasks", "workspaces"}
}

// Pending is whether a held notice has come due since the last look.
func (w *Batches) Pending() bool { return (w.due != 0 && w.now() >= w.due) || w.calmAt() != w.calm }

// calmAt is when the agents have been still for SettleAfter, a time to come while it has not lasted; 0 while one is busy.
func (w *Batches) calmAt() int64 {
	if w.Still == nil {
		return 0
	}
	since := w.Still()
	if since == 0 {
		return 0
	}
	return since + SettleAfter
}

func (w *Batches) now() int64 {
	if w.Now != nil {
		return w.Now()
	}
	return time.Now().Unix()
}

func (w *Batches) Scan(_ *sql.DB, _ Emit) error {
	w.due = 0
	w.calm = w.calmAt()
	ds, err := w.Devices.List()
	if err != nil {
		return err
	}
	owner, err := w.Owner()
	if err != nil {
		return err
	}
	for _, d := range ds {
		if d.Push == nil || d.Push.SealPub == "" || d.Notices.Level == devices.LevelNothing || !d.Notices.Holds() {
			continue
		}
		person := d.Person
		if person == "" {
			person = owner
		}
		if err := w.scan(d, person); err != nil {
			return err
		}
	}
	return nil
}

type heldNotice struct {
	shown int64 // when its schedule shows it
	kind  string
}

// held is what the phone d, whose person is person, holds for its next batch: each open notice, task done and unread chat message
// since it was told up to that its schedule held, with when each is shown; and what waits on the person.
func (w *Batches) held(d devices.Device, person string) (held []heldNotice, count int, err error) {
	told := max(d.Notices.ToldUntil, d.Created)
	w.mu.Lock()
	if p, ok := w.put[d.ID]; ok && w.now()-p.at < putGrace {
		told = max(told, p.until)
	}
	w.mu.Unlock()
	opened, count, err := w.Reads.For(person).OpenedAfter(told)
	if err != nil {
		return nil, 0, err
	}
	var calm time.Time
	if at := w.calmAt(); at > 0 {
		calm = time.Unix(at, 0)
	}
	for _, o := range opened {
		at := time.Unix(o.At, 0)
		if (o.Kind == devices.ReplyKind && !d.Notices.Replies || o.Kind != devices.ReplyKind && !d.Notices.Allows(o.Kind)) || !d.Notices.Held(at) {
			continue
		}
		held = append(held, heldNotice{d.Notices.ShownAtCalm(at, calm).Unix(), o.Kind})
	}
	return held, count, nil
}

// Held is how many notices the phone d holds now, for devices.list.
func (w *Batches) Held(d devices.Device) (int, error) {
	person := d.Person
	if person == "" {
		var err error
		if person, err = w.Owner(); err != nil {
			return 0, err
		}
	}
	held, _, err := w.held(d, person)
	return len(held), err
}

func (w *Batches) scan(d devices.Device, person string) error {
	held, count, err := w.held(d, person)
	if err != nil {
		return err
	}
	for len(held) > 0 {
		s := held[0].shown
		for _, h := range held {
			s = min(s, h.shown)
		}
		if s > w.now() {
			if w.due == 0 || s < w.due {
				w.due = s
			}
			return nil
		}
		counts, rest := map[string]int{}, held[:0:0]
		for _, h := range held {
			if h.shown <= s {
				counts[h.kind]++
			} else {
				rest = append(rest, h)
			}
		}
		w.tell(d, person, s, count, counts)
		held = rest
	}
	return nil
}

// tell puts the batch notice of counts for d, which is told up to s once it is sent.
func (w *Batches) tell(d devices.Device, person string, s int64, count int, counts map[string]int) {
	w.mu.Lock()
	if w.put == nil {
		w.put = map[string]putBatch{}
	}
	w.put[d.ID] = putBatch{s, w.now()}
	w.mu.Unlock()
	title, body := devices.BatchText(counts)
	w.Put(push.Note{Title: title, Body: body, Data: map[string]string{"kind": "requests"}, ID: devices.BatchID, Batch: true, Badge: count,
		Quiet: onlyQuiet(counts), Person: person,
		Delivery: push.NewDelivery([]string{d.ID}), At: s, Sent: func() error { return w.Devices.SetToldUntil(d.ID, s) }})
}

// onlyQuiet is whether counts hold nothing but done tasks and chat messages, which a person is not asked to answer.
func onlyQuiet(counts map[string]int) bool {
	for kind, n := range counts {
		if n > 0 && kind != "done" && kind != devices.ReplyKind {
			return false
		}
	}
	return true
}
