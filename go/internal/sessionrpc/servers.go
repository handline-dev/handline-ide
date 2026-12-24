package sessionrpc

import (
	"errors"
	"fmt"

	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/procload"
)

// ErrServerMachineOffline is what Env.StopServer says for a server on a machine that cannot be reached now.
var ErrServerMachineOffline = errors.New("the machine the agent's session is on is offline")

func registerServers(s *rpc.Server, e *Env) {
	if e.StopServer != nil {
		s.Register("agent.server.stop", rpc.Method{Session: true, Handler: e.stopServer})
	}
}

// stopServer is agent.server.stop: it ends the agent's listed server on a port, wherever its session is.
func (e *Env) stopServer(_ *rpc.Conn, params map[string]any) (any, error) {
	agent, err := rpc.AgentNamed(e.Home, params)
	if err != nil {
		return nil, err
	}
	port, ok := rpc.AsInt(params["port"])
	if !ok || port < 1 || port > 65535 {
		return nil, rpc.BadParam("port is a number from 1 to 65535", "port")
	}
	n, err := e.StopServer(agent, int(port))
	switch {
	case errors.Is(err, procload.ErrNoServer):
		return nil, rpc.NotFoundError(fmt.Sprintf("%s lists no server on port %d (it may have ended)", addr.Ref(agent), port))
	case errors.Is(err, ErrServerMachineOffline):
		return nil, rpc.Refused(addr.Ref(agent)+": "+err.Error(), "state", "")
	case err != nil:
		return nil, err
	}
	if e.RefreshView != nil { // the list drops it now, not at the next tick's view
		e.RefreshView(agent)
	}
	return map[string]any{"accepted": true, "said": fmt.Sprintf("%s: told the server on port %d to stop (%d process)", addr.Ref(agent), port, n)}, nil
}
