package procload

import (
	"fmt"
	"os"
)

// envOf is the HANDLINE_AGENT and HANDLINE_HOME in a process's environment, read from /proc/<pid>/environ.
func envOf(pid int) (ProcEnv, bool) {
	buf, err := os.ReadFile(fmt.Sprintf("/proc/%d/environ", pid))
	if err != nil {
		return ProcEnv{}, false
	}
	return ProcEnv{Agent: envFrom(buf, agentEnv), Home: envFrom(buf, homeEnv)}, true
}
