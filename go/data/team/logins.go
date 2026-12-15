package team

// Logins is whether an account is logged in, and where: on the master, or on a runner whose heartbeat names it. Every question that is
// about the account and not about one machine asks State; what runs on the master itself (its usage poll, its own turns) asks Here.
type Logins struct {
	Home string
	// Master is the master's own login check; nil asks the account's vendor (Accounts.LoginState).
	Master func(acct string) (loggedIn, known bool)
	// Runners is, by account, the runners it is logged in on (nodes.Registry.LoggedIn); nil is a master with none.
	Runners func() map[string][]string
}

// Here is whether acct is logged in on the master; known is false when this process cannot tell.
func (l Logins) Here(acct string) (loggedIn, known bool) {
	if l.Master != nil {
		return l.Master(acct)
	}
	return Accounts{Home: l.Home}.LoginState(acct)
}

// State is whether acct is logged in on any machine. A stalled account is logged in nowhere until a login or a turn there ends the stall:
// it is the account a turn found unusable, not one machine's login.
func (l Logins) State(acct string) (loggedIn, known bool) {
	in, known := l.Here(acct)
	if in || l.Runners == nil || (Accounts{Home: l.Home}).Stalled(acct) != nil {
		return in, known
	}
	if len(l.Runners()[acct]) > 0 {
		return true, true
	}
	return in, known
}
