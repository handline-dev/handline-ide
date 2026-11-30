package lifecycle

import (
	"net/url"
	"strings"
)

// electronGuard is loaded into every node process of an agent's session (NODE_OPTIONS --import). In an Electron main process it adds an
// uncaughtException listener, so Electron's own handler, which shows a modal error box when it is the only listener, stays quiet: an
// agent's dev Electron must never put a dialog on the person's screen. The error goes to stderr and the process runs on, as Electron's
// own does. Anywhere else it does nothing. It travels as a data URL, not a file: a file under the home any session may write would be
// code run in every other session's node.
const electronGuard = `if (process.versions.electron && process.type === 'browser') process.on('uncaughtException', (e) => ` +
	`process.stderr.write('Uncaught exception in the main process: ' + (e && e.stack ? e.stack : e) + '\n'));`

// electronGuardOption is the NODE_OPTIONS entry that loads electronGuard: one word, with no space or quote for node's parser to split.
var electronGuardOption = "--import=data:text/javascript," + strings.ReplaceAll(url.QueryEscape(electronGuard), "+", "%20")

// guardElectron adds the guard to env's NODE_OPTIONS, after what is there, once.
func guardElectron(env map[string]string) {
	if strings.Contains(env["NODE_OPTIONS"], electronGuardOption) {
		return
	}
	env["NODE_OPTIONS"] = strings.TrimSpace(env["NODE_OPTIONS"] + " " + electronGuardOption)
}
