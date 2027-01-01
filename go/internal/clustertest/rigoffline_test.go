package clustertest

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/handline/handline/go/kit/joined"
)

// holdMove starts a move while a turn is blocked at a FIFO, so a row can change the cluster at its wait stage.
func holdMove(r *rig, id int64) (func() bool, error) {
	fifo := filepath.Join(r.root, "move-gate")
	marker := filepath.Join(r.root, "move-turn")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		return nil, err
	}
	run := filepath.Join(r.root, "starts", "typist.run")
	if err := os.WriteFile(run, []byte(fmt.Sprintf(": > %q; read line < %q", marker, fifo)), 0o644); err != nil {
		return nil, err
	}
	release := gateRelease(fifo)
	if !until(func() bool { _, err := os.Stat(marker); return err == nil && r.state() == "RUNNING" }) {
		return release, fmt.Errorf("the turn did not start")
	}
	master, runner := joined.NodeIDOf(r.c.Master.Home), joined.NodeIDOf(r.c.Runners[0].Home)
	if _, err := r.c.Master.Call("task.move", map[string]any{"task": id, "from": master, "to": runner, "request_id": "rig-interrupted-move"}); err != nil {
		return release, err
	}
	if !until(func() bool {
		var stage string
		return r.q.QueryRow("SELECT stage FROM actions WHERE request_id = 'rig-interrupted-move'").Scan(&stage) == nil && stage == "wait"
	}) {
		return release, fmt.Errorf("the move did not wait for the turn")
	}
	return release, nil
}

// targetDrops removes the destination while the move waits for the turn.
func targetDrops(r *rig) seen {
	master := joined.NodeIDOf(r.c.Master.Home)
	id := r.newTask(r.t, master)
	release, err := holdMove(r, id)
	if release != nil {
		defer release()
	}
	if err != nil {
		return seen{"could not hold the move: " + err.Error(), false}
	}
	if err := r.c.Runners[0].Kill(); err != nil {
		return seen{"could not stop the runner: " + err.Error(), false}
	}
	runner := joined.NodeIDOf(r.c.Runners[0].Home)
	if !until(func() bool { device := row(r.c.Master, runner); return device != nil && device["online"] == false }) {
		return seen{"the runner was not observed offline during the move", false}
	}
	if !release() {
		return seen{"could not end the held turn", false}
	}
	var state, said string
	if !until(func() bool {
		return r.q.QueryRow("SELECT state, COALESCE(said, '') FROM actions WHERE request_id = 'rig-interrupted-move'").Scan(&state, &said) == nil && state == "failed"
	}) {
		return seen{fmt.Sprintf("move after target dropped: state %q, said %q, session %q, live %d", state, said, r.nodeOf(), r.live()), false}
	}
	lower := strings.ToLower(said)
	if !strings.Contains(lower, "not answering") && !strings.Contains(lower, "offline") {
		return seen{"move failed for a different reason: " + said, false}
	}
	var device string
	if err := r.q.QueryRow("SELECT COALESCE(device, '') FROM tasks WHERE id = ?", id).Scan(&device); err != nil || device != "" && device != master {
		return seen{fmt.Sprintf("task device after refusal %q: %v", device, err), false}
	}
	return r.interruptedMoveResult("target dropped: "+said, id)
}

// restartDuringMove restarts the main daemon while the move waits for a turn.
func restartDuringMove(r *rig) seen {
	master := joined.NodeIDOf(r.c.Master.Home)
	id := r.newTask(r.t, master)
	release, err := holdMove(r, id)
	defer func() {
		fd, err := syscall.Open(filepath.Join(r.root, "move-gate"), syscall.O_WRONLY|syscall.O_NONBLOCK, 0)
		if err == nil {
			_, _ = syscall.Write(fd, []byte("continue\n"))
			_ = syscall.Close(fd)
		}
	}()
	if err != nil {
		if release != nil {
			release()
		}
		return seen{"could not hold the move: " + err.Error(), false}
	}
	if err := r.c.Master.Restart(); err != nil {
		return seen{"could not restart the main daemon: " + err.Error(), false}
	}
	var state, said string
	if !until(func() bool {
		return r.q.QueryRow("SELECT state, COALESCE(said, '') FROM actions WHERE request_id = 'rig-interrupted-move'").Scan(&state, &said) == nil && state == "failed"
	}) {
		return seen{fmt.Sprintf("move after restart: state %q, said %q", state, said), false}
	}
	var device string
	if err := r.q.QueryRow("SELECT COALESCE(device, '') FROM tasks WHERE id = ?", id).Scan(&device); err != nil || device != "" && device != master {
		return seen{fmt.Sprintf("task device after restart %q: %v", device, err), false}
	}
	return r.interruptedMoveResult("move failed after restart: "+said, id)
}

