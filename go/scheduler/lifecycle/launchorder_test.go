package lifecycle

import (
	"testing"

	"github.com/handline/handline/go/data/db"
)

type preparingTerminal struct {
	Terminal
	q   db.Q
	err error
}

func (p *preparingTerminal) Relaunch(_, _ string, started func() bool) (bool, string) {
	_, p.err = db.AddEvent(p.q, "a", "session_prepared", db.KV{K: "launch", V: "new"})
	return started(), ""
}

func TestRelaunchRecordsPreparationBeforeTyping(t *testing.T) {
	m, _, _ := newManager(t)
	before, err := db.AddEvent(m.Q, "a", "session_prepared", db.KV{K: "launch", V: "old"})
	if err != nil {
		t.Fatal(err)
	}
	terminal := &preparingTerminal{Terminal: m.Term, q: m.Q}
	m.Term = terminal
	if ok, why := m.launchInPane("a", "t1", "/wt", "launch", func() bool { return true }); !ok || terminal.err != nil {
		t.Fatalf("relaunch=%v %q err=%v", ok, why, terminal.err)
	}
	var got int64
	if err := m.Q.QueryRow("SELECT json_extract(payload,'$.prepared_before') FROM events WHERE agent='a' AND kind='launching' ORDER BY id DESC LIMIT 1").Scan(&got); err != nil || got != before {
		t.Fatalf("prepared_before=%d want=%d err=%v", got, before, err)
	}
}
