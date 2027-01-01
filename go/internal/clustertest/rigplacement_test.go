package clustertest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/handline/handline/go/kit/joined"
)

// unavailableRunner checks what the device menu says before automatic placement.
func (r *rig) unavailableRunner(reason string) string {
	runner := joined.NodeIDOf(r.c.Runners[0].Home)
	var places any
	if until(func() bool {
		got, err := r.c.Master.Call("agent.places", map[string]any{"agent": "typist"})
		places = got
		if err != nil {
			return false
		}
		list, _ := got["places"].([]any)
		for _, item := range list {
			place, _ := item.(map[string]any)
			if place["node"] == runner && strings.Contains(fmt.Sprint(place["unavailable_reason"]), reason) {
				return true
			}
		}
		return false
	}) {
		return ""
	}
	return fmt.Sprintf("runner did not show %q: %v", reason, places)
}

func missingWorkspace(r *rig) seen {
	var origins string
	if err := r.q.QueryRow("SELECT origins FROM workspaces WHERE id = 90").Scan(&origins); err != nil {
		return seen{"could not read workspace remote: " + err.Error(), false}
	}
	if _, err := r.q.Exec("UPDATE workspaces SET origins = '{}' WHERE id = 90"); err != nil {
		return seen{"could not remove the remote: " + err.Error(), false}
	}
	share(r.t, r.c.Master, r.c.Runners[0])
	if why := r.unavailableRunner("No copy of the workspace"); why != "" {
		return seen{why, false}
	}
	master := joined.NodeIDOf(r.c.Master.Home)
	id, why := r.tryNewTask(master, automaticDevice)
	if why != "" {
		return seen{why, false}
	}
	if _, err := r.q.Exec("UPDATE workspaces SET origins = ? WHERE id = 90", origins); err != nil {
		return seen{"could not restore the workspace remote: " + err.Error(), false}
	}
	runner := joined.NodeIDOf(r.c.Runners[0].Home)
	if _, err := r.c.Master.Call("task.move", map[string]any{"task": id, "from": master, "to": runner, "request_id": "rig-copy-workspace"}); err != nil {
		return seen{"move to copyable runner refused: " + err.Error(), false}
	}
	if !until(func() bool {
		var n int
		return r.q.QueryRow("SELECT count(*) FROM workspace_copies WHERE workspace = 90 AND node = ?", runner).Scan(&n) == nil && n == 1
	}) {
		return seen{"the runner did not receive the workspace copy", false}
	}
	return r.movedTo(r.c.Runners[0], r.c.Master, "no copy selected main; after adding a remote the copy arrived", id)
}

func missingLogin(r *rig) seen {
	share(r.t, r.c.Master, r.c.Runners[0])
	if why := r.unavailableRunner("Not logged in"); why != "" {
		return seen{why, false}
	}
	master := joined.NodeIDOf(r.c.Master.Home)
	id, why := r.tryNewTask(master, automaticDevice)
	if why != "" {
		return seen{why, false}
	}
	return r.movedTo(r.c.Master, r.c.Runners[0], "no login, automatic chose main", id)
}

// cpuLimit holds a real turn on the runner and loads the machine until its
// heartbeat reports the configured limit. The other agent must wait there.
func cpuLimit(r *rig) seen {
	master := joined.NodeIDOf(r.c.Master.Home)
	runner := joined.NodeIDOf(r.c.Runners[0].Home)
	id := r.newTask(r.t, master)
	if _, err := r.c.Master.Call("task.move", map[string]any{"task": id, "from": master, "to": runner, "request_id": "rig-cpu-move"}); err != nil {
		return seen{"move refused: " + err.Error(), false}
	}
	if !until(r.readyOnRunner) {
		return seen{"the first session did not start on the runner", false}
	}
	fifo := filepath.Join(r.root, "cpu-gate")
	create := filepath.Join(r.root, "cpu-create")
	marker := filepath.Join(r.root, "cpu-turn")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		return seen{"could not create turn gate: " + err.Error(), false}
	}
	if err := syscall.Mkfifo(create, 0o600); err != nil {
		return seen{"could not create task gate: " + err.Error(), false}
	}
	release := gateRelease(fifo)
	defer release()
	startTask := gateRelease(create)
	defer startTask()
	script := fmt.Sprintf(": > %q; read line < %q; hl task new --assign other -t 30m 'other work' 'do the work' --no-parent > %q; read line < %q", marker, create, filepath.Join(r.root, "cpu-task-out"), fifo)
	if err := os.WriteFile(filepath.Join(r.root, "starts", "typist.run"), []byte(script), 0o600); err != nil {
		return seen{"could not hold turn: " + err.Error(), false}
	}
	if !until(func() bool { _, err := os.Stat(marker); return err == nil && r.state() == "RUNNING" }) {
		return seen{"the runner turn did not start", false}
	}
	if _, err := r.q.Exec("UPDATE nodes SET cpu_limit_pct = 25 WHERE id = ?", runner); err != nil {
		return seen{"could not set CPU limit: " + err.Error(), false}
	}
	for range runtime.NumCPU()/4 + 2 {
		cmd := exec.Command("sh", "-c", "while :; do :; done")
		if err := cmd.Start(); err != nil {
			return seen{"could not load CPU: " + err.Error(), false}
		}
		defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	}
	if !until(func() bool {
		device := row(r.c.Master, runner)
		cpu, _ := device["cpu_pct"].(float64)
		return cpu >= 25 && r.state() == "RUNNING"
	}) {
		return seen{fmt.Sprintf("runner did not report CPU at limit: %v", row(r.c.Master, runner)), false}
	}
	if _, err := r.q.Exec("INSERT INTO agents(id, workspace, name, owner, created_at, session_mode, device_pick) VALUES(92, 90, 'other', 'p1', 1, 'terminal', ?)", runner); err != nil {
		return seen{"could not add other agent: " + err.Error(), false}
	}
	if !startTask() {
		return seen{"could not ask the first agent to create the task", false}
	}
	var taskID int64
	if !until(func() bool { return r.q.QueryRow("SELECT id FROM tasks WHERE owner = 'a92'").Scan(&taskID) == nil }) {
		out, _ := os.ReadFile(filepath.Join(r.root, "cpu-task-out"))
		return seen{fmt.Sprintf("other task was not created: %s", out), false}
	}
	var task map[string]any
	var err error
	var otherNode, otherState string
	if !until(func() bool {
		task, err = r.c.Master.Call("task.get", map[string]any{"task": taskID})
		_ = r.q.QueryRow("SELECT COALESCE(node, ''), state FROM agent_state WHERE agent = 'a92'").Scan(&otherNode, &otherState)
		waiting, _ := task["waiting"].(map[string]any)
		return err == nil && (strings.Contains(strings.ToLower(fmt.Sprint(waiting["text"])), "cpu limit") || otherNode != "")
	}) {
		return seen{fmt.Sprintf("other task did not show the CPU wait: %v; %v", task, err), false}
	}
	waiting, _ := task["waiting"].(map[string]any)
	if otherNode != "" || !strings.Contains(strings.ToLower(fmt.Sprint(waiting["text"])), "cpu limit") {
		return seen{fmt.Sprintf("other started on %q, state %q, while runner CPU was at the limit; first state %q, runner %v", otherNode, otherState, r.state(), row(r.c.Master, runner)), false}
	}
	return seen{fmt.Sprintf("other task waited for the runner CPU limit: %v", task), true}
}
