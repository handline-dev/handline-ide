package clustertest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/handline/handline/go/internal/cluster"
	"github.com/handline/handline/go/kit/joined"
)

// rigNpm is the npm that owns the stand-in claude: it waits while hold is there, then puts the version in next on the device it runs on
// (its HOME) and touches the CLI, as an install replaces it.
const rigNpm = `#!/bin/sh
echo "$HOME $*" >> '%[1]s/npm.log'
while [ -f '%[1]s/npm.hold' ]; do sleep 1; done
cp '%[1]s/npm.next' "$HOME/cli-version"
touch '%[1]s/lib/node_modules/claude/claude'
`

// asNpmInstall moves the stand-in claude into an npm global folder under root, so the daemon reads it as installed by npm.
func (r *rig) asNpmInstall() {
	r.t.Helper()
	pkg := filepath.Join(r.root, "lib", "node_modules", "claude")
	for _, dir := range []string{pkg, filepath.Join(r.root, "bin")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			r.t.Fatal(err)
		}
	}
	stub := filepath.Join(r.root, "claude")
	if err := os.Rename(stub, filepath.Join(pkg, "claude")); err != nil {
		r.t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(pkg, "claude"), stub); err != nil {
		r.t.Fatal(err)
	}
	put(r.t, filepath.Join(r.root, "bin", "npm"), fmt.Sprintf(rigNpm, r.root), 0o755)
}

// version is what the stand-in claude of device n says it is.
func version(n *cluster.Node) string {
	b, _ := os.ReadFile(filepath.Join(n.UserHome(), "cli-version"))
	return strings.TrimSpace(string(b))
}

// updateCLI asks the main computer to update the runner's claude to next.
func (r *rig) updateCLI(next, request string) error {
	put(r.t, filepath.Join(r.root, "npm.next"), next+"\n", 0o644)
	var device string
	if err := r.q.QueryRow("SELECT device FROM nodes WHERE id = ?", joined.NodeIDOf(r.c.Runners[0].Home)).Scan(&device); err != nil {
		return err
	}
	_, err := r.c.Master.Call("device.update_cli", map[string]any{"device": device, "vendor": "claude", "request_id": request})
	return err
}

// update is the last CLI update as "<state> <stage> <said>".
func (r *rig) update() string {
	var state, stage, said string
	_ = r.q.QueryRow("SELECT state, COALESCE(stage, ''), COALESCE(said, '') FROM actions WHERE kind = 'cli_update' ORDER BY rowid DESC LIMIT 1").Scan(&state, &stage, &said)
	return state + " " + stage + " " + said
}

// cliUpdateRow is the two-device run of a CLI update: an agent picked for the runner gets a task while the runner's claude is being
// updated, waits, and starts once it is done; a second update then restarts its idle session in the same conversation.
func cliUpdateRow(r *rig) seen {
	master, runner := r.c.Master, r.c.Runners[0]
	r.asNpmInstall()
	hold := filepath.Join(r.root, "npm.hold")
	put(r.t, hold, "", 0o644)
	var err error
	picks := 0
	if !until(func() bool { // the runner links again after the main computer's restart
		picks++
		_, err = master.Call("agent.device.move", map[string]any{"agent": "typist", "from": joined.NodeIDOf(master.Home), "to": joined.NodeIDOf(runner.Home), "request_id": fmt.Sprintf("rig-pick-%d", picks)})
		return err == nil
	}) {
		return seen{"picking the runner refused: " + err.Error(), false}
	}
	if err := r.updateCLI("2.2.0", "rig-update-1"); err != nil {
		return seen{"update refused: " + err.Error(), false}
	}
	if !until(func() bool { return strings.Contains(r.update(), "updating") }) {
		return seen{"the update did not begin: " + r.update(), false}
	}
	if _, err := master.Call("task.new", map[string]any{"owner": "typist", "title": "work", "body": "do the work", "time_box": "30m", "request_id": "rig-task"}); err != nil {
		return seen{"task refused: " + err.Error(), false}
	}
	time.Sleep(15 * time.Second) // several ticks: a start that is not held has happened by now
	during := len(r.starts("typist"))
	if err := os.Remove(hold); err != nil {
		r.t.Fatal(err)
	}
	started := until(func() bool { return r.startedUnder(runner) == 1 && r.live() == 1 })
	var task int64
	took := started && until(func() bool {
		return r.q.QueryRow("SELECT current_task FROM agent_state WHERE agent = 'a91' AND state = 'IDLE' AND current_task IS NOT NULL").Scan(&task) == nil
	})
	what := fmt.Sprintf("starts while updating %d; after it: started on the runner %t, took its task %t, runner at %q, main computer at %q",
		during, started, took, version(runner), version(master))
	if during != 0 || !took || version(runner) != "2.2.0" || version(master) != "" {
		return seen{what + "; update " + r.update(), false}
	}
	if err := r.updateCLI("2.3.0", "rig-update-2"); err != nil {
		return seen{what + "; second update refused: " + err.Error(), false}
	}
	restarted := until(func() bool {
		starts := r.starts("typist")
		return len(starts) == 2 && strings.Contains(starts[1], "--resume") && r.startedUnder(runner) == 2 && r.live() == 1
	})
	var state, detail string
	_ = r.q.QueryRow("SELECT state, COALESCE(detail, '') FROM agent_state WHERE agent = 'a91'").Scan(&state, &detail)
	what += fmt.Sprintf("; second update (%s): idle session resumed on the new CLI %t (runner at %q, %d starts, %d live, agent %s %s)",
		strings.TrimSpace(r.update()), restarted, version(runner), len(r.starts("typist")), r.live(), state, detail)
	return seen{what, restarted && version(runner) == "2.3.0"}
}
