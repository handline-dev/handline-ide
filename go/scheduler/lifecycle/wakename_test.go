package lifecycle

import (
	"errors"
	"testing"

	"github.com/handline/handline/go/data/db"
)

type toldRecorder struct {
	Delivery
	session string
}

func (r *toldRecorder) RecordWakeTold(_ db.Q, _ string, _ int64, session string) error {
	r.session = session
	return nil
}

type failingRecord struct{ HandoffPort }

func (failingRecord) Record(db.Q, string, string) ([]string, error) {
	return nil, errors.New("record failed")
}

// A name that arrives between the caller's read and the finish is still what the request was told to.
func TestFinishWakeLaunchTellsTheNameThatArrived(t *testing.T) {
	m, delivery, _ := newManager(t)
	recorder := &toldRecorder{Delivery: delivery}
	m.Delivery = recorder
	request, err := db.AddRequest(m.Q, db.NewRequest{Requester: "a1", Target: "a2", Kind: "ask", Body: "work"})
	if err != nil {
		t.Fatal(err)
	}
	if kept, err := db.KeepWakeLaunch(m.Q, db.WakeLaunch{Agent: "a2", ID: "one", Request: request, Notices: "[]"}); err != nil || !kept {
		t.Fatalf("keep wake: %v %v", kept, err)
	}
	if _, err := db.AddEvent(m.Q, "a2", db.SessionPreparedKind, db.KV{K: "wake", V: "one"}, db.KV{K: "launch", V: "prepared"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddEvent(m.Q, "a2", "SessionStart", db.KV{K: "handline_launch", V: "prepared"}, db.KV{K: "session_id", V: "s9"}); err != nil {
		t.Fatal(err)
	}
	if finished, _, err := m.finishWakeLaunch("a2", "one", "", "", ""); err != nil || !finished {
		t.Fatalf("finished=%v err=%v", finished, err)
	}
	row, err := db.GetRequest(m.Q, request)
	if err != nil || recorder.session != "s9" || row.TypedSess.Valid {
		t.Fatalf("told %q, typed into %+v, %v", recorder.session, row.TypedSess, err)
	}
}

// A Stop never waits on the handoff record of a start that has no name.
func TestStoppedSessionAsksTheLaunchAndOutlivesAFailedRecord(t *testing.T) {
	m, _, _ := newManager(t)
	m.Handoff = failingRecord{m.Handoff}
	if got := m.stoppedSession("a2", ""); got != "" {
		t.Fatalf("nameless: %q", got)
	}
	if _, err := db.AddEvent(m.Q, "a2", db.SessionPreparedKind, db.KV{K: "launch", V: "prepared"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddEvent(m.Q, "a2", "SessionStart", db.KV{K: "handline_launch", V: "prepared"}, db.KV{K: "session_id", V: "s9"}); err != nil {
		t.Fatal(err)
	}
	if got := m.stoppedSession("a2", ""); got != "s9" {
		t.Fatalf("named since: %q", got)
	}
}
