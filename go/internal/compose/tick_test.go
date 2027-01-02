package compose

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/agentctl/verdict"
	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/housekeeping"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/scheduler/keepawake"
	"github.com/handline/handline/go/scheduler/tick"
)

func TestShutdownWaitsForTheTickInHandBeforeTheDatabaseCloses(t *testing.T) {
	p, _, _, _ := wired(t)
	stop := make(chan struct{})
	tk := p.Tick(cfgOf(p), TickConfig{Stop: stop})
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	tk.Tick.Passes = []tick.NamedSweep{{Name: "slow", Run: func(dbpkg.Q, int64) error {
		once.Do(func() { close(entered) })
		<-release // a close or a wake in the middle
		return nil
	}}}
	done := tk.Start()
	<-entered
	close(stop)
	select {
	case <-done:
		t.Fatal("the loop returned while a tick was still running")
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the loop did not return after the tick finished")
	}
}

func TestShutdownWaitsForTheChatReaderBeforeReturning(t *testing.T) {
	p, _, _, _ := wired(t)
	stop := make(chan struct{})
	tk := p.Tick(cfgOf(p), TickConfig{Stop: stop})
	tk.Startup = nil
	tk.Tick.Passes = nil
	started, exiting, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	tk.chat = func(ctx context.Context) {
		close(started)
		<-ctx.Done()
		close(exiting)
		<-release
	}
	done := tk.Start()
	<-started
	close(stop)
	<-exiting
	select {
	case <-done:
		t.Fatal("the tick returned before its Chat reader ended")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the tick did not return after its Chat reader ended")
	}
}

func TestTheTickRunsItsPassesWithoutHarmingAnAgent(t *testing.T) {
	p, _, _, _ := wired(t)
	tk := p.Tick(cfgOf(p), TickConfig{})
	if len(tk.Tick.Passes) != 23 {
		t.Fatalf("passes: %d", len(tk.Tick.Passes))
	}
	var mu sync.Mutex // the plan question logs from its own goroutine
	var logs []string
	cfg := cfgOf(p)
	cfg.Log = func(format string, a ...any) { mu.Lock(); logs = append(logs, fmt.Sprintf(format, a...)); mu.Unlock() }
	tk = p.Tick(cfg, TickConfig{})
	for i := 0; i < 3; i++ {
		if _, err := tk.Tick.Run(); err != nil {
			t.Fatal(err)
		}
	}
	waitForPlanAsks(p)
	mu.Lock()
	defer mu.Unlock()
	for _, l := range logs {
		if strings.Contains(l, "timebox:") || strings.Contains(l, "schedules:") || strings.Contains(l, "notice-digest:") || strings.Contains(l, "task-queue:") || strings.Contains(l, "task-holds:") || strings.Contains(l, "subscriptions:") || strings.Contains(l, "wait-for:") || strings.Contains(l, "apply-settings:") || strings.Contains(l, "proposal-held:") {
			t.Fatalf("a pass failed: %s", l)
		}
	}
}

func TestTheLastContextIsReadPastALineLongerThanAScannerAllows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	small := `{"type":"assistant","message":{"model":"m","usage":{"input_tokens":1}}}` + "\n"
	big := `{"type":"assistant","message":{"model":"m2","usage":{"input_tokens":7,"cache_read_input_tokens":3},"content":"` + strings.Repeat("x", 2<<20) + `"}}` + "\n"
	os.WriteFile(path, []byte(small+big), 0o644)
	if used, model, ok := lastContext(path); !ok || used != 10 || model != "m2" {
		t.Fatalf("%d %q %v", used, model, ok)
	}
}

func writeTranscript(t *testing.T, lines ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "s.jsonl")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func reply(model string, tokens int) string {
	return fmt.Sprintf(`{"type":"assistant","message":{"model":%q,"usage":{"input_tokens":%d}}}`, model, tokens)
}

func TestTheNewestReplyWinsWhenToolResultsAfterItSpanSeveralChunks(t *testing.T) {
	result := `{"type":"user","message":{"content":"` + strings.Repeat("r", 3*chunkBytes) + `"}}`
	path := writeTranscript(t, reply("old", 1), reply("new", 5), result, result, "")
	if used, model, ok := lastContext(path); !ok || used != 5 || model != "new" {
		t.Fatalf("%d %q %v", used, model, ok)
	}
}

