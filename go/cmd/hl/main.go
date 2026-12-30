// Command hl is the hl CLI. A command it does not have, or a form it does not parse, is refused with exit 2.
package main

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/handline/handline/go/internal/hlclient"
)

// command runs a command on its arguments; ok false is a form it does not take.
type command func(c *hlclient.Client, args []string) (code int, ok bool)

var commands = map[string]command{
	"agent":     agentCmd,
	"chat":      chat,
	"chats":     chatsCmd,
	"daemon":    daemonCmd,
	"dev":       dev,
	"device":    device,
	"handoff":   handoffCmd,
	"hook":      hook,
	"propose":   propose,
	"init":      initCmd,
	"github":    githubCmd,
	"inbox":     inbox,
	"land":      landCmd,
	"launch":    launch,
	"lesson":    lesson,
	"desk":      desk,
	"detach":    detach,
	"load":      loadCmd,
	"node":      nodeCmd,
	"office":    officeCmd,
	"prefs":     prefs,
	"progress":  progress,
	"read":      read,
	"say":       say,
	"screen":    screenCmd,
	"settings":  settingsCmd,
	"secrets":   secretsCmd,
	"sim":       simCmd,
	"task":      task,
	"traffic":   trafficCmd,
	"team":      teamCmd,
	"group":     groupCmd,
	"use":       useCmd,
	"browser":   browserCmd,
	"version":   versionCmd,
	"withdraw":  withdraw,
	"workspace": workspaceCmd,
}

func main() {
	argv := os.Args[1:]
	if len(argv) == 0 || argv[0] == "-h" || argv[0] == "--help" {
		fmt.Fprintf(os.Stderr, "usage: hl <command> ...\ncommands: %s\npropose: propose a change the founder approves (agents, links, team, context, schedules)\n", strings.Join(names(), ", "))
		os.Exit(2)
	}
	run := commands[argv[0]]
	if argv[0] == "opencode-chat" {
		run = opencodeChat
	}
	if run == nil {
		fmt.Fprintf(os.Stderr, "hl: unknown command %q\ncommands: %s\n", argv[0], strings.Join(names(), ", "))
		os.Exit(2)
	}
	c := hlclient.New()
	if argv[0] != "hook" { // a hook's output is the agent's CLI's to read
		c.OnWait = func() { fmt.Fprintln(os.Stderr, "hl: the daemon is restarting; waiting for it") }
	}
	if why := hlclient.LiveRefusal(c.Home); why != "" {
		fmt.Fprintln(os.Stderr, why)
		os.Exit(1)
	}
	watchSkew(c, argv[0], os.Stderr)
	if code, ok := run(c, argv[1:]); ok {
		os.Exit(code)
	}
	refuseArgs(argv[0], argv[1:])
	os.Exit(2)
}

// refuseArgs says on stderr what is wrong with a verb's arguments, then the verb's form and one example.
func refuseArgs(verb string, args []string) {
	why := ""
	if argProblem != "" {
		why = " (" + argProblem + ")"
	}
	fmt.Fprintf(os.Stderr, "hl %s: arguments not understood%s: %s\n", verb, why, strings.Join(args, " "))
	if u, ok := usageOf(verb, args); ok {
		fmt.Fprintf(os.Stderr, "usage: %s\ne.g.   %s\n", u[0], u[1])
	}
	if hint := askHint(verb, args); hint != "" {
		fmt.Fprintln(os.Stderr, hint)
	}
}

func names() []string {
	var out []string
	for n := range commands {
		if n == "launch" {
			continue // the daemon's own entry into an agent's pane, not a command for people
		}
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// plain is the arguments when none is an option.
func plain(args []string) bool {
	for _, a := range args {
		if len(a) > 1 && a[0] == '-' {
			return false
		}
	}
	return true
}
