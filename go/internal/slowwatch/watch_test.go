package slowwatch

import (
	"database/sql"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/slowspells"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
)

const start = int64(1_800_000_000)

type rig struct {
	t       *testing.T
	db      *sql.DB
	w       *Watch
	on      bool
	load    float64
	now     int64
	removed []string
	made    int
}

func newRig(t *testing.T) *rig {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	r := &rig{t: t, db: db, on: true, now: start}
	r.w = r.watch()
	return r
}

// watch is a watch over the rig's database, as a daemon that has just started has it.
func (r *rig) watch() *Watch {
	return &Watch{DB: r.db, On: func() bool { return r.on },
		Counts:  func(method, _ string) bool { return method != "inbox.queue" },
		Machine: func() (float64, int) { return r.load, 10 }, CPU: func() time.Duration { return 0 },
		Ticks: func() string { return "" },
		Programs: func() []slowspells.Program {
			return []slowspells.Program{{Name: "go", CPU: 300}, {Name: "handlined", CPU: 90}, {Name: "go", CPU: 80}, {Name: "node", CPU: 50}}
		},
		Profile: func() string { r.made++; return fmt.Sprint("profile", r.made) },
		Remove:  func(p string) { r.removed = append(r.removed, p) }}
}

// minute passes one minute whose calls of method took took each.
func (r *rig) minute(method string, took time.Duration) bool {
	r.t.Helper()
	r.now += 60
	changed, err := r.w.Minute([]rpc.TallyLine{{Method: method, Client: "web-pc", N: 2, Took: 2 * took, Max: took}}, r.now)
	if err != nil {
		r.t.Fatal(err)
	}
	return changed
}

func (r *rig) slow(n int) {
	r.t.Helper()
	for range n {
		r.minute("agents.list", 4*time.Second)
	}
}

func (r *rig) quiet(n int) {
	r.t.Helper()
	for range n {
		r.minute("agents.list", time.Second)
	}
}

func (r *rig) spells() []slowspells.Spell {
	r.t.Helper()
	all, err := slowspells.List(r.db)
	if err != nil {
		r.t.Fatal(err)
	}
	return all
}

func TestASpellOpensAtTheFifthSlowMinuteInTen(t *testing.T) {
	r := newRig(t)
	r.slow(4)
	r.quiet(2)
	if len(r.spells()) != 0 {
		t.Fatal("opened at the 4th")
	}
	r.slow(1)
	got := r.spells()
	if len(got) != 1 || got[0].Started != start+60 || got[0].Seconds != 4 || !slices.Equal(got[0].Causes, []string{slowspells.CauseHandline}) ||
		!slices.Equal(got[0].Programs, []string{"go", "node"}) || got[0].Profile != "profile1" {
		t.Fatalf("%+v", got)
	}

	r = newRig(t)
	for range 8 { // never five within ten minutes
		r.slow(1)
		r.quiet(2)
	}
	if len(r.spells()) != 0 {
		t.Fatal("slow minutes too far apart opened a spell")
	}
}

func TestAMethodThatWaitsByDesignOpensNone(t *testing.T) {
	r := newRig(t)
	for range 10 {
		r.minute("inbox.queue", time.Minute)
	}
	if len(r.spells()) != 0 {
		t.Fatal("opened")
	}
}

func TestASpellEndsAfterFifteenQuietMinutes(t *testing.T) {
	r := newRig(t)
	r.slow(5)
	r.quiet(14)
	if _, on, err := slowspells.Current(r.db); err != nil || !on {
		t.Fatal("ended early", err)
	}
	r.quiet(1)
	if _, on, err := slowspells.Current(r.db); err != nil || on {
		t.Fatal("still on", err)
	}
}

func TestARestartKeepsTheSpellAndASecondWithinSixHoursIsQuiet(t *testing.T) {
	r := newRig(t)
	r.slow(5)
	r.w = r.watch()
	r.slow(5)
	if got := r.spells(); len(got) != 1 || got[0].Ended != 0 {
		t.Fatalf("a restart opened another: %+v", got)
	}
	r.quiet(15)
	r.slow(5)
	if got := r.spells(); len(got) != 2 || !got[0].Quiet || got[1].Quiet {
		t.Fatalf("%+v", got)
	}
	r.quiet(15)
	r.now += int64(noticeGap / time.Second)
	r.slow(5)
	if got := r.spells(); got[0].Quiet {
		t.Fatal("still quiet after six hours")
	}
}

func TestTheSwitchOffRecordsNothingAndEndsASpell(t *testing.T) {
	r := newRig(t)
	r.on = false
	r.slow(8)
	if len(r.spells()) != 0 {
		t.Fatal("recorded while off")
	}
	r.on = true
	r.slow(5)
	r.on = false
	r.slow(1)
	if _, on, err := slowspells.Current(r.db); err != nil || on {
		t.Fatal("still on", err)
	}
}

func TestTheCauseIsTheLockTheBusyMachineOrBoth(t *testing.T) {
	r := newRig(t)
	r.load = 50
	r.slow(4)
	r.now += 60
	if _, err := r.w.Minute([]rpc.TallyLine{{Method: "task.get", Client: "hl", N: 1, Took: 4 * time.Second, Locked: 1}}, r.now); err != nil {
		t.Fatal(err)
	}
	if got := r.spells(); !slices.Equal(got[0].Causes, []string{slowspells.CauseLocked, slowspells.CauseBusy}) {
		t.Fatalf("%v", got[0].Causes)
	}
}

func TestTheTwentyFirstSpellDeletesTheOldestWithItsProfile(t *testing.T) {
	r := newRig(t)
	for range keep + 1 {
		r.slow(5)
		r.quiet(15)
	}
	got := r.spells()
	if len(got) != keep || got[keep-1].Profile != "profile2" || !slices.Equal(r.removed, []string{"profile1"}) {
		t.Fatalf("%d kept, removed %v", len(got), r.removed)
	}
}

func TestProgramsAreNamesAlone(t *testing.T) {
	got := parsePrograms("  0.0 idle\n 12.5 /usr/local/bin/node\n300.1 Google Chrome Helper\n 5.0 ps\n")
	if !slices.Equal(got, []slowspells.Program{{Name: "Google Chrome Helper", CPU: 300.1}, {Name: "node", CPU: 12.5}}) {
		t.Fatalf("%+v", got)
	}
	// a real process started with a secret in its arguments is named without it
	busy := exec.Command("sh", "-c", "while :; do :; done", "arg-secret")
	if err := busy.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = busy.Process.Kill(); _ = busy.Wait() }()
	for _, p := range TopPrograms() {
		if strings.Contains(p.Name, "secret") || strings.Contains(p.Name, " -c") {
			t.Fatalf("arguments kept: %q", p.Name)
		}
	}
}
