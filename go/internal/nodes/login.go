package nodes

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"github.com/handline/handline/go/accounts/weblogin"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/protocol/rpc"
)

// Logins runs the app's logins on the runners (weblogin.Remote): each runs there as a login of that machine's own, and the URL and a
// device login's code come back through here to the app as a login on this machine gives them; nothing here keeps or logs them.
type Logins struct{ R *Registry }

// Start is refused, with a plain reason, for a machine that is offline (or was never heard) or runs a Handline from before the call. A
// login on another person's machine spends no one's plan but the account's (account.login says who may log in where), but it must not
// take a folder of that machine's own: the runner is told the account is not its person's (foreign), and refuses a folder its master's
// login did not make. A runner on another version than this master's may not know that, so it is refused one.
func (l Logins) Start(node, account, vendor string) (weblogin.Login, error) {
	name := l.R.nodeName(node)
	if !l.R.State(node).Up {
		return weblogin.Login{}, &weblogin.Refusal{Reason: name + " is offline: log in there once it is back"}
	}
	kept, err := team.KeptForMachine(l.R.DB, account, node)
	if err != nil {
		return weblogin.Login{}, err
	}
	b, _, _ := l.R.Heard(node)
	if !kept && l.R.Version != "" && b.Version != l.R.Version {
		return weblogin.Login{}, &weblogin.Refusal{Reason: name + " runs another Handline than this one, so it cannot log in another person's account: update it first"}
	}
	folder := account
	if vendor != team.DefaultVendor {
		if folder, err = team.NewLoginFolder(l.R.DB, node, account); err != nil {
			return weblogin.Login{}, err
		}
		if folder == "" {
			return weblogin.Login{}, &weblogin.Refusal{Reason: "there is no account " + account}
		}
	}
	key := node + "/" + folder
	l.R.mu.Lock()
	l.R.logins[key] = true // before the call: the login's end sends a heartbeat at once
	l.R.mu.Unlock()
	got, err := l.R.Call(node, "runner.login.start", map[string]any{"account": folder, "vendor": vendor, "foreign": !kept})
	if err != nil {
		l.R.mu.Lock()
		delete(l.R.logins, key)
		l.R.mu.Unlock()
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

// LogOut logs board account acct out of every runner of the cluster whose heartbeat named a folder of it, or where this master began a
// login of it, with the vendor's own logout
// there (runner.login.logout), which deletes the folder. A machine of the cluster not heard from since this master started may hold
// one, and one offline does: either, or one that does not log it out, is in the error, as the account may still be logged in there. A
// machine of a removed person left the cluster with them, and is not asked.
func (l Logins) LogOut(acct string) error {
	there, errs := l.R.logOutPlan(acct)
	for node, folders := range there {
		name := l.R.nodeName(node)
		for _, folder := range folders {
			if _, err := l.R.Call(node, "runner.login.logout", map[string]any{"account": folder}); err != nil {
				errs = append(errs, fmt.Errorf("%s did not log %s out: %w", name, acct, loginErr(name, err)))
			}
		}
	}
	return errors.Join(errs...)
}

// logOutPlan is, by runner up now, the folders of acct LogOut asks it to log out, and why it cannot be sure of the others.
func (r *Registry) logOutPlan(acct string) (map[string][]string, []error) {
	cluster, err := team.MachinesInCluster(r.DB, r.Self)
	if err != nil {
		return nil, []error{err}
	}
	there := map[string][]string{}
	var errs []error
	for _, node := range cluster {
		own, err := team.LoginFolder(r.DB, node, acct)
		if err != nil {
			return nil, []error{err}
		}
		began := own != "" // kept on the board, so also a login begun before this master started
		own = cmp.Or(own, acct)
		r.mu.Lock()
		h := r.beats[node]
		heard := h.accounts != nil // a hello alone, before its first heartbeat, names none
		var folders []string
		for folder, board := range h.accounts {
			if board == acct {
				folders = append(folders, folder)
			}
		}
		if (began || r.logins[node+"/"+own]) && !slices.Contains(folders, own) { // a login begun there holds a folder no heartbeat names (not ended)
			folders = append(folders, own)
		}
		r.mu.Unlock()
		switch name := r.nodeName(node); {
		case !heard:
			errs = append(errs, fmt.Errorf("%s has not been heard from since Handline started here, so %s may be logged in there", name, acct))
		case len(folders) == 0:
		case !r.State(node).Up:
			errs = append(errs, fmt.Errorf("%s is offline, so %s is still logged in there", name, acct))
		default:
			slices.Sort(folders)
			there[node] = folders
		}
	}
	return there, errs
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
