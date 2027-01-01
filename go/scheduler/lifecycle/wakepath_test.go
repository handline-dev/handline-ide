package lifecycle

import (
	"cmp"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/scheduler/tick"
)

// Each reason a closed agent's wake starts fresh is one answer of freshOrResume, in its order, and a resume is the answer with none.
func TestFreshOrResumeGivesOneReason(t *testing.T) {
	big := int64(ResumeMaxContext + 1)
	for _, c := range []struct {
		name           string
		session        string
		restartFresh   bool
		noteWait, full bool
		owed, warm     bool
		ctx            int64
		movedTo        string
		kind           string // of the noted handoff, "" for context
		tool           bool   // its tool changed since its last session
		elsewhere      bool   // its next session opens on a machine without the conversation
		endedBare      bool   // its last session ended on a runner before it did anything
		why, cause     string
	}{
		{name: "no session", why: ""},
		{name: "resume while its cache lives", session: "s", warm: true},
		{name: "cache past", session: "s", why: freshTooBig},
		{name: "restart fresh", session: "s", restartFresh: true, full: true, why: freshRestart},
		{name: "handoff owed", session: "s", noteWait: true, full: true, why: freshHandoff, cause: "context_full"},
		{name: "compact asked, note owed", session: "s", noteWait: true, kind: states.CompactAskedKind, why: freshHandoff, cause: states.CompactAskedKind},
		{name: "compact asked and full, note owed", session: "s", noteWait: true, kind: states.CompactAskedKind, full: true, why: freshHandoff, cause: "context_full"},
		{name: "context full", session: "s", full: true, owed: true, why: freshContext, cause: "context_full"},
		{name: "next task", session: "s", owed: true, ctx: big, why: freshNextTask, cause: states.FreshTaskKind},
		{name: "too big to read", session: "s", ctx: big, why: freshTooBig},
		{name: "warm keeps a big one", session: "s", warm: true, owed: true, ctx: big},
		{name: "a move carries it", session: "s", full: true, owed: true, ctx: big, movedTo: "b"},
		{name: "a move carries it past a fresh restart and a note", session: "s", restartFresh: true, noteWait: true, movedTo: "b"},
		{name: "another tool", session: "s", warm: true, tool: true, why: freshTool},
		{name: "its last session ended before it did anything", session: "s", warm: true, endedBare: true, why: freshEnded},
		{name: "another device", session: "s", warm: true, elsewhere: true, why: freshElsewhere},
		{name: "a move to another device starts fresh too", session: "s", warm: true, elsewhere: true, movedTo: "b", why: freshElsewhere},
		{name: "a note owed before another tool", session: "s", noteWait: true, tool: true, why: freshHandoff, cause: "context_full"},
	} {
		m, _, _ := newManager(t)
		m.Handoff = fakeHandoff{full: c.full, ctx: c.ctx}
		m.FreshOwed = func(db.Q, string, bool, func() bool) (bool, error) { return c.owed, nil }
		if c.tool {
			m.ToolMoved = func(string) (string, string) { return "claude", "codex" }
		}
		m.ConversationElsewhere = func(string) bool { return c.elsewhere }
		if c.endedBare {
			ok(t, db.SetMeta(m.Q, bareEndKey("a"), "1"))
		}
		closedOn(t, m, c.session, "")
		if c.noteWait {
			ok(t, db.MarkNoteWait(m.Q, "a", cmp.Or(c.kind, "context"), m.now()))
		}
		row, _ := db.GetAgentState(m.Q, "a")
		o := WakeOpts{MovedTo: c.movedTo}
		s := m.freshOrResume("a", row, o, c.restartFresh, c.warm, m.owedNote("a", row, o))
		if s.Why != c.why || s.Cause != c.cause || s.Session != c.session || (s.Why != "" && s.Warm) {
			t.Fatalf("%s: %+v", c.name, s)
		}
	}
}

