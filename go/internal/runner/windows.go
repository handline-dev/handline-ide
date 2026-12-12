package runner

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/handline/handline/go/accounts/termlogin"
	"github.com/handline/handline/go/data/team"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/protocol/rpc"
)

// A person's shells and command windows beside this machine's agents, which the master opens, reads and closes here.

// windowCalls are the runner.* calls of shells and command windows, which windows serves.
var windowCalls = map[string]bool{"runner.shell.open": true, "runner.run.open": true, "runner.windows": true, "runner.run.output": true,
	"runner.window.close": true, "runner.login.open": true, "runner.login.ended": true}

func (r *Runner) windows(method string, p map[string]any) (any, error) {
	str := func(k string) string { s, _ := p[k].(string); return s }
	switch method {
	case "runner.shell.open":
		sh, can := r.cfg.Term.(term.Shells)
		if !can {
			return nil, rpc.Refused("this runner's terminal host cannot open a shell", "unsupported", "")
		}
		if str("agent") == "" || str("folder") == "" {
			return nil, rpc.BadRequestError("agent and folder are strings", "agent", rpc.InvalidParams)
		}
		h, why := sh.CreateShell(str("folder"), str("title"), str("agent"))
		return opened(h, why)
	case "runner.run.open":
		runs, can := r.cfg.Term.(term.Runs)
		if !can {
			return nil, rpc.Refused("this runner's terminal host cannot run a command", "unsupported", "")
		}
		if str("agent") == "" || str("folder") == "" || str("command") == "" {
			return nil, rpc.BadRequestError("agent, folder and command are strings", "agent", rpc.InvalidParams)
		}
		keep, _ := p["keep_done"].(bool)
		h, why := runs.CreateRun(str("folder"), str("title"), str("agent"), str("tag"), str("command"), keep)
		return opened(h, why)
	case "runner.windows":
		return r.listWindows()
	case "runner.run.output":
		runs, can := r.cfg.Term.(term.Runs)
		if !can {
			return nil, rpc.Refused("this runner's terminal host runs no command", "unsupported", "")
		}
		rows := 10
		if n, isInt := rpc.AsInt(p["rows"]); isInt && n > 0 {
			rows = int(n)
		}
		return map[string]any{"rows": append([]string{}, runs.RunOutput(str("handle"), rows)...)}, nil
	case "runner.window.close":
		return r.closeWindow(str("handle"))
	case "runner.login.open":
		return r.openLogin(str("account"), str("vendor"))
	case "runner.login.ended":
		r.mu.Lock()
		done, ended := r.logins[str("handle")]
		r.mu.Unlock()
		return map[string]any{"ended": ended, "done": done}, nil
	}
	return nil, rpc.BadRequestError("no such method: "+method, "method", rpc.NoSuchMethod)
}

// openLogin opens the vendor's login for account in a window here, in its folder on this machine (termlogin.FolderOn). The window
// closes once the credential is new or the login ends, and a heartbeat goes first so the master sees the login before the window goes.
func (r *Runner) openLogin(account, vendor string) (any, error) {
	runs, can := r.cfg.Term.(term.Runs)
	if !can {
		return nil, rpc.Refused("this runner's terminal host cannot run a command", "unsupported", "")
	}
	if account == "" || strings.Contains(account, "/") || strings.HasPrefix(account, ".") {
		return nil, rpc.BadRequestError("account is a name", "account", rpc.InvalidParams)
	}
	if err := team.CheckVendor(vendor); err != nil {
		return nil, rpc.BadRequestError(err.Error(), "vendor", rpc.InvalidParams)
	}
	dir := termlogin.FolderOn(r.cfg.AccountsHome, account, vendor)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, rpc.Refused("the account's config folder cannot be made here", "state", "")
	}
	if err := keepVendor(filepath.Dir(dir), vendor); err != nil {
		return nil, rpc.Refused("the account's folder cannot be marked "+vendor+" here", "state", "")
	}
	host := loginHost{runs, r.cfg.Term}
	var handle string
	h, _, why := termlogin.Opener{Host: host}.Open(vendor, dir, "Log in "+account, "login:"+account, func(done bool) {
		r.mu.Lock()
		if r.logins == nil {
			r.logins = map[string]bool{}
		}
		r.logins[handle] = done
		r.mu.Unlock()
		_ = r.SendBeat()
	})
	r.mu.Lock()
	handle = h
	r.mu.Unlock()
	return opened(h, why)
}

// keepVendor records the vendor of a folder that names none, as the master's own account folders do; a claude folder needs none.
func keepVendor(folder, vendor string) error {
	file := filepath.Join(folder, "vendor")
	if _, err := os.Stat(file); err == nil || vendor == team.DefaultVendor {
		return nil
	}
	return os.WriteFile(file, []byte(vendor+"\n"), 0o600)
}

// loginHost is the runner's terminal host as a login needs it.
type loginHost struct {
	term.Runs
	Terminals
}

func opened(handle, why string) (any, error) {
	if handle == "" {
		return nil, rpc.Refused("no window was opened: "+why, "state", "")
	}
	return map[string]any{"handle": handle}, nil
}

// listWindows is this machine's windows opened beside an agent, and the command windows among them.
func (r *Runner) listWindows() (any, error) {
	set := r.cfg.Term.ListTerminals()
	if set == nil {
		return nil, errors.New("the terminal host could not list its terminals")
	}
	shells := map[string]any{}
	if sh, ok := r.cfg.Term.(term.Shells); ok {
		for h := range set {
			if a, known := sh.PaneShell(h); known {
				shells[h] = a
			}
		}
	}
	runs := map[string]any{}
	if rs, ok := r.cfg.Term.(term.Runs); ok {
		got := rs.PaneRuns()
		if got == nil { // an empty answer would end every run here
			return nil, errors.New("the terminal host could not say what its command windows run")
		}
		for h, p := range got {
			runs[h] = map[string]any{"tag": p.Tag, "dead": p.Dead, "status": p.Status, "dead_time": p.DeadTime}
		}
	}
	return map[string]any{"shells": shells, "runs": runs}, nil
}

// wholeWindow closes a pane's window, not the pane alone.
const wholeWindow = true

// closeWindow closes a shell or command window; an agent's session is closed only by runner.stop.
func (r *Runner) closeWindow(handle string) (any, error) {
	r.mu.Lock()
	for _, s := range r.sessions {
		if s.Handle == handle {
			r.mu.Unlock()
			return nil, rpc.Refused(handle+" is an agent's session, not a window beside it", "terminal", "")
		}
	}
	r.mu.Unlock()
	if ok, why := r.cfg.Term.CloseTerminal(handle, wholeWindow); !ok {
		return nil, rpc.Refused("could not close "+handle+": "+why, "terminal", "")
	}
	return map[string]any{"accepted": true}, nil
}
