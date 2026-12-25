package sessionrpc

import (
	"github.com/handline/handline/go/protocol/rpc"
)

// LaunchRequest is what a terminal's `hl launch` knows that the daemon does not: where it runs and what it was given.
type LaunchRequest struct {
	Agent, Account, Why, By, PromptFile string
	Extra                               []string
	Force                               bool
	Cwd, Binary, HlExe                  string
	Env                                 map[string]string
	Handle, WorktreeID                  string
	PID                                 int
}

// LaunchResult is the command line and environment the caller becomes, and what it should tell the person first.
type LaunchResult struct {
	Argv, Env, Warnings []string
	Hold                *Hold
}

// Hold is a Chat session's holder: hl launch runs Argv under it.
type Hold struct {
	Socket string   `json:"socket"`
	Init   []string `json:"init"`
	Secret string   `json:"secret"`
}

// LaunchRefusal is a launch that must not go ahead, in words for the person at the terminal.
type LaunchRefusal struct{ Msg string }

func (r *LaunchRefusal) Error() string { return r.Msg }

// launchPrepare is session.launch_prepare: the builds and records of `hl launch`, which then locks the worktree and execs what this
// returns. Only the local socket serves it, for a process that is not yet any agent's session and runs in the terminal the daemon opened
// for the agent, or holds the founder key; the pid is the peer's own.
func (e *Env) launchPrepare(c *rpc.Conn, params map[string]any) (any, error) {
	if c.Server().Transport != "local" || c.Pid <= 0 {
		return nil, rpc.Refused("a launch is prepared on the local socket only", "role", "")
	}
	if c.Caller.Kind == "agent" { // its env carries the agent's secrets: no other session reads them this way
		return nil, rpc.Refused("a launch is prepared outside any agent's session", "role", "")
	}
	req, err := ParseLaunch(params)
	if err != nil {
		return nil, err
	}
	req.PID = c.Pid
	if req.Agent, err = rpc.AgentNamed(e.Home, params); err != nil { // the roster is asked once the input is known to be well formed
		return nil, err
	}
	// Without the founder key only the terminal the daemon opened for the agent launches it: any other process of this user, one that
	// left an agent's session behind included, would be handed the agent's secrets and recorded as its session.
	if c.Caller.Role != "owner" && (e.InOwnPane == nil || !e.InOwnPane(req.Agent, req.Handle, c.Pid)) {
		return nil, rpc.Refused("a launch is prepared in the terminal the daemon opened for the agent", "role", "")
	}
	res, err := e.Launch(req)
	if refused, ok := err.(*LaunchRefusal); ok {
		return nil, rpc.Refused(refused.Msg, "state", "")
	}
	if err != nil {
		return nil, err
	}
	out := map[string]any{"argv": res.Argv, "env": res.Env, "warnings": res.Warnings}
	if res.Hold != nil {
		out["hold"] = res.Hold
	}
	return out, nil
}

// ParseLaunch is session.launch_prepare's params but the agent, checked: what hl launch knows of where it runs.
func ParseLaunch(params map[string]any) (LaunchRequest, error) {
	var err error
	str := func(k string) (string, error) {
		v, present := params[k]
		if !present {
			return "", nil
		}
		s, ok := v.(string)
		if !ok {
			return "", rpc.BadParam(k+" is text", k)
		}
		return s, nil
	}
	req := LaunchRequest{}
	for k, dst := range map[string]*string{"account": &req.Account, "why": &req.Why, "by": &req.By, "prompt_file": &req.PromptFile,
		"cwd": &req.Cwd, "binary": &req.Binary, "hl_exe": &req.HlExe, "handle": &req.Handle, "worktree_id": &req.WorktreeID} {
		if *dst, err = str(k); err != nil {
			return LaunchRequest{}, err
		}
	}
	if req.Cwd == "" || req.Cwd[0] != '/' {
		return LaunchRequest{}, rpc.BadParam("cwd is the absolute folder the launch runs in", "cwd")
	}
	if req.Force, err = rpc.OptBool(params, "force"); err != nil {
		return LaunchRequest{}, err
	}
	if list, present := params["extra"]; present {
		items, ok := list.([]any)
		if !ok {
			return LaunchRequest{}, rpc.BadParam("extra is a list of text", "extra")
		}
		for _, it := range items {
			t, ok := it.(string)
			if !ok {
				return LaunchRequest{}, rpc.BadParam("extra is a list of text", "extra")
			}
			req.Extra = append(req.Extra, t)
		}
	}
	req.Env = map[string]string{}
	if m, present := params["env"]; present {
		obj, ok := m.(map[string]any)
		if !ok {
			return LaunchRequest{}, rpc.BadParam("env is an object of text", "env")
		}
		for k, v := range obj {
			t, ok := v.(string)
			if !ok {
				return LaunchRequest{}, rpc.BadParam("env is an object of text", "env")
			}
			req.Env[k] = t
		}
	}
	return req, nil
}
