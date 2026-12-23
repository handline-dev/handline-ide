package team

import (
	"database/sql"
	"errors"
	"maps"
	"slices"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
)

// A person's account_split (people.account_split) is how the agents that run on their accounts are placed: config.SplitAuto places and
// moves them by the accounts' room, config.SplitManual keeps each on the account it is on. It is that person's own choice: none of their
// own is manual, and they are asked once they have two accounts (AccountPlacementAsk).

// AccountSplitOf is the account_split of the person whose accounts agent runs on (its owner: a person's seat is kept for its person), "" when
// that person has none of their own.
func AccountSplitOf(q db.Q, agent string) (string, error) {
	k, id, ok := actor.Parse(agent)
	if !ok || k != actor.Agent {
		return "", nil
	}
	var split sql.NullString
	err := q.QueryRow("SELECT p.account_split FROM agents a JOIN people p ON 'p' || p.id = a.owner WHERE a.id = ?", id).Scan(&split)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return split.String, err
}

// PersonAccountSplit is person's own account_split, "" for none; ok is false when there is no such person.
func PersonAccountSplit(q db.Q, person string) (split string, ok bool, err error) {
	k, id, parsed := actor.Parse(person)
	if !parsed || k != actor.Person {
		return "", false, nil
	}
	var v sql.NullString
	err = q.QueryRow("SELECT account_split FROM people WHERE id = ? AND removed_at IS NULL", id).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return v.String, err == nil, err
}

// SetAccountSplit keeps person's account_split, "" taking their own away.
func SetAccountSplit(q db.Q, person, split string) error {
	_, id, _ := actor.Parse(person)
	var v any
	if split != "" {
		v = split
	}
	_, err := q.Exec("UPDATE people SET account_split = ? WHERE id = ?", v, id)
	return err
}

// AccountPlacementAsk is whether the person acct is kept for is to be asked about account_split: they have two accounts or more and no
// account_split of their own. false for an account kept for no person.
func AccountPlacementAsk(q db.Q, acct string) (bool, error) {
	var ask bool
	err := q.QueryRow(string("SELECT "+placementAskSQL("a.owner")+" FROM accounts a JOIN people p ON 'p' || p.id = a.owner WHERE a.name = ?"), acct).Scan(&ask)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return ask, err
}

// HoldersOtherAccounts is the other accounts of the person acct is kept for, by name.
func HoldersOtherAccounts(q db.Q, acct string) ([]string, error) {
	names, err := accountNames(q, "SELECT name FROM accounts WHERE owner = (SELECT owner FROM accounts WHERE name = ?1) AND name != ?1", acct)
	return slices.Sorted(maps.Keys(names)), err
}

// placementAskSQL is AccountPlacementAsk of the people row aliased p (none when a LEFT JOIN found none), whose key is the SQL
// expression key.
func placementAskSQL(key sqltext.SQL) sqltext.SQL {
	return "(p.id IS NOT NULL AND p.account_split IS NULL AND p.removed_at IS NULL AND (SELECT COUNT(*) FROM accounts b WHERE b.owner = " + key + ") >= 2)"
}

// The values account_split takes.
var AccountSplits = []string{config.SplitAuto, config.SplitManual}
