package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/handline/handline/go/internal/hlclient"
)

// handoffCheckLimit is how long a handoff_check may run before the handoff goes on without it: inside the two minutes an agent's shell
// tool gives a command by default, past which hl could be ended with nothing handed on.
const handoffCheckLimit = 110 * time.Second

// handoffTipEnv names, in handoff_check's environment, the commit the handoff hands on.
const handoffTipEnv = "HANDLINE_HANDOFF_TIP"

// handoffCheck runs the workspace's handoff_check before task tid is handed to its land_by agent `to`; false refuses the handoff.
func handoffCheck(c *hlclient.Client, tid int, to, branch string) bool {
	agent := hlclient.Agent()
	if agent == "" {
		return true
	}
	// A daemon that does not answer, or is older than the rule, names no check: the handoff itself says what is wrong.
	got, err := c.Call("land.handoff", map[string]any{"agent": agent, "task": tid, "to": to})
	if err != nil || str(got, "command") == "" {
		return true
	}
	command := str(got, "command")
	fmt.Printf("Running handoff_check `%s` (up to %s)...\n", command, handoffCheckLimit)
	pass, say := runHandoffCheck(command, branch, handoffCheckLimit)
	if say != "" {
		fmt.Printf("T%d %s\n", tid, say)
	}
	return pass
}

// runHandoffCheck runs command at the top of the repository this is in, naming it the commit handed on (branch, or HEAD): whether the
// handoff goes on, and what to say of the task, "" for a pass. A check that could not run, or ran past limit, lets it through and says so.
func runHandoffCheck(command, branch string, limit time.Duration) (bool, string) {
	unchecked := func(why string) (bool, string) {
		return true, fmt.Sprintf("goes on unchecked: handoff_check `%s` %s. The lander still checks everything.", command, why)
	}
	rev := "HEAD"
	if branch != "" {
		rev = "refs/heads/" + branch
	}
	top := strings.TrimSpace(originGit(".", "rev-parse", "--show-toplevel"))
	tip := ""
	if top != "" {
		tip = strings.TrimSpace(originGit(top, "rev-parse", "--verify", "--quiet", "--end-of-options", rev+"^{commit}"))
	}
	if tip == "" {
		return unchecked("could not start (no commit of " + rev + " here)")
	}
	stopped, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	ctx, cancel := context.WithTimeout(stopped, limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.Dir = top
	cmd.Env = append(os.Environ(), handoffTipEnv+"="+tip)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // one group, so the limit ends what the check started too
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.CombinedOutput()
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	tail := strings.Join(lines[max(0, len(lines)-40):], "\n")
	var exit *exec.ExitError
	switch {
	case stopped.Err() != nil:
		return false, "was not handed on: handoff_check was stopped."
	case ctx.Err() != nil:
		pass, say := unchecked("ran past " + limit.String())
		if tail != "" {
			say += " The end of its output:\n" + tail // where the time went
		}
		return pass, say
	case err == nil || errors.Is(err, exec.ErrWaitDelay): // exit 0, something it started still holding the output
		return true, ""
	case !errors.As(err, &exit):
		return unchecked("could not run (" + err.Error() + ")")
	}
	// 125 to 127 are the script's, or the shell's, word that the check did not run; -1 is a signal.
	if code := exit.ExitCode(); code < 0 || code >= 125 && code <= 127 {
		_, say := unchecked("could not run")
		return true, say + " The end of its output:\n" + tail
	}
	return false, fmt.Sprintf("was not handed on: handoff_check `%s` failed. The end of its output:\n%s", command, tail)
}
