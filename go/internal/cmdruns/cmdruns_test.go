package cmdruns

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/storetest"
)

func TestSettleEndsARunFromWhatItsWindowSays(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	cases := []struct {
		name    string
		pane    *term.PaneRun // nil: the window is gone
		state   string
		exit    int
		seconds int64
	}{
		{"running", &term.PaneRun{}, "running", 0, -1},
		{"done exit 0", &term.PaneRun{Dead: true, Status: 0, DeadTime: 1103}, "done", 0, 3},
		{"failed exit 1", &term.PaneRun{Dead: true, Status: 1, DeadTime: 1103}, "failed", 1, 3},
		{"window gone", nil, "stopped", 0, -1},
		{"another pane under the same id", &term.PaneRun{Tag: "9:9@5"}, "stopped", 0, -1},
	}
	for i, c := range cases {
		n := int64(i)
		b := Block{Message: 7, N: n}
		if _, err := Start(q, b, "%5", "", "", 1100); err != nil {
			t.Fatal(err)
		}
		panes := map[string]term.PaneRun{}
		if c.pane != nil {
			p := *c.pane
			if p.Tag == "" {
				p.Tag = Run{Block: b.String(), Started: 1100}.Tag()
			}
			panes["%5"] = p
		}
		if err := Settle(q, answer(panes), 2000, nil); err != nil {
			t.Fatal(err)
		}
		runs, err := OfBlocks(q, Block{Message: 7})
		if err != nil {
			t.Fatal(err)
		}
		got := runs[len(runs)-1]
		for _, r := range runs { // the latest by name is not always the latest start: find this block
			if r.Block == b.String() {
				got = r
			}
		}
		if got.State != c.state || got.Seconds() != c.seconds || (got.Exit != nil && *got.Exit != c.exit) || (c.seconds >= 0) != (got.Exit != nil) {
			t.Fatalf("%s: %+v", c.name, got)
		}
		if _, err := q.Exec("DELETE FROM meta WHERE name LIKE 'run:%'"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestACommandThatCannotBeAskedAboutKeepsItsRunAndARerunReplacesIt(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	b := Block{Message: 3, N: 0}
	Start(q, b, "%1", "", "", 100)
	if err := Settle(q, answer(nil), 500, nil); err != nil { // tmux could not answer: nothing ended
		t.Fatal(err)
	}
	if runs, _ := OfBlocks(q, Block{Message: 3}); len(runs) != 1 || runs[0].State != "running" {
		t.Fatalf("%+v", runs)
	}
	Start(q, b, "%2", "", "", 600)
	Start(q, Block{Message: 3, N: 1}, "%3", "", "", 550)
	runs, _ := OfBlocks(q, Block{Message: 3})
	if len(runs) != 2 || runs[0].Block != "3:1" || runs[1].Terminal != "%2" {
		t.Fatalf("a rerun is the block's last run, oldest start first: %+v", runs)
	}
	if _, ok := ParseBlock("3:x"); ok {
		t.Fatal("a block is two numbers")
	}
	if got, _ := OfBlocks(q, Block{Message: 4}); len(got) != 0 {
		t.Fatalf("another message has none: %+v", got)
	}
}

func TestAnEndedRunIsDroppedAfterThirtyDays(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	Start(q, Block{Message: 5, N: 0}, "%1", "", "", 1000)
	Start(q, Block{Message: 5, N: 1}, "%2", "", "", 1000)
	Settle(q, answer(map[string]term.PaneRun{"%1": {Tag: "5:0@1000", Dead: true, DeadTime: 1005}, "%2": {Tag: "5:1@1000"}}), 1010, nil)
	Settle(q, answer(map[string]term.PaneRun{"%2": {Tag: "5:1@1000"}}), 1005+keep, nil)
	if runs, _ := OfBlocks(q, Block{Message: 5}); len(runs) != 2 {
		t.Fatalf("a run that ended just now stays: %+v", runs)
	}
	Settle(q, answer(map[string]term.PaneRun{"%2": {Tag: "5:1@1000"}}), 1006+keep, nil)
	runs, _ := OfBlocks(q, Block{Message: 5})
	if len(runs) != 1 || runs[0].Block != "5:1" {
		t.Fatalf("the ended one is gone, the running one stays: %+v", runs)
	}
}

func TestADeadWindowWithNoEndTimeEndsNow(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	Start(q, Block{Message: 2, N: 0}, "%1", "", "", 1000)
	Settle(q, answer(map[string]term.PaneRun{"%1": {Tag: "2:0@1000", Dead: true, Status: 2}}), 1007, nil)
	if runs, _ := OfBlocks(q, Block{Message: 2}); len(runs) != 1 || runs[0].Ended != 1007 || runs[0].Seconds() != 7 || runs[0].State != "failed" {
		t.Fatalf("%+v", runs)
	}
}

func TestARowThatIsNotItsOwnBlockIsNotARun(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	q.Exec(`INSERT INTO meta(name, value, updated) VALUES('run:4:0', '{"block":"4:9","terminal":"%1","started":1,"state":"running"}', 1)`)
	if runs, _ := OfBlocks(q, Block{Message: 4}); len(runs) != 0 {
		t.Fatalf("%+v", runs)
	}
}

// "r<item id>:<n>" is a reply item's block, kept under run:r<id>:<n>; its runs and a message's with the same id never mix.
func TestAReplyItemsBlockIsKeptApartFromAMessagesOfTheSameID(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	b, ok := ParseBlock("r7:2")
	if !ok || b.Owner != ByReply || b.Message != 7 || b.N != 2 || b.String() != "r7:2" {
		t.Fatalf("%+v %v", b, ok)
	}
	for _, bad := range []string{"r:1", "rr7:1", "x7:1", "r7", "rp7:0"} {
		if _, ok := ParseBlock(bad); ok {
			t.Errorf("%q is no block", bad)
		}
	}
	if p, ok := ParseBlock("p9:0"); !ok || p != ProposalBlock(9) || p.String() != "p9:0" {
		t.Fatalf("a proposal's block: %+v", p)
	}
	if m, _ := ParseBlock("7:2"); m.Owner != ByMessage || m.String() != "7:2" {
		t.Fatalf("a message's block: %+v", m)
	}
	if _, err := Start(q, b, "%1", "", "", 100); err != nil {
		t.Fatal(err)
	}
	if _, err := Start(q, Block{Message: 7, N: 2}, "%2", "", "", 200); err != nil {
		t.Fatal(err)
	}
	var key string
	q.QueryRow("SELECT name FROM meta WHERE name LIKE 'run:r%'").Scan(&key)
	if key != "run:r7:2" {
		t.Fatalf("kept as %q", key)
	}
	replies, err := OfReply(q, 7)
	if err != nil || len(replies) != 1 || replies[0].Terminal != "%1" {
		t.Fatalf("the reply's runs: %+v %v", replies, err)
	}
	msgs, err := OfBlocks(q, Block{Message: 7})
	if err != nil || len(msgs) != 1 || msgs[0].Terminal != "%2" {
		t.Fatalf("the message's runs: %+v %v", msgs, err)
	}
	// Block 0 sorts first by name but started later: the runs go by start.
	if _, err := Start(q, Block{Message: 7, N: 0, Owner: ByReply}, "%3", "", "", 300); err != nil {
		t.Fatal(err)
	}
	all, err := Replies(q)
	if err != nil || len(all) != 1 || len(all[7]) != 2 || all[7][0].Block != "r7:2" || all[7][1].Block != "r7:0" {
		t.Fatalf("every reply's runs, oldest start first: %+v %v", all, err)
	}
}

// A run's end and what is told of it are one write: a tell that fails leaves the run running, so the next look ends and tells it again.
func TestARunWhoseTellFailedIsStillRunningAndToldNextTime(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	r, _ := Start(q, Block{Message: 4, N: 0}, "%1", "bob", "make", 1000)
	panes := map[string]term.PaneRun{"%1": {Tag: r.Tag(), Dead: true, Status: 0, DeadTime: 1002}}
	var told []string
	tell := func(r *Run) func(db.Q) error {
		return func(tx db.Q) error {
			if _, err := tx.Exec("INSERT INTO meta(name, value, updated) VALUES('told', ?, 0)", r.State); err != nil {
				return err
			}
			if len(told) == 0 {
				told = append(told, "failed")
				return errors.New("no")
			}
			told = append(told, r.State)
			return nil
		}
	}
	if err := Settle(q, answer(panes), 1003, tell); err == nil {
		t.Fatal("the failed tell is the settle's error")
	}
	if runs, _ := OfBlocks(q, Block{Message: 4}); runs[0].State != "running" {
		t.Fatalf("a run whose tell failed ended: %+v", runs[0])
	}
	if err := Settle(q, answer(panes), 1004, tell); err != nil {
		t.Fatal(err)
	}
	var n int
	q.QueryRow("SELECT COUNT(*) FROM meta WHERE name = 'told'").Scan(&n)
	if runs, _ := OfBlocks(q, Block{Message: 4}); runs[0].State != "done" || n != 1 || len(told) != 2 {
		t.Fatalf("%+v told %v, %d rows", runs[0], told, n)
	}
	if err := Settle(q, answer(panes), 1005, tell); err != nil || len(told) != 2 {
		t.Fatalf("an ended run is told once: %v %v", err, told)
	}
}

// A block started again after Settle read its old run keeps the new run: the old one's end is not written over it, nor told.
func TestTheEndOfARunStartedAgainSinceItWasReadIsDropped(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	old, _ := Start(q, Block{Message: 4, N: 0}, "%1", "bob", "make", 1000)
	Start(q, Block{Message: 4, N: 0}, "%2", "bob", "make", 1001)
	old.State, old.Ended = "stopped", 1002
	tell := func(*Run) func(db.Q) error {
		return func(tx db.Q) error {
			_, err := tx.Exec("INSERT INTO meta(name, value, updated) VALUES('told', '', 0)")
			return err
		}
	}
	if err := end(q, old, 1002, tell); err != nil {
		t.Fatal(err)
	}
	var told int
	q.QueryRow("SELECT COUNT(*) FROM meta WHERE name = 'told'").Scan(&told)
	if runs, _ := OfBlocks(q, Block{Message: 4}); len(runs) != 1 || runs[0].State != "running" || runs[0].Terminal != "%2" || told != 0 {
		t.Fatalf("%+v told %d", runs, told)
	}
}

// A run replaced by a rerun ends stopped untold, so a settle before the new run starts has nothing to tell. The tell's read runs before the
// store's write lock is taken: a write from outside the transaction there does not wait on it.
func TestARunReplacedByARerunIsNotToldAndTheTellReadsOutsideTheLock(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	a, _ := Start(q, Block{Message: 4, N: 0}, "%1", "bob", "make", 1000)
	b, _ := Start(q, Block{Message: 4, N: 1}, "%2", "bob", "make", 1000)
	if err := Replaced(q, a, term.PaneRun{Tag: a.Tag()}, 1001, nil); err != nil {
		t.Fatal(err)
	}
	var told []string
	tell := func(r *Run) func(db.Q) error {
		if _, err := q.Exec("INSERT INTO meta(name, value, updated) VALUES('read', '', 0)"); err != nil {
			t.Errorf("the read waited on the write lock: %v", err)
		}
		return func(db.Q) error { told = append(told, r.Block); return nil }
	}
	panes := map[string]term.PaneRun{"%2": {Tag: b.Tag(), Dead: true, DeadTime: 1002}}
	if err := Settle(q, answer(panes), 1003, tell); err != nil {
		t.Fatal(err)
	}
	if runs, _ := OfBlocks(q, Block{Message: 4}); runs[0].State != "stopped" || runs[1].State != "done" || len(told) != 1 || told[0] != b.Block {
		t.Fatalf("%+v told %v", runs, told)
	}
}

// A rerun of a block whose command has already ended tells that end, as Settle would have: its result is not lost as "stopped".
func TestARunReplacedAfterItsCommandEndedIsToldItsResult(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	r, _ := Start(q, Block{Message: 4, N: 0}, "%1", "bob", "make", 1000)
	var rows []string
	tell := Telling(func(handle string, n int) []string { rows = []string{handle}; return []string{"boom"} })
	if err := Replaced(q, r, term.PaneRun{Tag: r.Tag(), Dead: true, Status: 2, DeadTime: 1002}, 1003, tell); err != nil {
		t.Fatal(err)
	}
	runs, _ := OfBlocks(q, Block{Message: 4})
	var said string
	q.QueryRow("SELECT body FROM requests WHERE target = 'bob'").Scan(&said)
	if runs[0].State != "failed" || runs[0].Exit == nil || *runs[0].Exit != 2 || len(rows) != 1 || !strings.Contains(said, "boom") {
		t.Fatalf("%+v read %v said %q", runs[0], rows, said)
	}
}

// answer is a host that answers panes.
func answer(panes map[string]term.PaneRun) func() (map[string]term.PaneRun, func(string) bool) {
	return func() (map[string]term.PaneRun, func(string) bool) { return panes, nil }
}

// A run whose row is written after Settle read the rows is not stopped, however late its window shows in the host's answer.
func TestARunStartedDuringASettleIsNotStopped(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	first := Block{Message: 3, N: 0}
	if _, err := Start(q, first, "%1", "", "", 1000); err != nil {
		t.Fatal(err)
	}
	second := Block{Message: 3, N: 1}
	host := func() (map[string]term.PaneRun, func(string) bool) {
		answer := map[string]term.PaneRun{"%1": {Tag: Run{Block: first.String(), Started: 1000}.Tag(), Dead: true, DeadTime: 1001}}
		if _, err := Start(q, second, "%2", "", "", 1001); err != nil { // its window opens after this answer, its row is written now
			t.Fatal(err)
		}
		return answer, nil
	}
	if err := Settle(q, host, 1002, nil); err != nil {
		t.Fatal(err)
	}
	runs, _ := OfBlocks(q, Block{Message: 3})
	states := map[string]string{}
	for _, r := range runs {
		states[r.Block] = r.State
	}
	if states[first.String()] != "done" || states[second.String()] != "running" {
		t.Fatalf("%v", states)
	}
}

// A run on a machine that did not answer keeps running; one whose machine answered without its window is stopped.
func TestARunOnAMachineThatDidNotAnswerKeepsRunning(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	for i, h := range []string{"box:%9", "%1"} {
		if _, err := Start(q, Block{Message: 3, N: int64(i)}, h, "", "", 100); err != nil {
			t.Fatal(err)
		}
	}
	host := func() (map[string]term.PaneRun, func(string) bool) {
		return map[string]term.PaneRun{}, func(h string) bool { return !strings.HasPrefix(h, "box:") }
	}
	if err := Settle(q, host, 500, nil); err != nil {
		t.Fatal(err)
	}
	runs, _ := OfBlocks(q, Block{Message: 3})
	if len(runs) != 2 || runs[0].Terminal != "box:%9" || runs[0].State != "running" || runs[1].State != "stopped" {
		t.Fatalf("%+v", runs)
	}
}

// A run given a secret is told and kept with its value masked: the value as kept, its base64, and a line of a multi-line value printed
// alone, in the agent's message and in the run's row.
func TestARunsSecretsAreMaskedInWhatItTellsAndKeeps(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	key := filepath.Join(t.TempDir(), "run.cluster.ASC_KEY")
	value := "-----BEGIN TEST KEY-----\nMIGTAgEAMBMGByqGSM49AgEGCCqGSM49\n-----END TEST KEY-----"
	if err := os.WriteFile(key, []byte(value+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	b64 := base64.StdEncoding.EncodeToString([]byte(value + "\n"))
	started := time.Now().Unix()
	r, _ := StartWith(q, ProposalBlock(9), "%1", "bob", "tools/upload.sh", started, map[string]string{"ASC_KEY": key})
	tail := func(string, int) []string {
		return []string{"+ echo MIGTAgEAMBMGByqGSM49AgEGCCqGSM49", "b64 " + b64, "uploaded"}
	}
	if err := Replaced(q, r, term.PaneRun{Tag: r.Tag(), Dead: true, DeadTime: started + 2}, started+3, Telling(tail)); err != nil {
		t.Fatal(err)
	}
	var said, row string
	if q.QueryRow("SELECT body FROM requests WHERE target = 'bob'").Scan(&said) != nil ||
		q.QueryRow("SELECT value FROM meta WHERE name = ?", prefix+r.Block).Scan(&row) != nil {
		t.Fatal("nothing told or kept")
	}
	for _, text := range []string{said, row} {
		if strings.Contains(text, "MIGTAgEA") || strings.Contains(text, b64) || !strings.Contains(text, "b64 [secret ASC_KEY]") ||
			!strings.Contains(text, "+ echo [secret ASC_KEY]") || !strings.Contains(text, "uploaded") {
			t.Fatalf("not masked: %q", text)
		}
	}
}

// A run proposal the person stops keeps what its window showed, masked, as its window is closed: it has no exit status to read it by, and
// its window is gone when the run is settled as stopped.
func TestAStoppedProposalRunKeepsTheOutputItHadShown(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	key := filepath.Join(t.TempDir(), "run.cluster.TOKEN")
	value := "-----BEGIN TEST KEY-----\nMIGTAgEAMBMGByqGSM49AgEGCCqGSM49\n-----END TEST KEY-----"
	if err := os.WriteFile(key, []byte(value+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	started := time.Now().Unix()
	r, _ := StartWith(q, ProposalBlock(11), "%2", "bob", "pnpm install", started, map[string]string{"TOKEN": key})
	if err := KeepOutput(q, r, []string{"Progress: 40/200", "+ echo MIGTAgEAMBMGByqGSM49AgEGCCqGSM49"}, started+5); err != nil {
		t.Fatal(err)
	}
	if err := Settle(q, answer(map[string]term.PaneRun{}), started+9, Telling(func(string, int) []string { return []string{"read after it ended"} })); err != nil {
		t.Fatal(err)
	}
	got, _, err := OfProposalRun(q, 11)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != "stopped" || got.Exit != nil || got.Output != "Progress: 40/200\n+ echo [secret TOKEN]" {
		t.Fatalf("stopped, no exit, and what its window had shown: %+v", got)
	}
}

// A run on a runner ends, for good, when that runner's device is removed: also while the host cannot answer, and whatever device
// takes the same node id after it.
func TestSettleStopsARunWhoseDeviceWasRemoved(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	if _, err := q.Exec("INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_old', 'p1', 'Mac mini', 'h1', 1)"); err != nil {
		t.Fatal(err)
	}
	old := Block{Message: 7, N: 0}
	if _, err := StartOn(q, old, "n1:%5", "", "make", 1100, nil, "dev_old"); err != nil {
		t.Fatal(err)
	}
	if err := Settle(q, answer(nil), 1200, nil); err != nil {
		t.Fatal(err)
	}
	if runs, _ := OfBlocks(q, old); runs[0].State != "running" {
		t.Fatalf("a device still paired: %v", runs)
	}
	if _, err := q.Exec("DELETE FROM devices WHERE id = 'dev_old'"); err != nil {
		t.Fatal(err)
	}
	// the same node comes back as another device, and starts a run of its own
	if _, err := q.Exec("INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_new', 'p1', 'Mac mini', 'h2', 2)"); err != nil {
		t.Fatal(err)
	}
	fresh := Block{Message: 7, N: 1}
	if _, err := StartOn(q, fresh, "n1:%5", "", "make", 1300, nil, "dev_new"); err != nil {
		t.Fatal(err)
	}
	for range 2 { // a second pass leaves what the first wrote
		if err := Settle(q, answer(nil), 1400, nil); err != nil {
			t.Fatal(err)
		}
	}
	runs, _ := OfBlocks(q, Block{Message: 7})
	for _, r := range runs {
		switch r.Block {
		case old.String():
			if r.State != "stopped" || r.Ended != 1400 || r.RemovedDevice == nil || *r.RemovedDevice != "Mac mini" {
				t.Fatalf("the removed device's run: %+v", r)
			}
		case fresh.String():
			if r.State != "running" || r.RemovedDevice != nil {
				t.Fatalf("the rejoined device's run: %+v", r)
			}
		}
	}
}
