package reads

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/scheduler/settings"
)

// Reply is an agent's chat message to the person that they have not read.
type Reply struct {
	ID, At      int64
	Agent, Body string
}

// UnreadReplies is every Reply to the person the reads are for, oldest first: what founder_unread counts, less what waits for
// them, which has a notice of its own: an ask, and the message of a task whose turn is theirs.
func (e *Env) UnreadReplies() ([]Reply, error) {
	rows, err := e.mailboxRows()
	if err != nil {
		return nil, err
	}
	prefix := db.ForYouSeenOf(e.person())
	seen, err := db.CursorsWithPrefix(e.DB, prefix)
	if err != nil {
		return nil, err
	}
	var out []Reply
	for _, m := range rows {
		if m.kind == "say" && !m.gate && m.comment == 0 && m.id > seen[prefix+m.from] && actor.KindOf(m.from) == actor.Agent {
			out = append(out, Reply{ID: m.id, At: m.ts, Agent: m.from, Body: m.body})
		}
	}
	return out, nil
}

// ReplyNotice is r as a notice: the agent by the name the person uses, its words as one line, and whether it makes no sound.
func (e *Env) ReplyNotice(r Reply) (title, body string, silent bool) {
	if body = noticeLine(addr.RenderFor(e.DB, e.person(), r.Body)); body == "" { // only code, a link or a path
		body = "New message"
	}
	return addr.For(e.DB, e.person(), r.Agent), body,
		!(&settings.Settings{Home: e.Home}).Flag(NoticeSoundKey, noticeOnByDefault)
}
