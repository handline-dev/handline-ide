package clustertest

import (
	"fmt"
	"os"
	"os/exec"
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
	release := gateRelease(fifo)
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

func gateRelease(fifo string) func() bool {
	released := false
	return func() bool {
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

const idleSessionOpen, idleSessionClosed = true, false

func (r *rig) readyStarts() int {
	data, _ := os.ReadFile(filepath.Join(r.root, "starts", "typist.ready"))
	return len(strings.Fields(string(data)))
}

func (r *rig) waitForPick(node, request string) string {
	var pick, state, stage, said string
	var queryErr error
	ready := until(func() bool {
		queryErr = r.q.QueryRow("SELECT COALESCE(device_pick, '') FROM agents WHERE id = 91").Scan(&pick)
		if queryErr == nil && pick == node {
			return true
		}
		queryErr = r.q.QueryRow("SELECT state, COALESCE(stage, ''), COALESCE(said, '') FROM actions WHERE request_id = ?", request).Scan(&state, &stage, &said)
		return queryErr == nil && (state == "failed" || state == "cancelled")
	})
	if pick == node {
		return ""
	}
	var agentState, detail string
	_ = r.q.QueryRow("SELECT state, COALESCE(detail, '') FROM agent_state WHERE agent = 'a91'").Scan(&agentState, &detail)
	return fmt.Sprintf("move %s did not pick %q: pick %q, state %q, stage %q, said %q, agent state %q, detail %q, stopped %t, query error %v", request, node, pick, state, stage, said, agentState, detail, ready, queryErr)
}

func (r *rig) stopSession(request string) error {
	var stopErr error
	until(func() bool {
		_, stopErr = r.c.Master.Call("session.stop", map[string]any{"agent": "typist", "mode": "exit", "request_id": fmt.Sprintf("%s-%d", request, time.Now().UnixNano())})
		return stopErr == nil
	})
	return stopErr
}

func (r *rig) moveAgentWithRetries(from, to, request string) string {
	var moveErr error
	var moveRequest string
	if !until(func() bool {
		moveRequest = fmt.Sprintf("%s-%d", request, time.Now().UnixNano())
		_, moveErr = r.c.Master.Call("agent.device.move", map[string]any{"agent": "typist", "from": from, "to": to, "request_id": moveRequest})
		return moveErr == nil
	}) {
		return "move refused: " + moveErr.Error()
	}
	return r.waitForPick(to, moveRequest)
}

func (r *rig) closeWaitingSession(keepOpen bool) string {
	if keepOpen {
		return ""
	}
	if err := r.stopSession("rig-wait-stop"); err != nil {
		return fmt.Sprintf("stop refused: %v", err)
	}
	if !until(func() bool { return r.live() == 0 }) {
		return "the session did not close before the task resumed"
	}
	return ""
}

func (r *rig) checkTerminalMessages() string {
	longMessage := strings.Repeat("x", 2000)
	if _, err := r.c.Master.Call("chat.send", map[string]any{"agent": "typist", "body": longMessage, "request_id": "rig-long-terminal-message"}); err != nil {
		return "long message refused: " + err.Error()
	}
	if !until(func() bool { return r.takenIn(longMessage) == 1 }) {
		return "runner did not receive the long message"
	}
	if _, err := r.c.Master.Call("chat.send", map[string]any{"agent": "typist", "body": "after long message", "request_id": "rig-short-terminal-message"}); err != nil {
		return "short message refused: " + err.Error()
	}
	if !until(func() bool { return r.takenIn("after long message") == 1 }) {
		return "runner did not receive the short message after the long one"
	}
	return ""
}

// waitingTaskCommit resumes a blocked task after a commit that was not pushed.
func waitingTaskCommit(r *rig, keepOpen bool) seen {
	master := joined.NodeIDOf(r.c.Master.Home)
	runner := joined.NodeIDOf(r.c.Runners[0].Home)
	if _, err := r.c.Master.Call("setting.set", map[string]any{"key": "own_tasks", "device": runner, "value": "standby", "request_id": "rig-wait-own-tasks"}); err != nil {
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
	if !until(func() bool {
		return r.q.QueryRow("SELECT COALESCE(device, '') FROM tasks WHERE id = ?", id).Scan(&device) == nil && device == master
	}) {
		return seen{fmt.Sprintf("the commit was not kept on the master: device %q", device), false}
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
	ready := r.readyStarts()
	r.flag("no-auto-start")
	if _, err = r.c.Master.Call("agent.device.move", map[string]any{"agent": "typist", "from": master, "to": runner, "request_id": "rig-wait-move"}); err != nil {
		return seen{"move refused: " + err.Error(), false}
	}
	if why := r.waitForPick(runner, "rig-wait-move"); why != "" {
		return seen{why, false}
	}
	if _, err = r.c.Master.Call("chat.send", map[string]any{"agent": "typist", "body": "prepare for the waiting task", "request_id": "rig-wait-wake"}); err != nil {
		return seen{"wake refused: " + err.Error(), false}
	}
	if !until(func() bool {
		return r.nodeOf() == runner && r.startedUnder(r.c.Runners[0]) > 0 && r.live() == 1 && r.readyStarts() > ready
	}) {
		return seen{fmt.Sprintf("agent did not move before unblocking: node %q, state %s", r.nodeOf(), r.state()), false}
	}
	starts := r.startedUnder(r.c.Master)
	if !until(func() bool { return r.state() == "IDLE" }) {
		return seen{"the runner session did not become idle", false}
	}
	var unexpectedStarts int
	if err := r.q.QueryRow("SELECT count(*) FROM events e JOIN node_sessions s ON s.agent = e.agent WHERE e.agent = 'a91' AND e.kind = 'task_start' AND e.ts >= s.opened_at AND json_extract(e.payload, '$.task_id') = ?", id).Scan(&unexpectedStarts); err != nil || unexpectedStarts != 0 {
		return seen{fmt.Sprintf("the idle session started the waiting task: count %d, error %v", unexpectedStarts, err), false}
	}
	if why := r.closeWaitingSession(keepOpen); why != "" {
		return seen{why, false}
	}
	if _, err = r.c.Master.Call("task.edit", map[string]any{"task": id, "unblock": blocker["task"], "request_id": "rig-unblock"}); err != nil {
		return seen{"unblock refused: " + err.Error(), false}
	}
	if !untilTaskReturn(func() bool {
		var current int64
		return r.q.QueryRow("SELECT current_task FROM agent_state WHERE agent = 'a91'").Scan(&current) == nil && current == id &&
			r.nodeOf() == master && r.startedUnder(r.c.Master) > starts && r.live() == 1
	}) {
		var detail string
		_ = r.q.QueryRow("SELECT COALESCE(detail, '') FROM agent_state WHERE agent = 'a91'").Scan(&detail)
		what := fmt.Sprintf("the next session did not start on the master: node %q, state %s, detail %q, handoff asks received %d", r.nodeOf(), r.state(), detail, r.takenIn("Write your handoff"))
		return seen{what, false}
	}
	out = r.sessionSays("git show HEAD:waiting-work")
	if !strings.Contains(out, "waiting work\n") || !strings.HasSuffix(strings.TrimSpace(out), "rc=0") {
		return seen{"the next session lacks the waiting task commit: " + out, false}
	}
	return r.movedTo(r.c.Master, r.c.Runners[0], "waiting task resumed with its commit", id)
}

// A task returning from another device can wait for the handoff interval first.
func untilTaskReturn(ready func() bool) bool {
	for end := time.Now().Add(3 * time.Minute); time.Now().Before(end); time.Sleep(time.Second) {
		if ready() {
			return true
		}
	}
	return ready()
}

func waitingRunnerCommit(r *rig) seen {
	master := joined.NodeIDOf(r.c.Master.Home)
	runner := joined.NodeIDOf(r.c.Runners[0].Home)
	if why := r.moveAgentWithRetries(master, runner, "rig-reverse-pick"); why != "" {
		return seen{why, false}
	}
	if _, err := r.c.Master.Call("chat.send", map[string]any{"agent": "typist", "body": "prepare on the runner", "request_id": "rig-reverse-prepare"}); err != nil {
		return seen{"runner wake refused: " + err.Error(), false}
	}
	if !until(func() bool { return r.nodeOf() == runner && r.live() == 1 && r.state() == "IDLE" }) {
		return seen{"the session did not start on the runner", false}
	}
	if why := r.checkTerminalMessages(); why != "" {
		return seen{why, false}
	}
	id := r.newTask(r.t, runner)
	blocker, err := r.c.Master.Call("task.new", map[string]any{"owner": "typist", "title": "other work", "draft": true, "request_id": "rig-reverse-blocker"})
	if err != nil {
		return seen{"blocker refused: " + err.Error(), false}
	}
	out := r.sessionSays(rigSessionGit + fmt.Sprintf("git switch -q -c waiting-runner-work && printf 'runner work\\n' > runner-work && git add runner-work && git commit -q -m runner-work && hl task edit T%d --blocked-by T%v", id, blocker["task"]))
	if !strings.HasSuffix(strings.TrimSpace(out), "rc=0") {
		return seen{"commit and immediate block refused: " + out, false}
	}
	if !until(func() bool {
		var count int
		return r.q.QueryRow("SELECT count(*) FROM task_blocks WHERE task_id = ? AND blocks_on = ? AND NOT EXISTS (SELECT 1 FROM agent_state WHERE agent = 'a91' AND current_task = ?)", id, blocker["task"], id).Scan(&count) == nil && count == 1
	}) {
		return seen{"the task did not wait", false}
	}
	r.flag("no-auto-start")
	var lastEvent int64
	if err := r.q.QueryRow("SELECT COALESCE(MAX(id), 0) FROM events").Scan(&lastEvent); err != nil {
		return seen{"could not read events before the move: " + err.Error(), false}
	}
	if _, err = r.c.Master.Call("agent.device.move", map[string]any{"agent": "typist", "from": runner, "to": master, "request_id": "rig-reverse-agent"}); err != nil {
		return seen{"move to master refused: " + err.Error(), false}
	}
	if why := r.waitForPick(master, "rig-reverse-agent"); why != "" {
		return seen{why, false}
	}
	if _, err = r.c.Master.Call("chat.send", map[string]any{"agent": "typist", "body": "prepare for the waiting runner task", "request_id": "rig-reverse-wake"}); err != nil {
		return seen{"wake refused: " + err.Error(), false}
	}
	if !until(func() bool { return r.nodeOf() == master && r.live() == 1 && r.state() == "IDLE" }) {
		return seen{"the agent did not start on the master", false}
	}
	var unexpectedStarts int
	if err := r.q.QueryRow("SELECT count(*) FROM events WHERE agent = 'a91' AND kind = 'task_start' AND id > ? AND json_extract(payload, '$.task_id') = ?", lastEvent, id).Scan(&unexpectedStarts); err != nil || unexpectedStarts != 0 {
		return seen{fmt.Sprintf("the master session started the waiting task: count %d, error %v", unexpectedStarts, err), false}
	}
	starts := r.startedUnder(r.c.Runners[0])
	if _, err = r.c.Master.Call("task.edit", map[string]any{"task": id, "unblock": blocker["task"], "request_id": "rig-reverse-unblock"}); err != nil {
		return seen{"unblock refused: " + err.Error(), false}
	}
	if !untilTaskReturn(func() bool { return r.nodeOf() == runner && r.startedUnder(r.c.Runners[0]) > starts && r.live() == 1 }) {
		return seen{fmt.Sprintf("the task did not return to the runner: node %q, state %s", r.nodeOf(), r.state()), false}
	}
	out = r.sessionSays("git show HEAD:runner-work")
	if !strings.Contains(out, "runner work\n") || !strings.HasSuffix(strings.TrimSpace(out), "rc=0") {
		return seen{"the runner session lacks its commit: " + out, false}
	}
	out = r.sessionSays("git rev-parse HEAD")
	lines := strings.Split(out, "\n")
	if len(lines) < 2 || len(strings.TrimSpace(lines[1])) != 40 {
		return seen{"could not read runner commit: " + out, false}
	}
	commit := strings.TrimSpace(lines[1])
	if !until(func() bool {
		var sha string
		return r.q.QueryRow("SELECT sha FROM task_refs WHERE task = ? ORDER BY claim DESC LIMIT 1", id).Scan(&sha) == nil && sha == commit
	}) {
		return seen{"the runner commit was not copied after the session returned", false}
	}
	return r.movedTo(r.c.Runners[0], r.c.Master, "waiting task returned to its runner commit", id)
}

func runnerNewTaskCommit(r *rig) seen {
	master := joined.NodeIDOf(r.c.Master.Home)
	runner := joined.NodeIDOf(r.c.Runners[0].Home)
	if why := r.moveAgentWithRetries(master, runner, "rig-runner-pick"); why != "" {
		return seen{why, false}
	}
	if _, err := r.c.Master.Call("chat.send", map[string]any{"agent": "typist", "body": "prepare for a new task", "request_id": "rig-runner-chat"}); err != nil {
		return seen{"wake refused: " + err.Error(), false}
	}
	if !until(func() bool { return r.nodeOf() == runner && r.live() == 1 && r.state() == "IDLE" }) {
		return seen{"the session did not start on the runner", false}
	}
	answer, err := r.c.Master.Call("task.new", map[string]any{"owner": "typist", "title": "new runner work", "body": "do the new runner work", "time_box": "30m", "request_id": "rig-runner-new-task"})
	if err != nil {
		return seen{"new task refused: " + err.Error(), false}
	}
	if !until(func() bool {
		var current int
		return r.q.QueryRow("SELECT count(*) FROM agent_state WHERE agent = 'a91' AND current_task = ?", answer["task"]).Scan(&current) == nil && current == 1 && r.nodeOf() == runner && r.state() == "IDLE"
	}) {
		return seen{"the new task was not given on the runner", false}
	}
	starts := r.startedUnder(r.c.Runners[0])
	out := r.sessionSays(rigSessionGit + "printf 'new task work\\n' > new-task-work && git add new-task-work && /usr/bin/time -p git commit -q -m runner-new-task")
	if !strings.HasSuffix(strings.TrimSpace(out), "rc=0") {
		return seen{"the new task could not commit: " + out, false}
	}
	if !until(func() bool {
		var device, reported, copied, folder string
		if err := r.q.QueryRow("SELECT COALESCE(t.device, ''), COALESCE(r.reported_sha, ''), COALESCE(r.sha, ''), COALESCE(r.folder, '') FROM tasks t LEFT JOIN task_refs r ON r.task = t.id AND r.claim = t.claim WHERE t.id = ?", answer["task"]).Scan(&device, &reported, &copied, &folder); err != nil || device != runner || reported == "" || reported != copied || folder == "" {
			return false
		}
		out, err := exec.Command("git", "-C", folder, "show", copied+":new-task-work").Output()
		return err == nil && strings.TrimSpace(string(out)) == "new task work"
	}) {
		return seen{"the runner did not report its new task's commit", false}
	}
	if _, err := r.c.Master.Call("task.comment.add", map[string]any{"task": answer["task"], "text": "runner commit observed", "request_id": "rig-runner-check"}); err != nil {
		return seen{"check comment refused: " + err.Error(), false}
	}
	if !until(func() bool { return r.takenIn("runner commit observed") > 0 }) {
		return seen{"the runner session did not receive the check comment", false}
	}
	stayed := r.nodeOf() == runner && r.live() == 1 && r.startedUnder(r.c.Runners[0]) == starts
	var timing string
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "real ") {
			timing = line
		}
	}
	return seen{fmt.Sprintf("new task stayed on its runner after the commit: %v; commit %s", stayed, timing), stayed}
}
