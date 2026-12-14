// Package jobadopt serves session.adopt, on a master or a runner, against the protected store of the daemon's own home.
package jobadopt

import (
	"errors"
	"math"
	"strconv"

	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/protocol/sessiontoken"
)

// Handler is session.adopt: a job the caller started detached (hl detach) becomes one of the caller's agent's jobs, so it and what it
// starts prove to be that agent after the caller has exited. Only an agent's own process on the local socket, for its own running child.
func Handler(jobs *sessiontoken.Tokens) func(c *rpc.Conn, params map[string]any) (any, error) {
	return func(c *rpc.Conn, params map[string]any) (any, error) {
		if c.Server().Transport != "local" || c.Pid <= 0 {
			return nil, rpc.Refused("a job is adopted on the local socket only", "role", "")
		}
		if c.Caller.Kind != "agent" {
			return nil, rpc.Refused("only an agent's session hands its proof to a job; nothing is recorded for anyone else", "role", "")
		}
		if jobs.AgentOf(c.Pid) != c.Caller.Key { // the pid the connection came from now names another process
			return nil, rpc.Refused("the calling process is no longer the agent's", "role", "")
		}
		if jobs.Nested(c.Pid) {
			return nil, rpc.Refused("a Claude Code started inside an agent's session is not that agent", "role", "")
		}
		n, ok := rpc.AsInt(params["pid"])
		if !ok || n <= 1 || n > math.MaxInt32 {
			return nil, rpc.BadRequestError("pid is a process id", "pid", rpc.InvalidParams)
		}
		pid := int(n)
		if err := jobs.Adopt(c.Caller.Key, pid, c.Pid); errors.Is(err, sessiontoken.ErrNotChild) {
			return nil, rpc.Refused("process "+strconv.Itoa(pid)+" is not a running child of the caller", "state", "")
		} else if err != nil {
			return nil, err
		}
		return map[string]any{"pid": pid, "agent": c.Caller.Key}, nil
	}
}
