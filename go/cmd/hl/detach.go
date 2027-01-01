package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"

	"github.com/handline/handline/go/internal/hlclient"
)

// detach is `hl detach [--log FILE] [--asked REASON] -- <command...>`: the command runs in a session of its own, its input from nothing and its output
// to the log, and hl exits at once with its pid printed, so whatever ran hl (a git hook) does not wait for it. An agent's session asks the
// daemon to adopt it, so the job and what it starts stay that agent's after hl has gone; a founder's job needs nothing kept. Nothing runs
// for a caller the daemon cannot name. --asked marks the job as one the person asked for, with why: nothing ends it by itself.
func detach(c *hlclient.Client, args []string) (int, bool) {
	logFile, asked, argv, ok := detachArgs(args)
	if !ok {
		return 0, false
	}
	if hlclient.Agent() != "" && c.CurrentAgent() == "" {
		fmt.Fprintln(os.Stderr, hlclient.WhoRefusal("detach"))
		return 1, true
	}
	who, err := c.Call("whoami", nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "hl detach: nothing was started: %v\n", err)
		return 1, true
	}
	caller, _ := who["caller"].(map[string]any)
	kind := str(caller, "kind")
	if kind != "agent" && kind != "person" {
		fmt.Fprintf(os.Stderr, "hl detach: nothing was started: the daemon reads this caller as %s\n", kind)
		return 1, true
	}
	cmd, err := startDetached(argv, logFile, asked)
	if err != nil {
		fmt.Fprintf(os.Stderr, "hl detach: %v\n", err)
		return 1, true
	}
	pid := cmd.Process.Pid
	if kind == "agent" {
		if _, err := c.Call("session.adopt", map[string]any{"pid": pid}); err != nil { // the job would run as nobody: it does not run
			_ = syscall.Kill(-pid, syscall.SIGKILL)
			_, _ = cmd.Process.Wait()
			fmt.Fprintf(os.Stderr, "hl detach: the job was stopped, as the daemon did not adopt it: %v\n", err)
			return 1, true
		}
	}
	fmt.Println(pid)
	return 0, true
}

// detachArgs is the log file and the reason the person asked for the job ("" for none of either), and the command after --.
func detachArgs(args []string) (logFile, asked string, argv []string, ok bool) {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--":
			return logFile, asked, args[i+1:], i+1 < len(args)
		case "--log":
			if i+1 == len(args) || logFile != "" {
				return "", "", nil, false
			}
			i++
			logFile = args[i]
		case "--asked":
			if i+1 == len(args) || asked != "" || strings.TrimSpace(args[i+1]) == "" || strings.ContainsAny(args[i+1], "\r\n") {
				return "", "", nil, false
			}
			i++
			asked = strings.TrimSpace(args[i])
		default:
			return "", "", nil, false
		}
	}
	return "", "", nil, false
}

// jobEnv is set for a job hl detach starts, and so for all it runs: hl sim holds a device it boots there until the job ends.
const jobEnv = "HANDLINE_JOB"

// askedEnv is the reason of a job marked --asked, which all it runs carries: procload reads it.
const askedEnv = "HANDLINE_ASKED"

// startDetached starts argv in a new session, stdin from /dev/null and stdout and stderr to logFile, appended (/dev/null when "").
func startDetached(argv []string, logFile, asked string) (*exec.Cmd, error) {
	in, err := os.Open(os.DevNull)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	outPath, flags := os.DevNull, os.O_WRONLY
	if logFile != "" {
		outPath, flags = logFile, os.O_WRONLY|os.O_CREATE|os.O_APPEND
	}
	out, err := os.OpenFile(outPath, flags, 0o644)
	if err != nil {
		return nil, fmt.Errorf("nothing was started: the log: %w", err)
	}
	defer out.Close()
	cmd := exec.CommandContext(context.Background(), argv[0], argv[1:]...) // it outlives hl: nothing cancels it
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, out
	cmd.Env = append(os.Environ(), jobEnv+"=1")
	if asked != "" {
		cmd.Env = append(cmd.Env, askedEnv+"="+asked)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("nothing was started: %w", err)
	}
	return cmd, nil
}
