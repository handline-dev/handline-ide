package handoff

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
)

// session starts one of the agent's sessions now, as a restart does: its start kept, its SessionStart naming a transcript with a warm
// cache (and a tool call when worked), and the wake's prompt.
func (w *world) session(agent, id string, worked bool) {
	w.t.Helper()
	w.now += 100
	if _, err := db.NoteSessionStart(w.DB, agent, "restart", false, id, "", "", "", "", ""); err != nil {
		w.t.Fatal(err)
	}
	p := w.transcript("alpha", "-p", id)
	w.event(agent, "SessionStart", fmt.Sprintf(`{"session_id":%q,"transcript_path":%q}`, id, p))
	w.event(agent, "UserPromptSubmit", "")
	w.now += 10
	stamp := timeFormat(w.now)
	lines := `{"type":"user","timestamp":"` + stamp + `","message":{"content":"wake"}}` + "\n"
	if worked {
		lines += `{"type":"assistant","timestamp":"` + stamp + `","message":{"content":[{"type":"tool_use","name":"Bash"}]}}` + "\n"
	}
	lines += `{"type":"assistant","timestamp":"` + stamp + `","message":{"content":[{"type":"text","text":"ok"}],"usage":{"cache_creation":{"ephemeral_1h_input_tokens":9}}}}` + "\n"
	if err := os.WriteFile(p, []byte(lines), 0o644); err != nil {
		w.t.Fatal(err)
	}
	w.status[agent] = [2]string{id, p}
	w.event(agent, "Stop", "")
}

// closeWith is one close: Hold asks if it will, the agent writes note when asked ("" writes none), and the record is kept.
func (w *world) closeWith(agent, note string) (asked bool, record string) {
	w.t.Helper()
	before := len(w.telling.typed)
	w.hold(agent)
	asked = len(w.telling.typed) > before
	if asked && note != "" {
		w.writeNote(agent, note)
		w.event(agent, "UserPromptSubmit", "")
	}
	if _, err := w.Record(agent, ""); err != nil {
		w.t.Fatal(err)
	}
	record, err := db.GetHandoff(w.DB, agent)
	if err != nil {
		w.t.Fatal(err)
	}
	return asked, record
}

func TestASessionThatDidNothingIsNotAskedAndCarriesTheNoteBefore(t *testing.T) {
	w := newWorld(t)
	w.agent("a", "IDLE", "alpha", "")
	w.telling.accept = true
	w.session("a", "s1", true)
	if asked, rec := w.closeWith("a", "the before note"); !asked || NoteOf(rec) != "the before note" {
		t.Fatalf("before: asked %v, record %q", asked, rec)
	}
	w.session("a", "s2", false)
	asked, rec := w.closeWith("a", "")
	if asked {
		t.Error("a session that did nothing was asked")
	}
	if !strings.Contains(rec, "carried over 1 restart:\n  the before note") {
		t.Errorf("the record the after session gets: %q", rec)
	}
	if n := len(w.archiveFiles("a")); n != 1 {
		t.Errorf("a carried note is archived again: %d files", n)
	}
	w.session("a", "s3", false)
	if _, rec := w.closeWith("a", ""); !strings.Contains(rec, "carried over 2 restarts:\n  the before note") {
		t.Errorf("carried twice: %q", rec)
	}
}

func (w *world) idle(agent string) bool {
	w.t.Helper()
	idle, err := w.didNoWork(agent)
	if err != nil {
		w.t.Fatal(err)
	}
	return idle
}

func TestASecondPromptOrAToolCallIsWork(t *testing.T) {
	w := newWorld(t)
	w.agent("a", "IDLE", "alpha", "")
	w.session("a", "s1", true)
	if w.idle("a") {
		t.Error("a tool call")
	}
	w.session("a", "s2", false)
	if !w.idle("a") {
		t.Error("the wake alone")
	}
	w.event("a", "UserPromptSubmit", "")
	if w.idle("a") {
		t.Error("a second prompt")
	}
}

