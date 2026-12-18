package macask

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"

	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/agentctl/agentstart"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/protocol/sessiontoken"
)

// commandCap is how much of a command a row keeps, in code points.
const commandCap = 2000

// Local is the watcher of the machine whose daemon home is home: calls is the newest call of an agent's running turn here (nil: none
// known), and each change of a row goes to tell.
func Local(home string, calls func(agent string) *turns.Doing, tell func(Row) error, log func(string, ...any)) *Watcher {
	tokens := sessiontoken.New(home)
	callOf := func(agent string) *turns.Doing {
		if calls == nil || agent == "" {
			return nil
		}
		return calls(agent)
	}
	return &Watcher{
		Home:    home,
		AgentOf: tokens.AgentOf,
		Command: func(agent string, pid int) (string, string) {
			if c := callOf(agent); c != nil && c.Text != "" {
				return Capped(c.Text), callKey(c)
			}
			return commandLine(pid), ""
		},
		Running: func(agent string, pid int, call string) bool {
			if !alive(pid) {
				return false
			}
			if call == "" {
				return true
			}
			c := callOf(agent)
			return c != nil && callKey(c) == call
		},
		OwnApp:  ownApp(),
		Helper:  agentstart.App(),
		Windows: Windows,
		Tell:    tell,
		Log:     log,
	}
}

// Kept is the row as the master's board keeps it, told by node.
func (r Row) Kept(node string) db.MacAsk {
	k := db.MacAsk{Node: node, Ref: r.Ref, Agent: r.Agent, Command: r.Command, Since: r.Since, Ended: r.Ended}
	for _, a := range r.Asks {
		k.Items = append(k.Items, db.MacAskItem{Msg: a.Msg, Service: a.Service, Name: a.Name, State: a.State, At: a.At})
	}
	return k
}

func callKey(c *turns.Doing) string { return fmt.Sprint(c.At, "\x00", c.Text) }

// alive is whether process pid still runs.
func alive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// commandLine is process pid's command line, "" when it is gone.
func commandLine(pid int) string {
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ps", "-o", "command=", "-p", fmt.Sprint(pid)).Output()
	if err != nil {
		return ""
	}
	return Capped(strings.TrimSpace(string(out)))
}

// Capped is s cut to the code points a row keeps of a command.
func Capped(s string) string {
	if r := []rune(s); len(r) > commandCap {
		return string(r[:commandCap])
	}
	return s
}

// ownApp is the .app folder this daemon's executable is in, "" when it is in none.
func ownApp() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if i := strings.Index(exe, ".app/"); i >= 0 {
		return exe[:i+len(".app")]
	}
	return ""
}
