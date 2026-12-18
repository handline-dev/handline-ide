package runner

import (
	"errors"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/protocol/rpc"
)

// A person's shells and command windows beside this machine's agents, which the master opens, reads and closes here.

// windowCalls are the runner.* calls of shells and command windows, which windows serves.
var windowCalls = map[string]bool{"runner.shell.open": true, "runner.run.open": true, "runner.windows": true, "runner.run.output": true,
	"runner.window.close": true}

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
		h, why := runs.CreateRun(str("folder"), str("title"), str("agent"), str("tag"), "", str("command"), keep)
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
	}
	return nil, rpc.BadRequestError("no such method: "+method, "method", rpc.NoSuchMethod)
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
