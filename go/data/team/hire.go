package team

import "github.com/handline/handline/go/data/db"

// MayHireOn is whether machine (a node id) is one of person's, and whether person added an account: what a member needs to hire there.
func MayHireOn(q db.Q, person, machine string) (mine, hasAccount bool, err error) {
	err = q.QueryRow(`SELECT EXISTS(SELECT 1 FROM nodes n JOIN people p ON p.id = n.person WHERE n.id = ? AND 'p' || p.id = ?),
		EXISTS(SELECT 1 FROM accounts WHERE owner = ?)`, machine, person, person).Scan(&mine, &hasAccount)
	return mine, hasAccount, err
}

// KeptFor is whether account acct is kept for person: only their agents use it, and only they log it in.
func KeptFor(q db.Q, acct, person string) (bool, error) {
	var kept bool
	err := q.QueryRow("SELECT EXISTS(SELECT 1 FROM accounts WHERE name = ? AND owner = ?)", acct, person).Scan(&kept)
	return kept, err
}

// MayLogInOn is whether person may log an account of theirs in on machine (a node id): one of their own, or the machine a workspace
// of the cluster runs on, where that workspace's seats start.
func MayLogInOn(q db.Q, person, machine string) (bool, error) {
	var may bool
	err := q.QueryRow(`SELECT EXISTS(SELECT 1 FROM nodes n JOIN people p ON p.id = n.person WHERE n.id = ?1 AND 'p' || p.id = ?2)
		OR EXISTS(SELECT 1 FROM workspaces WHERE machine = ?1)`, machine, person).Scan(&may)
	return may, err
}

// KeptForMachine is whether account acct is kept for the person whose machine node is.
func KeptForMachine(q db.Q, acct, node string) (bool, error) {
	var kept bool
	err := q.QueryRow(`SELECT EXISTS(SELECT 1 FROM accounts a JOIN nodes n ON 'p' || n.person = a.owner WHERE a.name = ? AND n.id = ?)`, acct, node).Scan(&kept)
	return kept, err
}
