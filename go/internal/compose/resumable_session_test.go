package compose

import (
	"testing"

	"github.com/handline/handline/go/data/sessionstate/sessiontest"
)

func TestResumableSessionDoesNotReuseAnOlderLaunch(t *testing.T) {
	r := newStopRig(t)
	if err := sessiontest.Resume(r.p.db, r.agent, "saved"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.p.db.Exec("INSERT INTO events(ts,agent,kind,payload) VALUES(1,?,'session_prepared','{}')", r.agent); err != nil {
		t.Fatal(err)
	}
	tu := tickUsage{p: r.p, u: r.p.LC.usage, roster: r.p.LC.roster}
	if got := r.p.resumableSession(r.p.db, r.agent, tu); got != "saved" {
		t.Fatalf("legacy session = %q", got)
	}
	if _, err := r.p.db.Exec("INSERT INTO events(ts,agent,kind,payload) VALUES(2,?,'session_prepared','{\"launch\":\"new\"}')", r.agent); err != nil {
		t.Fatal(err)
	}
	if got := r.p.resumableSession(r.p.db, r.agent, tu); got != "" {
		t.Fatalf("new launch without a session = %q", got)
	}
}
