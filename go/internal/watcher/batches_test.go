package watcher

import (
	"crypto/ecdh"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/push"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/protocol/devices"
)

// batchRig is a phone that holds its notices for an hour, and a Batches on a clock the test moves; started again, it has looked at nothing.
type batchRig struct {
	*Batches
	d     *sql.DB
	store db.DeviceStore
	now   int64
	off   bool // the account server does not answer: what is put is not sent
	put   []push.Note
	home  string
}

func newBatchRig(t *testing.T, n devices.Notices) *batchRig {
	t.Helper()
	d, _ := rig(t)
	r := &batchRig{d: d, store: db.DeviceStore{DB: d}, now: t0, home: t.TempDir()}
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	dev := devices.Device{ID: "a", Name: "phone", Person: "p1", Created: t0 - 100, EncPub: base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes())}
	if _, err := r.store.AddReplacing(dev, "hash", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := r.store.SetPush("a", devices.Push{Platform: push.APNs, Token: "token"}); err != nil {
		t.Fatal(err)
	}
	n.Replies = true
	n.TZ = "UTC"
	if ok, err := r.store.SetNotices("a", n); !ok || err != nil {
		t.Fatal(ok, err)
	}
	r.start()
	return r
}

// start is the daemon starting: a Batches that has looked at nothing yet.
func (r *batchRig) start() {
	r.Batches = &Batches{Reads: &reads.Env{DB: r.d, Home: r.home}, Devices: r.store, Owner: func() (string, error) { return "p1", nil },
		Put: r.take, Now: func() int64 { return r.now }}
}

func (r *batchRig) take(n push.Note) {
	r.put = append(r.put, n)
	if !r.off {
		if err := n.Sent(); err != nil {
			panic(err)
		}
	}
}