func TestTheFirstLineOfAWholeFileIsARepliesLineEvenWithoutANewline(t *testing.T) {
	if used, model, ok := lastContext(writeTranscript(t, reply("m", 4))); !ok || used != 4 || model != "m" {
		t.Fatalf("%d %q %v", used, model, ok)
	}
}

func TestASidechainReplyAfterTheMainOneIsPassedOver(t *testing.T) {
	side := `{"type":"assistant","isSidechain":true,"message":{"model":"side","usage":{"input_tokens":9}}}`
	if used, model, ok := lastContext(writeTranscript(t, reply("main", 2), side)); !ok || used != 2 || model != "main" {
		t.Fatalf("%d %q %v", used, model, ok)
	}
}

func TestAUsageLimitReplyClaudeCodeWroteItselfIsPassedOverForTheModelsLast(t *testing.T) {
	limit := `{"type":"assistant","isApiErrorMessage":true,"message":{"model":"<synthetic>","usage":{"input_tokens":0,"cache_read_input_tokens":0,"cache_creation_input_tokens":0}}}`
	if used, model, ok := lastContext(writeTranscript(t, reply("real", 285_000), limit)); !ok || used != 285_000 || model != "real" {
		t.Fatalf("%d %q %v", used, model, ok)
	}
	errorOnly := `{"type":"assistant","isApiErrorMessage":true,"message":{"model":"m","usage":{"input_tokens":0}}}`
	if used, _, ok := lastContext(writeTranscript(t, reply("real", 9), errorOnly)); !ok || used != 9 {
		t.Fatalf("an api error reply was read: %d %v", used, ok)
	}
	notice := `{"type":"assistant","message":{"model":"<synthetic>","usage":{"input_tokens":0}}}`
	if used, _, ok := lastContext(writeTranscript(t, reply("real", 8), notice)); !ok || used != 8 {
		t.Fatalf("an interrupt notice was read: %d %v", used, ok)
	}
}

func TestAnAssistantLineWithoutUsageIsNotAReading(t *testing.T) {
	bare := `{"type":"assistant","message":{"model":"bare"}}`
	if used, model, ok := lastContext(writeTranscript(t, reply("used", 3), bare)); !ok || used != 3 || model != "used" {
		t.Fatalf("%d %q %v", used, model, ok)
	}
}

func TestAUserLineWithAnAssistantRoleIsNotAReply(t *testing.T) {
	user := `{"type":"user","message":{"role":"assistant","model":"u","usage":{"input_tokens":8}}}`
	if used, model, ok := lastContext(writeTranscript(t, reply("a", 6), user)); !ok || used != 6 || model != "a" {
		t.Fatalf("%d %q %v", used, model, ok)
	}
}

func TestTheLineTheTailCutsIntoIsNotRead(t *testing.T) {
	cut := reply("cut", 1) // the tail starts right where this reply does, inside a longer line
	filler := strings.Repeat("f", tailBytes-len(cut)-1)
	if _, _, ok := lastContext(writeTranscript(t, strings.Repeat("p", chunkBytes)+cut, filler)); ok {
		t.Fatal("the fragment at the cut was read as a reply")
	}
}

// countingReader is a transcript in memory that counts the bytes read from it.
type countingReader struct {
	data []byte
	read int
}

func (c *countingReader) ReadAt(p []byte, off int64) (int, error) {
	c.read += len(p)
	return copy(p, c.data[off:]), nil
}

func TestALineOfManyChunksIsReadOnceToFindItsStartAndOnceWhole(t *testing.T) {
	long := `{"type":"user","message":{"content":"` + strings.Repeat("l", 40*chunkBytes) + `"}}`
	data := []byte(reply("before", 7) + "\n" + long)
	r := &countingReader{data: data}
	if used, model, ok := newestReply(r, int64(len(data))); !ok || used != 7 || model != "before" {
		t.Fatalf("%d %q %v", used, model, ok)
	}
	if limit := 2*len(long) + 2*chunkBytes; r.read > limit {
		t.Fatalf("read %d bytes for a %d-byte line, more than %d", r.read, len(long), limit)
	}
}

func TestAReplyOnlyFurtherBackThanTheTailIsNotRead(t *testing.T) {
	filler := strings.Repeat(`{"type":"user"}`+"\n", tailBytes/16+chunkBytes)
	if _, _, ok := lastContext(writeTranscript(t, reply("far", 1), filler)); ok {
		t.Fatal("a reply before the tail was read")
	}
}

