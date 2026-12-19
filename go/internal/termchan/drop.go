package termchan

import (
	"encoding/base64"
	"errors"
	"strconv"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/kit/drops"
	"github.com/handline/handline/go/protocol/rpc"
)

// A file the owner drops on a shell or command window that runs on another machine than their app is uploaded to that machine
// (attachment.put's destination drop) and kept in its drops folder (kit/drops); terminal.where tells the app which windows those are.

// Drop takes a chunk of a file the owner dropped on shell or command window handle: kept in this machine's drops folder for a window
// here, sent over its link to the runner for a window there.
func (e *Env) Drop(c *rpc.Conn, handle string, in drops.Chunk) (map[string]any, error) {
	if !c.Caller.Allows("owner") {
		return nil, rpc.Refused("a file is dropped on a shell or command window only by the owner, who alone types there", "role", "")
	}
	if node, pane, ok := e.onRunner(handle); ok {
		got, err := e.Relay.Call(node, "runner.drop", map[string]any{"handle": pane, "name": in.Name, "bytes": in.Bytes,
			"offset": in.Offset, "upload": in.Upload, "data": base64.StdEncoding.EncodeToString(in.Data)})
		var refusal *rpc.Error
		if err != nil && !errors.As(err, &refusal) {
			return nil, rpc.Refused("the machine window "+handle+" runs on was not reached: "+err.Error(), "state", "")
		}
		return got, err
	}
	if e.Drops == nil {
		return nil, rpc.Refused("this daemon takes no dropped file", "unsupported", "")
	}
	return DropInto(e.Drops, e.localHost(), handle, in)
}

// DropInto is a chunk of a file dropped on window handle of host, put in store: the window is checked on the chunk that opens the upload.
func DropInto(store *drops.Store, host any, handle string, in drops.Chunk) (map[string]any, error) {
	if in.Upload == "" {
		if err := dropWindow(host, handle); err != nil {
			return nil, err
		}
	}
	out, err := store.Put(handle, in)
	if e := drops.As(err); e != nil {
		switch {
		case e.Limit:
			return nil, rpc.Refused(e.Message, "limit", "")
		case e.Unknown:
			return nil, notFound(e.Message, "upload", in.Upload)
		}
		r := rpc.BadRequestError(e.Message, e.Field, rpc.InvalidParams)
		if e.Field == "offset" {
			r.Data["received"] = e.Received
		}
		return nil, r
	}
	if err != nil {
		return nil, err
	}
	reply := map[string]any{"accepted": true, "said": strconv.FormatInt(out.Received, 10) + " of " + strconv.FormatInt(in.Bytes, 10) + " bytes",
		"upload": out.Upload, "received": out.Received}
	if out.Path != "" {
		reply["path"] = out.Path
	}
	return reply, nil
}

// dropWindow refuses a handle that is not an open shell or command window of host: an agent's own terminal takes a file as a chat
// attachment, and a command that has ended reads nothing more.
func dropWindow(host any, handle string) error {
	sh, ok := host.(term.Shells)
	if !ok {
		return rpc.Refused("this terminal host opens no shell to drop a file on", "unsupported", "")
	}
	if agent, known := sh.PaneShell(handle); !known || agent == "" {
		return notFound("no shell or command window "+handle+": a file for an agent goes in its chat", "terminal", handle)
	}
	if r, ok := host.(term.Runs); ok && r.PaneRuns()[handle].Dead {
		return rpc.Refused("the command of window "+handle+" has ended", "state", "")
	}
	return nil
}

// OpenWindows is the windows of host whose drops stay: every one it lists. A command window that ended keeps them until it closes, since
// its output is told to the agent after it ends, masked with them. nil when host cannot say.
func OpenWindows(host any) map[string]bool {
	l, ok := host.(interface{ ListTerminals() map[string]bool })
	if !ok {
		return nil
	}
	list := l.ListTerminals()
	if list == nil {
		return nil
	}
	open := map[string]bool{}
	for h, listed := range list {
		if listed {
			open[h] = true
		}
	}
	return open
}

// SweepDrops removes the drops of this machine's windows that closed.
func (e *Env) SweepDrops() {
	if e != nil && e.Drops != nil {
		e.Drops.Sweep(func() map[string]bool { return OpenWindows(e.localHost()) })
	}
}

// closedWindow removes the drops of a window of this machine that was just closed; a runner removes its own (runner.window.close).
func (e *Env) closedWindow(handle string) {
	if _, _, remote := e.onRunner(handle); !remote && e.Drops != nil {
		_ = e.Drops.Remove(handle)
	}
}

// localHost is the terminal host of this machine alone.
func (e *Env) localHost() term.Backend {
	b := e.Backend()
	if m, ok := b.(*term.Machines); ok {
		return m.Local
	}
	return b
}

// where is terminal.where: the machine a terminal runs on, and whether that is the caller's own (Where).
func (e *Env) where(c *rpc.Conn, params map[string]any) (any, error) {
	handle, _, err := e.handleOf(map[string]any{"terminal": params["terminal"]})
	if err != nil {
		return nil, err
	}
	node, _, _ := e.onRunner(handle)
	machine, here, err := e.Where(c, node)
	if err != nil {
		return nil, err
	}
	return map[string]any{"terminal": handle, "machine": machine, "here": here}, nil
}
