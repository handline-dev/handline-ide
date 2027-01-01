package clustertest

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/handline/handline/go/kit/joined"
)

// moveDuringTurn holds the stand-in in a turn until the move has reached its wait stage.
func moveDuringTurn(r *rig) seen {
	master := joined.NodeIDOf(r.c.Master.Home)
	runner := joined.NodeIDOf(r.c.Runners[0].Home)
	id := r.newTask(r.t, master)
	fifo := filepath.Join(r.root, "turn-gate")
	marker := filepath.Join(r.root, "turn-started")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		return seen{"could not create turn gate: " + err.Error(), false}
	}
	run := filepath.Join(r.root, "starts", "typist.run")
	if err := os.WriteFile(run, []byte(fmt.Sprintf(": > %q; read line < %q", marker, fifo)), 0o644); err != nil {
		return seen{"could not start turn: " + err.Error(), false}
	}
	released := false
	release := func() bool {
		return released || until(func() bool {
			fd, err := syscall.Open(fifo, syscall.O_WRONLY|syscall.O_NONBLOCK, 0)
			if err != nil {
				return false
			}
			f := os.NewFile(uintptr(fd), fifo)
			_, err = f.WriteString("continue\n")
			_ = f.Close()
			released = err == nil
			return released
		})
	}
	defer release()
	if !until(func() bool { _, err := os.Stat(marker); return err == nil && r.state() == "RUNNING" }) {
		return seen{"turn did not start", false}
	}
	if _, err := r.c.Master.Call("task.move", map[string]any{"task": id, "from": master, "to": runner, "request_id": "rig-busy-move"}); err != nil {
		return seen{"move refused: " + err.Error(), false}
	}
	var stage string
	if !until(func() bool {
		return r.q.QueryRow("SELECT stage FROM actions WHERE request_id = 'rig-busy-move'").Scan(&stage) == nil && stage == "wait"
	}) || r.nodeOf() != master || r.live() != 1 {
		return seen{fmt.Sprintf("move did not wait for the turn: stage %q, session %q, live %d", stage, r.nodeOf(), r.live()), false}
	}
	if !release() {
		return seen{"could not release the held turn", false}
	}
	return r.movedTo(r.c.Runners[0], r.c.Master, "after a turn in progress ended", id)
}

func (r *rig) readyOnRunner() bool {
	return r.nodeOf() == joined.NodeIDOf(r.c.Runners[0].Home) && r.startedUnder(r.c.Runners[0]) > 0 && r.live() == 1
}

// moveWithBackgroundWork leaves a child running while the idle session is sent to the runner.
func moveWithBackgroundWork(r *rig) seen {
	master := joined.NodeIDOf(r.c.Master.Home)
	runner := joined.NodeIDOf(r.c.Runners[0].Home)
	id := r.newTask(r.t, master)
	fifo := filepath.Join(r.root, "background-gate")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		return seen{"could not create background gate: " + err.Error(), false}
	}
	defer func() {
		fd, err := syscall.Open(fifo, syscall.O_WRONLY|syscall.O_NONBLOCK, 0)
		if err == nil {
			_ = syscall.Close(fd)
		}
	}()
	out := r.sessionSays(fmt.Sprintf("cat %q >/dev/null 2>&1 & echo background=$!", fifo))
	if !strings.Contains(out, "background=") || !strings.HasSuffix(strings.TrimSpace(out), "rc=0") {
		return seen{"could not start background work: " + out, false}
	}
	pidText, _, _ := strings.Cut(strings.SplitN(out, "background=", 2)[1], "\n")
	pid, err := strconv.Atoi(strings.TrimSpace(pidText))
	if err != nil || syscall.Kill(pid, 0) != nil {
		return seen{"background work was not running: " + out, false}
	}
	if !until(func() bool { return r.state() == "IDLE" && syscall.Kill(pid, 0) == nil }) {
		return seen{fmt.Sprintf("session did not become idle with background work running: state %s", r.state()), false}
	}
	if _, err := r.c.Master.Call("task.move", map[string]any{"task": id, "from": master, "to": runner, "request_id": "rig-background-move"}); err != nil {
		return seen{"move refused: " + err.Error(), false}
	}
	return r.movedTo(r.c.Runners[0], r.c.Master, "with background work running", id)
}

// editsAndCommits checks that both a commit absent from the remote and a later edit reach the new session.
func editsAndCommits(r *rig) seen {
	master := joined.NodeIDOf(r.c.Master.Home)
	runner := joined.NodeIDOf(r.c.Runners[0].Home)
	id := r.newTask(r.t, master)
	out := r.sessionSays(rigSessionGit + "printf 'committed\\n' > rig-work && git add rig-work && git commit -q -m work && printf 'edited\\n' >> rig-work")
	if !strings.HasSuffix(strings.TrimSpace(out), "rc=0") {
		return seen{"could not prepare commit and edit: " + out, false}
	}
	if _, err := r.c.Master.Call("task.move", map[string]any{"task": id, "from": master, "to": runner, "request_id": "rig-work-move"}); err != nil {
		return seen{"move refused: " + err.Error(), false}
	}
	if !until(r.readyOnRunner) {
		return seen{fmt.Sprintf("move did not start on runner: session %q, live %d", r.nodeOf(), r.live()), false}
	}
	out = r.sessionSays("git show HEAD:rig-work && printf '%s\\n' '---worktree---' && cat rig-work && git status --short rig-work")
	if !strings.Contains(out, "committed\n---worktree---\ncommitted\nedited\n") || !strings.Contains(out, " M rig-work") || !strings.HasSuffix(strings.TrimSpace(out), "rc=0") {
		return seen{"new session did not see both commit and edit: " + out, false}
	}
	return r.movedTo(r.c.Runners[0], r.c.Master, "commit and edit arrived", id)
}

