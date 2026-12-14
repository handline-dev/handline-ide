package paths

import (
	"database/sql"
	"errors"

	"github.com/handline/handline/go/kit/actor"
)

// A row with agents.hired_from is a seat of that agent, of one of two kinds. A temp is a seat whose owner is its agent's owner: it takes a
// task that came to the agent while busy and reports to the agent alone. A person's seat is a seat whose owner is another person: it
// serves that person on their own accounts and answers them directly, so the temp helpers below treat it as an agent of its own. Both
// read the agent's role and settings (KnowsAs); a temp also its lessons and memory, while a person's seat keeps its own (LearnsAs).

// HiredFrom is the key of the agent the temp key was hired from (agents.hired_from), "" for an agent of its own, a person's seat or no
// agent.
func HiredFrom(q rowQ, key string) (string, error) {
	from, _, err := temp(q, key)
	return from, err
}

// SeatOf is the key of the agent key is a seat of, a temp or a person's seat, "" for an agent of its own or no agent.
func SeatOf(q rowQ, key string) (string, error) {
	r, err := seatRow(q, key)
	return r.from, err
}

// PersonSeat is the agent key is a person's seat of and the person it serves; both "" when key is no person's seat.
func PersonSeat(q rowQ, key string) (agent, person string, err error) {
	r, err := seatRow(q, key)
	if err != nil || r.from == "" || r.temp {
		return "", "", err
	}
	return r.from, r.owner, nil
}

// KnowsAs is whose role and settings agent key works with: the agent a seat (a temp or a person's seat) is of; key itself for an agent of
// its own.
func KnowsAs(q rowQ, key string) (string, error) {
	from, err := SeatOf(q, key)
	if from == "" || err != nil {
		return key, err
	}
	return from, nil
}

// LearnsAs is whose lessons and memory folder agent key works with: the agent a temp was hired from; key itself for an agent of its own
// or a person's seat, since what a seat learns from its person is that person's alone.
func LearnsAs(q rowQ, key string) (string, error) {
	from, err := HiredFrom(q, key)
	if from == "" || err != nil {
		return key, err
	}
	return from, nil
}

// Reaches is who a word sent to key reaches: the agent a temp was hired from while the temp sits idle (agents.hired_for unset), else key.
func Reaches(q rowQ, key string) (string, error) {
	from, at, err := temp(q, key)
	if from == "" || at || err != nil {
		return key, err
	}
	return from, nil
}

// TakesTask is who task tid given to key goes to: the agent a temp was hired from, unless the temp is at work on tid itself; else key.
func TakesTask(q rowQ, key string, tid int64) (string, error) {
	r, err := seatRow(q, key)
	if err != nil || r.from == "" || !r.temp || (r.task.Valid && r.task.Int64 == tid) {
		return key, err
	}
	return r.from, nil
}

// StandsInFor is the agent the temp key stands in for while it is at work (agents.hired_for set), "" for an idle temp, a person's seat or
// an agent of its own.
func StandsInFor(q rowQ, key string) (string, error) {
	from, at, err := temp(q, key)
	if !at || err != nil {
		return "", err
	}
	return from, nil
}

// temp is the agent the temp key was hired from and whether it is at work (agents.hired_for set); "" for any other key.
func temp(q rowQ, key string) (from string, atWork bool, err error) {
	r, err := seatRow(q, key)
	if err != nil || !r.temp {
		return "", false, err
	}
	return r.from, r.task.Valid, nil
}

type seatFacts struct {
	from, owner string
	temp        bool
	task        sql.NullInt64
}

// seatRow is key's agents.hired_from, owner and hired_for, and whether it is a temp: a seat with its agent's owner.
func seatRow(q rowQ, key string) (seatFacts, error) {
	var r seatFacts
	k, id, ok := actor.Parse(key)
	if !ok || k != actor.Agent {
		return r, nil
	}
	var f sql.NullString
	err := q.QueryRow(`SELECT a.hired_from, a.owner, a.hired_for, a.hired_from IS NOT NULL AND a.owner IS COALESCE(o.owner, a.owner)
		FROM agents a LEFT JOIN agents o ON 'a' || o.id = a.hired_from WHERE a.id = ?`, id).Scan(&f, &r.owner, &r.task, &r.temp)
	if errors.Is(err, sql.ErrNoRows) {
		return seatFacts{}, nil
	}
	r.from = f.String
	return r, err
}
