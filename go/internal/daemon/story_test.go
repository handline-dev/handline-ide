package daemon

import (
	"fmt"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/internal/watcher"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/scheduler/tick"
)

// storyPorts is the timebox's real ports where the story needs them (the doing test, a notice written for the digest).
type storyPorts struct {
	tick.TimeboxPorts
	d *Daemon
}

func (p storyPorts) TaskDoing(q db.Q, t *db.Task) bool {
	s, err := db.TaskState(q, t)
	return err == nil && s == "doing"
}
func (p storyPorts) OwnerWaits(db.Q, string) bool { return false }
func (p storyPorts) StoppedOnTask(db.Q, string, int64, int64) (bool, error) {
	return false, nil
}
func (p storyPorts) Try(q db.Q, c db.Chase, why string, now int64) (db.Permit, bool, error) {
	return p.d.env().Try(q, c, why, now)
}
func (p storyPorts) TellAbout(q db.Q, to, agent string, tid int64, text string, permit db.Permit, now int64) error {
	return p.d.env().TellAbout(q, to, agent, tid, text, permit, now)
}
func (p storyPorts) NoticeTarget(q db.Q, to, agent string) string {
	return p.d.env().NoticeTarget(q, to, agent)
}
func (p storyPorts) SendBatch(q db.Q, agent, text string, _ db.Permit) error {
	_, err := p.d.env().Notice(q, agent, text, "timebox")
	return err
}

// storyHost is a host with agents, by key, and nothing else.
type storyHost struct {
	tick.Host
	agents []string
}

func (h storyHost) Agents() []string { return h.agents }

// One story through the real paths: a task the founder gave alice, a child bob does for it, three comments with no @ (told to the holder), the child done
// (which leaves bob nothing to start, so alice, who gave it, is told that once), the parent done, and bob's own task running past its timeout. It
// counts what each recipient is told.
func TestAStoryTellsTheFounderOneNoticeAndAgentsOnlyWhatTheyMustActOn(t *testing.T) {
	t.Parallel()
	d, _ := tellDaemon(t, true)
	alice, bob := key(t, d, "alice"), key(t, d, "bob")
	var entries []stream.Entry
	notes := &watcher.Notifications{Reads: &reads.Env{DB: d.db, Home: d.cfg.Home}}
	emit := func(e stream.Entry) (*stream.Event, error) { entries = append(entries, e); return &stream.Event{}, nil }
	if err := notes.Scan(d.db, emit); err != nil { // primes the cursors: what came before is history
		t.Fatal(err)
	}
	parent, err := db.NewTask(d.db, "the founder's job", alice, actor.OwnerKey, 0, db.DefaultPriority, "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	child, err := db.NewTask(d.db, "its part", bob, alice, parent, db.DefaultPriority, "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AddBlock(d.db, parent, child); err != nil { // the parent waits on its child
		t.Fatal(err)
	}
	f := pipeTo(t, d, "")
	for i, text := range []string{"first thought", "second thought", "third thought"} {
		result(t, f.ask(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"task.comment.add","params":{"task":%d,"text":%q,"request_id":"story-m%d"}}`, 10+i, parent, text, i)))
	}
	f = pipeTo(t, d, "k") // the founder marks both done: the callers of this fixture are told apart by pid or key
	result(t, f.ask(fmt.Sprintf(`{"jsonrpc":"2.0","id":20,"method":"task.done","params":{"task":%d,"evidence":"built it","request_id":"story-c"}}`, child)))
	if _, err := d.env().ReleaseEndedBlockers(); err != nil {
		t.Fatal(err)
	}
	result(t, f.ask(fmt.Sprintf(`{"jsonrpc":"2.0","id":21,"method":"task.done","params":{"task":%d,"evidence":"all done","request_id":"story-p"}}`, parent)))

	// bob's own task, opened by alice, runs past its timeout
	slow, err := db.NewTask(d.db, "slow", bob, alice, 0, db.DefaultPriority, "", 100, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.SetTaskQueued(d.db, slow, actor.OwnerKey); err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.env().AdvanceCurrentTask(d.db, bob); err != nil {
		t.Fatal(err)
	}
	tk := &tick.Tick{Q: d.db, Log: func(l string) { t.Log(l) }, Host: storyHost{agents: []string{alice, bob}}}
	box := &tick.Timebox{Ports: storyPorts{d: d}}
	box.SweepTaskTimeouts(tk, 1000)
	box.SweepTaskTimeouts(tk, 1200)

	if err := notes.Scan(d.db, emit); err != nil {
		t.Fatal(err)
	}
	count := func(pattern string) map[string]int {
		out := map[string]int{}
		rows, err := d.db.Query("SELECT target FROM requests WHERE requester = 'sys' AND body LIKE ?", pattern)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var to string
			rows.Scan(&to)
			out[to]++
		}
		return out
	}
	comment, result_, timeout := count("% comment % by %"), count("%done by%"), count("%past its%")
	idle := count("%has nothing it can start now.")
	for to, n := range idle { // the idle say carries the done; it is counted on its own
		if result_[to] -= n; result_[to] == 0 {
			delete(result_, to)
		}
	}
	founder := 0
	for _, e := range entries {
		if e.Type == "for_you.notice" {
			founder++
		}
	}
	total := founder + len(comment) + len(result_) + len(timeout) + len(idle)
	for _, m := range []map[string]int{comment, result_, timeout, idle} {
		for _, n := range m {
			total += n - 1
		}
	}
	t.Logf("founder done notices %d; comment notices %v; child-result notices %v; idle says %v; timeout notices %v; total %d", founder, comment, result_, idle, timeout, total)
	if founder != 1 {
		t.Fatalf("the founder is told once, of their task done: %d", founder)
	}
	if len(comment) != 1 || comment[alice] != 3 || len(result_) != 0 {
		t.Fatalf("the holder is told of each comment with no @, no one else, and no one of a child that did not fail: %v %v", comment, result_)
	}
	if len(idle) != 1 || idle[alice] != 1 {
		t.Fatalf("bob has nothing to start once the child is done: alice, who gave it, is told once: %v", idle)
	}
	if len(timeout) != 1 || timeout[bob] != 1 {
		t.Fatalf("the timeout goes only to its holder: %v", timeout)
	}
	if total != 6 {
		t.Fatalf("the story sends %d notices, want 6", total)
	}
}