func (r *rig) interruptedMoveResult(label string, task int64) seen {
	result := r.movedTo(r.c.Master, r.c.Runners[0], label, task)
	var current int64
	var state string
	_, stuck := r.messages()
	if !result.pass && !stuck && r.nodeOf() == joined.NodeIDOf(r.c.Master.Home) && r.startedUnder(r.c.Master) > 0 && r.live() == 0 &&
		r.q.QueryRow("SELECT COALESCE(current_task, 0), state FROM agent_state WHERE agent = 'a91'").Scan(&current, &state) == nil && current == task && state == "IDLE" {
		result.what = "agent stays closed holding its task until the 10-minute reminder; " + result.what
	}
	return result
}

// sourceReturns keeps the old runner session alive while its offline task is taken over, then rejoins that runner.
func sourceReturns(r *rig) seen {
	master, runner := joined.NodeIDOf(r.c.Master.Home), joined.NodeIDOf(r.c.Runners[0].Home)
	id := r.newTask(r.t, master)
	if _, err := r.c.Master.Call("task.move", map[string]any{"task": id, "from": master, "to": runner, "request_id": "rig-source-runner"}); err != nil {
		return seen{"initial move refused: " + err.Error(), false}
	}
	if !until(func() bool { return r.nodeOf() == runner && r.startedUnder(r.c.Runners[0]) > 0 && r.live() == 1 }) {
		return seen{"initial session did not start on the runner", false}
	}
	if !until(func() bool {
		var state string
		return r.q.QueryRow("SELECT state FROM actions WHERE request_id = 'rig-source-runner'").Scan(&state) == nil && state == "done"
	}) {
		return seen{"initial move did not finish", false}
	}
	pids, _ := os.ReadFile(filepath.Join(r.root, "starts", "typist.pids"))
	fields := strings.Fields(string(pids))
	if len(fields) == 0 {
		return seen{"runner session has no recorded pid", false}
	}
	oldPID, err := strconv.Atoi(fields[len(fields)-1])
	if err != nil {
		return seen{"runner session pid is invalid", false}
	}
	if err := r.c.Runners[0].Pause(); err != nil {
		return seen{"could not pause the runner: " + err.Error(), false}
	}
	paused := true
	defer func() {
		if paused {
			_ = r.c.Runners[0].Resume()
		}
	}()
	if r.live() != 1 {
		return seen{"the old runner session did not remain open", false}
	}
	if !until(func() bool { device := row(r.c.Master, runner); return device != nil && device["online"] == false }) {
		return seen{"the runner was not observed offline", false}
	}
	if _, moveErr := r.c.Master.Call("task.move", map[string]any{"task": id, "from": runner, "to": master, "request_id": "rig-takeover"}); moveErr != nil {
		return seen{fmt.Sprintf("offline takeover refused: %v", moveErr), false}
	}
	if !until(func() bool { return r.nodeOf() == master && r.startedUnder(r.c.Master) >= 2 }) {
		return seen{fmt.Sprintf("takeover did not start on main: node %q, live %d", r.nodeOf(), r.live()), false}
	}
	if err := syscall.Kill(oldPID, 0); err != nil {
		return seen{"the old runner session ended before rejoining: " + err.Error(), false}
	}
	if err := r.c.Runners[0].Resume(); err != nil {
		return seen{"could not resume the runner: " + err.Error(), false}
	}
	paused = false
	if !until(func() bool {
		device := row(r.c.Master, runner)
		return device != nil && device["online"] == true && syscall.Kill(oldPID, 0) != nil && r.nodeOf() == master && r.live() == 1
	}) {
		return seen{fmt.Sprintf("old runner rejoined: node %q, live %d", r.nodeOf(), r.live()), false}
	}
	return r.movedTo(r.c.Master, r.c.Runners[0], "old runner returned after takeover", id)
}

// offlineTarget refuses to send a task to a device that has gone offline.
func offlineTarget(r *rig) seen {
	master := joined.NodeIDOf(r.c.Master.Home)
	runner := joined.NodeIDOf(r.c.Runners[0].Home)
	id := r.newTask(r.t, master)
	if err := r.c.Runners[0].Kill(); err != nil {
		return seen{"could not stop the runner: " + err.Error(), false}
	}
	var why string
	if !until(func() bool {
		got, err := r.c.Master.Call("agent.places", map[string]any{"agent": "typist"})
		if err != nil {
			return false
		}
		list, _ := got["places"].([]any)
		for _, p := range list {
			v, ok := p.(map[string]any)
			if ok && v["node"] == runner {
				why, _ = v["unavailable_reason"].(string)
				return strings.Contains(strings.ToLower(why), "offline")
			}
		}
		return false
	}) {
		return seen{fmt.Sprintf("runner did not show offline: %q", why), false}
	}
	_, err := r.c.Master.Call("task.move", map[string]any{"task": id, "from": master, "to": runner, "request_id": "rig-offline-target"})
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "not answering") || r.nodeOf() != master || r.live() != 1 {
		return seen{fmt.Sprintf("offline move: refusal %v, session %q, live %d", err, r.nodeOf(), r.live()), false}
	}
	return r.movedTo(r.c.Master, r.c.Runners[0], "offline target refused: "+err.Error(), id)
}
