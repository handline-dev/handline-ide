package nodes

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/handline/handline/go/accounts/weblogin"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/protocol/rpc"
)

// Logins runs the app's logins on the runners (weblogin.Remote): each runs there as a login of that machine's own, and the URL and a
// device login's code come back through here to the app as a login on this machine gives them; nothing here keeps or logs them.
type Logins struct{ R *Registry }

// Start is refused, with a plain reason, for a machine that is offline (or was never heard) or runs a Handline from before the call. A
// login on another person's machine spends no one's plan but the account's (account.login says who may log in where), but it must not
// take a folder of that machine's own: the runner is told the account is not its person's (foreign), and refuses a folder its master's
// login did not make. A runner whose wire is older than that flag's is refused one.
func (l Logins) Start(node, account, vendor string) (weblogin.Login, error) {
	name := l.R.nodeName(node)
	if !l.R.State(node).Up {
		return weblogin.Login{}, &weblogin.Refusal{Reason: name + " is offline: log in there once it is back"}
	}
	kept, err := team.KeptForMachine(l.R.DB, account, node)
	if err != nil {
		return weblogin.Login{}, err
	}
	if why := l.R.WireWhy(node, runner.WireForeignLogin, "log in another person's account"); !kept && why != "" {
		return weblogin.Login{}, &weblogin.Refusal{Reason: why}
	}
	folder := account
	if vendor == team.DefaultVendor && kept {
		// A runner may know this email under a different folder name. Renew the folder its open session actually uses.
		if failed := l.R.failedLoginFolder(node, account); failed != "" {
			folder = failed
		}
	} else if vendor != team.DefaultVendor {
		if folder, err = team.NewLoginFolder(l.R.DB, node, account); err != nil {
			return weblogin.Login{}, err
		}
		if folder == "" {
			return weblogin.Login{}, &weblogin.Refusal{Reason: "there is no account " + account}
		}
	}
	if err := l.R.logOutFirst(node, folder); err != nil {
		return weblogin.Login{}, &weblogin.Refusal{Reason: name + " still holds the login of a removed account there: " + err.Error()}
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

func (r *Registry) failedLoginFolder(node, account string) string {
	r.mu.Lock()
	beat := r.beats[node]
	r.mu.Unlock()
	folders := beat.live(r.accountKeys())
	for _, login := range beat.beat.Accounts {
		if login.LoginFailed && folders[login.Name] == account {
			return login.Name
		}
	}
	return ""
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
			if _, err := l.R.logOutFolder(node, folder); err != nil {
				errs = append(errs, fmt.Errorf("%s did not log %s out: %w", name, acct, loginErr(name, err)))
			}
		}
	}
	return errors.Join(errs...)
}

// LogOutOn logs board account acct out of runner node alone, as LogOut does on each: its logins on the other machines and the account
// stay. Refused, with a plain reason, for a machine offline or not heard from since this master started, one where it is not logged in,
// and a login of the machine's own, which only that machine logs out.
func (l Logins) LogOutOn(node, acct string) error {
	name := l.R.nodeName(node)
	folders, err := l.foldersToLogOut(node, acct)
	if err != nil {
		return err
	}
	for _, folder := range folders {
		left, err := l.R.logOutFolder(node, folder)
		if err != nil {
			return loginErr(name, err)
		}
		if left {
			return &weblogin.Refusal{Reason: team.AccountName(l.R.DB, l.R.Home, acct) + " is logged in on " + name + " by a login of its own: log it out there"}
		}
	}
	return nil
}

// CanLogOutOn is why LogOutOn would ask node for no logout, nil when it would. A login of the machine's own is known only to it.
func (l Logins) CanLogOutOn(node, acct string) error {
	_, err := l.foldersToLogOut(node, acct)
	return err
}

func (l Logins) foldersToLogOut(node, acct string) ([]string, error) {
	name := l.R.nodeName(node)
	if !l.R.State(node).Up {
		return nil, &weblogin.Refusal{Reason: name + " is offline: log " + team.AccountName(l.R.DB, l.R.Home, acct) + " out there once it is back"}
	}
	folders, heard, err := l.R.foldersOf(node, acct)
	switch {
	case err != nil:
		return nil, err
	case !heard:
		return nil, &weblogin.Refusal{Reason: name + " has not been heard from yet: try again in a moment"}
	case !slices.Contains(l.R.LoggedIn()[acct], node): // a folder its heartbeat does not name logged in is gone, or holds no login yet
		return nil, &weblogin.Refusal{Reason: team.AccountName(l.R.DB, l.R.Home, acct) + " is not logged in on " + name}
	}
	return folders, nil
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
		folders, heard, err := r.foldersOf(node, acct)
		if err != nil {
			return nil, []error{err}
		}
		switch name := r.nodeName(node); {
		case !heard:
			errs = append(errs, fmt.Errorf("%s has not been heard from since Handline started here, so %s may be logged in there", name, acct))
		case len(folders) == 0:
		case !r.State(node).Up:
			errs = append(errs, fmt.Errorf("%s is offline, so %s is still logged in there", name, acct))
		default:
			there[node] = folders
		}
	}
	return there, errs
}

