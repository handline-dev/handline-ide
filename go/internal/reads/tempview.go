package reads

import (
	"slices"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/sqltext"
)

// tempTalk tells what a person's view of a task leaves out: the talk between an agent and its own temps, which agents still read.
type tempTalk struct {
	hired map[string]string // temp's key -> the key of the agent it was hired from
}

// tempTalk is the temps of every agent (team.Temps), read once for one answer (oneAnswer). Its map is only read.
func (e *Env) tempTalk() (tempTalk, error) {
	if e.once != nil && e.once.temps != nil {
		return *e.once.temps, nil
	}
	m, err := team.Temps(e.DB)
	t := tempTalk{hired: m}
	if err == nil && e.once != nil {
		e.once.temps = &t
	}
	return t, err
}

// shownSQL is the events that put a comment before a person, a Ready's or a turn's, of the comments named after it: the events_shown_comment
// index holds them by comment, so no other event's payload is read.
const shownSQL = "SELECT kind, COALESCE(json_extract(payload, '$.to'), '') AS \"to\", COALESCE(json_extract(payload, '$.agent'), '') AS agent, " +
	shownComment + " AS comment FROM events WHERE kind IN ('" + db.ReadyKind + "', 'task_turn_push', 'task_turn_ask') AND " + shownComment + " IN "

const shownComment = "CASE WHEN json_valid(payload) THEN json_extract(payload, '$.comment') END"

// withoutTempTalk is comments, rows with an id, an author and a body, less the talk between an agent and its own temps: a temp's, or an
// agent's that names only its own temps, unless it was put before a person.
func (e *Env) withoutTempTalk(comments []row) ([]row, error) {
	t, err := e.tempTalk()
	if err != nil || len(t.hired) == 0 {
		return comments, err
	}
	var talk []any
	for _, m := range comments {
		if t.talk(m.str("author"), m.str("body")) {
			talk = append(talk, m.i("id"))
		}
	}
	if len(talk) == 0 {
		return comments, nil
	}
	shown := map[int64]bool{}
	for chunk := range slices.Chunk(talk, 500) {
		rows, err := query(e.DB, shownSQL+"("+sqltext.Marks(len(chunk))+")", chunk...)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			switch r.str("kind") {
			case "task_turn_push":
				if !actor.IsPerson(r.str("to")) {
					continue
				}
			case "task_turn_ask":
				if !actor.IsPerson(r.str("agent")) {
					continue
				}
			}
			shown[r.i("comment")] = true
		}
	}
	return slices.DeleteFunc(comments, func(m row) bool { return !shown[m.i("id")] && t.talk(m.str("author"), m.str("body")) }), nil
}

// between is whether a and b are an agent and one of its own temps, either way.
func (t tempTalk) between(a, b string) bool {
	return a != "" && b != "" && (t.hired[a] == b || t.hired[b] == a)
}

// talk is whether a comment by author is such talk, unless it was put before a person: a temp's, or an agent's that names only its own temps.
func (t tempTalk) talk(author, body string) bool {
	if t.hired[author] != "" {
		return true
	}
	named := addr.Refs(body)
	for _, k := range named {
		if t.hired[k] != author {
			return false
		}
	}
	return len(named) > 0
}

// tempTalkSQL is the chat lists' form of between for agent's chat: a request either way between it and one of its own temps.
var tempTalkSQL = "((requester = ? AND target IN " + tempsOfSQL + ") OR (target = ? AND requester IN " + tempsOfSQL + "))"

var tempsOfSQL = "(SELECT 'a' || t.id FROM agents t WHERE t.hired_from = ? AND " + team.TempSQL("t") + ")"