// A resume's transcript holds the conversation before its start: a tool call there is not this session's, one after it is; a compact
// goes on with the session, so its work before the compact counts.
func TestOnlyWorkSinceTheStartCountsAndACompactIsNoStart(t *testing.T) {
	w := newWorld(t)
	w.agent("a", "IDLE", "alpha", "")
	p := w.transcript("alpha", "-p", "s1")
	start := w.now
	line := func(at int64, tool bool) string {
		part := `{"type":"text","text":"ok"}`
		if tool {
			part = `{"type":"tool_use","name":"Bash"}`
		}
		return `{"type":"assistant","timestamp":"` + timeFormat(at) + `","message":{"content":[` + part + `]}}` + "\n"
	}
	write := func(lines string) {
		if err := os.WriteFile(p, []byte(lines), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w.event("a", "SessionStart", fmt.Sprintf(`{"source":"resume","transcript_path":%q}`, p))
	write(line(start-2, true) + line(start+5, false))
	if !w.idle("a") {
		t.Error("a tool call before the resume made it work")
	}
	write(line(start-2, true) + line(start+5, true))
	if w.idle("a") {
		t.Error("a tool call after the resume")
	}
	write(line(start-2, true) + line(start+5, false))
	w.now += 60
	w.event("a", "SessionStart", fmt.Sprintf(`{"source":"compact","transcript_path":%q}`, p))
	write(line(start-2, true) + line(start+5, true) + line(w.now+1, false))
	if w.idle("a") {
		t.Error("the compact hid the work before it")
	}
}

func TestTheRestartCountTakesAFreshStartInTheArchivesSecondAndNoResume(t *testing.T) {
	w := newWorld(t)
	w.agent("a", "IDLE", "alpha", "")
	w.telling.accept = true
	w.session("a", "s1", true)
	w.closeWith("a", "the before note")
	for _, resumed := range []bool{false, true} { // the launch that took the record, at once; then a resume
		if _, err := db.NoteSessionStart(w.DB, "a", "restart", resumed, "", "", "", "", "", ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, heading, err := w.carriedNote("a"); err != nil || !strings.HasSuffix(heading, "carried over 1 restart:") {
		t.Errorf("%q %v", heading, err)
	}
}

func TestTheSkipIsLoggedOncePerSession(t *testing.T) {
	w := newWorld(t)
	w.agent("a", "IDLE", "alpha", "")
	w.telling.accept = true
	w.session("a", "s1", false)
	w.hold("a")
	w.hold("a")
	if n := strings.Count(strings.Join(w.logs, "\n"), "did nothing since"); n != 1 || len(w.telling.typed) != 0 {
		t.Errorf("logged %d, typed %q", n, w.telling.typed)
	}
}

func TestANoteThatSaysNothingCarriesTheOneBefore(t *testing.T) {
	w := newWorld(t)
	w.agent("a", "IDLE", "alpha", "")
	w.telling.accept = true
	w.session("a", "s1", true)
	w.closeWith("a", "the before note")
	w.session("a", "s2", true)
	asked, rec := w.closeWith("a", "nothing")
	if !asked || !strings.Contains(rec, "carried over 1 restart:\n  the before note") || strings.Contains(rec, "nothing") {
		t.Errorf("asked %v, record %q", asked, rec)
	}
}

func TestANewNoteReplacesTheCarriedOne(t *testing.T) {
	w := newWorld(t)
	w.agent("a", "IDLE", "alpha", "")
	w.telling.accept = true
	w.session("a", "s1", true)
	w.closeWith("a", "the before note")
	w.session("a", "s2", true)
	if asked, rec := w.closeWith("a", "the middle note"); !asked || NoteOf(rec) != "the middle note" || strings.Contains(rec, "the before note") {
		t.Fatalf("asked %v, record %q", asked, rec)
	}
	w.session("a", "s3", false)
	if _, rec := w.closeWith("a", ""); !strings.Contains(rec, "carried over 1 restart:\n  the middle note") || strings.Contains(rec, "the before note") {
		t.Errorf("the newest note is the one carried, alone: %q", rec)
	}
}
