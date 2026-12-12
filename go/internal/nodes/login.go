package nodes

import (
	"errors"
	"strings"

	"github.com/handline/handline/go/accounts/termlogin"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/protocol/rpc"
)

// OpenLogin opens account's login on runner node (runner.login.open) and answers its window's handle as the master names it
// (term.RunnerHandle). Refused, with a plain reason, for a machine that is offline (or was never heard), is another person's (a login
// there spends that person's subscription) or runs a Handline from before the call.
func (r *Registry) OpenLogin(node, account, vendor string) (string, error) {
	name := r.nodeName(node)
	if !r.State(node).Up {
		return "", &termlogin.Refusal{Reason: name + " is offline: log in there once it is back"}
	}
	if owner, err := r.ownerNode(node); err != nil {
		return "", err
	} else if !owner {
		return "", &termlogin.Refusal{Reason: name + " is another person's machine: a login there would spend their subscription"}
	}
	got, err := r.Call(node, "runner.login.open", map[string]any{"account": account, "vendor": vendor})
	h, err := handleIn(got, tooOld(name, err))
	if err != nil {
		return "", err
	}
	return term.RunnerHandle(node, h), nil
}

// tooOld is a runner's refusal of a call it does not know as a plain reason: it runs a Handline from before the call.
func tooOld(name string, err error) error {
	if e := (*rpc.Error)(nil); errors.As(err, &e) && e.RPCCode == rpc.NoSuchMethod {
		return &termlogin.Refusal{Reason: name + " runs a Handline too old to log in from here: update it first"}
	}
	return err
}

// LoginEnded is how the login window handle (as the master names it) on node ended: done when its credential was new there; known
// false when node cannot say (offline, or it has no record of the window).
func (r *Registry) LoginEnded(node, handle string) (done, known bool) {
	h, ok := strings.CutPrefix(handle, node+":")
	if !ok {
		return false, false
	}
	got, err := r.Quick(node, "runner.login.ended", map[string]any{"handle": h})
	if err != nil {
		return false, false
	}
	ended, _ := got["ended"].(bool)
	done, _ = got["done"].(bool)
	return done && ended, ended
}
