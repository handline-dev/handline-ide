package nodes

import (
	"errors"

	"github.com/handline/handline/go/accounts/weblogin"
	"github.com/handline/handline/go/protocol/rpc"
)

// Logins runs the app's logins on the runners (weblogin.Remote): each runs there as a login of that machine's own, and the URL and a
// device login's code come back through here to the app as a login on this machine gives them; nothing here keeps or logs them.
type Logins struct{ R *Registry }

// Start is refused, with a plain reason, for a machine that is offline (or was never heard), is another person's (a login there spends
// that person's subscription) or runs a Handline from before the call.
func (l Logins) Start(node, account, vendor string) (weblogin.Login, error) {
	name := l.R.nodeName(node)
	if !l.R.State(node).Up {
		return weblogin.Login{}, &weblogin.Refusal{Reason: name + " is offline: log in there once it is back"}
	}
	if owner, err := l.R.ownerNode(node); err != nil {
		return weblogin.Login{}, err
	} else if !owner {
		return weblogin.Login{}, &weblogin.Refusal{Reason: name + " is another person's machine: a login there would spend their subscription"}
	}
	got, err := l.R.Call(node, "runner.login.start", map[string]any{"account": account, "vendor": vendor})
	if err != nil {
		return weblogin.Login{}, loginErr(name, err)
	}
	id, _ := got["login_id"].(string)
	url, _ := got["url"].(string)
	if id == "" || url == "" {
		return weblogin.Login{}, errors.New("the runner gave no login")
	}
	code, _ := got["device_code"].(string)
	state, _ := got["state"].(string)
	return weblogin.Login{ID: id, State: state, URL: url, DeviceCode: code}, nil
}

func (l Logins) Code(node, id, code string) error {
	_, err := l.R.Call(node, "runner.login.code", map[string]any{"login_id": id, "code": code})
	return loginErr(l.R.nodeName(node), err)
}

func (l Logins) Cancel(node, id string) error {
	_, err := l.R.Quick(node, "runner.login.cancel", map[string]any{"login_id": id})
	return loginErr(l.R.nodeName(node), err)
}

func (l Logins) State(node, id string) (weblogin.Login, error) {
	got, err := l.R.Quick(node, "runner.login.state", map[string]any{"login_id": id})
	if err != nil {
		return weblogin.Login{}, loginErr(l.R.nodeName(node), err)
	}
	state, _ := got["state"].(string)
	reason, _ := got["reason"].(string)
	return weblogin.Login{ID: id, State: state, Reason: reason}, nil
}

// loginErr is a runner's answer to a login call as weblogin takes it: its refusal as a plain reason, a login it does not know as
// weblogin.ErrUnknown, and a call it does not know as a Handline too old for it.
func loginErr(name string, err error) error {
	e := (*rpc.Error)(nil)
	if !errors.As(err, &e) {
		return err
	}
	switch {
	case e.RPCCode == rpc.NoSuchMethod:
		return &weblogin.Refusal{Reason: name + " runs a Handline too old to log in from here: update it first"}
	case e.RPCCode == rpc.NotFound:
		return weblogin.ErrUnknown
	case e.Code == "refused":
		return &weblogin.Refusal{Reason: e.Message}
	}
	return err
}
