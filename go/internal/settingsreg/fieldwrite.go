package settingsreg

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
)

// WriteField writes one of agent's own fields through r and keeps on q who changed it and who asked for the restart that applies it,
// under key ("" for an agent the same team diff adds: nothing is kept). setting.set, a team diff's settings step and a move to another
// tool's account write by it; why refuses a value the roster does not take.
func WriteField(r *team.Roster, q db.Q, agent, key, field string, value any, by string, now int64) (why string, err error) {
	if why, err := r.SetField(agent, field, value); why != "" || err != nil {
		return why, err
	}
	if key == "" {
		return "", nil
	}
	if err := db.SetMeta(q, db.SettingsByMeta(key), by); err != nil {
		return "", err
	}
	return "", Record(q, Agent, key, field, by, now)
}
