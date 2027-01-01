package lifecycle

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/kit/paths"
)

type changingCapture struct {
	fakeHandoff
	end      sessionstate.End
	archived bool
}

type blockingCapture struct {
	fakeHandoff
	entered, release chan struct{}
	calls            atomic.Int32
}

type watchedHandoff struct {
	fakeHandoff
	captures int
	archived string
}

type replaceDuringFlush struct {
	fakeHandoff
	q db.Q
}

func (h *replaceDuringFlush) Flush(agent string) error {
	end, err := sessionstate.CurrentEnd(h.q, agent)
	if err != nil || end == nil {
		return err
	}
	_, err = sessionstate.ClaimEnd(h.q, *end)
	return err
}

func TestLogoutDoesNotCloseWhenEndChangesDuringFlush(t *testing.T) {
	m, _, terminal := newManager(t)
	if err := sessionstate.Terminal(m.Q, "a", "t1", "/wt"); err != nil {
		t.Fatal(err)
	}
	sessionUp(m, terminal)
	request := sessionstate.End{Agent: "a", ID: "first", Step: "ending", StepAt: m.now(), Why: "context", AskedBy: "daemon", Next: "fresh", Terminal: "t1"}
	if _, _, err := sessionstate.AskEnd(m.Q, request, sessionstate.EndAfterTurn); err != nil {
		t.Fatal(err)
	}
	m.Handoff = &replaceDuringFlush{q: m.Q}
	if ok, _, err := m.EndForLogout("a"); err != nil || ok {
		t.Fatalf("logout=%v: %v", ok, err)
	}
	if handle, err := db.Terminal(m.Q, "a"); err != nil || handle != "t1" {
		t.Fatalf("terminal=%q: %v", handle, err)
	}
}

func (h *watchedHandoff) CaptureForEnd(db.Q, string, string) (string, []string, int64, error) {
	h.captures++
	return "new record", nil, 0, nil
}

func (h *watchedHandoff) Archive(_ db.Q, _ string, text string) error {
	h.archived = text
	return nil
}

func TestLogoutAfterCaptureKeepsTheCommittedRecord(t *testing.T) {
	m, _, terminal := newManager(t)
	if err := sessionstate.Terminal(m.Q, "a", "t1", "/wt"); err != nil {
		t.Fatal(err)
	}
	sessionUp(m, terminal)
	if err := db.SetHandoff(m.Q, "a", "committed note"); err != nil {
		t.Fatal(err)
	}
	request := sessionstate.End{Agent: "a", ID: "first", Step: "ending", StepAt: m.now(), Why: "context", AskedBy: "daemon", Next: "fresh", Terminal: "t1"}
	if _, _, err := sessionstate.AskEnd(m.Q, request, sessionstate.EndAfterTurn); err != nil {
		t.Fatal(err)
	}
	handoff := &watchedHandoff{}
	m.Handoff = handoff
	if ok, said, err := m.EndForLogout("a"); err != nil || !ok {
		t.Fatalf("logout: %v %q %v", ok, said, err)
	}
	if handoff.captures != 0 || handoff.archived != "committed note" {
		t.Fatalf("captures=%d archived=%q", handoff.captures, handoff.archived)
	}
	if record, err := db.GetHandoff(m.Q, "a"); err != nil || record != "committed note" {
		t.Fatalf("record=%q: %v", record, err)
	}
}

func (h *blockingCapture) CaptureForEnd(db.Q, string, string) (string, []string, int64, error) {
	if h.calls.Add(1) == 1 {
		close(h.entered)
		<-h.release
		return "late record", nil, 0, nil
	}
	return "winner record", nil, 0, nil
}

func TestCaptureLosesToTimeoutLogoutOrStop(t *testing.T) {
	for _, winner := range []string{"timeout", "logout", "stop"} {
		t.Run(winner, func(t *testing.T) {
			m, _, tm := newManager(t)
			if err := sessionstate.Terminal(m.Q, "a", "t1", "/wt"); err != nil {
				t.Fatal(err)
			}
			sessionUp(m, tm)
			if err := db.SetCursor(m.Q, "handoff_ask:a", 12); err != nil {
				t.Fatal(err)
			}
			note := paths.HandoffNoteFile(m.Home, "a", 12)
			if err := os.MkdirAll(filepath.Dir(note), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(note, []byte("note"), 0o600); err != nil {
				t.Fatal(err)
			}
			request := sessionstate.End{Agent: "a", ID: "first", Step: "saving_note", StepAt: m.now() - 2, Deadline: m.now() - 1, Why: "context", AskedBy: "daemon", Next: "fresh", Terminal: "t1"}
			end, _, err := sessionstate.AskEnd(m.Q, request, sessionstate.EndAfterTurn)
			if err != nil {
				t.Fatal(err)
			}
			handoff := &blockingCapture{entered: make(chan struct{}), release: make(chan struct{})}
			m.Handoff = handoff
			done := make(chan *sessionstate.End, 1)
			go func() { advanced, _ := m.captureHandoffEnd(*end); done <- advanced }()
			<-handoff.entered
			switch winner {
			case "timeout":
				if _, _, err := sessionstate.ExpireHandoffEnd(m.Q, *end, m.now(), m.now()+10, HandoffStall); err != nil {
					t.Fatal(err)
				}
			case "logout":
				if ok, said, err := m.EndForLogout("a"); err != nil || !ok {
					t.Fatalf("logout: %v %q %v", ok, said, err)
				}
			case "stop":
				if ok, why := m.stopHandoffForClose("a", "p1"); !ok {
					t.Fatal(why)
				}
			}
			close(handoff.release)
			if advanced := <-done; advanced != nil {
				t.Fatalf("late capture advanced: %+v", advanced)
			}
			record, err := db.GetHandoff(m.Q, "a")
			if err != nil || record == "late record" || winner != "logout" && record != "" {
				t.Fatalf("record=%q: %v", record, err)
			}
			if ask, err := db.Cursor(m.Q, "handoff_ask:a"); err != nil || ask != 12 {
				t.Fatalf("ask=%d: %v", ask, err)
			}
			if data, err := os.ReadFile(note); err != nil || string(data) != "note" {
				t.Fatalf("note=%q: %v", data, err)
			}
		})
	}
}

func (h *changingCapture) CaptureForEnd(q db.Q, _, _ string) (string, []string, int64, error) {
	_, err := sessionstate.ClaimEnd(q, h.end)
	return "late record", nil, 0, err
}

func (h *changingCapture) Archive(db.Q, string, string) error {
	h.archived = true
	return nil
}

func TestCaptureThatLosesItsEndKeepsNoRecord(t *testing.T) {
	m, _, _ := newManager(t)
	request := sessionstate.End{Agent: "a", ID: "first", Step: "saving_note", StepAt: 10, Why: "context", AskedBy: "daemon", Next: "fresh"}
	end, _, err := sessionstate.AskEnd(m.Q, request, sessionstate.EndAfterTurn)
	if err != nil {
		t.Fatal(err)
	}
	handoff := &changingCapture{end: *end}
	m.Handoff = handoff
	mover := &Mover{M: m}
	advanced, _ := mover.captureEnd(*end)
	if advanced != nil || handoff.archived {
		t.Fatalf("advanced=%+v archived=%v", advanced, handoff.archived)
	}
	if record, err := db.GetHandoff(m.Q, "a"); err != nil || record != "" {
		t.Fatalf("record=%q: %v", record, err)
	}
}
