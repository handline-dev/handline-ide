package cluster

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// end signals the daemon's process group and waits for its terminal shells before cleanup.
func (n *Node) end(sig syscall.Signal) error {
	panes, paneErr := n.terminalProcesses()
	pid := n.pid()
	if pid != 0 {
		if err := syscall.Kill(-pid, sig); err != nil && !errors.Is(err, syscall.ESRCH) {
			return err
		}
		if !n.gone(pid) {
			_ = syscall.Kill(-pid, syscall.SIGKILL)
			if !n.gone(pid) {
				return fmt.Errorf("%s (pid %d) did not stop", n.Name, pid)
			}
		}
	}
	if n.lifeline != nil {
		_ = n.lifeline.Close()
	}
	n.cmd, n.lifeline = nil, nil
	_ = os.Remove(n.pidFile())
	lastPanes, lastErr := n.terminalProcesses()
	if panes == nil {
		panes = lastPanes
	} else {
		for pid, start := range lastPanes {
			panes[pid] = start
		}
	}
	paneErr = errors.Join(paneErr, lastErr)
	out, killErr := n.terminalCommand("kill-server")
	if killErr != nil && !noTerminalServer(out) {
		return errors.Join(paneErr, fmt.Errorf("stop terminal server: %s: %w", strings.TrimSpace(string(out)), killErr))
	}
	return errors.Join(paneErr, waitTerminalProcesses(panes))
}

func (n *Node) terminalCommand(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), StopWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, "tmux", append([]string{"-L", n.tmux()}, args...)...)
	cmd.WaitDelay = time.Second
	return cmd.CombinedOutput()
}

// terminalProcesses identifies the live pane leaders before tmux drops their terminals.
func (n *Node) terminalProcesses() (map[string]string, error) {
	out, err := n.terminalCommand("list-panes", "-a", "-F", "#{pane_dead} #{pane_pid}")
	if err != nil {
		if noTerminalServer(out) {
			return nil, nil
		}
		return nil, fmt.Errorf("list terminal processes: %s: %w", strings.TrimSpace(string(out)), err)
	}
	var pids []string
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) != 2 || fields[0] != "0" && fields[0] != "1" {
			return nil, fmt.Errorf("unrecognized terminal pane entry: %q", line)
		}
		if fields[0] == "1" {
			continue
		}
		pid, err := strconv.Atoi(fields[1])
		if err != nil || pid <= 1 {
			return nil, fmt.Errorf("invalid terminal process in pane entry: %q", line)
		}
		pids = append(pids, fields[1])
	}
	return terminalIdentities(pids)
}

func noTerminalServer(out []byte) bool {
	message := strings.ToLower(string(out))
	return strings.Contains(message, "no server running") ||
		strings.Contains(message, "error connecting") && strings.Contains(message, "no such file or directory")
}

// terminalIdentities keeps the start time with each pid, so a reused pid cannot hold up cleanup.
func terminalIdentities(pids []string) (map[string]string, error) {
	if len(pids) == 0 {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), StopWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ps", "-o", "pid=,lstart=,stat=", "-p", strings.Join(pids, ","))
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 && len(out) == 0 && len(exit.Stderr) == 0 {
			return nil, nil // none remains
		}
		return nil, fmt.Errorf("read terminal processes: %w", err)
	}
	identities := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) != 7 {
			return nil, fmt.Errorf("unrecognized terminal process entry: %q", line)
		}
		if !strings.HasPrefix(fields[6], "Z") {
			identities[fields[0]] = strings.Join(fields[1:6], " ")
		}
	}
	return identities, nil
}

func waitTerminalProcesses(panes map[string]string) error {
	deadline := time.Now().Add(StopWait)
	for len(panes) != 0 {
		pids := make([]string, 0, len(panes))
		for pid := range panes {
			pids = append(pids, pid)
		}
		live, err := terminalIdentities(pids)
		if err != nil {
			return err
		}
		for pid, start := range panes {
			if live[pid] != start {
				delete(panes, pid)
			}
		}
		if len(panes) == 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("terminal processes did not stop: %v", pids)
		}
		time.Sleep(50 * time.Millisecond)
	}
	return nil
}
