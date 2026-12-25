package watcher

import (
	"database/sql"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/push"
	"github.com/handline/handline/go/internal/reads"
)

// replyWait is how long an agent's chat message stays unread before a phone is told: one read on the Mac by then never reaches it.
const replyWait = 30

// Replies tells the phones of an agent's chat message its person has not read within replyWait, one notice for each agent with the newest
// in place of the older, and takes it back once nothing of the agent's is unread. It puts no event on the stream: no screen shows these. The notice an
// agent has standing is a cursor in the database, kept once the notice is sent, so what came of age, was read or was not sent yet when the
// daemon went down is told, or taken back, when it is back.
type Replies struct {
	Reads *reads.Env
	Put   func(push.Note)
	Now   func() int64     // unix seconds; nil is the clock
	due   int64            // when the next unread message comes of age; 0 when none is waiting
	put   map[string]int64 // by cursor: what was put since the start, sent or not yet; 0 is taken back
}

func (*Replies) Name() string { return "replies" }

func (*Replies) Tables() []string {
	return []string{"agents", "cursors", "people", "requests", "task_requests", "task_turns", "tasks"}
}

// Pending is whether a message has come of age since the last look.
func (w *Replies) Pending() bool { return w.due != 0 && w.now() >= w.due }

func (w *Replies) now() int64 {
	if w.Now != nil {
		return w.Now()
	}
	return time.Now().Unix()
}

func (w *Replies) Scan(_ *sql.DB, _ Emit) error {
	w.due = 0
	people, err := db.People(w.Reads.DB)
	if err != nil {
		return err
	}
	for _, p := range people {
		if err := w.scan(p); err != nil {
			return err
		}
	}
	return nil
}

func (w *Replies) scan(person string) error {
	r := w.Reads.For(person)
	unread, err := r.UnreadReplies()
	if err != nil {
		return err
	}
	prefix := "reply_notice:" + person + ":"
	standing, err := db.CursorsWithPrefix(w.Reads.DB, prefix)
	if err != nil {
		return err
	}
	for name, id := range w.put {
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		if standing[name] = id; id == 0 {
			delete(standing, name)
		}
	}
	newest, some := map[string]reads.Reply{}, map[string]bool{} // by agent: the newest of age, and whether any is unread
	for _, m := range unread {
		some[m.Agent] = true
		if at := m.At + replyWait; at <= w.now() {
			newest[m.Agent] = m
		} else if w.due == 0 || at < w.due {
			w.due = at
		}
	}
	for name := range standing {
		agent := strings.TrimPrefix(name, prefix)
		if some[agent] {
			continue // a newer one takes its place, or its own read takes it back: a withdrawal could reach the phone after the newer one
		}
		w.tell(name, 0, push.Note{Silent: true, Withdraw: replyNoticeID(agent)}, person)
	}
	for agent, m := range newest {
		if m.ID <= standing[prefix+agent] {
			continue
		}
		title, body, quiet := r.ReplyNotice(m)
		w.tell(prefix+agent, m.ID, push.Note{Title: title, Body: body, Data: map[string]string{"kind": "chat", "id": agent},
			ID: replyNoticeID(agent), Quiet: quiet, At: m.At}, person)
	}
	return nil
}

// tell puts n, and keeps id as what the cursor name has standing once it is sent: 0 for nothing.
func (w *Replies) tell(name string, id int64, n push.Note, person string) {
	if w.put == nil {
		w.put = map[string]int64{}
	}
	w.put[name] = id
	n.Reply, n.Person = true, person
	n.Sent = func() error {
		if id == 0 {
			return db.ClearCursor(w.Reads.DB, name)
		}
		return db.SetCursor(w.Reads.DB, name, id)
	}
	w.Put(n)
}

func replyNoticeID(agent string) string { return "chat:" + agent }
