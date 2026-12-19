package runner

import (
	"encoding/base64"
	"errors"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/internal/termchan"
	"github.com/handline/handline/go/kit/drops"
	"github.com/handline/handline/go/protocol/rpc"
)

// A person's shells and command windows beside this machine's agents, which the master opens, reads and closes here.

// windowCalls are the runner.* calls of shells and command windows, which windows serves.
var windowCalls = map[string]bool{"runner.shell.open": true, "runner.run.open": true, "runner.windows": true, "runner.run.output": true,
	"runner.window.close": true, "runner.drop": true}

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
		return map[string]any{"rows": append([]string{}, r.drops.Mask(str("handle"), runs.RunOutput(str("handle"), rows))...)}, nil
	case "runner.window.close":
		return r.closeWindow(str("handle"))
	case "runner.drop":
		return r.drop(p)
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
	_ = r.drops.Remove(handle)
	return map[string]any{"accepted": true}, nil
}

// drop takes a chunk of a file the owner dropped on a shell or command window here, which the master sends on (termchan.Env.Drop).
func (r *Runner) drop(p map[string]any) (any, error) {
	in := drops.Chunk{}
	in.Name, _ = p["name"].(string)
	in.Upload, _ = p["upload"].(string)
	in.Bytes, _ = rpc.AsInt(p["bytes"])
	in.Offset, _ = rpc.AsInt(p["offset"])
	data, _ := p["data"].(string)
	var err error
	if in.Data, err = base64.StdEncoding.DecodeString(data); err != nil {
		return nil, rpc.BadRequestError("data is not base64", "data", rpc.InvalidParams)
	}
	handle, _ := p["handle"].(string)
	return termchan.DropInto(r.drops, r.cfg.Term, handle, in)
}

// sweepDrops removes the drops of the windows here that closed.
func (r *Runner) sweepDrops() {
	r.drops.Sweep(func() map[string]bool { return termchan.OpenWindows(r.cfg.Term) })
}
