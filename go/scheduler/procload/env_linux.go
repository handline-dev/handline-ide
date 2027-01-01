package procload

import (
	"context"
	"fmt"
	"os"
	"strings"
)

func readExecutables(_ context.Context, rows []Raw) {
	for index := range rows {
		exe, _ := os.Readlink(fmt.Sprintf("/proc/%d/exe", rows[index].PID))
		rows[index].Exe = strings.TrimSuffix(exe, " (deleted)")
	}
}

// envOf is the HANDLINE_AGENT and HANDLINE_HOME in a process's environment, read from /proc/<pid>/environ.
func envOf(pid int) (ProcEnv, bool) {
	buf, err := os.ReadFile(fmt.Sprintf("/proc/%d/environ", pid))
	if err != nil {
		return ProcEnv{}, false
	}
	return ProcEnv{Agent: envFrom(buf, agentEnv), Key: envFrom(buf, keyEnv), Home: envFrom(buf, homeEnv), OwnerAgent: envFrom(buf, ownerAgentEnv), OwnerHome: envFrom(buf, ownerHomeEnv),
		Job: envFrom(buf, jobEnv) != "", Asked: envFrom(buf, askedEnv)}, true
}

func processEnvValue(pid int, name string) (string, bool) {
	buf, err := os.ReadFile(fmt.Sprintf("/proc/%d/environ", pid))
	if err != nil {
		return "", false
	}
	return envFrom(buf, name), true
}
