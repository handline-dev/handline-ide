package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"github.com/handline/handline/go/internal/hlclient"
)

// detach is `hl detach [--log FILE] -- <command...>`: the command runs in a session of its own, its input from nothing and its output
// to the log, and hl exits at once with its pid printed, so whatever ran hl (a git hook) does not wait for it. An agent's session asks the
// daemon to adopt it, so the job and what it starts stay that agent's after hl has gone; a founder's job needs nothing kept. Nothing runs
// for a caller the daemon cannot name.
func detach(c *hlclient.Client, args []string) (int, bool) {
	logFile, argv, ok := detachArgs(args)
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
	cmd, err := startDetached(argv, logFile)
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

// detachArgs is the log file ("" for none) and the command after --.
func detachArgs(args []string) (logFile string, argv []string, ok bool) {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--":
			return logFile, args[i+1:], i+1 < len(args)
		case "--log":
			if i+1 == len(args) || logFile != "" {
				return "", nil, false
			}
			i++
			logFile = args[i]
		default:
			return "", nil, false
		}
	}
	return "", nil, false
}

// jobEnv is set for a job hl detach starts, and so for all it runs: hl sim holds a device it boots there until the job ends.
const jobEnv = "HANDLINE_JOB"

// startDetached starts argv in a new session, stdin from /dev/null and stdout and stderr to logFile, appended (/dev/null when "").
func startDetached(argv []string, logFile string) (*exec.Cmd, error) {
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
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("nothing was started: %w", err)
	}
	return cmd, nil
}
