package team

import "github.com/handline/handline/go/data/db"

// RefusedAccounts is the accounts that cannot run agent's model without usage credits, and the reason a person reads for each.
func RefusedAccounts(q db.Q, r *Roster, agent string) (map[string]bool, string, error) {
	if some, err := db.AnyRefusals(q); err != nil || !some {
		return nil, "", err
	}
	model, err := r.Model(agent)
	if err != nil || model == "" {
		return nil, "", err
	}
	refused, err := db.RefusedBy(q, model)
	return refused, "cannot run " + model + " without usage credits", err
}

// ModelWorked forgets that agent's account refused its model, once a turn of it there has ended well.
func ModelWorked(q db.Q, home, agent string) error {
	acct, err := CurrentAccount(q, agent)
	if err != nil || acct == "" {
		return err
	}
	if has, err := db.HasRefusals(q, acct); err != nil || !has {
		return err
	}
	model, err := NewRosterOn(q, home).Model(agent)
	if err != nil || model == "" {
		return err
	}
	return db.ClearRefusals(q, acct, model)
}

// RefuseModelOf keeps that acct cannot run agent's model, from a turn of it refused there at at.
func RefuseModelOf(q db.Q, home, agent, acct string, at int64) error {
	model, err := NewRosterOn(q, home).Model(agent)
	if err != nil || model == "" {
		return err
	}
	return db.RefuseModel(q, acct, model, at)
}
