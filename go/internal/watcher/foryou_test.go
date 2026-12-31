package watcher

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
)

func TestForYouReconcilesChangesWhileStopped(t *testing.T) {
	d, l := rig(t)
	home := t.TempDir()
	w := &ForYou{Reads: &reads.Env{DB: d, Home: home}}
	if err := w.Scan(d, l.Append); err != nil {
		t.Fatal(err)
	}
	exec(t, d, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'first', 'p1', 'boss', 1, 'boss'); "+
		"INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p1', 'decide', 'boss', 1)")
	if err := w.Scan(d, l.Append); err != nil {
		t.Fatal(err)
	}
	before, err := l.Since(0, []string{"for_you"}, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	exec(t, d, "UPDATE tasks SET done_evidence = 'x', done_at = 9 WHERE id = 1; "+
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(2, 'second', 'p1', 'boss', 1, 'boss'); "+
		"INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(2, 1, 'p1', 'decide', 'boss', 1)")
	w = &ForYou{Reads: &reads.Env{DB: d, Home: home}}
	if err := w.Scan(d, l.Append); err != nil {
		t.Fatal(err)
	}
	after, err := l.Since(0, []string{"for_you"}, "", 100)
	if err != nil || len(after) != len(before)+2 {
		t.Fatalf("restart events: before %d, after %d, %v", len(before), len(after), err)
	}
	closed, opened := after[len(before)], after[len(before)+1]
	if closed.Type != "for_you.closed" || !strings.Contains(string(closed.Data), `"withdraw":"task:1"`) ||
		opened.Type != "for_you.opened" || !strings.Contains(string(opened.Data), `"task:2"`) {
		t.Fatalf("restart events: %s %s; %s %s", closed.Type, closed.Data, opened.Type, opened.Data)
	}
}

