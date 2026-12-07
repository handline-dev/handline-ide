package procload

import "golang.org/x/sys/unix"

// envOf is the HANDLINE_AGENT and HANDLINE_HOME in a process's environment, read with sysctl KERN_PROCARGS2 (same user, no root); ok
// false when the process cannot be read (another user's, or gone).
func envOf(pid int) (ProcEnv, bool) {
	buf, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return ProcEnv{}, false
	}
	return ProcEnv{Agent: envValue(buf, agentEnv), Home: envValue(buf, homeEnv)}, true
}
