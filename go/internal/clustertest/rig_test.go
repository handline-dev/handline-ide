package clustertest

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/cluster"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/storetest"
)

// rigCLI starts the stand-in claude (rigclaude) with the rig's log folder and hl: the PATH of the daemons names this script as claude.
const rigCLI = `#!/bin/sh
export RIG_LOG='%s' RIG_HL='%s'
exec '%s' "$@"
`

// Each copied repository needs its own test identity, independent of the machine's Git configuration.
const rigSessionGit = "export GIT_CONFIG_GLOBAL=/dev/null; git config user.useConfigOnly true && git config user.name Test && git config user.email test@localhost && "

// buildRigClaude is the stand-in claude built from this tree.
func buildRigClaude(t *testing.T, root string) string {
	t.Helper()
	Build(t) // keys the result to the daemon's code
	mod, err := moduleDir()
	if err != nil {
		t.Fatal(err)
	}
	// Read so that go test's cache sees it: what a subprocess builds is otherwise no part of the key.
	if _, err := os.ReadFile(filepath.Join(mod, "internal", "clustertest", "rigclaude", "main.go")); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "rigclaude")
	if out, err := exec.CommandContext(context.Background(), "go", "-C", mod, "build", "-o", bin, "./internal/clustertest/rigclaude").CombinedOutput(); err != nil {
		t.Fatalf("go build rigclaude: %v\n%s", err, out)
	}
	return bin
}

// rig is a cluster of stand-in CLIs, each device with a login, and a workspace with one agent on the main computer.
type rig struct {
	t      *testing.T
	c      *cluster.Cluster
	q      *sql.DB
	root   string // the test's scratch folder; its starts/ holds each agent's start log
	folder string
}

func newRig(t *testing.T) *rig {
	const allRunnerLogins = false
	return newRigWith(t, 0, allRunnerLogins)
}

