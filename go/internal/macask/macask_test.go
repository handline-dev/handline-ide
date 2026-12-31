package macask

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

const app = "/Applications/Handline.app"

func prompting(msg, service string, pid int, binary string) []byte {
	return promptingFor(app+"/Contents/MacOS/Handline", msg, service, pid, binary)
}

// promptingFor is a window macOS names for the app whose program is owner.
func promptingFor(owner, msg, service string, pid int, binary string) []byte {
	m := fmt.Sprintf("AUTHREQ_PROMPTING: msgID=%s, service=kTCCService%s, subject=Sub:{dev.handline.app}Resp:{TCCDProcess: identifier=dev.handline.app, "+
		"pid=%d, auid=501, euid=501, responsible_path=%s, binary_path=%s},", msg, service, pid, owner, binary)
	b, _ := json.Marshal(map[string]any{"eventMessage": m, "processID": 646})
	return b
}

func result(msg string, value int) []byte {
	m := fmt.Sprintf("AUTHREQ_RESULT: msgID=%s, authValue=%d, authReason=2, authVersion=1, desired_auth=0, error=(null),", msg, value)
	b, _ := json.Marshal(map[string]any{"eventMessage": m})
	return b
}

func TestALineOfTccdReadsAsAnAskOrItsAnswer(t *testing.T) {
	a, s := ParseLine(prompting("9831.7713", "SystemPolicyDesktopFolder", 52944, "/x/claude/versions/2.1.348"))
	if s != nil || a == nil || a.Msg != "9831.7713" || a.Service != "kTCCServiceSystemPolicyDesktopFolder" || a.Pid != 52944 ||
		a.Binary != "/x/claude/versions/2.1.348" || a.Owner != app+"/Contents/MacOS/Handline" || a.Ident != "dev.handline.app" {
		t.Fatalf("asked: %+v", a)
	}
	if a, s := ParseLine(result("9831.7713", 0)); a != nil || s == nil || s.Msg != "9831.7713" || s.Value != 0 {
		t.Fatalf("settled: %+v", s)
	}
	for _, l := range []string{`{"eventMessage":"AUTHREQ_CTX: msgID=1.2, service=x"}`, `not json`, `{"eventMessage":"AUTHREQ_PROMPTING: msgID=1.2,"}`} {
		if a, s := ParseLine([]byte(l)); a != nil || s != nil {
			t.Errorf("%s read as %+v %+v", l, a, s)
		}
	}
	if Name("kTCCServiceSystemPolicyDesktopFolder") != "Desktop folder" || Name("kTCCServiceScreenCapture") != "Screen Recording" ||
		Name("kTCCServiceSomethingNew") != "Something New" {
		t.Error("names")
	}
}

type fixture struct {
	w       *Watcher
	told    []Row
	now     int64
	windows int
	running bool
}

func newFixture(t *testing.T, home string) *fixture {
	t.Helper()
	f := &fixture{now: 1000, windows: 1, running: true}
	f.w = &Watcher{
		Home:    home,
		AgentOf: func(pid int) string { return map[int]string{10: "a1", 11: "a1"}[pid] },
		Command: func(agent string, pid int) (string, string) { return "find / -name x", "call" },
		Running: func(string, int, string) bool { return f.running },
		OwnApp:  app,
		Windows: func() (int, error) { return f.windows, nil },
		Tell:    func(r Row) error { f.told = append(f.told, r); return nil },
		Now:     func() time.Time { return time.Unix(f.now, 0) },
	}
	return f
}

func (f *fixture) last() Row { return f.told[len(f.told)-1] }

func TestTheWindowsOfOneCommandAreOneRowUntilEachIsAnswered(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.w.Line(prompting("1.1", "SystemPolicyDownloadsFolder", 10, "/bin/find"))
	f.w.Line(prompting("1.2", "SystemPolicyDesktopFolder", 10, "/bin/find"))
	f.w.Line(prompting("1.2", "SystemPolicyDesktopFolder", 10, "/bin/find")) // the same line again
	r := f.last()
	if len(f.told) != 2 || r.Ref != "1.1@1000" || r.Agent != "a1" || r.Command != "find / -name x" || len(r.Asks) != 2 ||
		r.Asks[1].Name != "Desktop folder" || r.Asks[1].State != Waiting || r.Since != 1000 {
		t.Fatalf("told %d, last %+v", len(f.told), r)
	}
	f.w.Line(result("1.2", 0))
	f.w.Line(result("9.9", 2)) // an answer to no window of ours
	if r := f.last(); len(f.told) != 3 || r.Asks[1].State != Denied || !r.Open() {
		t.Fatalf("after the answer: %+v", r)
	}
	f.w.Line(result("1.1", 2))
	if r := f.last(); r.Asks[0].State != Allowed || r.Open() {
		t.Fatalf("after the last answer: %+v", r)
	}
	f.w.Line(prompting("1.3", "SystemPolicyDocumentsFolder", 10, "/bin/find"))
	if r := f.last(); r.Ref != "1.3@1000" || len(r.Asks) != 1 {
		t.Fatalf("a window after the row closed starts another: %+v", r)
	}
}

