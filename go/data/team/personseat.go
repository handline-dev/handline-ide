package team

import (
	"context"
	"database/sql"
	"errors"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/sqltext"
)

// A person's seat (paths.PersonSeat) is how one agent serves several people: each person who is not the agent's owner works with a seat of
// it of their own, kept for them (its owner), which runs on their accounts, keeps its own chat and answers them directly. The agent's own
// row serves its owner.

// TempSQL is the SQL test that the agents row aliased a is a temp: a seat whose owner is its agent's owner, or whose agent is gone
// (paths.SeatOf agrees).
func TempSQL(a sqltext.SQL) sqltext.SQL {
	return "(" + a + ".hired_from IS NOT NULL AND " + a + ".owner IS COALESCE((SELECT o.owner FROM agents o WHERE 'a' || o.id = " + a +
		".hired_from), " + a + ".owner))"
}

// PersonSeatSQL is the SQL test that the agents row aliased a is a person's seat.
func PersonSeatSQL(a sqltext.SQL) sqltext.SQL {
	return "(" + a + ".hired_from IS NOT NULL AND NOT " + TempSQL(a) + ")"
}

// SeatFor is the seat of agent that serves person, made on first use (FindSeat). On a database handle it looks and makes in one
// transaction, so two first uses make one seat, and the new row is never an idle temp of the owner's.
func SeatFor(q db.Q, agent, person string, now int64) (string, error) {
	h, ok := q.(*sql.DB)
	if !ok {
		return seatFor(q, agent, person, now)
	}
	tx, err := h.BeginTx(context.Background(), nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()
	seat, err := seatFor(tx, agent, person, now)
	if err != nil {
		return "", err
	}
	return seat, tx.Commit()
}

func seatFor(q db.Q, agent, person string, now int64) (string, error) {
	origin, seat, err := FindSeat(q, agent, person)
	if err != nil || seat != "" {
		return seat, err
	}
	made, err := NewSeat(q, origin, now)
	if err != nil {
		return "", err
	}
	_, id, _ := actor.Parse(made)
	_, err = q.Exec("UPDATE agents SET owner = ? WHERE id = ?", person, id)
	return made, err
}

// FindSeat is the agent a seat of agent is of (origin) and the seat of it that serves person: the agent's own row when person owns it, is
// no person on the board (the daemon, an agent, a removed person) or the agent is its workspace's land_by agent, which keeps one seat;
// else person's seat of it, "" while it has none. agent may be a seat itself; a temp serves its owner and anyone who is no person, and
// another person their seat of its agent.
func FindSeat(q db.Q, agent, person string) (origin, seat string, err error) {
	from, err := paths.SeatOf(q, agent)
	if err != nil {
		return "", "", err
	}
	if from != "" {
		h, err := paths.HiredFrom(q, agent)
		if err != nil {
			return "", "", err
		}
		if h != "" {
			if serves, err := tempServes(q, agent, person); err != nil || serves {
				return h, agent, err
			}
		}
		agent = from
	}
	if k, id, ok := actor.Parse(agent); !ok || k != actor.Agent || !exists(q, id) {
		return agent, agent, nil
	}
	if role, err := addr.PersonRole(q, person); err != nil || role == "" {
		return agent, agent, err
	}
	owner, err := addr.OwnerOf(q, agent)
	if err != nil || owner == person {
		return agent, agent, err
	}
	if lands, err := landsFor(q, agent); err != nil || lands {
		return agent, agent, err
	}
	_, id, _ := actor.Parse(agent)
	var s int64
	err = q.QueryRow("SELECT id FROM agents WHERE hired_from = ? AND owner = ? ORDER BY id LIMIT 1", actor.Key(actor.Agent, id), person).Scan(&s)
	if errors.Is(err, sql.ErrNoRows) {
		return agent, "", nil
	}
	if err != nil {
		return "", "", err
	}
	return agent, actor.Key(actor.Agent, s), nil
}

// ActsFor is the person a word sender writes is for, when it goes to an agent: a person themself, an agent's owner (a person's seat's is
// its person); "" for anyone else, whose word goes to the agent as named.
func ActsFor(q db.Q, sender string) (string, error) {
	if k := actor.KindOf(sender); k != actor.Person && k != actor.Agent {
		return "", nil
	}
	return addr.OwnerOf(q, sender)
}

// PersonSeats is the person's seats of agent, by key, each with the person it serves.
func PersonSeats(q db.Q, agent string) (map[string]string, error) {
	rows, err := q.Query(string("SELECT a.id, a.owner FROM agents a WHERE a.hired_from = ? AND "+PersonSeatSQL("a")), agent)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id int64
		var owner string
		if err := rows.Scan(&id, &owner); err != nil {
			return nil, err
		}
		out[actor.Key(actor.Agent, id)] = owner
	}
	return out, rows.Err()
}

// SeatsOn is the seats of the person account is kept for.
func SeatsOn(q db.Q, account string) ([]string, error) {
	return agentKeys(q, "SELECT a.id FROM agents a WHERE a.owner = (SELECT owner FROM accounts WHERE name = ?) AND "+PersonSeatSQL("a")+" ORDER BY a.id", account)
}

// tempServes is whether temp works for person itself: person is its owner, or no person on the board.
func tempServes(q db.Q, temp, person string) (bool, error) {
	role, err := addr.PersonRole(q, person)
	if err != nil || role == "" {
		return true, err
	}
	owner, err := addr.OwnerOf(q, temp)
	return owner == person, err
}

// RemovedPeoplesSeats is the keys of the person's seats whose person was removed.
func RemovedPeoplesSeats(q db.Q) ([]string, error) {
	return agentKeys(q, "SELECT a.id FROM agents a JOIN people p ON 'p' || p.id = a.owner WHERE p.removed_at IS NOT NULL AND "+PersonSeatSQL("a")+
		" ORDER BY a.id")
}

func exists(q db.Q, id int64) bool {
	var n int
	return q.QueryRow("SELECT COUNT(*) FROM agents WHERE id = ?", id).Scan(&n) == nil && n > 0
}

// landsFor is whether agent is one of its workspace's land_by agents.
func landsFor(q db.Q, agent string) (bool, error) {
	rules, _, err := AgentRules(q, agent)
	if err != nil {
		return false, err
	}
	for _, r := range rules {
		if r.Key == RuleLandBy {
			who, _ := r.Value.(string)
			return Lands(who, agent), nil
		}
	}
	return false, nil
}
