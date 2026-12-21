package runner

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/kit/paths"
)

// Older runners type the command as sent. The shell can find its own CLI
// without needing the main computer's installation path.
const launchViaShell = `/bin/sh -c 'if [ -x "$HANDLINE_BIN" ]; then exec "$HANDLINE_BIN" "$@"; fi; if command -v hl >/dev/null; then exec hl "$@"; fi; if command -v handline >/dev/null; then exec handline "$@"; fi; exec "$HOME/.local/bin/hl" "$@"' hl`

// LaunchForShell keeps a launch line usable by an older runner and leaves
// ordinary terminal commands alone.
func LaunchForShell(command string) string {
	args, ok := launchArguments(command)
	if !ok {
		return command
	}
	return launchViaShell + " launch " + args
}

func launchArguments(command string) (string, bool) {
	const separator = " launch "
	for offset := 0; offset < len(command); {
		index := strings.Index(command[offset:], separator)
		if index < 0 {
			break
		}
		at := offset + index
		prefix, args := command[:at], command[at+len(separator):]
		if prefix == launchViaShell {
			return args, args != ""
		}
		if executable, literal := term.CommandWord(prefix); literal {
			isHL := slices.Contains(paths.Commands, filepath.Base(executable)) || executable == paths.HlExe()
			return args, isHL && args != ""
		}
		if command[0] != '\'' {
			break
		}
		// A quoted path can contain the separator before its closing quote.
		offset = at + len(separator)
	}
	return "", false
}

func (r *Runner) localLaunchKeys(handle, keys string) string {
	args, ok := launchArguments(keys)
	if !ok {
		return keys
	}
	agent, _ := r.sessionInPane(handle)
	return r.localLaunch(agent, args, keys)
}

func (r *Runner) localLaunch(agent, args, original string) string {
	asked, _, _ := strings.Cut(args, " ")
	if agent == "" || asked != agent {
		return original
	}
	return shellQuote(r.cfg.HL) + " launch " + args
}
