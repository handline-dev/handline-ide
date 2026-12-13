package team

import "github.com/handline/handline/go/data/db"

// MayHireOn is whether machine (a node id) is one of person's, and whether person added an account: what a member needs to hire there.
func MayHireOn(q db.Q, person, machine string) (mine, hasAccount bool, err error) {
	err = q.QueryRow(`SELECT EXISTS(SELECT 1 FROM nodes n JOIN people p ON p.id = n.person WHERE n.id = ? AND 'p' || p.id = ?),
		EXISTS(SELECT 1 FROM accounts WHERE owner = ?)`, machine, person, person).Scan(&mine, &hasAccount)
	return mine, hasAccount, err
}
