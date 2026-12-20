package nodes

import (
	"slices"
	"strings"

	"github.com/handline/handline/go/protocol/rpc"
)

// useCall is a Bash call of an agent's whose command names hl use, as its PreToolUse hook told it before the command started.
type useCall struct{ id, command string }

// UseCallsKept is how many of an agent's hl use calls no run has named yet are kept; past it the oldest goes.
const UseCallsKept = 16

// leaseCall is lease.call: the PreToolUse hook of a Bash call that names hl use tells its tool call id and command, so the run that
// command starts elsewhere is kept against that call (callServed); its PostToolUse tells it ended, and a call no run took is forgotten.
func (r *Registry) leaseCall(c *rpc.Conn, p map[string]any) (any, error) {
	agent, _ := p["agent"].(string)
	use, _ := p["use"].(string)
	command, _ := p["command"].(string)
	ended, _ := p["ended"].(bool)
	if agent == "" || use == "" || command == "" && !ended {
		return nil, rpc.BadRequestError("lease.call takes an agent, the tool call's id and its command", "use", rpc.InvalidParams)
	}
	if err := c.RequireSelf(agent); err != nil {
		return nil, err
	}
	if ended {
		r.forgetCall(agent, use)
	} else {
		r.tellCall(agent, use, command)
	}
	return map[string]any{}, nil
}

// tellCall keeps agent's call use, whose command names hl use, for callServed.
func (r *Registry) tellCall(agent, use, command string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.useCall == nil {
		r.useCall = map[string][]useCall{}
	}
	calls := append(r.useCall[agent], useCall{id: use, command: command})
	r.useCall[agent] = calls[max(0, len(calls)-UseCallsKept):]
}

// forgetCall drops agent's call use once it ended, whether or not a run took it.
func (r *Registry) forgetCall(agent, use string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	calls := slices.DeleteFunc(r.useCall[agent], func(c useCall) bool { return c.id == use })
	if len(calls) == 0 {
		delete(r.useCall, agent)
	} else {
		r.useCall[agent] = calls
	}
}

// callServed is the tool call of agent's whose hl use ran argv, taken so no later run names it too: the oldest call still running whose
// command holds argv's words in order, as Claude Code starts a message's calls in order; "" when none does.
func (r *Registry) callServed(agent string, argv []string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	calls := r.useCall[agent]
	for i, c := range calls {
		if holdsInOrder(c.command, argv) {
			r.useCall[agent] = slices.Delete(calls, i, i+1)
			return c.id
		}
	}
	return ""
}

// holdsInOrder is whether command holds each of words as a whole shell word (bounded by a space, quote or operator, or an end), each
// after the one before.
func holdsInOrder(command string, words []string) bool {
	for _, w := range words {
		at := wordAt(command, w)
		if at < 0 {
			return false
		}
		command = command[at+len(w):]
	}
	return true
}

// wordAt is where command first holds w as a whole shell word, -1 when it does not.
func wordAt(command, w string) int {
	const bounds = " \t\n'\";|&()<>="
	for from := 0; from <= len(command); {
		i := strings.Index(command[from:], w)
		if i < 0 {
			return -1
		}
		at, end := from+i, from+i+len(w)
		if (at == 0 || strings.IndexByte(bounds, command[at-1]) >= 0) && (end == len(command) || strings.IndexByte(bounds, command[end]) >= 0) {
			return at
		}
		from = at + 1
	}
	return -1
}