func newRigWith(t *testing.T, runners int, noRunnerLogin bool) *rig {
	t.Helper()
	if noRunnerLogin && runners < 2 {
		runners = 2 // the other runner reports the account; the target has no login
	}
	root := skewRoot(t)
	log := filepath.Join(root, "starts")
	stub := filepath.Join(root, "claude")
	hl := filepath.Join(Build(t), "hl")
	put(t, stub, fmt.Sprintf(rigCLI, log, hl, buildRigClaude(t, root)), 0o755)
	c := Start(t, Opts{Runners: runners, Flags: []string{"-claude", stub}, Env: []string{"PATH=" + root + ":" + os.Getenv("PATH")}})
	for i, n := range c.Nodes() {
		if i == 1 && noRunnerLogin {
			continue
		}
		login(t, n, "main", "claude")
		put(t, filepath.Join(paths.AccountsDir(n.Home), "main", ".claude", ".credentials.json"), "{}", 0o600) // what the main computer reads as a login
	}
	// The board names an account by what the first device that logged in reported; the main computer logs in under that name.
	var account string
	q0 := board(t, c)
	waitFor(t, "the account on the board", func() bool { return q0.QueryRow("SELECT name FROM accounts LIMIT 1").Scan(&account) == nil })
	acctFolder, err := paths.AccountFolderIn(q0, account)
	if err != nil || acctFolder == "" {
		t.Fatalf("the account's folder on the main computer: %q %v", acctFolder, err)
	}
	acctFolder = filepath.Join(paths.AccountsDir(c.Master.Home), acctFolder)
	put(t, filepath.Join(acctFolder, ".claude", ".credentials.json"), "{}", 0o600)
	put(t, filepath.Join(acctFolder, ".claude", ".claude.json"), `{"oauthAccount":{"emailAddress":"main@example.com"}}`, 0o600)
	if err := c.Master.Restart(); err != nil { // the main computer reads its logins as it starts
		t.Fatal(err)
	}
	q, err := sql.Open("sqlite", "file:"+paths.DBFile(c.Master.Home)+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	url := serveRepo(t, root, "shop")
	folder := filepath.Join(root, "shop")
	gitIn(t, root, "clone", "-q", url, folder)
	master := joined.NodeIDOf(c.Master.Home)
	origins, _ := json.Marshal(map[string]string{folder: url})
	for _, s := range []storetest.Stmt{
		storetest.Q("INSERT INTO workspaces(id, name, folder, created_at, machine, origins) VALUES(90, 'shop', ?, 1, ?, ?)", folder, master, string(origins)),
		storetest.Q("INSERT INTO agents(id, workspace, name, owner, created_at, session_mode) VALUES(91, 90, 'typist', 'p1', 1, 'terminal')"),
	} {
		if _, err := q.Exec(string(s.Text), s.Args...); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	return &rig{t: t, c: c, q: q, root: root, folder: folder}
}

// starts is every start of agent's CLI so far, oldest first, each as "<config folder> <arguments>".
func (r *rig) starts(agent string) []string {
	b, _ := os.ReadFile(filepath.Join(r.root, "starts", agent+".starts"))
	if strings.TrimSpace(string(b)) == "" {
		return nil
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

// seen is what a row found: a sentence for the table, and whether the outcome is the right one.
type seen struct {
	what string
	pass bool
}

// rigRow is one way work goes to another device. known, when set, is a text of what the row sees while it fails on main today: a failure
// that does not show it is red, and so is a pass, so the mark is taken off with the fix.
type rigRow struct {
	name          string
	known         string
	run           func(r *rig) seen
	runners       int
	noRunnerLogin bool
	exclusive     bool
}

// rigWait is how long a row waits for what it expects before it says what it saw.
const rigWait = 2 * time.Minute

// until polls cond for rigWait.
func until(cond func() bool) bool {
	for end := time.Now().Add(rigWait); time.Now().Before(end); time.Sleep(time.Second) {
		if cond() {
			return true
		}
	}
	return cond()
}

// newTask opens a task for typist and waits until its session is up and has taken the task: the agent is idle on node with its task held.
const automaticDevice, thisDevice = false, true

func (r *rig) newTask(t *testing.T, node string) int64 {
	return r.newTaskWith(t, node, automaticDevice)
}

func (r *rig) newTaskWith(t *testing.T, node string, thisDevice bool) int64 {
	t.Helper()
	id, why := r.tryNewTask(node, thisDevice)
	if why != "" {
		t.Fatal(why)
	}
	return id
}

func (r *rig) tryNewTask(node string, thisDevice bool) (int64, string) {
	if _, err := r.c.Master.Call("task.new", map[string]any{"owner": "typist", "title": "work", "body": "do the work", "time_box": "30m", "this_device": thisDevice, "request_id": "rig-task"}); err != nil {
		return 0, "task.new refused: " + err.Error()
	}
	var id int64
	if !until(func() bool {
		return r.q.QueryRow("SELECT id FROM tasks WHERE id = (SELECT current_task FROM agent_state WHERE agent = 'a91')").Scan(&id) == nil && r.nodeOf() == node &&
			r.live() == 1 && r.state() == "IDLE"
	}) {
		return id, fmt.Sprintf("the session did not take the task on %s: on %q, state %s", node, r.nodeOf(), r.state())
	}
	return id, ""
}

// nodeOf is the device the agent's session is on, "" for none.
func (r *rig) nodeOf() string {
	var node string
	_ = r.q.QueryRow("SELECT COALESCE(node, '') FROM agent_state WHERE agent = 'a91'").Scan(&node)
	return node
}

// startedUnder is how many starts of the agent's CLI ran under device n's own config folder.
func (r *rig) startedUnder(n *cluster.Node) (count int) {
	for _, l := range r.starts("typist") {
		if strings.HasPrefix(l, n.Home+"/") {
			count++
		}
	}
	return count
}

// live is how many CLIs of the agent are still running, by the pid each start recorded (a killed CLI writes nothing on its way out).
func (r *rig) live() (count int) {
	b, _ := os.ReadFile(filepath.Join(r.root, "starts", "typist.pids"))
	for _, f := range strings.Fields(string(b)) {
		if pid, err := strconv.Atoi(f); err == nil && syscall.Kill(pid, 0) == nil {
			count++
		}
	}
	return count
}

// sessionSays has the live session run script (hl calls, as the agent) and returns what it printed, "" when no session took it.
func (r *rig) sessionSays(script string) string {
	dir := filepath.Join(r.root, "starts")
	_ = os.Remove(filepath.Join(dir, "typist.out"))
	if err := os.WriteFile(filepath.Join(dir, "typist.run"), []byte(script), 0o644); err != nil {
		r.t.Fatal(err)
	}
	var out string
	until(func() bool {
		b, _ := os.ReadFile(filepath.Join(dir, "typist.out"))
		out = string(b)
		return strings.Contains(out, "rc=")
	})
	return out
}

// takenIn is how many messages the agent's CLI took in that hold text.
func (r *rig) takenIn(text string) int {
	got, _ := os.ReadFile(filepath.Join(r.root, "starts", "typist.got"))
	return strings.Count(string(got), text)
}

// messages says what became of every message to the agent: its request's state, and how many times the stand-in took it in. stuck is
// whether one is still queued or was taken in twice.
func (r *rig) messages() (said string, stuck bool) {
	got, _ := os.ReadFile(filepath.Join(r.root, "starts", "typist.got"))
	rows, err := r.q.Query("SELECT id, state, landed_at IS NOT NULL, delivered_at IS NOT NULL, typed_at IS NOT NULL, read_at IS NOT NULL, kind, substr(body, 1, 60) FROM board_requests WHERE target = 'a91' AND requester LIKE 'p%' ORDER BY id")
	if err != nil {
		return err.Error(), true
	}
	defer rows.Close()
	var parts []string
	for rows.Next() {
		var id int64
		var state string
		var landed, delivered, typed, read bool
		var kind, body sql.NullString
		if rows.Scan(&id, &state, &landed, &delivered, &typed, &read, &kind, &body) != nil {
			continue
		}
		parts = append(parts, fmt.Sprintf("#%d %s %q %s landed=%v delivered=%v typed=%v read=%v", id, kind.String, body.String, state, landed, delivered, typed, read))
		stuck = stuck || state == "queued" && !landed && !read
	}
	if err := rows.Err(); err != nil {
		return err.Error(), true
	}
	for _, line := range strings.Split(strings.TrimSpace(string(got)), "\n") {
		if line == "" {
			continue
		}
		parts = append(parts, fmt.Sprintf("taken in: %.70q", line))
	}
	return strings.Join(parts, ", "), stuck
}

// movedTo is the right outcome of a move to n: the agent's session is recorded on n and its CLI was started there.
func (r *rig) movedTo(n *cluster.Node, from *cluster.Node, label string, task int64) seen {
	node := joined.NodeIDOf(n.Home)
	ok := until(func() bool { return r.nodeOf() == node && r.startedUnder(n) > 0 && r.live() == 1 })
	var state, detail, said string
	_ = r.q.QueryRow("SELECT state, COALESCE(detail, '') FROM agent_state WHERE agent = 'a91'").Scan(&state, &detail)
	_ = r.q.QueryRow("SELECT COALESCE(said, '') FROM actions ORDER BY rowid DESC LIMIT 1").Scan(&said)
	what := fmt.Sprintf("%s: session on %q (want %q), starts under the target %d, under the source %d, live CLIs %d; agent %s (%s); last action said %q",
		label, r.nodeOf(), node, r.startedUnder(n), r.startedUnder(from), r.live(), state, detail, said)
	for _, l := range r.starts("typist") {
		what += fmt.Sprintf("; start args end: %.300s", l[max(len(l)-300, 0):])
	}
	if ok { // what the new session can do: comment, hand off and finish its task
		out := r.sessionSays(rigSessionGit + fmt.Sprintf("git commit -q --allow-empty -m work && hl task comment T%d add 'from the new session' && for i in 1 2 3 4 5 6 7 8 9 10; do hl task done T%d 'done on the new device' && exit 0; sleep 4; done; exit 1", task, task))
		calls := strings.Join(strings.Fields(out), " ")
		what += fmt.Sprintf("; its calls (%d refusals before the last): %.200s", strings.Count(out, "not copied yet"), calls[max(len(calls)-200, 0):])
		ok = strings.Contains(out, "ran under "+n.Home+"/") && strings.HasSuffix(strings.TrimSpace(out), "rc=0")
	}
	// the messages that waited for the move, and the one held behind the task, each arrive once
	var msgs string
	var stuck bool
	until(func() bool { msgs, stuck = r.messages(); return !stuck })
	what += "; messages: " + msgs
	ok = ok && !stuck
	return seen{what, ok}
}

// flag asks the stand-in for the agent for something at its next start: "dies" exits at once.
func (r *rig) flag(name string) {
	if err := os.MkdirAll(filepath.Join(r.root, "starts"), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.root, "starts", "typist."+name), nil, 0o644); err != nil {
		r.t.Fatal(err)
	}
}

// afterMove is what the daemon says of the agent some time after a move that began a start: its state, why, and what the stand-in saw.
func (r *rig) afterMove(label string, wait time.Duration, target *cluster.Node) string {
	time.Sleep(wait)
	var state, detail, stop string
	_ = r.q.QueryRow("SELECT state, COALESCE(detail, ''), COALESCE(stop_kind, '') FROM agent_state WHERE agent = 'a91'").Scan(&state, &detail, &stop)
	got, _ := os.ReadFile(filepath.Join(r.root, "starts", "typist.got"))
	return fmt.Sprintf("%s: session on %q, %d starts under the target, live CLIs %d; agent %s (%s) stop %q; taken in %d times", label, r.nodeOf(), r.startedUnder(target), r.live(), state, detail, stop, strings.Count(string(got), "\n"))
}

// restartAndStop presses Restart and Stop on an agent working on the other device, with its session up and then ended.
func restartAndStop(r *rig) seen {
	t := r.t
	master, runner := joined.NodeIDOf(r.c.Master.Home), r.c.Runners[0]
	runnerNode := joined.NodeIDOf(runner.Home)
	id := r.newTask(t, master)
	if _, err := r.c.Master.Call("task.move", map[string]any{"task": id, "from": master, "to": runnerNode, "request_id": "rig-move"}); err != nil {
		return seen{"refused: " + err.Error(), false}
	}
	up := func(starts int) bool {
		return until(func() bool {
			return r.startedUnder(runner) >= starts && r.live() == 1 && r.nodeOf() == runnerNode && r.state() == "IDLE"
		})
	}
	if !up(1) {
		return seen{r.afterMove("the session did not come up there", 0, runner), false}
	}
	var what, failed []string
	// press is the button. Restart is to start one session there and have it up; Stop is to end the session. An agent that holds a task
	// may be woken again by the daemon's own ask after a Stop, so starts are counted for Restart alone.
	press := func(label, method string, params map[string]any) {
		before := r.startedUnder(runner)
		params["agent"] = "typist"
		var err error
		until(func() bool { // refused for a moment while the daemon itself is typing there: a person presses again
			params["request_id"] = fmt.Sprint("rig-press-", time.Now().UnixNano())
			_, err = r.c.Master.Call(method, params)
			return err == nil
		})
		restart := method == "session.restart"
		var came bool
		if restart {
			came = up(before + 1)
		} else {
			// A Stop pressed while a start is under way is done once that start is: a button pressed before then takes the start over.
			came = until(func() bool {
				var pending int
				err := r.q.QueryRow("SELECT (SELECT count(*) FROM wake_launches WHERE agent = 'a91') + (SELECT count(*) FROM session_ends WHERE agent = 'a91')").Scan(&pending)
				return err == nil && pending == 0 && r.live() == 0
			})
		}
		started := r.startedUnder(runner) - before
		if err != nil || !came || restart && started != 1 {
			failed = append(failed, label)
		}
		what = append(what, fmt.Sprintf("%s: %d new starts, live CLIs %d, agent %s, refusal %v", label, started, r.live(), r.state(), err))
	}
	press("Restart, up", "session.restart", map[string]any{})
	press("Stop, up", "session.stop", map[string]any{"mode": "exit"})
	press("Stop, ended", "session.stop", map[string]any{"mode": "exit"})
	press("Restart, ended", "session.restart", map[string]any{})
	return seen{fmt.Sprintf("failed [%s]; %s", strings.Join(failed, " + "), strings.Join(what, "; ")), len(failed) == 0}
}

// stopWhileStarting presses Stop between the end here and the start on the other device.
func stopWhileStarting(r *rig) seen {
	t := r.t
	master, runner := joined.NodeIDOf(r.c.Master.Home), r.c.Runners[0]
	id := r.newTask(t, master)
	if _, err := r.c.Master.Call("task.move", map[string]any{"task": id, "from": master, "to": joined.NodeIDOf(runner.Home), "request_id": "rig-move"}); err != nil {
		return seen{"refused: " + err.Error(), false}
	}
	if !r.betweenDevices(runner) {
		return seen{"the move was not caught between the two sessions", false}
	}
	_, err := r.c.Master.Call("session.stop", map[string]any{"agent": "typist", "mode": "close", "request_id": "rig-stop"})
	if err != nil {
		var step, next string
		_ = r.q.QueryRow("SELECT step, next FROM session_ends WHERE agent='a91'").Scan(&step, &next)
		var launches int
		_ = r.q.QueryRow("SELECT COUNT(*) FROM wake_launches WHERE agent='a91'").Scan(&launches)
		return seen{fmt.Sprintf("Stop refused: %v; end %q/%q; wakes %d", err, step, next, launches), false}
	}
	time.Sleep(30 * time.Second)
	var left int
	_ = r.q.QueryRow("SELECT COUNT(*) FROM session_ends WHERE agent='a91'").Scan(&left)
	log, _ := os.ReadFile(r.c.Master.Log())
	stopped := strings.Contains(string(log), "the start was stopped")
	// The work still queued may wake the agent again after the Stop, as it does after any Stop of an agent that holds work.
	starts := r.startedUnder(runner)
	return seen{fmt.Sprintf("Stop accepted, start stopped %v, ends left %d, then %d starts on the other device, live CLIs %d, agent %s", stopped, left, starts, r.live(), r.state()), stopped && left == 0 && starts <= 1 && r.live() == starts}
}

// betweenDevices waits for the moment of a move when the session here is recorded closed and none has been started on n yet; false
// when that moment was not seen.
func (r *rig) betweenDevices(n *cluster.Node) bool {
	for end := time.Now().Add(rigWait); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		var closed int64
		_ = r.q.QueryRow("SELECT COALESCE(closed_at, 0) FROM agent_state WHERE agent = 'a91'").Scan(&closed)
		if r.startedUnder(n) > 0 {
			return false
		}
		if closed != 0 && r.live() == 0 {
			return true
		}
	}
	return false
}

// state is the agent's state on the board.
func (r *rig) state() (state string) {
	_ = r.q.QueryRow("SELECT state FROM agent_state WHERE agent = 'a91'").Scan(&state)
	return state
}

func (r *rig) sharedRunnerReady() string {
	share(r.t, r.c.Master, r.c.Runners[0])
	runner := joined.NodeIDOf(r.c.Runners[0].Home)
	var places any
	if until(func() bool {
		got, err := r.c.Master.Call("agent.places", map[string]any{"agent": "typist"})
		places = got
		if err != nil {
			return false
		}
		list, _ := got["places"].([]any)
		for _, p := range list {
			v, ok := p.(map[string]any)
			if ok && v["node"] == runner && v["shared"] == true && v["logged_in"] == true && v["unavailable_reason"] == nil {
				return true
			}
		}
		return false
	}) {
		return ""
	}
	return fmt.Sprintf("runner is not ready for placement: %v", places)
}

var rigRows = []rigRow{
	{name: "17 no workspace copy", run: missingWorkspace},
	{name: "15 no login", noRunnerLogin: true, run: missingLogin},
	{name: "16 CPU limit", exclusive: true, run: cpuLimit},
	{name: "1b runner to runner and back", runners: 2, run: runnerRoundTrip},
	{name: "waiting task resumes with its commits", run: func(r *rig) seen { return waitingTaskCommit(r, idleSessionClosed) }},
	{name: "waiting task returns from an idle session", run: func(r *rig) seen { return waitingTaskCommit(r, idleSessionOpen) }},
	{name: "waiting runner task returns with its commits", run: waitingRunnerCommit},
	{name: "runner new task stays after its commit", run: runnerNewTaskCommit},
	{name: "14 offline target", run: offlineTarget},
	// After a failed move or a lost terminal, the agent stays closed holding its task until the 10-minute reminder.
	{name: "14b target drops during move", known: "agent stays closed holding its task until the 10-minute reminder", run: targetDrops},
	{name: "20 old source returns with its session", run: sourceReturns},
	{name: "21 main restarts during move", known: "agent stays closed holding its task until the 10-minute reminder", run: restartDuringMove},
	{name: "11 move during a turn", run: moveDuringTurn},
	{name: "11b move with background work", run: moveWithBackgroundWork},
	{name: "13 commits and uncommitted edits", run: editsAndCommits},
	{name: "3a Automatic chosen on the agent", run: func(r *rig) seen {
		master := joined.NodeIDOf(r.c.Master.Home)
		id := r.newTask(r.t, master)
		for i, to := range []string{master, "automatic"} {
			if _, err := r.c.Master.Call("agent.device.move", map[string]any{"agent": "typist", "from": master, "to": to, "request_id": fmt.Sprintf("agent-auto-%d", i)}); err != nil {
				return seen{"refused: " + err.Error(), false}
			}
			if i == 0 && !until(func() bool {
				var pick, by string
				return r.q.QueryRow("SELECT COALESCE(a.device_pick, ''), COALESCE(t.device_by, '') FROM agents a JOIN tasks t ON t.id = ? WHERE a.id = 91", id).Scan(&pick, &by) == nil && pick == master && by != ""
			}) {
				return seen{"agent pick was not recorded", false}
			}
		}
		var pick, device, by string
		err := r.q.QueryRow("SELECT COALESCE(a.device_pick, ''), COALESCE(t.device, ''), COALESCE(t.device_by, '') FROM agents a JOIN tasks t ON t.id = ? WHERE a.id = 91", id).Scan(&pick, &device, &by)
		if err != nil || pick != "" || by != "" || r.nodeOf() != master || r.live() != 1 {
			return seen{fmt.Sprintf("agent pick %q, task device %q chosen by %q, session %q, live %d, error %v", pick, device, by, r.nodeOf(), r.live(), err), false}
		}
		return r.movedTo(r.c.Master, r.c.Runners[0], "agent returned to Automatic", id)
	}},
	{name: "3b Automatic chosen on the task", run: func(r *rig) seen {
		master := joined.NodeIDOf(r.c.Master.Home)
		id := r.newTask(r.t, master)
		for i, to := range []string{master, "automatic"} {
			if _, err := r.c.Master.Call("task.move", map[string]any{"task": id, "from": master, "to": to, "request_id": fmt.Sprintf("task-auto-%d", i)}); err != nil {
				return seen{"refused: " + err.Error(), false}
			}
			if i == 0 && !until(func() bool {
				var by string
				return r.q.QueryRow("SELECT COALESCE(device_by, '') FROM tasks WHERE id = ?", id).Scan(&by) == nil && by != ""
			}) {
				return seen{"task pick was not recorded", false}
			}
		}
		var auto int
		err := r.q.QueryRow("SELECT device_auto FROM tasks WHERE id = ?", id).Scan(&auto)
		if err != nil || auto != 1 || r.nodeOf() != master || r.live() != 1 {
			return seen{fmt.Sprintf("task automatic %d, session %q, live %d, error %v", auto, r.nodeOf(), r.live(), err), false}
		}
		return r.movedTo(r.c.Master, r.c.Runners[0], "task returned to Automatic", id)
	}},
	{name: "4a new task automatically placed on runner", run: func(r *rig) seen {
		if why := r.sharedRunnerReady(); why != "" {
			return seen{why, false}
		}
		runner := joined.NodeIDOf(r.c.Runners[0].Home)
		id, why := r.tryNewTask(runner, automaticDevice)
		if why != "" {
			return seen{why, false}
		}
		return r.movedTo(r.c.Runners[0], r.c.Master, "automatically placed", id)
	}},
	{name: "4b new task on This device", run: func(r *rig) seen {
		if why := r.sharedRunnerReady(); why != "" {
			return seen{why, false}
		}
		master := joined.NodeIDOf(r.c.Master.Home)
		id, why := r.tryNewTask(master, thisDevice)
		if why != "" {
			return seen{why, false}
		}
		return r.movedTo(r.c.Master, r.c.Runners[0], "opened on This device", id)
	}},
	{name: "3 old CLI updated on the runner, a waiting agent", run: cliUpdateRow},
	{name: "9 closed, its conversation still worth resuming, sent to the other device", run: func(r *rig) seen {
		t := r.t
		master, runnerNode := joined.NodeIDOf(r.c.Master.Home), joined.NodeIDOf(r.c.Runners[0].Home)
		id := r.newTask(t, master)
		if closeErr := r.stopSession("rig-close"); closeErr != nil {
			return seen{"close refused for a minute: " + closeErr.Error(), false}
		}
		if !until(func() bool { return r.live() == 0 }) {
			return seen{"the session did not close", false}
		}
		if _, err := r.c.Master.Call("task.move", map[string]any{"task": id, "from": master, "to": runnerNode, "request_id": "rig-move"}); err != nil {
			return seen{"refused: " + err.Error(), false}
		}
		return r.movedTo(r.c.Runners[0], r.c.Master, "after the session was closed and its task moved", id)
	}},
	{name: "19 the CLI dies as it starts on the other device", run: func(r *rig) seen {
		t := r.t
		master, runnerNode := joined.NodeIDOf(r.c.Master.Home), joined.NodeIDOf(r.c.Runners[0].Home)
		id := r.newTask(t, master)
		r.flag("dies")
		if _, err := r.c.Master.Call("task.move", map[string]any{"task": id, "from": master, "to": runnerNode, "request_id": "rig-move"}); err != nil {
			return seen{"refused: " + err.Error(), false}
		}
		what := r.afterMove("the CLI exits at once", 60*time.Second, r.c.Runners[0])
		var state string
		_ = r.q.QueryRow("SELECT state FROM agent_state WHERE agent = 'a91'").Scan(&state)
		stopped := !strings.Contains(what, "stop \"\"") || state == "STALLED"
		return seen{what, stopped && r.startedUnder(r.c.Runners[0]) > 0}
	}},
	{name: "12 a person's message waits while the agent is sent to the other device", run: func(r *rig) seen {
		t := r.t
		master, runnerNode := joined.NodeIDOf(r.c.Master.Home), joined.NodeIDOf(r.c.Runners[0].Home)
		id := r.newTask(t, master)
		if _, err := r.c.Master.Call("task.move", map[string]any{"task": id, "from": master, "to": runnerNode, "request_id": "rig-move"}); err != nil {
			return seen{"refused: " + err.Error(), false}
		}
		// Sent once the session here is closed and before one is up there, so that it waits: one sent while the old session closes is
		// given up as not delivered, which is a fault of its own and too short a moment for a row to hit every time.
		if !r.betweenDevices(r.c.Runners[0]) {
			return seen{"the move was not caught between the two sessions", false}
		}
		const marker = "rig-person-message-after-move"
		if _, err := r.c.Master.Call("chat.send", map[string]any{"agent": "typist", "body": "a word from a person while you move\n" + marker, "request_id": "rig-word"}); err != nil {
			return seen{"the message was refused: " + err.Error(), false}
		}
		got := r.movedTo(r.c.Runners[0], r.c.Master, "after task.move with a message waiting", id)
		arrived := until(func() bool { _, ok := r.marker(marker); return ok })
		time.Sleep(5 * time.Second) // a second arrival would show by now
		said, once := r.marker(marker)
		got.what += "; " + said
		got.pass = got.pass && arrived && once
		return got
	}},
	// Known: the main computer keeps the status reading of the session it ran before the move, and resumes that conversation on the
	// other device, which does not have it: the Restart starts one that exits, then a fresh one.
	{name: "22 Restart and Stop on the other device, the session up and ended", run: restartAndStop},
	{name: "22b Stop while the agent is starting on the other device", run: stopWhileStarting},
	{name: "1 and 8 task move, main to runner, session idle", run: func(r *rig) seen {
		t := r.t
		id := r.newTask(t, joined.NodeIDOf(r.c.Master.Home))
		if _, err := r.c.Master.Call("task.move", map[string]any{"task": id, "from": joined.NodeIDOf(r.c.Master.Home), "to": joined.NodeIDOf(r.c.Runners[0].Home), "request_id": "rig-move"}); err != nil {
			return seen{"refused: " + err.Error(), false}
		}
		return r.movedTo(r.c.Runners[0], r.c.Master, "after task.move", id)
	}},
	{name: "2 device picked in the chat, agent with a task", run: func(r *rig) seen {
		t := r.t
		id := r.newTask(t, joined.NodeIDOf(r.c.Master.Home))
		if _, err := r.c.Master.Call("agent.device.move", map[string]any{"agent": "typist", "from": joined.NodeIDOf(r.c.Master.Home), "to": joined.NodeIDOf(r.c.Runners[0].Home), "request_id": "rig-pick"}); err != nil {
			return seen{"refused: " + err.Error(), false}
		}
		return r.movedTo(r.c.Runners[0], r.c.Master, "after agent.device.move", id)
	}},
}

// TestRigRows runs every row on a cluster of its own and prints the table: row, what happened, pass, known failure, or red.
func TestRigRows(t *testing.T) {
	if os.Getenv("HANDLINE_RIG") != "1" {
		t.Skip("starts two-device clusters and takes minutes: set HANDLINE_RIG=1 (the nightly run does)")
	}
	type outcome struct{ name, status, what string }
	results := make([]outcome, len(rigRows))
	t.Run("rows", func(t *testing.T) {
		for i, row := range rigRows {
			t.Run(strings.Fields(row.name)[0], func(t *testing.T) {
				if !row.exclusive {
					t.Parallel()
				}
				results[i] = outcome{row.name, "FAIL", "the row did not finish: see its log"}
				r := newRigWith(t, row.runners, row.noRunnerLogin)
				got := row.run(r)
				status := "pass"
				switch {
				case got.pass && row.known != "":
					status = "UNEXPECTED PASS: take the known failure off"
					t.Error(status)
				case !got.pass && row.known != "" && strings.Contains(got.what, row.known):
					status = "known failure: " + row.known
				case !got.pass && row.known != "":
					status = "FAIL, and not as marked (" + row.known + ")"
					t.Error(status + ": " + got.what)
				case !got.pass:
					status = "FAIL"
					t.Error(got.what)
				}
				results[i] = outcome{row.name, status, got.what}
			})
		}
	})
	var table strings.Builder
	for _, o := range results {
		fmt.Fprintf(&table, "%-50s | %-60s | %s\n", o.name, o.status, o.what)
	}
	t.Logf("\n%s", table.String())
	if file := os.Getenv("HANDLINE_RIG_TABLE"); file != "" {
		if err := os.WriteFile(file, []byte(table.String()), 0o644); err != nil {
			t.Error(err)
		}
	}
}
