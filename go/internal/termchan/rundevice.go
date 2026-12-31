package termchan

import (
	"errors"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/cmdruns"
	"github.com/handline/handline/go/protocol/rpc"
)

// createRun opens the run's window and writes its row in q; a row that cannot be written closes the window.
func (e *Env) createRun(q db.Q, host term.Shells, agent, cwd, command string, block cmdruns.Block, secretFiles map[string]string) (string, func(), error) {
	runner, can := host.(term.Runs)
	if !can {
		return "", nil, rpc.Refused("the terminal host ("+e.Backend().Name()+") cannot run a command", "unsupported", "")
	}
	started := cmdruns.Now()
	// The runner's device is read before the window opens and again before the row: if it changed meanwhile, the window is closed.
	device, err := runnerDevice(q, host, cwd)
	if err != nil {
		return "", nil, rpc.Refused("no shell was opened: "+err.Error(), "state", "")
	}
	const keepDone = true
	handle, why := runner.CreateRun(cwd, agent+"-run", agent, cmdruns.Run{Block: block.String(), Started: started}.Tag(), secretsPrelude(secretFiles), command, keepDone)
	if handle == "" {
		return "", nil, rpc.Refused("no shell was opened: "+why, "state", "")
	}
	undo := func() {
		if h, ok := host.(term.Host); ok { // a window with no row is no run: nothing would settle it
			const closeTab = true
			h.CloseTerminal(handle, closeTab)
		}
	}
	if after, err := runnerDevice(q, host, cwd); err != nil || after != device {
		undo()
		if err == nil {
			err = errors.New("its device was replaced as the window opened")
		}
		return "", nil, rpc.Refused("no shell was opened: "+err.Error(), "state", "")
	}
	if _, err := cmdruns.StartOn(q, block, handle, agent, command, started, secretFiles, device); err != nil {
		undo()
		return "", nil, err
	}
	return handle, undo, nil
}

// runnerDevice is the device row of the runner a command run for cwd opens on; "" when it opens on this machine.
func runnerDevice(q db.Q, host term.Shells, cwd string) (string, error) {
	on, ok := host.(interface {
		RunnerOf(cwd string) (string, error)
	})
	if !ok {
		return "", nil
	}
	node, err := on.RunnerOf(cwd)
	if err != nil || node == "" {
		return "", err
	}
	device, err := db.DeviceOfNode(q, node)
	if err == nil && device == "" {
		err = errors.New("its device is not paired")
	}
	return device, err
}