// foldersOf is the folders of acct on node, as its newest heartbeat and the logins begun there tell; heard false when no heartbeat came
// since this master started, and folders may then lack one.
func (r *Registry) foldersOf(node, acct string) (folders []string, heard bool, err error) {
	own, err := team.LoginFolder(r.DB, node, acct)
	if err != nil {
		return nil, false, err
	}
	began := own != "" // kept on the board, so also a login begun before this master started
	own = cmp.Or(own, acct)
	keys := r.accountKeys()
	r.mu.Lock()
	defer r.mu.Unlock()
	h := r.beats[node]
	live := h.live(keys)
	for folder, board := range live {
		if board == acct {
			folders = append(folders, folder)
		}
	}
	// A login begun there holds a folder no heartbeat names (not ended); one that ended as another account's email is that account's.
	if (began || r.logins[node+"/"+own]) && live[own] == "" {
		folders = append(folders, own)
	}
	slices.Sort(folders)
	return folders, h.accounts != nil, nil // a hello alone, before its first heartbeat, names none
}

// Of is, by runner of the cluster, the folders acct may be logged in to there, for its removal to leave for LogOutLeft. A runner not
// heard from since this master started may hold it in the folder a login from here makes, the account's own name.
func (l Logins) Of(acct string) (map[string][]string, error) {
	cluster, err := team.MachinesInCluster(l.R.DB, l.R.Self)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, node := range cluster {
		folders, heard, err := l.R.foldersOf(node, acct)
		if err != nil {
			return nil, err
		}
		if !heard && len(folders) == 0 {
			folders = []string{acct}
		}
		if len(folders) > 0 {
			out[node] = folders
		}
	}
	return out, nil
}

// LogoutAgain is how long a login a removed account left on a runner that did not log it out waits for the next try.
const LogoutAgain = 10 * time.Minute

// When logOutLeft tries a runner it tried within LogoutAgain: a removal does, a heartbeat does not.
const (
	tryLogoutNow = true
	retryLogout  = false
)

// LogOutLeft logs the logins removed accounts left out of the runners up now, in the background. One offline does it at the first
// heartbeat once it is back.
func (l Logins) LogOutLeft() {
	for _, node := range l.R.Linked() {
		l.R.mu.Lock()
		heard := l.R.beats[node].accounts != nil // its first heartbeat says whose its folders are
		l.R.mu.Unlock()
		if heard {
			l.R.logOutLeft(node, tryLogoutNow)
		}
	}
}

// logOutLeft logs the logins removed accounts left on node (team.LogoutsLeft) out there, in the background. One not logged out stays
// left, for a heartbeat to try again.
func (r *Registry) logOutLeft(node string, now bool) {
	folders, err := team.LogoutsLeft(r.DB, node)
	if err != nil {
		r.log("nodes: %s: the logins left there cannot be read: %v", node, err)
	}
	if len(folders) == 0 {
		return
	}
	at := r.Now()
	r.mu.Lock()
	last, tried := r.leftAt[node]
	wait := !now && tried && at.Sub(last) < LogoutAgain
	if !wait {
		r.leftAt[node] = at
	}
	r.mu.Unlock()
	if wait {
		return
	}
	go func() {
		for _, folder := range folders {
			if err := r.logOutFirst(node, folder); err != nil {
				r.log("nodes: %s: the login a removed account left in %s is still there: %v", node, folder, err)
			}
		}
	}()
}

// logOutFirst logs folder out on node when a removed account left its login there, and returns once it is.
func (r *Registry) logOutFirst(node, folder string) error {
	if left, err := team.LogoutsLeft(r.DB, node); err != nil || !slices.Contains(left, folder) {
		return err
	}
	r.leftMu.Lock()
	defer r.leftMu.Unlock()
	if left, err := team.LogoutsLeft(r.DB, node); err != nil || !slices.Contains(left, folder) { // another call did it meanwhile
		return err
	}
	if _, err := r.logOutFolder(node, folder); err != nil {
		return loginErr(r.nodeName(node), err)
	}
	leave, err := r.enter()
	if err != nil {
		return err
	}
	defer leave()
	return team.LoggedOutThere(r.DB, node, folder)
}

// logOutFolder has node log account folder out with the vendor's own logout and delete it (runner.login.logout); left is a folder no
// login of this master's made, the machine's own, which it leaves logged in.
func (r *Registry) logOutFolder(node, folder string) (left bool, err error) {
	got, err := r.Call(node, "runner.login.logout", map[string]any{"account": folder})
	if err != nil {
		return false, err
	}
	r.mu.Lock()
	delete(r.logins, node+"/"+folder)
	r.mu.Unlock()
	if left, _ = got["left"].(bool); !left {
		r.heardLoggedOut(node, folder)
	}
	return left, nil
}

// heardLoggedOut takes folder's login off node's newest heartbeat, so no start goes on it there before the next one says so.
func (r *Registry) heardLoggedOut(node, folder string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	h, ok := r.beats[node]
	if !ok {
		return
	}
	h.beat.Accounts = slices.Clone(h.beat.Accounts) // readers hold the old one outside the lock
	for i := range h.beat.Accounts {
		if h.beat.Accounts[i].Name == folder {
			h.beat.Accounts[i].LoginFailed = true
		}
	}
	r.beats[node] = h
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
