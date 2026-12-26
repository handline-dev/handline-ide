package watcher

import (
	"testing"

	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/reads"
)

type settledRig struct {
	*Settled
	t    *testing.T
	home string
	now  int64
	told []stream.Entry
}

func newSettledRig(t *testing.T) *settledRig {
	d, _ := rig(t)
	r := &settledRig{t: t, home: t.TempDir(), now: t0}
	r.Settled = &Settled{Reads: &reads.Env{DB: d, Home: r.home}, Now: func() int64 { return r.now }}
	return r
}

func (r *settledRig) scan(at int64) {
	r.t.Helper()
	r.now, r.told = t0+at, nil
	if err := r.Scan(nil, func(e stream.Entry) (*stream.Event, error) { r.told = append(r.told, e); return nil, nil }); err != nil {
		r.t.Fatal(err)
	}
}

// With no agent at all nothing is busy: the first look says nothing, the settle comes two minutes after it, and a level trigger.
func TestAgentsAreSettledAfterTwoMinutesStill(t *testing.T) {
	r := newSettledRig(t)
	r.scan(0)
	if since, settled := r.State(); since != t0 || settled || len(r.told) != 0 {
		t.Fatalf("%d %v %v", since, settled, r.told)
	}
	if r.Pending() {
		t.Fatal("pending before it has lasted")
	}
	r.now = t0 + SettleAfter - 1
	if _, settled := r.State(); settled || r.Pending() {
		t.Fatal("one second short")
	}
	r.now = t0 + SettleAfter
	if _, settled := r.State(); !settled || !r.Pending() {
		t.Fatal("two minutes still: settled, and a look is owed")
	}
	r.scan(SettleAfter)
	if len(r.told) != 1 || r.told[0].Type != "for_you.settled" || r.told[0].Topic != "for_you" {
		t.Fatalf("%+v", r.told)
	}
	if got := r.told[0].Data.(map[string]any); got["settled"] != true || got["settled_since"] != int64(t0) {
		t.Fatalf("%v", got)
	}
	if r.Pending() {
		t.Fatal("told")
	}
	r.scan(SettleAfter + 5)
	if len(r.told) != 0 {
		t.Fatalf("nothing changed: %+v", r.told)
	}
}