// ask opens a decision on person p1 at t0+s.
func (r *batchRig) ask(t *testing.T, task, s int64) {
	t.Helper()
	exec(t, r.d, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(?, 'pick', 'p1', 'boss', 1, 'boss')", task)
	exec(t, r.d, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(?, 1, 'p1', 'decide', 'boss', ?)", task, t0+s)
}

func (r *batchRig) done(t *testing.T, task, s int64) {
	t.Helper()
	exec(t, r.d, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, done_at) VALUES(?, 'built', 'w', 'p1', 1, 'p1', ?)", task, t0+s)
}

// at moves the clock to t0+s and is what a look there puts, as "<title> | <body>".
func (r *batchRig) at(t *testing.T, s int64) []string {
	t.Helper()
	r.now, r.put = t0+s, nil
	if err := r.Scan(r.d, nil); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, n := range r.put {
		if !n.Batch || n.ID != devices.BatchID || n.Person != "p1" || n.Delivery == nil || n.Data["kind"] != "requests" {
			t.Fatalf("%+v", n)
		}
		out = append(out, n.Title+" | "+n.Body)
	}
	return out
}

func (r *batchRig) toldUntil(t *testing.T) int64 {
	t.Helper()
	ds, err := r.store.List()
	if err != nil || len(ds) != 1 {
		t.Fatal(ds, err)
	}
	return ds[0].Notices.ToldUntil
}

// What a phone holds goes out at its slot as one notice of what is open and done since it was last told, not before; the time it is told
// up to moves with it, so the same things are not told twice.
func TestAHoldingPhoneIsToldWhatItHeldAtItsSlot(t *testing.T) {
	r := newBatchRig(t, devices.Notices{Level: devices.LevelEverything, Every: 60}) // t0 is 13:46:40; the slot is 14:00:00, t0+800
	r.ask(t, 1, 10)
	is(t, "before the slot", r.at(t, 20))
	if held, err := r.Held(r.device(t)); err != nil || held != 1 {
		t.Fatalf("holds %d %v", held, err)
	}
	r.ask(t, 2, 100)
	r.done(t, 3, 200)
	if got := r.at(t, 799); len(got) != 0 || r.Pending() {
		t.Fatalf("a second early: %q %v", got, r.Pending())
	}
	is(t, "at the slot", r.at(t, 800), "3 waiting | 2 Decide · 1 Done")
	if r.put[0].Badge != 2 || r.put[0].Quiet {
		t.Fatalf("%+v", r.put[0])
	}
	if got := r.toldUntil(t); got != t0+800 {
		t.Fatalf("told up to %d", got)
	}
	is(t, "told once", r.at(t, 830))
	// the next one waits for the next slot, 15:00:00, t0+4400
	r.ask(t, 4, 900)
	is(t, "after the slot", r.at(t, 1000))
	is(t, "the next slot", r.at(t, 4400), "1 waiting | 1 Decide")
}

// A daemon that was down while a slot passed tells it at its start: nothing is kept in memory but the time up to which the phone was
// told, and a batch put and not sent is put again only after the grace.
func TestAHeldBatchSurvivesARestart(t *testing.T) {
	r := newBatchRig(t, devices.Notices{Level: devices.LevelNeedsMe, Every: 60})
	r.ask(t, 1, 10)
	is(t, "before", r.at(t, 20))
	r.start() // down over the slot
	is(t, "at its start", r.at(t, 5000), "1 waiting | 1 Decide")
	is(t, "told", r.at(t, 5010))

	r.off = true
	r.ask(t, 2, 5100)
	is(t, "put", r.at(t, 8000), "1 waiting | 1 Decide")
	is(t, "not put twice while it waits to go", r.at(t, 8030))
	is(t, "put again once it was lost", r.at(t, 8000+putGrace+1), "1 waiting | 1 Decide")
}

// An item closed before its slot is not told, and done tasks count only under a level that has done; the quiet end is the time shown.
func TestAHeldItemThatClosedIsNotToldAndLevelsChoose(t *testing.T) {
	r := newBatchRig(t, devices.Notices{Level: devices.LevelNeedsMe, Every: 60})
	r.ask(t, 1, 10)
	r.done(t, 3, 20)
	exec(t, r.d, "DELETE FROM task_turns WHERE task_id = 1") // answered before the slot
	is(t, "nothing open and no done under needs me", r.at(t, 800))

	q := newBatchRig(t, devices.Notices{Level: devices.LevelEverything, QuietHours: devices.QuietHours{On: true, From: "13:00", To: "14:30"}})
	q.ask(t, 1, 10)
	is(t, "quiet", q.at(t, 20))
	if q.at(t, 20); q.due != t0+2600 { // 14:30:00
		t.Fatalf("due %d", q.due)
	}
	is(t, "when it ends", q.at(t, 2600), "1 waiting | 1 Decide")

	c := newBatchRig(t, devices.Notices{Level: devices.LevelCustom, Kinds: []string{"done"}, Every: 60})
	c.ask(t, 1, 10)
	c.done(t, 3, 20)
	is(t, "custom", c.at(t, 800), "1 waiting | 1 Done")
}

func (r *batchRig) device(t *testing.T) devices.Device {
	t.Helper()
	ds, err := r.store.List()
	if err != nil || len(ds) != 1 {
		t.Fatal(ds, err)
	}
	return ds[0]
}

// A phone that gathers its notices is told what it holds when every agent has been still for two minutes, not only at its next slot; a
// phone with no period is not touched by it.
func TestAGatheringPhoneIsToldWhenTheAgentsSettle(t *testing.T) {
	r := newBatchRig(t, devices.Notices{Level: devices.LevelEverything, Every: 60}) // the slot is t0+800
	still := int64(0)
	r.Still = func() int64 { return still }
	r.ask(t, 1, 10)
	is(t, "an agent is busy", r.at(t, 20))
	still = t0 + 30 // every agent went still at 30 s
	if !r.Pending() {
		t.Fatal("a settle is a change to look at")
	}
	is(t, "still for a minute", r.at(t, 90))
	if !r.Pending() && r.due != t0+30+SettleAfter {
		t.Fatalf("waits for %d", r.due)
	}
	is(t, "one second short", r.at(t, 30+SettleAfter-1))
	is(t, "still for two minutes", r.at(t, 30+SettleAfter), "1 waiting | 1 Decide")
	still = 0 // busy again: what opens now waits for the slot
	r.ask(t, 2, 200)
	is(t, "busy", r.at(t, 210))
	is(t, "at the slot", r.at(t, 800), "1 waiting | 1 Decide")
}

// Quiet time wins over a settle.
func TestASettleDoesNotBreakQuietHours(t *testing.T) {
	n := devices.Notices{Level: devices.LevelEverything, Every: 60, QuietHours: devices.QuietHours{On: true, From: "13:00", To: "15:00"}}
	r := newBatchRig(t, n) // t0 is 13:46, inside the quiet window that ends at 15:00 (t0+4400)
	r.Still = func() int64 { return t0 }
	r.ask(t, 1, 10)
	is(t, "settled in quiet hours", r.at(t, 400))
	is(t, "quiet ends", r.at(t, 4400), "1 waiting | 1 Decide")
}