func TestAReplyLongerThanTheTailIsNotReadFromTheFileStart(t *testing.T) {
	huge := `{"type":"assistant","message":{"model":"huge","usage":{"input_tokens":2},"content":"` + strings.Repeat("h", tailBytes) + `"}}`
	if _, _, ok := lastContext(writeTranscript(t, huge, `{"type":"user"}`)); ok {
		t.Fatal("a line that starts before the tail was read")
	}
}

func TestTheLoopEndsForARestartWhenDevModeFindsAChangedExecutableThatStarts(t *testing.T) {
	p, _, _, _ := wired(t)
	exe := filepath.Join(t.TempDir(), "handlined")
	os.WriteFile(exe, []byte("old"), 0o755)
	var clock atomic.Int64 // the usage read beside the loop reads it too
	clock.Store(1_800_000_000)
	cfg := cfgOf(p)
	cfg.Now = func() time.Time { return time.Unix(clock.Load(), 0) }
	tk := p.Tick(cfg, TickConfig{Stop: make(chan struct{})})
	tk.dev.Exe, tk.dev.Check = exe, func(string) error { return nil }
	tk.dev.Baseline()
	tk.Loop.Sleep = func(time.Duration) bool { clock.Add(31); return true }
	os.WriteFile(paths.ConfigFile(p.home), []byte("dev_mode: true\n"), 0o644)
	os.WriteFile(exe, []byte("a new build"), 0o755) // another size: a changed executable
	select {
	case <-tk.Start():
	case <-time.After(20 * time.Second):
		t.Fatal("the loop never ended")
	}
	if !tk.Restarting() {
		t.Fatal("it ended without asking to restart")
	}
}

func TestTheTickRelinksAccountsToSharedItemsAddedAfterTheyWereRegistered(t *testing.T) {
	p, _, _, _ := wired(t)
	cdir, _ := team.AccountConfigDir(p.home, teamtest.Account(t, p.home, "a1"))
	os.MkdirAll(filepath.Join(p.home, "shared", ".claude"), 0o755)
	os.WriteFile(filepath.Join(p.home, "shared", ".claude", "CLAUDE.md"), []byte("x"), 0o644)
	tk := p.Tick(cfgOf(p), TickConfig{})
	got, err := tk.Tick.Sweeps.RelinkAccounts()
	if err != nil || len(got["a1"]) == 0 {
		t.Fatalf("%v %v", got, err)
	}
	if _, err := os.Lstat(filepath.Join(cdir, "CLAUDE.md")); err != nil {
		t.Fatal("not linked")
	}
}

func TestTheLoopRunsTheDescriptorCheckAndLogRotationAfterEachTick(t *testing.T) {
	p, _, _, _ := wired(t)
	var mu sync.Mutex
	var logged []string
	cfg := cfgOf(p)
	cfg.Log = func(f string, a ...any) { mu.Lock(); logged = append(logged, fmt.Sprintf(f, a...)); mu.Unlock() }
	log := filepath.Join(p.home, "logs", "daemon.err.log")
	os.MkdirAll(filepath.Dir(log), 0o755)
	os.WriteFile(log, make([]byte, 11<<20), 0o644)
	tk := p.Tick(cfg, TickConfig{Stop: make(chan struct{})})
	tk.Loop.MaxTicks = 1
	<-tk.Start()
	if st, _ := os.Stat(log); st.Size() != 0 {
		t.Fatal("the log over its limit was not rotated")
	}
	mu.Lock()
	defer mu.Unlock()
	if !strings.Contains(strings.Join(logged, "\n"), "fds: ") {
		t.Fatalf("no descriptor count: %q", logged)
	}
}

// passRuns reports whether the named pass reaches the db: on a closed one it errors or panics, and .
func passRuns(t *testing.T, name string) (ran bool) {
	p, _, _, _ := wired(t)
	tk := p.Tick(cfgOf(p), TickConfig{})
	p.db.Close()
	for _, s := range tk.Tick.Passes {
		if s.Name == name {
			defer func() {
				if recover() != nil {
					ran = true
				}
			}()
			return s.Run(p.db, time.Now().Unix()) != nil
		}
	}
	t.Fatalf("no pass %s", name)
	return
}

