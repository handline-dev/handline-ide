package compose

import (
	"errors"
	"strings"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/scheduler/lifecycle"
)

// StopForLogout keeps new sessions off acct on the machine node, "" for this one, and ends those of the agents on it there. release
// lets sessions start on it again; an error has already let go.
func (p *Parts) StopForLogout(node, acct string) (release func(), err error) {
	lc := p.LC
	release = lc.Launch.HoldLogout(node, acct)
	// Closed ones too: a start under way has recorded its account and terminal while its closed mark still stands.
	users, err := team.Accounts{Home: lc.Manager.Home}.RecordedOn(p.db, acct)
	if err != nil {
		release()
		return nil, err
	}
	var left []string
	for _, agent := range users {
		if why := p.endForLogout(agent, node); why != "" {
			left = append(left, addr.Ref(agent)+": "+why)
		}
	}
	if len(left) > 0 {
		release()
		return nil, errors.New("not logged out, as a session could not be ended - " + strings.Join(left, "; "))
	}
	return release, nil
}

// endForLogout ends agent's session when it is on node, and is why it could not, "" when it did or had none there.
func (p *Parts) endForLogout(agent, node string) string {
	m := p.LC.Manager
	release, ok := m.TakeForLogout(agent)
	if !ok {
		return lifecycle.TypingElsewhere
	}
	defer release()
	// Read with the terminal taken: a start under way has by now said which machine it is on.
	on, err := team.SessionMachine(p.db, agent)
	if err != nil {
		return err.Error()
	}
	if on != node {
		return ""
	}
	ended, said, err := m.EndForLogout(agent)
	switch {
	case err != nil:
		return err.Error()
	case !ended:
		return said
	}
	return ""
}
