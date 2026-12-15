package team

// Logins is where an account is logged in: on this machine by its own credential, and on each runner whose newest heartbeat names its
// login good. An account logged in on any machine of the cluster is logged in: what a person is shown, the login alert, a move and a read
// asked by hand all ask State; a start asks for the one machine it runs on.
type Logins struct {
	Home string
	// Here is the login on this machine; nil reads its credential (Accounts.LoginState).
	Here func(acct string) (in, known bool)
	// Runners is, by account, the runners its login is good on (nodes.Registry.LoggedIn); nil is none.
	Runners func() map[string][]string
}

// Where is the account's login on this machine, and the runners it is logged in on.
func (l Logins) Where(acct string) (in, known bool, runners []string) {
	if l.Here != nil {
		in, known = l.Here(acct)
	} else {
		in, known = Accounts{Home: l.Home}.LoginState(acct)
	}
	if l.Runners != nil {
		runners = l.Runners()[acct]
	}
	return in, known, runners
}

// State is the account's login in the cluster: logged in when a runner has it, else as this machine says. A stalled account is out
// wherever it is logged in: its stall (a billing error, a hold) is the account's, not one machine's.
func (l Logins) State(acct string) (in, known bool) {
	if (Accounts{Home: l.Home}).Stalled(acct) != nil {
		return false, true
	}
	in, known, runners := l.Where(acct)
	if len(runners) > 0 {
		return true, true
	}
	return in, known
}

// LoggedIn is a confirmed login somewhere in the cluster.
func (l Logins) LoggedIn(acct string) bool {
	in, known := l.State(acct)
	return in && known
}