// Each kind of item is told as it joins the count and as it leaves it, with the count after it; an item deferred leaves, and comes back.
func TestForYouTellsEachKindOpeningAndClosingWithTheCount(t *testing.T) {
	d, l := rig(t)
	home := t.TempDir()
	w := &ForYou{Reads: &reads.Env{DB: d, Home: home}}
	told := 0
	scan := func() (out []string) {
		t.Helper()
		if err := w.Scan(d, l.Append); err != nil {
			t.Fatal(err)
		}
		got, err := l.Since(0, []string{"for_you"}, "", 100)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range got[told:] {
			var data map[string]any
			if err := json.Unmarshal(e.Data, &data); err != nil {
				t.Fatal(err)
			}
			if item, ok := data["item"].(map[string]any); ok {
				out = append(out, fmt.Sprintf("%s %s/%s %v", e.Type, item["kind"], item["id"], data["count"]))
			} else {
				out = append(out, fmt.Sprintf("%s %s/%s %v", e.Type, data["kind"], data["id"], data["count"]))
			}
		}
		told = len(got)
		return out
	}
	step := func(want string, q sqltext.SQL, args ...any) {
		t.Helper()
		if q != "" {
			exec(t, d, q, args...)
		}
		if got := scan(); len(got) != 1 || got[0] != want {
			t.Fatalf("want %q, got %q", want, got)
		}
	}
	if got := scan(); len(got) != 0 {
		t.Fatalf("a first look told %v", got)
	}
	now := time.Now().Unix()
	exec(t, d, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(2, 'other', 'w', 'boss', 1, 'boss')")
	exec(t, d, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(7, 2, 'w', '@human?', 1)")

	step("for_you.opened task/1 1", "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'pick', 'p1', 'boss', 1, 'boss'); "+
		"INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p1', 'decide', 'boss', 1)")
	step("for_you.opened comment/7 2", "INSERT INTO board_requests(id, ref, ts, requester, target, body, state, comment_id, edge_ok) VALUES(70, 'aaaaaaaaaaa7', 1, 'w', 'p1', '@human?', 'queued', 7, 1)")
	step("for_you.opened prompt/fp1 3", "INSERT INTO p_7031.prompt_blocks(agent, kind, fingerprint, title, panel, detail, first_seen, last_seen) VALUES('bob', 'permission', 'fp1', 't', '[]', '{}', ?, ?)", now, now)
	if err := os.MkdirAll(filepath.Join(home, "proposals"), 0o755); err != nil {
		t.Fatal(err)
	}
	hr := "id: \"0000000b\"\nkind: retire\nagent: old\nrequested_by: boss\nwhy: \"idle\"\ncreated: 5\nstate: %s\n"
	put := func(state string) {
		if err := os.WriteFile(filepath.Join(home, "proposals", "0000000b.yaml"), []byte(fmt.Sprintf(hr, state)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("proposed")
	step("for_you.opened proposal/11 4", "")
	step("for_you.opened machine/disk 4", "INSERT INTO cursors(name, row_id, updated) VALUES('disk_full_since', 9, 9)")

	// deferred: it leaves the count; back: it joins again
	later := func(entries string) {
		exec(t, d, "INSERT INTO prefs(person, nav, updated_at) VALUES('p1', ?, 0) ON CONFLICT(person) DO UPDATE SET nav = excluded.nav", strings.ReplaceAll(`{"later":`+entries+`}`, `"until"`, `"at":"2099-01-01T00:00:00Z","until"`))
	}
	later(fmt.Sprintf(`{"task:1":{"until":%q}}`, time.Unix(now+3600, 0).UTC().Format(time.RFC3339)))
	step("for_you.closed task/1 3", "")
	later(`{}`)
	step("for_you.opened task/1 4", "")
	// its time passing alone brings it back, and the signature says so
	before := ForYouSignature(d)
	later(fmt.Sprintf(`{"task:1":{"until":%q}}`, time.Unix(now+2, 0).UTC().Format(time.RFC3339)))
	step("for_you.closed task/1 3", "")
	later(fmt.Sprintf(`{"task:1":{"until":%q}}`, time.Unix(now-1, 0).UTC().Format(time.RFC3339)))
	step("for_you.opened task/1 4", "")
	if ForYouSignature(d) == before {
		t.Errorf("a deferral that ran out left the signature at %s", before)
	}

	// an ask its agent dates leaves the count, and its day brings it back with a notice, as the signature says
	later(`{}`)
	step("for_you.closed task/1 3", "UPDATE task_turns SET from_at = ?", now+3600)
	before = ForYouSignature(d)
	step("for_you.opened task/1 4", "UPDATE task_turns SET from_at = ?", now-1)
	if ForYouSignature(d) == before {
		t.Errorf("a day that came left the signature at %s", before)
	}
	if evs, err := l.Since(0, []string{"for_you"}, "", 100); err != nil || !strings.Contains(string(evs[len(evs)-1].Data), `"notice"`) {
		t.Errorf("back with no notice: %v", err)
	}

	step("for_you.closed task/1 3", "UPDATE tasks SET done_evidence = 'x', done_at = 9 WHERE id = 1")
	step("for_you.closed comment/7 2", "UPDATE board_requests SET state = 'landed' WHERE id = 70")
	step("for_you.closed prompt/fp1 1", "UPDATE p_7031.prompt_blocks SET gone_at = 1")
	put("rejected")
	step("for_you.closed proposal/11 0", "")
	step("for_you.closed machine/disk 0", "DELETE FROM cursors WHERE name = 'disk_full_since'")
	if got := scan(); len(got) != 0 {
		t.Fatalf("told again: %v", got)
	}
}

// A task whose question (the founder's turn) is rewritten opens again with the new question, the count unchanged; the same text tells nothing.
func TestForYouTellsARewrittenQuestionAgainOnlyWhenItChanges(t *testing.T) {
	d, l := rig(t)
	w := &ForYou{Reads: &reads.Env{DB: d, Home: t.TempDir()}}
	told := 0
	scan := func() (out []string) {
		t.Helper()
		if err := w.Scan(d, l.Append); err != nil {
			t.Fatal(err)
		}
		got, err := l.Since(0, []string{"for_you"}, "", 100)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range got[told:] {
			var data map[string]any
			if err := json.Unmarshal(e.Data, &data); err != nil {
				t.Fatal(err)
			}
			out = append(out, fmt.Sprintf("%s %s %v", e.Type, *e.Title, data["count"]))
		}
		told = len(got)
		return out
	}
	exec(t, d, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'pick', 'w', 'boss', 1, 'boss')")
	scan()
	exec(t, d, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p1', 'A or B?', 'w', 1)")
	if got := scan(); len(got) != 1 || got[0] != "for_you.opened pick 1" {
		t.Fatalf("pushed: %q", got)
	}
	exec(t, d, "UPDATE task_turns SET ask = 'A, B or C?' WHERE task_id = 1")
	if got := scan(); len(got) != 1 || got[0] != "for_you.opened A, B or C? 1" {
		t.Fatalf("rewritten: %q", got)
	}
	if got := scan(); len(got) != 0 {
		t.Fatalf("unchanged told %q", got)
	}
}

// A task Ready for the founder is told by the line its finish said changes for them, when it said one; a newer finish's line opens it again.
func TestForYouTellsAReadyTaskByItsSummaryLine(t *testing.T) {
	home := t.TempDir()
	d, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	l := &stream.Log{DB: d}
	w := &ForYou{Reads: &reads.Env{DB: d, Home: home}}
	told := 0
	scan := func() (out []string) {
		t.Helper()
		if err := w.Scan(d, l.Append); err != nil {
			t.Fatal(err)
		}
		got, err := l.Since(0, []string{"for_you"}, "", 100)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range got[told:] {
			out = append(out, *e.Title)
		}
		told = len(got)
		return out
	}
	ready := func(comment int, line string) {
		exec(t, d, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(?, 1, 'w', ?, 1)", comment, fmt.Sprint("built it ", comment))
		exec(t, d, `INSERT INTO events(ts, agent, kind, payload) VALUES(1, 'w', 'task_ready', json_object('task_id', 1, 'land_by', 'l', 'comment', ?, `+
			`'summary', ?, 'summary_before', 'a', 'summary_now', 'b'))`, comment, line)
	}
	exec(t, d, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'part', 'w', 'boss', 1, 'boss')")
	scan()
	ready(5, "Cards say what changed")
	exec(t, d, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since, comment) VALUES(1, 1, 'p1', '', 'w', 1, 5)")
	if got := scan(); fmt.Sprint(got) != "[Cards say what changed]" {
		t.Fatalf("Ready: %q", got)
	}
	ready(6, "Cards lead with a line")
	exec(t, d, "UPDATE task_turns SET comment = 6 WHERE task_id = 1")
	if got := scan(); fmt.Sprint(got) != "[Cards lead with a line]" {
		t.Fatalf("a newer Ready: %q", got)
	}
}

// A change to what requests.view answers that opens and closes nothing (a row's title, a decided task moving on) is one for_you.changed;
// a scan with nothing changed tells nothing.
func TestForYouTellsAViewChangeThatOpensNothingOnce(t *testing.T) {
	d, l := rig(t)
	scan := scanner(t, d, l)
	exec(t, d, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'pick', 'w', 'boss', 1, 'boss')")
	exec(t, d, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p1', 'A or B?', 'w', 1)")
	scan()
	exec(t, d, "UPDATE tasks SET title = 'pick one' WHERE id = 1")
	if got := scan(); fmt.Sprint(got) != "[for_you.changed]" {
		t.Fatalf("a row's title changed: %q", got)
	}
	if got := scan(); len(got) != 0 {
		t.Fatalf("unchanged told %q", got)
	}
}

func TestForYouCarriesARequestProgressChange(t *testing.T) {
	d, log := rig(t)
	scan := scanner(t, d, log)
	exec(t, d, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, request, delivered_at) VALUES(1, 'request', 'a1', 'p1', 1, 'p1', 1, 10)")
	scan()
	exec(t, d, "INSERT INTO agent_state(agent, state, updated, current_task, terminal) VALUES('a1', 'RUNNING', 10, 1, '%1')")
	if got := scan(); fmt.Sprint(got) != "[for_you.changed]" {
		t.Fatalf("events: %v", got)
	}
	events, err := log.Since(0, []string{"for_you"}, "", 100)
	if err != nil || len(events) == 0 {
		t.Fatalf("events: %v %v", events, err)
	}
	var data struct {
		Requests struct {
			View struct {
				InProgress []struct {
					State string `json:"state"`
				} `json:"in_progress"`
			} `json:"view"`
		} `json:"requests"`
	}
	if err := json.Unmarshal(events[len(events)-1].Data, &data); err != nil || len(data.Requests.View.InProgress) != 1 || data.Requests.View.InProgress[0].State != "running" {
		t.Fatalf("change: %s (%v)", events[len(events)-1].Data, err)
	}
}

// scanner scans a fresh ForYou watch on each call and gives the types of the for_you events that scan told.
func scanner(t *testing.T, d *sql.DB, l *stream.Log) func() []string {
	w := &ForYou{Reads: &reads.Env{DB: d, Home: t.TempDir()}}
	told := 0
	return func() (out []string) {
		t.Helper()
		if err := w.Scan(d, l.Append); err != nil {
			t.Fatal(err)
		}
		got, err := l.Since(0, []string{"for_you"}, "", 100)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range got[told:] {
			out = append(out, e.Type)
		}
		told = len(got)
		return out
	}
}

// With two people each item is told to the person it waits on: its event carries that person, and the other is told nothing.
func TestForYouTellsEachPersonTheirOwn(t *testing.T) {
	d, l := rig(t)
	exec(t, d, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)")
	w := &ForYou{Reads: &reads.Env{DB: d, Home: t.TempDir()}}
	if err := w.Scan(d, l.Append); err != nil {
		t.Fatal(err)
	}
	exec(t, d, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'hers', 'p2', 'boss', 1, 'boss'); "+
		"INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p2', 'decide', 'boss', 1)")
	if err := w.Scan(d, l.Append); err != nil {
		t.Fatal(err)
	}
	exec(t, d, "UPDATE tasks SET done_evidence = 'ok', done_at = 2 WHERE id = 1")
	if err := w.Scan(d, l.Append); err != nil {
		t.Fatal(err)
	}
	got, err := l.Since(0, []string{"for_you"}, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Type != "for_you.opened" || got[1].Type != "for_you.closed" {
		t.Fatalf("told: %+v", got)
	}
	for _, e := range got {
		if e.Agent == nil || *e.Agent != "p2" {
			t.Fatalf("%s is not Kim's: %v", e.Type, e.Agent)
		}
	}
	var opened struct {
		Requests struct {
			View struct {
				Rows map[string]map[string]map[string]any
			}
		}
	}
	if err := json.Unmarshal(got[0].Data, &opened); err != nil || opened.Requests.View.Rows["turn"]["t1"]["my_turn"] != true {
		t.Fatalf("the rows carried are read for Kim: %v %s", err, got[0].Data)
	}
}

// A task coming to wait on a person, or ceasing to (put off, back, answered), is one people.changed, as people.list counts the waits between people; a view change
// that opens nothing tells none.
func TestForYouTellsPeopleWhenATaskWaitsOrStops(t *testing.T) {
	d, l := rig(t)
	w := &ForYou{Reads: &reads.Env{DB: d, Home: t.TempDir()}}
	told := 0
	scan := func() int {
		t.Helper()
		if err := w.Scan(d, l.Append); err != nil {
			t.Fatal(err)
		}
		got, err := l.Since(0, []string{"people"}, "", 100)
		if err != nil {
			t.Fatal(err)
		}
		n := len(got) - told
		told = len(got)
		return n
	}
	scan()
	exec(t, d, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'pick', 'w', 'boss', 1, 'boss'); "+
		"INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p1', 'decide', 'boss', 1)")
	if n := scan(); n != 1 {
		t.Fatalf("a task came to wait: %d people.changed", n)
	}
	exec(t, d, "UPDATE tasks SET title = 'pick one' WHERE id = 1")
	if n := scan(); n != 0 {
		t.Fatalf("a title changed: %d people.changed", n)
	}
	exec(t, d, `INSERT INTO prefs(person, nav, updated_at) VALUES('p1', '{"later":{"task:1":{"at":"2099-01-01T00:00:00Z","until":"2099-01-02T00:00:00Z"}}}', 0)`)
	if n := scan(); n != 1 {
		t.Fatalf("the task was put off: %d people.changed", n)
	}
	exec(t, d, "DELETE FROM prefs")
	if n := scan(); n != 1 {
		t.Fatalf("the task came back: %d people.changed", n)
	}
	exec(t, d, "DELETE FROM task_turns WHERE task_id = 1")
	if n := scan(); n != 1 {
		t.Fatalf("a task stopped waiting: %d people.changed", n)
	}
}

// A push note has no directory: an opened item's title names the refs in it, and its agent comes with the name the person uses.
func TestForYouOpenedNamesItsAgentAndRefs(t *testing.T) {
	d, l := rig(t)
	hire(t, d, "bob")
	w := &ForYou{Reads: &reads.Env{DB: d, Home: t.TempDir()}}
	if err := w.Scan(d, l.Append); err != nil {
		t.Fatal(err)
	}
	exec(t, d, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'ask <@a1>', 'a1', 'a1', 1, 'a1')")
	exec(t, d, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p1', '', 'a1', 1)")
	if err := w.Scan(d, l.Append); err != nil {
		t.Fatal(err)
	}
	got, err := l.Since(0, []string{"for_you"}, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	var data map[string]any
	if len(got) != 1 || *got[0].Title != "ask @bob" || json.Unmarshal(got[0].Data, &data) != nil || data["agent_name"] != "bob" {
		t.Fatalf("%+v %s", got, got[0].Data)
	}
}

// The last event of a change carries what changed in requests.view: each section's keys in order, and only the
// rows that are new or changed; the decided page only when it changed.
func TestForYouCarriesOnlyTheRowsThatChanged(t *testing.T) {
	d, l := rig(t)
	scan := scanner(t, d, l)
	exec(t, d, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'pick', 'w', 'boss', 1, 'boss'), "+
		"(2, 'other', 'w', 'boss', 1, 'boss')")
	exec(t, d, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p1', 'A or B?', 'w', 1)")
	scan()
	carried := func() map[string]any {
		t.Helper()
		got, err := l.Since(0, []string{"for_you"}, "", 100)
		if err != nil || len(got) == 0 {
			t.Fatalf("%v %v", err, got)
		}
		var data struct{ Requests map[string]any }
		if err := json.Unmarshal(got[len(got)-1].Data, &data); err != nil || data.Requests == nil {
			t.Fatalf("no requests: %v %s", err, got[len(got)-1].Data)
		}
		return data.Requests
	}
	exec(t, d, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(2, 1, 'p1', 'C or D?', 'w', 2)")
	if got := scan(); fmt.Sprint(got) != "[for_you.opened]" {
		t.Fatalf("a turn opened: %q", got)
	}
	first := carried()["view"].(map[string]any)
	if _, ok := first["decided"]; !ok || len(first["rows"].(map[string]any)["turn"].(map[string]any)) != 2 {
		t.Fatalf("the first change after a start carries every row and the decided page: %v", first)
	}
	exec(t, d, "UPDATE tasks SET title = 'pick one' WHERE id = 1")
	if got := scan(); fmt.Sprint(got) != "[for_you.changed]" {
		t.Fatalf("a row's title changed: %q", got)
	}
	r := carried()
	v := r["view"].(map[string]any)
	turn := v["rows"].(map[string]any)["turn"].(map[string]any)
	if len(turn) != 1 || turn["t1"].(map[string]any)["title"] != "pick one" {
		t.Fatalf("only the changed row: %v", turn)
	}
	if order := fmt.Sprint(v["order"].(map[string]any)["turn"]); order != "[t2 t1]" && order != "[t1 t2]" {
		t.Fatalf("the turn's keys: %s", order)
	}
	if _, ok := v["decided"]; ok || v["counts"].(map[string]any)["turn"] != float64(2) {
		t.Fatalf("decided did not change, the counts are whole: %v", v)
	}
}

// A decision that commits while a scan is still reading must not reach a client as a mix of before and after (a row in the person's
// turn and in decided at once), and the change carries the cursor of the moment the scan began at, so a client read begun after the
// decision is not laid over by it.
func TestForYouReadsOneMomentAndStampsTheChangeWithTheCursorItBeganAt(t *testing.T) {
	d, l := rig(t)
	w := &ForYou{Reads: &reads.Env{DB: d, Home: t.TempDir()}}
	ask := func(id int) {
		exec(t, d, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(?, 'pick', 'w', 'boss', 1, 'boss')", id)
		exec(t, d, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(?, 1, 'p1', 'decide', 'boss', 1)", id)
	}
	ask(1)
	if err := w.Scan(d, l.Append); err != nil {
		t.Fatal(err)
	}
	ask(2) // the view changes, so the next scan tells it
	var after int64
	w.betweenReads = func() { // the founder decides task 1 after the items were read and before the view is
		w.betweenReads = nil
		exec(t, d, "DELETE FROM task_turns WHERE task_id = 1")
		exec(t, d, "INSERT INTO events(ts, agent, kind, payload) VALUES(5, 'p1', 'task_verdict', '{\"task_id\":1,\"verdict\":\"ok\"}')")
		e, err := l.Append(stream.Entry{Topic: "tasks", Type: "task.changed", Data: map[string]any{}})
		if err != nil {
			t.Fatal(err)
		}
		after = e.Cursor
	}
	if _, err := l.Append(stream.Entry{Topic: "tasks", Type: "task.changed", Data: map[string]any{}}); err != nil {
		t.Fatal(err)
	}
	began, err := l.Newest()
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Scan(d, l.Append); err != nil {
		t.Fatal(err)
	}
	if after == 0 {
		t.Fatal("the decision was never made")
	}
	got, err := l.Since(0, []string{"for_you"}, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	var change map[string]any
	for _, e := range got {
		var data struct{ Requests map[string]any }
		if err := json.Unmarshal(e.Data, &data); err != nil {
			t.Fatal(err)
		}
		if data.Requests != nil {
			change = data.Requests
		}
	}
	if change == nil {
		t.Fatal("no change told")
	}
	if at := int64(change["at"].(float64)); at < began || at >= after {
		t.Fatalf("change at %d, want the cursor the scan began at (%d), before the decision's event %d", at, began, after)
	}
	view := change["view"].(map[string]any)
	inTurn := false
	for _, k := range view["order"].(map[string]any)["turn"].([]any) {
		inTurn = inTurn || k == "t1"
	}
	decided, _ := json.Marshal(view["decided"])
	if inTurn && strings.Contains(string(decided), `"id":1,`) {
		t.Fatalf("task 1 is in the turn and decided at once: %s", decided)
	}
}