func TestOnlyAnAgentsProgramOrOneUnderTheAppsNameMakesARow(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.w.Line(prompting("2.1", "Camera", 99, app+"/Contents/Frameworks/Handline Helper.app/Contents/MacOS/Handline Helper"))
	if len(f.told) != 0 {
		t.Fatalf("the app's own window made a row: %+v", f.told)
	}
	f.w.OwnApp = "/Applications/Other.app"
	f.w.Line(prompting("2.2", "Camera", 99, "/usr/bin/python3"))
	if len(f.told) != 0 {
		t.Fatalf("another app's window made a row: %+v", f.told)
	}
	f.w.OwnApp = app
	f.w.Line(prompting("2.3", "Camera", 99, "/usr/bin/python3"))
	if r := f.last(); len(f.told) != 1 || r.Agent != "" {
		t.Fatalf("one under the app's name with no agent: %+v", f.told)
	}
	helper := "/var/h/agent-start/Handline Agent.app"
	f.w.Line(promptingFor(helper+"/Contents/MacOS/agent-start", "2.4", "Camera", 98, "/usr/bin/python3"))
	if len(f.told) != 1 {
		t.Fatalf("one under the agent helper's name before the watcher knows it: %+v", f.told)
	}
	f.w.Helper = helper
	f.w.Line(promptingFor(helper+"/Contents/MacOS/agent-start", "2.5", "Camera", 97, "/usr/bin/python3"))
	if r := f.last(); len(f.told) != 2 || r.Agent != "" || r.Asks[0].Msg != "2.5" {
		t.Fatalf("one under the agent helper's name with no agent: %+v", f.told)
	}
}

func TestAWindowGoneWithNoAnswerIsAnsweredAndAnEndedCommandIsTold(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.w.Line(prompting("3.1", "SystemPolicyDesktopFolder", 10, "/bin/find"))
	f.windows = 0
	f.now += windowShows - 1
	f.w.Look()
	if r := f.last(); r.Asks[0].State != Waiting {
		t.Fatalf("a window just asked is not drawn yet: %+v", r)
	}
	f.windows, f.running = 1, false
	f.w.Look()
	if r := f.last(); !r.Ended || !r.Open() {
		t.Fatalf("the command ended: %+v", r)
	}
	f.windows = 0
	f.now++
	f.w.Look()
	if r := f.last(); r.Asks[0].State != Answered || r.Asks[0].At != f.now || r.Open() {
		t.Fatalf("the window went: %+v", r)
	}
}

func TestARestartGoesOnWithTheOpenRowsAndTellsWhatWasNotTaken(t *testing.T) {
	home := t.TempDir()
	f := newFixture(t, home)
	f.w.Tell = func(Row) error { return fmt.Errorf("away") }
	f.w.Line(prompting("4.1", "ScreenCapture", 10, "/usr/sbin/screencapture"))
	g := newFixture(t, home)
	g.w.Look()
	if len(g.told) != 1 || g.last().Ref != "4.1@1000" || g.last().Asks[0].Name != "Screen Recording" {
		t.Fatalf("the row not told after the restart: %+v", g.told)
	}
	g.w.Line(result("4.1", 2))
	h := newFixture(t, home)
	h.w.Look()
	if len(h.told) != 0 {
		t.Fatalf("a closed row is told again before the command ends: %+v", h.told)
	}
	h.running = false
	h.w.Look()
	if len(h.told) != 1 {
		t.Fatalf("the closed row did not record its command ending after restart: %+v", h.told)
	}
	last := h.last()
	if !last.Ended || last.Open() {
		t.Fatalf("the closed row did not record its command ending after restart: %+v", h.told)
	}
	i := newFixture(t, home)
	i.w.Look()
	if len(i.told) != 0 || len(i.w.rows) != 0 {
		t.Fatalf("an ended and told row was kept: %+v", i.told)
	}
}
