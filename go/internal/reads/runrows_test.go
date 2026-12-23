package reads

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/internal/cmdruns"
)

func TestATasksTimelineCarriesTheRunsAskedWhileDoingIt(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'a', 'bob', 'amy', 10)")
	run(t, e, "INSERT INTO task_comments(task_id, author, body, created_at) VALUES(1, 'amy', 'a comment', 25)")
	dir := filepath.Join(e.Home, "proposals")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []struct{ id, kind, task, created, state string }{
		{"0000000a", "run", "1", "20", "rejected"},
		{"0000000b", "run", "1", "30", "applied"},
		{"0000000c", "run", "2", "15", "proposed"},    // another task's
		{"0000000d", "run", "", "16", "proposed"},     // asked while doing none
		{"0000000e", "run", "0", "17", "proposed"},    // no task
		{"0000000f", "retire", "1", "18", "proposed"}, // not a command
	} {
		task := ""
		if p.task != "" {
			task = "task: " + p.task + "\n"
		}
		body := fmt.Sprintf("id: %s\nkind: %s\nagent: bob\nrequested_by: bob\nwhy: w\ncreated: %s\nstate: %s\n%sset.command: '\"echo %s\"'\nset.cwd: /tmp\n",
			p.id, p.kind, p.created, p.state, task, p.id)
		if err := os.WriteFile(filepath.Join(dir, p.id+".yaml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r, err := cmdruns.StartWith(e.DB, cmdruns.ProposalBlock(0xb), "%9", "bob", "echo 0000000b", 31, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := cmdruns.Replaced(e.DB, r, term.PaneRun{Dead: true, Status: 3, DeadTime: 32}, 32, nil); err != nil {
		t.Fatal(err)
	}
	got, err := e.taskGet(nil, map[string]any{"task": json.Number("1")})
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, x := range got.(map[string]any)["timeline"].([]any) {
		m := x.(map[string]any)
		if m["kind"] != "run" {
			rows = append(rows, fmt.Sprint(m["kind"]))
			continue
		}
		p := m["proposal"].(map[string]any)
		run, _ := p["run"].(map[string]any)
		rows = append(rows, fmt.Sprintf("run|%v|%v|%v|%v|%v|%v", m["who"], m["text"], p["task"], p["state"], run["state"], run["exit"]))
	}
	want := []string{"run|bob|echo 0000000a|1|rejected|<nil>|<nil>", "comment", "run|bob|echo 0000000b|1|approved|failed|3"}
	if fmt.Sprint(rows) != fmt.Sprint(want) {
		t.Fatalf("got  %q\nwant %q", rows, want)
	}
}

func TestARunWrittenAfterATaskWasReadShowsOnItsNextRead(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'a', 'bob', 'amy', 10)")
	dir := filepath.Join(e.Home, "proposals")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(id, state string) { // as the store writes: a new file renamed in, at one fixed time
		body := fmt.Sprintf("id: %s\nkind: run\nagent: bob\nrequested_by: bob\nwhy: w\ncreated: 20\nstate: %s\ntask: 1\nset.command: '\"echo %s\"'\nset.cwd: /tmp\n", id, state, id)
		tmp := filepath.Join(dir, id+".tmp")
		if err := os.WriteFile(tmp, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		at := time.Unix(100, 0)
		if err := os.Chtimes(tmp, at, at); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(tmp, filepath.Join(dir, id+".yaml")); err != nil {
			t.Fatal(err)
		}
	}
	states := func() string {
		got, err := e.taskGet(nil, map[string]any{"task": json.Number("1")})
		if err != nil {
			t.Fatal(err)
		}
		var s []string
		for _, x := range got.(map[string]any)["timeline"].([]any) {
			if m := x.(map[string]any); m["kind"] == "run" {
				s = append(s, fmt.Sprint(m["text"], "|", m["proposal"].(map[string]any)["state"]))
			}
		}
		return fmt.Sprint(s)
	}
	write("0000000a", "proposed")
	if got := states(); got != "[echo 0000000a|open]" {
		t.Fatalf("first read: %s", got)
	}
	write("0000000a", "rejected")
	write("0000000b", "proposed")
	if got := states(); got != "[echo 0000000a|rejected echo 0000000b|open]" {
		t.Fatalf("after the writes: %s", got)
	}
}

// A run proposal that ended keeps its window's last rows, and proposal.list serves them; its agent is still told.
func TestAnEndedRunProposalKeepsItsRows(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	now := time.Now().Unix()
	putProposal(t, e, "0000000b", fmt.Sprintf("id: 0000000b\nkind: run\nagent: bob\nrequested_by: bob\nwhy: w\ncreated: %d\nstate: applied\napplied: %d\nset.command: '\"xcodebuild\"'\nset.cwd: /tmp\n", now-5, now-4))
	r, err := cmdruns.StartWith(e.DB, cmdruns.ProposalBlock(0xb), "%9", "bob", "xcodebuild", now-4, nil)
	if err != nil {
		t.Fatal(err)
	}
	tail := func(string, int) []string { return []string{"Build settings", "** BUILD FAILED **"} }
	if err := cmdruns.Replaced(e.DB, r, term.PaneRun{Dead: true, Status: 65, DeadTime: now - 1}, now-1, cmdruns.Telling(tail)); err != nil {
		t.Fatal(err)
	}
	got, err := e.proposalList(nil, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	run := got.(map[string]any)["proposals"].([]any)[0].(map[string]any)["run"].(map[string]any)
	var told int
	if err := e.DB.QueryRow("SELECT COUNT(*) FROM requests WHERE target = 'bob' AND body LIKE '%BUILD FAILED%'").Scan(&told); err != nil {
		t.Fatal(err)
	}
	if run["output"] != "Build settings\n** BUILD FAILED **" || run["exit"] != 65 || told != 1 {
		t.Fatalf("run %v, told %d", run, told)
	}
}

// A run the founder started is listed while it runs, in no count, and leaves for Decided once it ends.
func TestARunningRunProposalStaysInYourTurnUntilItEnds(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	now := time.Now().Unix()
	putProposal(t, e, "0000000b", fmt.Sprintf("id: 0000000b\nkind: run\nagent: bob\nrequested_by: bob\nwhy: w\ncreated: %d\nstate: applied\napplied: %d\nset.command: '\"xcodebuild\"'\nset.cwd: /tmp\n", now-5, now-4))
	r, err := cmdruns.StartWith(e.DB, cmdruns.ProposalBlock(0xb), "%9", "bob", "xcodebuild", now-4, nil)
	if err != nil {
		t.Fatal(err)
	}
	v := requestsViewOf(t, e, map[string]any{})
	if got := rowsOf(v["running"].([]map[string]any)); got != "[P11:run]" || rowsOf(v["turn"].([]map[string]any)) != "[]" || decidedOf(v) != "[]" {
		t.Fatalf("running: running %s, turn %v, decided %s", got, v["turn"], decidedOf(v))
	}
	if err := cmdruns.Replaced(e.DB, r, term.PaneRun{Dead: true, Status: 65, DeadTime: now - 1}, now-1, nil); err != nil {
		t.Fatal(err)
	}
	v = requestsViewOf(t, e, map[string]any{})
	if got := rowsOf(append(v["turn"].([]map[string]any), v["running"].([]map[string]any)...)); got != "[]" || decidedOf(v) != "[P11:approved]" {
		t.Fatalf("ended: turn %s, decided %s", got, decidedOf(v))
	}
}

// A run proposal on a task is that task's one ask: its item stands for the turn it put there, so the task is one item and one in the count;
// another agent's question on the task is a second item of the same row; while the run runs it is listed and counted nowhere.
func TestARunProposalIsItsTasksOneAsk(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	now := time.Now().Unix()
	me := e.person()
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'iOS build', 'bob', 'amy', 10)")
	run(t, e, fmt.Sprintf("INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since, on_pass, evidence) VALUES(1, 1, '%s', 'allow it', 'bob', %d, 'run', '0000000b')", me, now-5))
	putProposal(t, e, "0000000b", fmt.Sprintf("id: 0000000b\nkind: run\nagent: bob\nrequested_by: bob\nwhy: w\ncreated: %d\nstate: proposed\ntask: 1\nset.command: '\"xcodebuild\"'\nset.cwd: /tmp\n", now-5))
	items := func() (string, int) {
		t.Helper()
		got, n, err := e.ForYou()
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, it := range got {
			out = append(out, fmt.Sprintf("%v:%v:T%v:%v", it["kind"], it["id"], it["task"], it["need"]))
		}
		return fmt.Sprint(out), n
	}
	if got, n := items(); got != "[proposal:11:T1:proposal]" || n != 1 {
		t.Fatalf("waiting: %s, count %d", got, n)
	}
	v := requestsViewOf(t, e, map[string]any{})
	if got := rowsOf(v["turn"].([]map[string]any)); got != "[P11:run]" || v["turn"].([]map[string]any)[0]["task"] != int64(1) {
		t.Fatalf("waiting: turn %v", v["turn"])
	}
	run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(7, 1, 'amy', '@human register the iPhone?', 20)")
	run(t, e, fmt.Sprintf("INSERT INTO requests(id, ref, ts, requester, target, body, state, comment_id, edge_ok) VALUES(70, 'aaaaaaaaaaa7', %d, 'amy', '%s', '@human register the iPhone?', 'queued', 7, 1)", now-1, me))
	if got, n := items(); got != "[comment:7:T1:question proposal:11:T1:proposal]" || n != 1 {
		t.Fatalf("two asks: %s, count %d", got, n)
	}
	run(t, e, "DELETE FROM requests")
	run(t, e, "DELETE FROM task_turns")
	putProposal(t, e, "0000000b", fmt.Sprintf("id: 0000000b\nkind: run\nagent: bob\nrequested_by: bob\nwhy: w\ncreated: %d\nstate: applied\napplied: %d\ntask: 1\nset.command: '\"xcodebuild\"'\nset.cwd: /tmp\n", now-5, now-4))
	if _, err := cmdruns.StartWith(e.DB, cmdruns.ProposalBlock(0xb), "%9", "bob", "xcodebuild", now-4, nil); err != nil {
		t.Fatal(err)
	}
	if got, n := items(); got != "[proposal:11:T1:running]" || n != 0 {
		t.Fatalf("running: %s, count %d", got, n)
	}
	v = requestsViewOf(t, e, map[string]any{})
	if got := rowsOf(v["running"].([]map[string]any)); got != "[P11:run]" || len(v["turn"].([]map[string]any)) != 0 || v["counts"].(map[string]any)["turn"] != 0 {
		t.Fatalf("running: running %s, turn %v, counts %v", got, v["turn"], v["counts"])
	}
}