// A closed agent whose tool changed starts fresh on the new tool, told from which tool it was moved, by whom, and where its last session's
// transcript is; the start after it, on the same tool, is told nothing of it.
func TestAWakeOnANewToolStartsFreshAndSaysSo(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	m.ToolMoved = func(string) (string, string) { return "claude", "codex" }
	closedOn(t, m, "sess-1", "a")
	ok(t, db.SetMeta(m.Q, db.SettingsByMeta("a"), "p1"))
	if ok, said, err := m.wake("a", WakeOpts{Force: true}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if len(tm.relaunched) != 1 || strings.Contains(tm.relaunched[0], "--resume") {
		t.Fatalf("a resume across tools: %v", tm.relaunched)
	}
	text, err := m.WakePrompt("a", freshStart, WakePromptIn{WasClosed: true, ToolNote: m.toolNote("a", "")})
	ok(t, err)
	want := "You were moved from Claude Code to Codex by <@p1>. The task record is the authority; your last session's transcript: /t/s0.jsonl."
	if !strings.HasPrefix(text, want) {
		t.Fatalf("wake prompt %q", text)
	}
	m.ToolMoved = func(string) (string, string) { return "", "" }
	if note := m.toolNote("a", "p1"); note != "" {
		t.Fatalf("a start on the same tool: %q", note)
	}
}

func TestToolMoveNoticeSaysWho(t *testing.T) {
	if got := ToolMoveNotice("Codex", "Claude Code", "p1", ""); !strings.HasPrefix(got, "You were moved from Codex to Claude Code by ") ||
		!strings.HasSuffix(got, "your last session's transcript: not found.") {
		t.Fatal(got)
	}
	if got := ToolMoveNotice("Claude Code", "Codex", "", "/x.jsonl"); got != "You were moved from Claude Code to Codex. The task record is the authority; your last session's transcript: /x.jsonl." {
		t.Fatal(got)
	}
}

// ownTaken: the agent's own account is neither walled nor paused, but it cannot run there at all; Place sends it to "b".
type ownTaken struct{ fakeLaunch }

func (ownTaken) CanChoose(_, acct string) Verdict {
	return Verdict{OK: acct != "a", Why: "is not logged in or may not start"}
}
func (ownTaken) Place(_ string, ex map[string]string, _ Asker) (string, string) {
	if _, out := ex["a"]; !out {
		return "a", ""
	}
	return "b", ""
}

// A resume whose own account cannot run it goes where Place sends it, from its handoff, and the move says why it left.
func TestAWakeWhoseOwnAccountCannotTakeItGoesWherePlaceSends(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	m.Launch = ownTaken{}
	closedOn(t, m, "sess-1", "a")
	if ok, said, err := m.wake("a", WakeOpts{Force: true}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	_, p, moved, _ := db.LastEvent(m.Q, "a", "moved_account")
	if !moved || p["from"] != "a" || p["to"] != "b" || p["reason"] != "a is not logged in or may not start." {
		t.Fatalf("%v %v", moved, p)
	}
	if len(tm.relaunched) != 1 || strings.Contains(tm.relaunched[0], "--resume") {
		t.Fatalf("a move starts from the handoff: %v", tm.relaunched)
	}
}

// With its own account able to run it the resume stays, and no move is written.
func TestAWakeWhoseOwnAccountCanTakeItStays(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "Here is your request.", true, true
	closedOn(t, m, "sess-1", "a")
	if ok, said, err := m.wake("a", WakeOpts{Force: true}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if _, p, moved, _ := db.LastEvent(m.Q, "a", "moved_account"); moved {
		t.Fatalf("moved: %v", p)
	}
}

// closedOn records agent a closed with session, on acct when given, its last activity now.
func closedOn(t *testing.T, m *Manager, session, acct string) {
	t.Helper()
	ok(t, sessionstate.Terminal(m.Q, "a", "t1", "/wt"))
	ok(t, sessiontest.Close(m.Q, "a", session))
	if acct != "" {
		ok(t, db.SetAccount(m.Q, "a", acct, "recorded"))
		_, err := db.AddEvent(m.Q, "a", "Stop")
		ok(t, err)
	}
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// A closed agent woken for a task its session did not work, which only agents gave it, starts fresh; one a person talked with resumes
// while its prompt cache serves the resume, and starts fresh once that has run out.
func TestAWakeForAnUnrelatedTaskResumesASessionAPersonTalkedWithWhileItsCacheServes(t *testing.T) {
	for _, c := range []struct {
		name          string
		talked, stale bool
		why           string
	}{
		{name: "only agents, warm", why: freshNextTask},
		{name: "a person talked, warm", talked: true},
		{name: "a person talked, run out", talked: true, stale: true, why: freshNextTask},
	} {
		m, _, _ := newManager(t)
		m.FreshOwed = tick.FreshOwed
		now := m.now()
		closedOn(t, m, "sess-1", "a")
		ok(t, run(m, "INSERT INTO p_7031.session_starts(agent, ts, cause, resumed, text, prompt) VALUES('a', ?, 'wake', 0, '', '')", now-1_000))
		if c.talked {
			ok(t, run(m, "INSERT INTO board_requests(ts, requester, target, body, kind, delivered_at) VALUES(?, ?, 'a', 'hi', 'say', ?)", now-900, actor.OwnerKey, now-900))
		}
		ok(t, run(m, "INSERT INTO tasks(title, owner, opened_by, created_at, done_evidence, done_at) VALUES('done', 'a', 'lead', 1, 'ok', ?)", now-100))
		tid, err := db.NewTask(m.Q, "next", "a", "lead", 0, db.DefaultPriority, "", 0, "")
		ok(t, err)
		rid, err := db.AddRequest(m.Q, db.NewRequest{Requester: "lead", Target: "a", Body: "do it", Kind: "task"})
		ok(t, err)
		ok(t, db.LinkRequest(m.Q, tid, rid))
		if c.stale {
			m.Now = func() int64 { return now + states.ResumeWarmS + 60 }
		}
		row, _ := db.GetAgentState(m.Q, "a")
		if s := m.freshOrResume("a", row, WakeOpts{}, noRestartFresh, notWarm, noteOwed{}); s.Why != c.why {
			t.Errorf("%s: %+v", c.name, s)
		}
	}
}

const (
	noRestartFresh = false
	notWarm        = false
	warmWake       = true
)

func run(m *Manager, query sqltext.SQL, args ...any) error {
	_, err := m.Q.Exec(string(query), args...)
	return err
}

// The fresh start a bare end owes is for one start: a start that is fresh for another reason uses it up, and the wake after resumes.
func TestTheBareEndMarkIsUsedUpByAnyStart(t *testing.T) {
	m, _, _ := newManager(t)
	m.Handoff = fakeHandoff{}
	closedOn(t, m, "s", "")
	ok(t, db.SetMeta(m.Q, bareEndKey("a"), "1"))
	row, _ := db.GetAgentState(m.Q, "a")
	m.takeFresh("a", row, start{Session: "s", Why: freshHandoff}) // fresh for a handoff, the mark's own reason not the one that won
	if m.endedBare("a") {
		t.Fatal("the mark outlived the start that was fresh for another reason")
	}
	closedOn(t, m, "s", "")
	row, _ = db.GetAgentState(m.Q, "a")
	if s := m.freshOrResume("a", row, WakeOpts{}, noRestartFresh, warmWake, noteOwed{}); s.Why != "" {
		t.Fatalf("the next wake did not resume: %+v", s)
	}
}
