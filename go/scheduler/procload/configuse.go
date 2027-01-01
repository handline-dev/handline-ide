package procload

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/kit/lock"
)

// ConfigInUse checks for a live process of this user with the named config
// path. A process we cannot inspect may still need it.
func ConfigInUse(env, dir string) bool {
	used, err := readSample(context.Background(), time.Second, func(ctx context.Context) (bool, error) {
		return configInUse(ctx, env, dir), nil
	})
	return err != nil || used
}

func configInUse(ctx context.Context, env, dir string) bool {
	cmd := exec.CommandContext(ctx, "ps", "-wwaxo", "uid=,pid=,stat=,comm=")
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return true
	}
	uid := strconv.Itoa(os.Geteuid())
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 || fields[0] != uid || strings.HasPrefix(fields[2], "Z") ||
			!loginProcess(env, filepath.Base(strings.Join(fields[3:], " "))) {
			continue
		}
		pid, err := strconv.Atoi(fields[1])
		if err != nil {
			return true
		}
		value, known := processEnvValue(pid, env)
		if value != "" && filepath.Clean(value) == dir || !known && lock.Alive(pid) {
			return true
		}
	}
	return false
}

// The vendor binaries and their Node wrappers are the only processes that
// can hold a login session.
func loginProcess(env, command string) bool {
	if command == "node" {
		return true
	}
	switch env {
	case "CLAUDE_CONFIG_DIR":
		return command == "claude" || strings.HasPrefix(command, "claude-")
	case "CODEX_HOME":
		return command == "codex" || strings.HasPrefix(command, "codex-")
	default:
		return false
	}
}