// waitingTaskCommit resumes a blocked task on another device after a commit that was not pushed.
func waitingTaskCommit(r *rig) seen {
	master := joined.NodeIDOf(r.c.Master.Home)
	runner := joined.NodeIDOf(r.c.Runners[0].Home)
	if _, err := r.c.Master.Call("setting.set", map[string]any{"key": "own_tasks", "device": runner, "value": "picked", "request_id": "rig-wait-own-tasks"}); err != nil {
		return seen{"could not set runner placement: " + err.Error(), false}
	}
	id := r.newTask(r.t, master)
	var device string
	if err := r.q.QueryRow("SELECT COALESCE(device, '') FROM tasks WHERE id = ?", id).Scan(&device); err != nil || device != "" {
		return seen{fmt.Sprintf("task kept device %q before waiting: %v", device, err), false}
	}
	out := r.sessionSays(rigSessionGit + "printf 'waiting work\\n' > waiting-work && git add waiting-work && git commit -q -m waiting-work")
	if !strings.HasSuffix(strings.TrimSpace(out), "rc=0") {
		return seen{"could not commit the work: " + out, false}
	}
	blocker, err := r.c.Master.Call("task.new", map[string]any{"owner": "typist", "title": "other work", "draft": true, "request_id": "rig-blocker"})
	if err != nil {
		return seen{"blocker refused: " + err.Error(), false}
	}
	if _, err = r.c.Master.Call("task.edit", map[string]any{"task": id, "blocked_by": blocker["task"], "request_id": "rig-block"}); err != nil {
		return seen{"block refused: " + err.Error(), false}
	}
	if !until(func() bool {
		var blocked int
		return r.q.QueryRow("SELECT count(*) FROM task_blocks WHERE task_id = ? AND blocks_on = ? AND NOT EXISTS (SELECT 1 FROM agent_state WHERE agent = 'a91' AND current_task = ?)", id, blocker["task"], id).Scan(&blocked) == nil && blocked == 1
	}) {
		return seen{"the task did not wait", false}
	}
	if _, err = r.c.Master.Call("agent.device.move", map[string]any{"agent": "typist", "from": master, "to": runner, "request_id": "rig-wait-move"}); err != nil {
		return seen{"move refused: " + err.Error(), false}
	}
	if !until(func() bool {
		var pick string
		return r.q.QueryRow("SELECT COALESCE(device_pick, '') FROM agents WHERE id = 91").Scan(&pick) == nil && pick == runner
	}) {
		return seen{"the runner was not picked for the next session", false}
	}
	if _, err = r.c.Master.Call("chat.send", map[string]any{"agent": "typist", "body": "prepare for the waiting task", "request_id": "rig-wait-wake"}); err != nil {
		return seen{"wake refused: " + err.Error(), false}
	}
	if !until(r.readyOnRunner) {
		return seen{fmt.Sprintf("agent did not move before unblocking: node %q, state %s", r.nodeOf(), r.state()), false}
	}
	starts := r.startedUnder(r.c.Runners[0])
	if !until(func() bool {
		if r.state() != "IDLE" {
			return false
		}
		_, err = r.c.Master.Call("session.stop", map[string]any{"agent": "typist", "mode": "exit", "request_id": fmt.Sprintf("rig-wait-stop-%d", time.Now().UnixNano())})
		return err == nil
	}) {
		return seen{fmt.Sprintf("stop refused: %v", err), false}
	}
	if !until(func() bool { return r.live() == 0 }) {
		return seen{"the session did not close before the task resumed", false}
	}
	if _, err = r.c.Master.Call("task.edit", map[string]any{"task": id, "unblock": blocker["task"], "request_id": "rig-unblock"}); err != nil {
		return seen{"unblock refused: " + err.Error(), false}
	}
	if !until(func() bool {
		var current int64
		return r.q.QueryRow("SELECT current_task FROM agent_state WHERE agent = 'a91'").Scan(&current) == nil && current == id &&
			r.nodeOf() == runner && r.startedUnder(r.c.Runners[0]) > starts && r.live() == 1
	}) {
		var detail string
		_ = r.q.QueryRow("SELECT COALESCE(detail, '') FROM agent_state WHERE agent = 'a91'").Scan(&detail)
		what := fmt.Sprintf("the next session did not start on the runner: node %q, state %s, detail %q", r.nodeOf(), r.state(), detail)
		lower := strings.ToLower(detail)
		return seen{what, r.live() == 0 && strings.Contains(lower, "waiting") && strings.Contains(lower, "commit")}
	}
	out = r.sessionSays("git show HEAD:waiting-work")
	if !strings.Contains(out, "waiting work\n") || !strings.HasSuffix(strings.TrimSpace(out), "rc=0") {
		return seen{"the next session lacks the waiting task commit: " + out, false}
	}
	return r.movedTo(r.c.Runners[0], r.c.Master, "waiting task resumed with its commit", id)
}
