package procload

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// readExecutables reads ps's executable paths without arguments, preserving spaces.
func readExecutables(parent context.Context, rows []Raw) {
	ctx, cancel := context.WithTimeout(parent, time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ps", "-wwaxo", "pid=,comm=")
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return
	}
	paths := make(map[int]string, len(rows))
	for _, line := range strings.Split(string(out), "\n") {
		pidText, path, _ := strings.Cut(strings.TrimSpace(line), " ")
		pid, err := strconv.Atoi(pidText)
		if err == nil {
			paths[pid] = strings.TrimSpace(path)
		}
	}
	for index := range rows {
		rows[index].Exe = strings.Clone(paths[rows[index].PID])
	}
}

// envOf is the HANDLINE_AGENT and HANDLINE_HOME in a process's environment, read with sysctl KERN_PROCARGS2 (same user, no root); ok
// false when the process cannot be read (another user's, or gone).
func envOf(pid int) (ProcEnv, bool) {
	buf, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return ProcEnv{}, false
	}
	return ProcEnv{Agent: envValue(buf, agentEnv), Key: envValue(buf, keyEnv), Home: envValue(buf, homeEnv), OwnerAgent: envValue(buf, ownerAgentEnv), OwnerHome: envValue(buf, ownerHomeEnv),
		Job: envValue(buf, jobEnv) != "", Asked: envValue(buf, askedEnv)}, true
}

func processEnvValue(pid int, name string) (string, bool) {
	buf, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return "", false
	}
	return envValue(buf, name), true
}