func TestEveryPassTheTickMakesReachesTheDatabase(t *testing.T) {
	for _, name := range []string{"task-queue", "task-holds", "subscriptions", "notice-digest", "wait-for"} {
		if !passRuns(t, name) {
			t.Errorf("%s did not run", name)
		}
	}
}

func TestTheSubscriptionsPassRuns(t *testing.T) {
	p, _, _, _ := wired(t)
	t.Setenv("PATH", t.TempDir()) // the plan question must not reach a real claude
	tk := p.Tick(cfgOf(p), TickConfig{})
	for _, s := range tk.Tick.Passes {
		if s.Name == "subscriptions" {
			if err := s.Run(p.db, time.Now().Unix()); err != nil {
				t.Fatal(err)
			}
		}
	}
	var n int
	p.db.QueryRow("SELECT COUNT(*) FROM cursors WHERE name LIKE 'plan_checked:%'").Scan(&n)
	if n == 0 {
		t.Fatal("the pass left no plan cursor")
	}
}

func TestTheTickRunsTheNoticeSweepAsALevelOfPersistedState(t *testing.T) {
	p, _, _, _ := wired(t)
	alice := teamtest.Key(t, p.home, "alice")
	d := p.db
	key := "stopped_told:fatal:" + alice
	tick := func() {
		t.Helper()
		if _, err := p.Tick(cfgOf(p), TickConfig{}).Tick.Run(); err != nil { // a new tick each time: nothing is remembered in memory
			t.Fatal(err)
		}
	}
	for i := 0; i < verdict.MaxTries; i++ {
		if _, _, err := sessionstate.Failed(d, alice, sessionstate.Cause{Kind: verdict.ParseStuckKind("start"), What: "boom"}); err != nil {
			t.Fatal(err)
		}
	}
	tick()
	if v, _ := dbpkg.Cursor(d, key); v != 1 {
		t.Fatalf("a FATAL agent is marked as told once the tick has run: %d", v)
	}
	var said int
	count := func() {
		d.QueryRow("SELECT COUNT(*) FROM events WHERE kind = 'notified'").Scan(&said)
	}
	count()
	before := said
	tick()
	if count(); said != before {
		t.Fatal("the same spell is told once, however many ticks follow")
	}
	if err := sessiontest.Set(d, alice, states.Idle, 0, ""); err != nil {
		t.Fatal(err)
	}
	tick()
	if v, _ := dbpkg.Cursor(d, key); v != 0 {
		t.Fatalf("the mark ends with the spell: %d", v)
	}
}

func TestTheStartRunsReconcileSettleStartWaitingInThatOrder(t *testing.T) {
	var calls []string
	ports := startPorts{
		Reconcile:    func() ([]string, error) { calls = append(calls, "reconcile"); return nil, nil },
		Settle:       func() error { calls = append(calls, "settle"); return nil },
		StartWaiting: func() []string { calls = append(calls, "start-waiting"); return nil },
	}
	runStartup(func(string) {}, ports)
	if got := strings.Join(calls, ","); got != "reconcile,settle,start-waiting" {
		t.Fatalf("%s", got)
	}
}

func TestAReconcileThatFailsEndsTheStartBeforeAnyAgentIsStarted(t *testing.T) {
	var calls, logs []string
	ports := startPorts{
		Reconcile: func() ([]string, error) {
			calls = append(calls, "reconcile")
			return []string{"x: resumed"}, fmt.Errorf("database is locked")
		},
		Settle:       func() error { calls = append(calls, "settle"); return nil },
		StartWaiting: func() []string { calls = append(calls, "start-waiting"); return nil },
	}
	runStartup(func(s string) { logs = append(logs, s) }, ports)
	if strings.Join(calls, ",") != "reconcile" {
		t.Fatalf("%v", calls)
	}
	if all := strings.Join(logs, "\n"); !strings.Contains(all, "database is locked") || !strings.Contains(all, "x: resumed") {
		t.Fatalf("%q", logs)
	}
}

