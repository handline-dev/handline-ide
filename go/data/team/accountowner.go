package team

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
)

// OthersAccounts is the accounts agent may not run on: those another person added, and all of them once its owner was removed. An
// account is its holder's alone, so an agent runs only on accounts its owner added, and a removed person's agents run nowhere.
func OthersAccounts(q db.Q, agent string) (map[string]bool, error) {
	k, id, ok := actor.Parse(agent)
	if !ok || k != actor.Agent {
		return nil, nil
	}
	if person, err := RunAs(q, agent); err != nil {
		return nil, err
	} else if person != "" { // another person took its task over: that person's accounts are the ones it runs on
		return accountNames(q, `SELECT name FROM accounts WHERE owner != ?1
		OR EXISTS(SELECT 1 FROM people p WHERE 'p' || p.id = ?1 AND p.removed_at IS NOT NULL)`, person)
	}
	return accountNames(q, `SELECT name FROM accounts WHERE owner != (SELECT owner FROM agents WHERE id = ?1)
		OR EXISTS(SELECT 1 FROM agents a JOIN people p ON 'p' || p.id = a.owner WHERE a.id = ?1 AND p.removed_at IS NOT NULL)`, id)
}

// AccountsOf is the accounts person added.
func AccountsOf(q db.Q, person string) (map[string]bool, error) {
	return accountNames(q, "SELECT name FROM accounts WHERE owner = ?", person)
}

// Holder is the person an account is kept for: their key and the name people.list gives them, and whether they are to be asked about
// account_split (AccountPlacementAsk).
type Holder struct {
	Key, Name string
	Ask       bool
}

// AccountHolders is the person each account is kept for, by account name; an account kept for no person is left out.
func AccountHolders(q db.Q) (map[string]Holder, error) {
	rows, err := q.Query(string("SELECT a.name, a.owner, COALESCE(p.display_name, ''), COALESCE(" + placementAskSQL("a.owner") +
		", 0) FROM accounts a LEFT JOIN people p ON 'p' || p.id = a.owner WHERE a.owner != ''"))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Holder{}
	for rows.Next() {
		var name string
		var h Holder
		if err := rows.Scan(&name, &h.Key, &h.Name, &h.Ask); err != nil {
			return nil, err
		}
		out[name] = h
	}
	return out, rows.Err()
}

// AccountKeys is the key of each account, by name.
func AccountKeys(q db.Q) (map[string]string, error) {
	rows, err := q.Query("SELECT name, id FROM accounts")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var name string
		var id int64
		if err := rows.Scan(&name, &id); err != nil {
			return nil, err
		}
		out[name] = actor.Key(actor.Account, id)
	}
	return out, rows.Err()
}

func accountNames(q db.Q, query sqltext.SQL, args ...any) (map[string]bool, error) {
	rows, err := q.Query(string(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out[name] = true
	}
	return out, rows.Err()
}
