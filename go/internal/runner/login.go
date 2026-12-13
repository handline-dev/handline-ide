package runner

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/handline/handline/go/accounts/weblogin"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// loginCalls are the runner.* calls of the logins the master starts here for its app, which login serves.
var loginCalls = map[string]bool{"runner.login.start": true, "runner.login.code": true, "runner.login.cancel": true,
	"runner.login.state": true}

// login serves a login call: the master's account.login, account.login_code and account.login_cancel for this machine, and its asks of how
// a login is. The code is handed to the login and nowhere else.
func (r *Runner) login(method string, p map[string]any) (any, error) {
	str := func(k string) string { s, _ := p[k].(string); return s }
	m := r.logins()
	if m == nil {
		return nil, rpc.Refused("Handline is stopping there: log in once it is back", "state", "")
	}
	switch method {
	case "runner.login.start":
		return r.startLogin(m, str("account"), str("vendor"))
	case "runner.login.code":
		return loginAnswer(m.SendCode(str("login_id"), str("code")))
	case "runner.login.cancel":
		return loginAnswer(m.Cancel(str("login_id")))
	}
	l, ok := m.ByID(str("login_id"))
	if !ok {
		return nil, rpc.NotFoundError(weblogin.ErrUnknown.Error())
	}
	out := map[string]any{"state": l.State}
	if l.Reason != "" {
		out["reason"] = l.Reason
	}
	return out, nil
}

// startLogin begins account's login in its folder here (its named one for a login again, else one under accounts/.unregistered/, which
// the heartbeat counts once it holds a login) and answers its URL and a device login's code.
func (r *Runner) startLogin(m *weblogin.Manager, account, vendor string) (any, error) {
	if account == "" || strings.Contains(account, "/") || strings.HasPrefix(account, ".") {
		return nil, rpc.BadRequestError("account is a name", "account", rpc.InvalidParams)
	}
	if err := team.CheckVendor(vendor); err != nil {
		return nil, rpc.BadRequestError(err.Error(), "vendor", rpc.InvalidParams)
	}
	folder := paths.AccountDir(r.cfg.AccountsHome, account)
	if _, err := os.Stat(folder); err != nil {
		if err := os.MkdirAll(folder, 0o700); err != nil {
			return nil, rpc.Refused("the account's folder cannot be made here", "state", "")
		}
		if err := keepVendor(folder, vendor); err != nil {
			return nil, rpc.Refused("the account's folder cannot be marked "+vendor+" here", "state", "")
		}
	}
	dir, err := team.AccountConfigDir(r.cfg.AccountsHome, account)
	if err != nil {
		return nil, rpc.Refused(err.Error(), "state", "")
	}
	// The master starts one only when it has none for the account: one still running here is a login it lost (it restarted, or the
	// answer to its start never came), which would refuse this one until it timed out.
	if old := m.Of(account); old != nil && (old.State == weblogin.Waiting || old.State == weblogin.CodeSent) {
		_ = m.Cancel(old.ID)
	}
	l, err := m.StartIn(account, vendor, dir)
	if err != nil {
		return loginAnswer(err)
	}
	out := map[string]any{"login_id": l.ID, "state": l.State, "url": l.URL}
	if l.DeviceCode != "" {
		out["device_code"] = l.DeviceCode
	}
	return out, nil
}

// loginAnswer is a login call's answer to err: accepted, or the refusal the master tells as it is.
func loginAnswer(err error) (any, error) {
	var no *weblogin.Refusal
	switch {
	case err == nil:
		return map[string]any{"accepted": true}, nil
	case errors.Is(err, weblogin.ErrUnknown):
		return nil, rpc.NotFoundError(err.Error())
	case errors.Is(err, weblogin.ErrBadCode):
		return nil, rpc.BadRequestError(err.Error(), "code", rpc.InvalidParams)
	case errors.As(err, &no):
		return nil, rpc.Refused(no.Reason, "state", "")
	}
	return nil, rpc.Refused("the login did not take it: "+err.Error(), "", "")
}

// logins is the runner's logins, made at the first, nil once the runner is stopping: a login's end sends a heartbeat at once, so the master sees it logged in (or not)
// without waiting for the next one.
func (r *Runner) logins() *weblogin.Manager {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		return nil
	}
	if r.loginMgr == nil {
		r.loginMgr = &weblogin.Manager{Home: r.cfg.AccountsHome, Log: r.cfg.Log, Changed: func(_ string, l weblogin.Login) {
			if l.State != weblogin.Waiting && l.State != weblogin.CodeSent {
				go func() { _ = r.SendBeat() }()
			}
		}}
	}
	return r.loginMgr
}

// keepVendor records the vendor of a folder that names none, as the master's own account folders do; a claude folder needs none.
func keepVendor(folder, vendor string) error {
	file := filepath.Join(folder, "vendor")
	if _, err := os.Stat(file); err == nil || vendor == team.DefaultVendor {
		return nil
	}
	return os.WriteFile(file, []byte(vendor+"\n"), 0o600)
}