func TestTheDiskWatchEntryRaisesOneCardFromTheTaskBoard(t *testing.T) {
	p, _, _, _ := wired(t)
	cfg := cfgOf(p)
	cfg.DiskFree = func(string) (int64, int64, error) { return 9 << 30, 500 << 30, nil }
	tk := p.Tick(cfg, TickConfig{Stop: make(chan struct{})})
	var watch *tick.NamedSweep
	for i, h := range tk.Loop.Housekeeping {
		if h.Name == "disk watch" {
			watch = &tk.Loop.Housekeeping[i]
		}
	}
	if watch == nil {
		t.Fatal("the loop has no disk watch")
	}
	now := time.Now().Unix()
	if err := watch.Run(p.db, now); err != nil {
		t.Fatal(err)
	}
	since, _, ok := housekeeping.DiskNeed(p.db)
	if !ok {
		t.Fatal("no disk item after a volume under the default floor")
	}
	var inbox, tasks int
	p.db.QueryRow("SELECT COUNT(*) FROM requests WHERE target = ?", actor.OwnerKey).Scan(&inbox)
	p.db.QueryRow("SELECT COUNT(*) FROM tasks WHERE owner = ?", actor.OwnerKey).Scan(&tasks)
	if inbox != 0 || tasks != 0 {
		t.Fatalf("a low volume is a founder alert, not a message (%d) or a task (%d)", inbox, tasks)
	}
	if err := watch.Run(p.db, now+601); err != nil {
		t.Fatal(err)
	}
	if again, _, _ := housekeeping.DiskNeed(p.db); again != since {
		t.Fatalf("a second check at the same level raised it again: %d, was %d", again, since)
	}
}

func TestTheNoticeSweepsRunInTheGoTick(t *testing.T) {
	p, _, _, _ := wired(t)
	alice := teamtest.Key(t, p.home, "alice")
	d := p.db
	// alice is closed, so no digest is typed to her: the stopped sweep's mark says whether the sweeps ran
	for i := 0; i < verdict.MaxTries; i++ {
		if _, _, err := sessionstate.Failed(d, alice, sessionstate.Cause{Kind: verdict.ParseStuckKind("start"), What: "gone wrong"}); err != nil {
			t.Fatal(err)
		}
	}
	tk := p.Tick(cfgOf(p), TickConfig{})
	for _, s := range tk.Tick.Passes {
		if s.Name == "notice-digest" {
			if err := s.Run(d, time.Now().Unix()); err != nil {
				t.Fatal(err)
			}
		}
	}
	marked, err := dbpkg.Cursor(d, "stopped_told:fatal:"+alice)
	if err != nil {
		t.Fatal(err)
	}
	if marked == 0 {
		t.Fatal("the notice sweep left no stopped mark")
	}
}

