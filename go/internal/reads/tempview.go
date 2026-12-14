package reads

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
)

// tempTalk tells what a person's view of a task leaves out: the talk between an agent and its own temps, which agents still read.
type tempTalk struct {
	hired map[string]string // temp's key -> the key of the agent it was hired from
	shown map[int64]bool    // comments put before a person: a Ready's, or one a turn to a person carries
}

// tempTalk is loadTempTalk, read once for one answer (oneAnswer). Its maps are only read.
func (e *Env) tempTalk() (tempTalk, error) {
	if e.once != nil && e.once.temps != nil {
		return *e.once.temps, nil
	}
	t, err := loadTempTalk(e.DB)
	if err == nil && e.once != nil {
		e.once.temps = &t
	}
	return t, err
}

func loadTempTalk(q db.Q) (tempTalk, error) {
	m, err := team.Temps(q)
	if err != nil || len(m) == 0 {
		return tempTalk{hired: m}, err
	}
	rows, err := query(q, "SELECT kind, COALESCE(json_extract(payload, '$.to'), '') AS \"to\", COALESCE(json_extract(payload, '$.agent'), '') AS agent, "+
		"json_extract(payload, '$.comment') AS comment FROM events WHERE kind IN (?, 'task_turn_push', 'task_turn_ask') AND json_valid(payload) "+
		"AND json_extract(payload, '$.comment') > 0", db.ReadyKind)
	if err != nil {
		return tempTalk{}, err
	}
	shown := map[int64]bool{}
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
	return tempTalk{hired: m, shown: shown}, nil
}

// between is whether a and b are an agent and one of its own temps, either way.
func (t tempTalk) between(a, b string) bool {
	return a != "" && b != "" && (t.hired[a] == b || t.hired[b] == a)
}

// comment is whether comment id by author is such talk: a temp's, or an agent's that names only its own temps, unless it was put before a person.
func (t tempTalk) comment(id int64, author, body string) bool {
	if t.shown[id] {
		return false
	}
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
