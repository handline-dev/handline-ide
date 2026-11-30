package reads

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/addr"
)

// tempTalk tells what a person's view of a task leaves out: the talk between an agent and its own temps, which agents still read.
type tempTalk map[string]string // temp's key -> the key of the agent it was hired from

func loadTempTalk(q db.Q) (tempTalk, error) {
	m, err := team.Temps(q)
	return tempTalk(m), err
}

// between is whether a and b are an agent and one of its own temps, either way.
func (t tempTalk) between(a, b string) bool {
	return a != "" && b != "" && (t[a] == b || t[b] == a)
}

// comment is whether a comment by author is such talk: a temp's, or an agent's that names only its own temps.
func (t tempTalk) comment(author, body string) bool {
	if t[author] != "" {
		return true
	}
	named := addr.Refs(body)
	for _, k := range named {
		if t[k] != author {
			return false
		}
	}
	return len(named) > 0
}

// tempTalkSQL is the chat lists' form of between for agent's chat: a request either way between it and one of its own temps.
const tempTalkSQL = "((requester = ? AND target IN (SELECT 'a' || id FROM agents WHERE hired_from = ?))" +
	" OR (target = ? AND requester IN (SELECT 'a' || id FROM agents WHERE hired_from = ?)))"