func TestTheStartupBringsUpWaitingWorkAndSettlesAnOldToldSayButNotAnOwedOneBeforeAnyTick(t *testing.T) {
	p, _, _, _ := wired(t)
	alice, bob := teamtest.Key(t, p.home, "alice"), teamtest.Key(t, p.home, "bob")
	d := p.db
	say, err := dbpkg.AddRequest(d, dbpkg.NewRequest{Requester: "carol", Target: bob, Body: "old", Kind: "say"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dbpkg.MarkDelivered(d, say); err != nil { // told by the daemon before
		t.Fatal(err)
	}
	owed, err := dbpkg.AddRequest(d, dbpkg.NewRequest{Requester: "carol", Target: bob, Body: "sent just before the restart", Kind: "say"})
	if err != nil {
		t.Fatal(err)
	}
	tk := p.Tick(cfgOf(p), TickConfig{Terminals: true})
	tk.Startup()
	if row, _ := dbpkg.GetAgentState(d, alice); row == nil || row.Terminal.String == "" {
		t.Fatalf("alice has work waiting and no session: startup wakes her in a terminal without waiting for a tick: %+v", row)
	}
	if r, _ := dbpkg.GetRequest(d, say); r == nil || r.State == "queued" {
		t.Fatalf("an old told say is settled at start: %+v", r)
	}
	if r, _ := dbpkg.GetRequest(d, owed); r == nil || r.State != "queued" {
		t.Fatalf("a say not yet told is owed after a restart, not settled: %+v", r)
	}
}

func TestStartupSettlesWakesBeforeInterruptedSends(t *testing.T) {
	var order []string
	runStartup(func(string) {}, startPorts{
		Reconcile:    func() ([]string, error) { order = append(order, "reconcile"); return nil, nil },
		SettleWakes:  func() error { order = append(order, "wakes"); return nil },
		Settle:       func() error { order = append(order, "sends"); return nil },
		StartWaiting: func() []string { order = append(order, "start"); return nil },
	})
	if got := strings.Join(order, ","); got != "reconcile,wakes,sends,start" {
		t.Fatalf("startup order: %s", got)
	}
}

func TestTheTickTypesAnAgentsScheduledMessageWhenItIsDue(t *testing.T) {
	p, _, _, _ := wired(t)
	d := p.db
	teamtest.Set(t, p.home, "alice", "schedules", `[{"cron": "* * * * *", "message": "check the queue"}]`)
	alice := teamtest.Key(t, p.home, "alice")
	tk := p.Tick(cfgOf(p), TickConfig{})
	var run func(q dbpkg.Q, now int64) error
	for _, s := range tk.Tick.Passes {
		if s.Name == "schedules" {
			run = s.Run
		}
	}
	if run == nil {
		t.Fatal("the tick has no schedules pass")
	}
	t0 := time.Now().Unix()
	t0 -= t0 % 60
	if err := run(d, t0); err != nil {
		t.Fatal(err)
	}
	if err := run(d, t0+120); err != nil {
		t.Fatal(err)
	}
	var body string
	if err := d.QueryRow("SELECT body FROM requests WHERE requester = 'schedule' AND target = ?", alice).Scan(&body); err != nil || body != "[schedule * * * * *] check the queue" {
		t.Fatalf("%q %v", body, err)
	}
}

// The tick's keep-awake pass syncs the holder the status reads: with keep_awake on, Parts.KeepAwake says it holds, since when.
func TestTheKeepAwakePassHoldsTheLockTheStatusReads(t *testing.T) {
	p, _, _, _ := wired(t)
	p.awake.Start = func() (*keepawake.Lock, error) {
		return &keepawake.Lock{Release: func() {}, Alive: func() bool { return true }}, nil
	}
	if err := os.WriteFile(paths.ConfigFile(p.home), []byte("keep_awake: \"on\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tk := p.Tick(cfgOf(p), TickConfig{})
	ran := false
	for _, s := range tk.Tick.Passes {
		if s.Name == "keep-awake" {
			if err := s.Run(p.db, 1); err != nil {
				t.Fatal(err)
			}
			ran = true
		}
	}
	if held, since := p.KeepAwake(); !ran || !held || since.IsZero() {
		t.Fatalf("ran %v, held %v since %v", ran, held, since)
	}
}

func TestTheLoginWatchEntryKeepsAStalledAccount(t *testing.T) {
	p, _, _, _ := wired(t)
	at := time.Now().Unix() + 1000 // after any credential the rig has, so the stall stands
	dir := teamtest.AccountDir(t, p.home, "stalled")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "login_expired.json"), []byte(fmt.Sprintf(`{"why":"x","error":"billing_error","at":%d}`, at)), 0o644); err != nil {
		t.Fatal(err)
	}
	tk := p.Tick(cfgOf(p), TickConfig{Stop: make(chan struct{})})
	for _, h := range tk.Loop.Housekeeping {
		if h.Name == "login watch" {
			if err := h.Run(p.db, time.Now().Unix()); err != nil {
				t.Fatal(err)
			}
		}
	}
	v, _, _ := dbpkg.Meta(p.db, dbpkg.LoginNeedPrefix+"stalled")
	if n, ok := dbpkg.ReadLoginNeed(v); !ok || n.Since != at || n.Unusable != "billing_error" {
		t.Fatalf("the loop's login watch kept %q", v)
	}
}

func TestTheTickMovesAgentsOffAPausedAccount(t *testing.T) {
	p, _, _, _ := wired(t)
	if err := usage.SetAccount(p.db, "rest", map[string]any{"paused": true}); err != nil {
		t.Fatal(err)
	}
	tk := p.Tick(cfgOf(p), TickConfig{})
	if tk.Tick.Login.Paused == nil || tk.Tick.Login.Paused("rest") == "" || tk.Tick.Login.Paused("other") != "" {
		t.Fatal("the tick does not see which account is paused")
	}
}

// The tick judges an early move at the week's line the account's reading carries.
func TestTheTicksStatusCarriesTheWeekLine(t *testing.T) {
	if got := statusOf(&usage.AccountStatus{WeekLine: states.WeekWallPct}).WeekLine; got != states.WeekWallPct {
		t.Fatalf("%d", got)
	}
}
