package agentview

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/handline/handline/go/agentctl/dialogs"
	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/internal/prompts"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/scheduler/procload"
)

type fakeSessions struct{ structured, alive, busy map[string]bool }

func (f fakeSessions) Structured(a string) bool { return f.structured[a] }
func (f fakeSessions) Alive(a string) bool      { return f.alive[a] }
func (f fakeSessions) Busy(a string) bool       { return f.busy[a] }

type fakeBackground struct {
	wall    map[string]string
	wallErr map[string]error
	work    map[string]bool
	owes    map[string]bool
}

func (f fakeBackground) HasBackgroundWork(_ db.Q, a string) (bool, error) { return f.work[a], nil }
func (f fakeBackground) BgOwesNothing(_ db.Q, a string) (bool, error)     { return !f.owes[a], nil }
func (fakeBackground) BgSince(db.Q, string) (int64, bool, error)          { return 0, false, nil }
func (fakeBackground) BgStale(db.Q, string, int64) (bool, error)          { return false, nil }
func (fakeBackground) BgToldAt(db.Q, string) (int64, error)               { return 0, nil }
func (f fakeBackground) WallReason(_ db.Q, a string, _ *db.AgentState) (string, error) {
	return f.wall[a], f.wallErr[a]
}

type fakeWakes struct{ would, expired map[string]bool }

func (f fakeWakes) WouldWake(row *db.AgentState) (bool, error)            { return f.would[row.Agent], nil }
func (f fakeWakes) CacheExpired(a string) (bool, error)                   { return f.expired[a], nil }
func (fakeWakes) RestartRetryNote(string, *db.AgentState) (string, error) { return "", nil }

type fakePrompts struct{ open map[string]*prompts.Block }

func (f fakePrompts) OpenBlockOf(a string) (*prompts.Block, error) { return f.open[a], nil }

type rig struct {
	env  *Env
	load func(agent string) hold.List // the gate's reasons
	wall func(agent string) *Wall     // what walls a wake that is due
	sess fakeSessions
	bg   fakeBackground
	pr   fakePrompts
	wake fakeWakes
}

func newRig(t *testing.T, structured ...string) *rig {
	t.Helper()
	d, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	r := &rig{
		sess: fakeSessions{map[string]bool{}, map[string]bool{}, map[string]bool{}},
		bg:   fakeBackground{wall: map[string]string{}, wallErr: map[string]error{}, work: map[string]bool{}, owes: map[string]bool{}},
		pr:   fakePrompts{open: map[string]*prompts.Block{}},
		wake: fakeWakes{would: map[string]bool{}},
	}
	names := []string{}
	for _, n := range structured {
		r.sess.structured[n] = true
		names = append(names, n)
	}
	r.env = &Env{Q: d, Home: t.TempDir(), Sessions: r.sess, Background: r.bg, Wakes: r.wake, Prompts: r.pr,
		Agents: func() []string { return names }, Now: func() int64 { return 5000 }}
	r.env.Holds = func(agent string, row *db.AgentState) hold.List {
		var out hold.List
		if r.load != nil {
			out = append(out, r.load(agent)...)
		}
		if r.wall != nil && row != nil {
			if w := r.wall(agent); w != nil {
				out = append(out, w.reason())
			}
		}
		blocked, err := BlockedBy(d, agent)
		if err != nil {
			t.Fatal(err)
		}
		return append(out, blocked...)
	}
	r.env.LimitWait = func(agent string, _ *db.AgentState) *LimitWait {
		if r.wall != nil {
			if w := r.wall(agent); w != nil && !w.Slot {
				return &LimitWait{Account: "a", Cause: "usage", Since: 4990, Until: w.Reset, Text: w.Text}
			}
		}
		return nil
	}
	return r
}

// Wall is what walls a wake that is due, as a test says it: a window (Reset) or a slot.
type Wall struct {
	Text  string
	Reset int64
	Slot  bool
}

func (w *Wall) reason() hold.Reason {
	if w.Slot {
		return hold.Reason{Kind: hold.SlotFull, Cause: w.Text}
	}
	return hold.Reason{Kind: hold.UsageWall, Cause: w.Text, Until: w.Reset}
}

func (r *rig) state(t *testing.T, agent, state, detail string) {
	t.Helper()
	if err := db.SetAgentState(r.env.Q, agent, state, 0, detail); err != nil {
		t.Fatal(err)
	}
}

// moving is the row the move machinery writes while it waits: queued, its park reason moving.
func (r *rig) moving(t *testing.T, agent string) {
	t.Helper()
	if err := db.SetParked(r.env.Q, agent, states.Queued, 0, string(verdict.ParkMoving), states.MovingMark+" a -> b"); err != nil {
		t.Fatal(err)
	}
}

func (r *rig) stored(t *testing.T, agent string) map[string]any {
	t.Helper()
	var raw string
	if err := r.env.Q.QueryRow("SELECT view FROM agent_view WHERE agent = ?", agent).Scan(&raw); err != nil {
		t.Fatalf("no stored view for %s: %v", agent, err)
	}
	out := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestViewOfAStructuredAgentFollowsItsSession(t *testing.T) {
	r := newRig(t, "run", "idle", "ask", "crash", "gone")
	r.state(t, "run", states.Running, "")
	r.sess.alive["run"], r.sess.busy["run"] = true, true
	r.state(t, "idle", states.Idle, "")
	r.sess.alive["idle"] = true
	r.state(t, "ask", states.Running, "")
	r.sess.alive["ask"], r.sess.busy["ask"] = true, true
	r.pr.open["ask"] = &prompts.Block{Kind: "permission", Detail: map[string]any{"tool": "Bash", "command": "rm -rf build"}}
	r.state(t, "crash", states.Stalled, "the session exited: signal: killed")
	r.state(t, "gone", states.Idle, "")

	r.env.RefreshOne("run")
	r.env.RefreshOne("idle")
	r.env.RefreshOne("ask")
	r.env.RefreshOne("crash")
	r.env.RefreshOne("gone")

	for _, c := range []struct {
		agent, state, detail string
		dialog               bool
	}{
		{"run", "running", "", false},
		{"idle", "idle", "", false},
		{"ask", "waiting", "Bash: rm -rf build", true},
		{"crash", "stalled", "the session exited: signal: killed", false},
		{"gone", "no_terminal", "", false},
	} {
		v := r.stored(t, c.agent)
		if v["state"] != c.state || v["state_detail"] != c.detail || v["has_dialog"] != c.dialog {
			t.Errorf("%s: state %v / %q, dialog %v; want %s / %q, %v", c.agent, v["state"], v["state_detail"], v["has_dialog"], c.state, c.detail, c.dialog)
		}
	}
}

func TestAnAgentThatNeedsAPersonIsWaitingWithNeedsYouAndOneThatDoesNotHasNull(t *testing.T) {
	r := newRig(t, "needy", "plain", "noline")
	for _, a := range []string{"needy", "plain", "noline"} {
		r.state(t, a, states.Idle, "")
		r.sess.alive[a] = true
	}
	r.env.NeedsYou = func(a string) *NeedsYou {
		switch a {
		case "needy":
			return &NeedsYou{Kind: "permission", Source: "hook", Title: "Waiting for your OK", Text: "Bash: ls", Since: 4000}
		case "noline":
			return &NeedsYou{Kind: "dialog", Source: "session", Title: "Waiting at a dialog for longer than forty\ncharacters", Since: 4100}
		}
		return nil
	}
	for _, a := range []string{"needy", "plain", "noline"} {
		r.env.RefreshOne(a)
	}
	v := r.stored(t, "needy")
	n, _ := v["needs_you"].(map[string]any)
	if v["state"] != "waiting" || v["has_dialog"] != true || v["state_detail"] != "Bash: ls" || n["kind"] != "permission" || n["source"] != "hook" ||
		n["text"] != "Bash: ls" || n["since"] != "1970-01-01T01:06:40Z" || n["title"] != "Waiting for your OK" {
		t.Errorf("needy: %v", v)
	}
	if n := r.stored(t, "noline")["needs_you"].(map[string]any); n["text"] != nil || n["kind"] != "dialog" ||
		utf8.RuneCountInString(n["title"].(string)) > 40 || strings.Contains(n["title"].(string), "\n") {
		t.Errorf("a need with no text says null: %v", n)
	}
	if v := r.stored(t, "plain"); v["needs_you"] != nil || v["state"] != "idle" || v["has_dialog"] != false {
		t.Errorf("plain: %v", v)
	}
}

func TestNeedsYouIsReadOnceAndNeverForAnAgentWithNoRow(t *testing.T) {
	r := newRig(t, "norow", "long")
	r.state(t, "long", states.Running, "")
	reads := 0
	r.env.NeedsYou = func(a string) *NeedsYou {
		reads++
		return &NeedsYou{Kind: "dialog", Source: "session", Text: "line one\nline two " + strings.Repeat("x", 300), Since: 4000}
	}
	r.env.RefreshOne("norow")
	if v := r.stored(t, "norow"); v["needs_you"] != nil || v["has_dialog"] != false || v["state"] != "no_terminal" || reads != 0 {
		t.Errorf("an agent with no row waits for nobody: %v (read %d times)", v, reads)
	}
	r.env.RefreshOne("long")
	n := r.stored(t, "long")["needs_you"].(map[string]any)
	if reads != 1 || strings.Contains(n["text"].(string), "\n") || !strings.HasSuffix(n["text"].(string), strings.Repeat("x", 300)) {
		t.Errorf("read %d times, one line and whole, for the card to wrap; text %q", reads, n["text"])
	}
}

func TestNeedsYouCarriesItsDetailOnOneLineClippedAndNoneWhenEmpty(t *testing.T) {
	r := newRig(t, "why", "bare")
	for _, a := range []string{"why", "bare"} {
		r.state(t, a, states.Idle, "")
		r.sess.alive[a] = true
	}
	r.env.NeedsYou = func(a string) *NeedsYou {
		n := &NeedsYou{Kind: "stuck", Source: "daemon", Title: "Stuck", Since: 4000}
		if a == "why" {
			n.Detail = "launch failed\nexit 1 " + strings.Repeat("x", 2*textCap)
		}
		return n
	}
	r.env.RefreshOne("why")
	r.env.RefreshOne("bare")
	d, _ := r.stored(t, "why")["needs_you"].(map[string]any)["detail"].(string)
	if !strings.HasPrefix(d, "launch failed") || strings.Contains(d, "\n") || utf8.RuneCountInString(d) != textCap {
		t.Errorf("detail %q (%d runes): want one line, clipped to %d", d, utf8.RuneCountInString(d), textCap)
	}
	if n := r.stored(t, "bare")["needs_you"].(map[string]any); n["detail"] != nil {
		t.Errorf("a need with no detail has none: %v", n)
	}
}

func TestALiveTurnShowsRunningWhateverTheRowSays(t *testing.T) {
	r := newRig(t, "a")
	r.state(t, "a", states.Idle, "")
	r.sess.alive["a"], r.sess.busy["a"] = true, true
	r.env.RefreshOne("a")
	if got := r.stored(t, "a")["state"]; got != "running" {
		t.Fatalf("state %v, want running", got)
	}
}

// doing is the running turn's newest tool call while the agent runs, and null once its turn has ended.
func TestDoingIsTheRunningTurnsToolCallAndNullAtRest(t *testing.T) {
	r := newRig(t, "a")
	r.env.Doing = func(string) (string, int64, bool) { return "Bash sleep 30", 4990, true }
	r.state(t, "a", states.Idle, "")
	r.sess.alive["a"], r.sess.busy["a"] = true, true
	r.env.RefreshOne("a")
	if got, _ := r.stored(t, "a")["doing"].(map[string]any); got["text"] != "Bash sleep 30" || got["at"] != "1970-01-01T01:23:10Z" {
		t.Fatalf("doing %v", r.stored(t, "a")["doing"])
	}
	r.sess.busy["a"] = false
	r.env.RefreshOne("a")
	if v := r.stored(t, "a"); v["state"] != "idle" || v["doing"] != nil {
		t.Fatalf("at rest: state %v doing %v", v["state"], v["doing"])
	}
}

// task is the task the agent holds in doing: current_task names it from delivery until after done, so a queued, blocked or ended
// one is null.
func TestTaskIsOnlyTheTaskTheAgentHoldsInDoing(t *testing.T) {
	r := newRig(t, "queued", "doing", "blocked", "ended")
	for _, sql := range []sqltext.SQL{
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, sent_at, done_evidence) VALUES" +
			"(1, 'q', 'queued', 'm', 1, NULL, NULL), (2, 'd', 'doing', 'm', 1, 1, NULL), (3, 'b', 'blocked', 'm', 1, 1, NULL)," +
			"(4, 'e', 'ended', 'm', 1, 1, 'PASS'), (5, 'other', 'm', 'm', 1, NULL, NULL)",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(3, 5, 1)",
	} {
		if _, err := r.env.Q.Exec(string(sql)); err != nil {
			t.Fatal(err)
		}
	}
	for i, a := range []string{"queued", "doing", "blocked", "ended"} {
		r.state(t, a, states.Idle, "")
		if _, err := r.env.Q.Exec("UPDATE agent_state SET current_task = ? WHERE agent = ?", i+1, a); err != nil {
			t.Fatal(err)
		}
		r.env.RefreshOne(a)
	}
	if got, _ := r.stored(t, "doing")["task"].(map[string]any); got["id"] != float64(2) || got["title"] != "d" {
		t.Errorf("doing: task %v, want T2 d", r.stored(t, "doing")["task"])
	}
	for _, a := range []string{"queued", "blocked", "ended"} {
		if got := r.stored(t, a)["task"]; got != nil {
			t.Errorf("%s: task %v, want null", a, got)
		}
	}
}

// An agent at rest is on its account only while its prompt cache lives; a running one always is.
func TestAnAgentAtRestPastItsCacheIsOnNoAccount(t *testing.T) {
	r := newRig(t, "a")
	r.env.Account = func(string) (string, error) { return "beta", nil }
	left, known := 60.0, true
	r.env.CacheLeft = func(string, float64) (float64, bool, error) { return left, known, nil }
	r.state(t, "a", states.Idle, "")
	r.sess.alive["a"] = true
	for _, c := range []struct {
		left        float64
		known, busy bool
		account     any
	}{
		{60, true, false, "beta"},
		{0, true, false, nil},
		{-60, true, false, nil},
		{0, false, false, nil},
		{-60, true, true, "beta"},
	} {
		left, known, r.sess.busy["a"] = c.left, c.known, c.busy
		r.env.RefreshOne("a")
		if got := r.stored(t, "a")["account"]; got != c.account {
			t.Errorf("cache left %v (known %v), busy %v: account %v, want %v", c.left, c.known, c.busy, got, c.account)
		}
	}
	r.sess.busy["a"] = false // the cache still cold
	r.env.PaneRuns = func(string) bool { return true }
	db.AddEventAt(r.env.Q, 4990, "a", "launching")
	r.env.RefreshOne("a")
	if v := r.stored(t, "a"); v["state"] != "starting" || v["account"] != "beta" {
		t.Fatalf("a launch is on the account it starts on: %v %v", v["state"], v["account"])
	}
}

func TestAParkedAgentWhoseTurnRunsShowsRunning(t *testing.T) {
	r := newRig(t, "a", "b")
	r.state(t, "a", states.Parked, "")
	r.state(t, "b", states.Parked, "")
	r.sess.alive["a"], r.sess.busy["a"] = true, true
	r.sess.alive["b"] = true
	r.env.RefreshOne("a")
	r.env.RefreshOne("b")
	if got := r.stored(t, "a")["state"]; got != "running" {
		t.Errorf("busy: state %v, want running", got)
	}
	if got := r.stored(t, "b")["state"]; got == "running" {
		t.Errorf("not busy: state %v, want not running", got)
	}
}

func TestAQueuedMoveIsParkedMoving(t *testing.T) {
	r := newRig(t, "a")
	r.moving(t, "a")
	r.env.RefreshOne("a")
	v := r.stored(t, "a")
	if v["state"] != "parked" || v["state_detail"] != "moving" {
		t.Fatalf("got %v / %v", v["state"], v["state_detail"])
	}
}

// Only the park reason says a row is moving: a detail that starts with the word does not.
func TestADetailThatSaysMovingIsNotAMove(t *testing.T) {
	r := newRig(t, "a")
	r.state(t, "a", states.Queued, states.MovingMark+" to b")
	r.env.RefreshOne("a")
	if v := r.stored(t, "a"); v["state_detail"] == states.MovingMark {
		t.Fatalf("got %v / %v", v["state"], v["state_detail"])
	}
}

func TestATerminalAgentKeepsItsStoredView(t *testing.T) {
	r := newRig(t, "s")
	r.state(t, "t", states.Running, "")
	r.env.Agents = func() []string { return []string{"s", "t"} }
	const kept = `{"name":"t","state":"idle","from":"python"}`
	if _, err := r.env.Q.Exec("INSERT INTO agent_view(agent, view, updated) VALUES('t', ?, 1)", kept); err != nil {
		t.Fatal(err)
	}
	r.state(t, "s", states.Idle, "")
	if err := r.env.Refresh(); err != nil {
		t.Fatal(err)
	}
	var raw string
	var updated int64
	if err := r.env.Q.QueryRow("SELECT view, updated FROM agent_view WHERE agent = 't'").Scan(&raw, &updated); err != nil {
		t.Fatal(err)
	}
	if raw != kept || updated != 1 {
		t.Fatalf("terminal agent's row changed: %s @ %d", raw, updated)
	}
	r.stored(t, "s")
}

func TestARowForAnAgentThatIsGoneGoesAndAFailingAgentKeepsItsLast(t *testing.T) {
	r := newRig(t, "a", "b")
	r.state(t, "a", states.Idle, "")
	r.state(t, "b", states.Idle, "")
	if _, err := r.env.Q.Exec("INSERT INTO agent_view(agent, view, updated) VALUES('old', '{}', 1)"); err != nil {
		t.Fatal(err)
	}
	if err := r.env.Refresh(); err != nil {
		t.Fatal(err)
	}
	before := r.stored(t, "b")
	r.bg.wallErr["b"] = errors.New("db is locked")
	r.state(t, "a", states.Running, "")
	r.state(t, "b", states.Running, "")
	var logs []string
	r.env.Log = func(s string) { logs = append(logs, s) }
	if err := r.env.Refresh(); err != nil {
		t.Fatal(err)
	}
	if got := r.stored(t, "b"); got["state"] != before["state"] {
		t.Errorf("b's view changed to %v although it could not be worked out", got["state"])
	}
	if got := r.stored(t, "a")["state"]; got != "running" {
		t.Errorf("a stayed %v behind b's failure", got)
	}
	if len(logs) != 1 {
		t.Errorf("logs %v", logs)
	}
	var n int
	if err := r.env.Q.QueryRow("SELECT count(*) FROM agent_view WHERE agent = 'old'").Scan(&n); err != nil || n != 0 {
		t.Errorf("gone agent's row kept (%d, %v)", n, err)
	}
}

func TestAHandoffShowsFromTheNoteWaitThroughTheLaunchUntilTheNewSessionBegins(t *testing.T) {
	r := newRig(t, "a")
	r.state(t, "a", states.Idle, "")
	handoff := func() any {
		t.Helper()
		r.env.RefreshOne("a")
		return r.stored(t, "a")["handoff"]
	}
	if h := handoff(); h != nil {
		t.Fatalf("no handoff, got %v", h)
	}

	if err := db.MarkNoteWait(r.env.Q, "a", "context", 4990); err != nil {
		t.Fatal(err)
	}
	if err := db.MarkNoteWait(r.env.Q, "a", "context", 4995); err != nil { // the wait keeps its start
		t.Fatal(err)
	}
	h, _ := handoff().(map[string]any)
	if h["cause"] != "context_full" || h["phase"] != "writing" || h["since"] != stamp(4990) {
		t.Fatalf("note wait: %v", h)
	}

	db.ClearNoteWait(r.env.Q, "a")
	if err := db.StartHandoff(r.env.Q, "h1", "a", "", "context", 5060); err != nil {
		t.Fatal(err)
	}
	h, _ = handoff().(map[string]any)
	if h["cause"] != "context_full" || h["phase"] != "writing" || h["since"] != stamp(5060-states.HandoffDeadlineS) {
		t.Fatalf("in flight: %v", h)
	}

	if err := db.AdvanceHandoff(r.env.Q, "h1", "released", "done", ""); err != nil {
		t.Fatal(err)
	}
	r.state(t, "a", states.Parked, "")
	h, _ = handoff().(map[string]any)
	if h["cause"] != "context_full" || h["phase"] != "starting" {
		t.Fatalf("released: %v", h)
	}
	// Parked until a time already past, as a restart parks it, with work waiting: it waits for its next session, not a clock, so the
	// agent list keeps it among the waking, not the sleeping.
	if _, err := db.AddRequest(r.env.Q, db.NewRequest{Requester: "x", Target: "a", Body: "x", Kind: "say"}); err != nil {
		t.Fatal(err)
	}
	if err := db.SetAgentState(r.env.Q, "a", states.Parked, 5000, ""); err != nil {
		t.Fatal(err)
	}
	r.env.RefreshOne("a")
	if v := r.stored(t, "a"); v["state"] != "queued" || v["state_detail"] != "" {
		t.Fatalf("a restart reads %v %q", v["state"], v["state_detail"])
	}

	// One restart is one state: the line stays until the chat can show the New session line, which needs the session's id.
	if _, err := db.NoteSessionStart(r.env.Q, "a", "context_full", false, "", "", "", "", "", ""); err != nil {
		t.Fatal(err)
	}
	if h := handoff(); h == nil {
		t.Fatal("a launch with no session id yet has no New session line, so the restart is still on")
	}
	if _, err := r.env.Q.Exec("UPDATE p_7031.session_starts SET session_id = 's2' WHERE agent = 'a'"); err != nil {
		t.Fatal(err)
	}
	if h := handoff(); h != nil {
		t.Fatalf("the new session is shown, got %v", h)
	}
}

// A restart for changed settings shows in the handoff's place with what it applies: waiting while the turn under way ends, then starting
// from the restart until the new session's start is recorded.
func TestASettingsRestartShowsWaitingForTheTurnThenStartingUntilTheNewSession(t *testing.T) {
	r := newRig(t, "a")
	handoff := func() map[string]any {
		t.Helper()
		r.env.RefreshOne("a")
		h, _ := r.stored(t, "a")["handoff"].(map[string]any)
		return h
	}
	r.state(t, "a", states.Running, "")
	if err := db.SetSettingsOwed(r.env.Q, "a", []string{"role"}, 4980, false); err != nil {
		t.Fatal(err)
	}
	if h := handoff(); h != nil {
		t.Fatalf("owed until a fresh start shows a restart: %v", h)
	}
	if err := db.SetSettingsOwed(r.env.Q, "a", []string{"model"}, 4990, true); err != nil {
		t.Fatal(err)
	}
	if err := db.SetSettingsOwed(r.env.Q, "a", []string{"model"}, 4995, true); err != nil { // the same change keeps its start
		t.Fatal(err)
	}
	h := handoff()
	if h["cause"] != "settings_applied" || h["phase"] != "waiting" || h["since"] != stamp(4990) || fmt.Sprint(h["settings"]) != "[model]" {
		t.Fatalf("owed mid-turn: %v", h)
	}
	r.state(t, "a", states.Idle, "")
	if h := handoff(); h != nil {
		t.Fatalf("owed is only waiting while a turn runs: %v", h)
	}
	if _, err := db.AddEvent(r.env.Q, "a", "restart_owed", db.KV{K: "by", V: "the daemon"}, db.KV{K: "cause", V: "settings_applied"},
		db.KV{K: "applying", V: []string{"model"}}); err != nil {
		t.Fatal(err)
	}
	h = handoff()
	if h["cause"] != "settings_applied" || h["phase"] != "starting" || fmt.Sprint(h["settings"]) != "[model]" {
		t.Fatalf("restarting: %v", h)
	}
	if _, err := db.NoteSessionStart(r.env.Q, "a", "settings_applied", true, "", "", "", "", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := r.env.Q.Exec("UPDATE p_7031.session_starts SET session_id = 's2', ts = ts + 1 WHERE agent = 'a'"); err != nil {
		t.Fatal(err)
	}
	if h := handoff(); h != nil {
		t.Fatalf("the new session is up, got %v", h)
	}
}

func TestAHandoffForAUsageWindowDoesNotShowAsStartingAndAStaleNoteWaitShowsNothing(t *testing.T) {
	r := newRig(t, "a")
	r.state(t, "a", states.Parked, "")
	db.StartHandoff(r.env.Q, "h1", "a", "", "usage", 5060)
	db.AdvanceHandoff(r.env.Q, "h1", "released", "done", "")
	r.env.RefreshOne("a")
	if h := r.stored(t, "a")["handoff"]; h != nil {
		t.Fatalf("usage: %v", h)
	}
	db.MarkNoteWait(r.env.Q, "a", "context", 5000-db.NoteWaitStaleS-1)
	r.env.RefreshOne("a")
	if h := r.stored(t, "a")["handoff"]; h != nil {
		t.Fatalf("stale: %v", h)
	}
}

func TestANoteWaitThatEndedWithItsSessionDoesNotHoldTheNextOneToItsTimeOrKind(t *testing.T) {
	r := newRig(t, "a")
	r.state(t, "a", states.Idle, "")
	db.MarkNoteWait(r.env.Q, "a", "context", 1000)
	db.MarkNoteWait(r.env.Q, "a", "usage", 4990)
	r.env.RefreshOne("a")
	h, _ := r.stored(t, "a")["handoff"].(map[string]any)
	if h["cause"] != "usage" || h["phase"] != "writing" || h["since"] != stamp(4990) {
		t.Fatalf("got %v", h)
	}
}

// An agent that answered the ask for its note is closed as idle before its handoff goes on; the mark stays for its wake.
func TestANoteWaitWhoseSessionWasClosedShowsNoHandoff(t *testing.T) {
	r := newRig(t, "a")
	r.state(t, "a", states.Idle, "")
	if err := db.MarkNoteWait(r.env.Q, "a", "context", 4990); err != nil {
		t.Fatal(err)
	}
	r.env.RefreshOne("a")
	if h, _ := r.stored(t, "a")["handoff"].(map[string]any); h["phase"] != "writing" {
		t.Fatalf("open: %v", h)
	}
	if err := db.SetClosed(r.env.Q, "a", "sess-1"); err != nil {
		t.Fatal(err)
	}
	r.env.RefreshOne("a")
	if h := r.stored(t, "a")["handoff"]; h != nil {
		t.Fatalf("closed: %v", h)
	}
	if _, owed, _ := db.CloseOwedHandoff(r.env.Q, "a", 5000, 5000); !owed {
		t.Fatal("the mark its wake starts fresh by is gone")
	}
}

// A move starts its next session, then writes its last step: an agent closed soon after it is not waking.
func TestAnAgentClosedSoonAfterItsMoveShowsNoHandoff(t *testing.T) {
	r := newRig(t, "a")
	r.state(t, "a", states.Idle, "")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.StartHandoff(r.env.Q, "h1", "a", "s1", "forced", 4950+states.HandoffDeadlineS))
	must(db.AdvanceHandoff(r.env.Q, "h1", "released", "done", ""))
	const resumed = true
	_, err := db.NoteSessionStart(r.env.Q, "a", "move", resumed, "s1", "", "", "", "", "")
	must(err)
	start := func(ts int64) any {
		t.Helper()
		_, err := r.env.Q.Exec("UPDATE p_7031.session_starts SET ts = ? WHERE agent = 'a'", ts)
		must(err)
		r.env.RefreshOne("a")
		return r.stored(t, "a")["handoff"]
	}
	_, err = r.env.Q.Exec("UPDATE handoff SET updated = 4980 WHERE id = 'h1'")
	must(err)
	must(db.SetClosed(r.env.Q, "a", "s1"))
	if h, _ := start(4940).(map[string]any); h["phase"] != "starting" {
		t.Fatalf("only the session before the move has started: %v", h)
	}
	if h := start(4960); h != nil {
		t.Fatalf("the move's session started and was closed: %v", h)
	}
	r.state(t, "a", states.Parked, "")
	if h, _ := start(4960).(map[string]any); h["phase"] != "starting" {
		t.Fatalf("the start did not take and the agent is parked for another: %v", h)
	}
}

func TestALaunchReadsStartingFromWhatIsRecordedUntilItsSessionsFirstHook(t *testing.T) {
	r := newRig(t, "new", "busy")
	r.state(t, "new", states.Idle, "")
	r.state(t, "busy", states.Running, "")
	r.sess.alive["busy"], r.sess.busy["busy"] = true, true
	pane := map[string]bool{"new": true, "busy": true} // whether claude, not the shell, is in front of the pane
	r.env.PaneRuns = func(a string) bool { return pane[a] }
	for _, a := range []string{"new", "busy"} { // hl launch kept the start just before it became claude
		_, _ = r.env.Q.Exec("INSERT INTO p_7031.session_starts(agent, ts, cause, resumed, text, prompt) VALUES(?, 4990, 'wake', 0, '', '')", a)
	}
	word := func(a string) any { r.env.RefreshOne(a); return r.stored(t, a)["state"] }
	if w := word("new"); w != "starting" {
		t.Fatalf("a launch whose session has sent nothing yet: %v", w)
	}
	if w := word("busy"); w != "running" {
		t.Fatalf("starting never hides a turn that runs: %v", w)
	}
	db.AddEventAt(r.env.Q, 4980, "new", "Stop") // the session before this launch
	if w := word("new"); w != "starting" {
		t.Fatalf("an older session's hook does not end this launch: %v", w)
	}
	pane["new"] = false
	if w := word("new"); w == "starting" {
		t.Fatal("a launch whose claude died is back at the shell, or its pane is gone: not starting, however long ago it began")
	}
	pane["new"] = true
	for _, over := range []string{"wake_failed", "SessionEnd", "UserPromptSubmit"} {
		r.env.Q.Exec("DELETE FROM events WHERE ts > 4990")
		db.AddEventAt(r.env.Q, 4995, "new", over)
		if w := word("new"); w == "starting" {
			t.Fatalf("%s after the start ends starting", over)
		}
	}
}

func TestALaunchTheDaemonBeganReadsStartingBeforeHlLaunchKeepsItsStart(t *testing.T) {
	r := newRig(t, "new")
	r.state(t, "new", states.Idle, "")
	shell := true // the launch line is typed at the pane's shell and runs there through hl's bash wrapper
	r.env.PaneRuns = func(string) bool { return !shell }
	db.AddEventAt(r.env.Q, 4980, "new", "SessionEnd") // the session before this launch
	db.AddEventAt(r.env.Q, 4990, "new", "launching")
	r.env.RefreshOne("new")
	if w := r.stored(t, "new")["state"]; w != "starting" {
		t.Fatalf("no session_starts row yet, the pane still at its shell: %v", w)
	}
	now := r.env.Now
	r.env.Now = func() int64 { return 4990 + LaunchShellGraceS }
	r.env.RefreshOne("new")
	if w := r.stored(t, "new")["state"]; w == "starting" {
		t.Fatal("a launch still at the shell after the grace died there")
	}
	shell = false
	r.env.RefreshOne("new")
	if w := r.stored(t, "new")["state"]; w != "starting" {
		t.Fatalf("a launch whose pane runs claude is starting however long it takes: %v", w)
	}
	r.env.Now = now
	db.AddEventAt(r.env.Q, 4995, "new", "SessionStart")
	r.env.RefreshOne("new")
	if w := r.stored(t, "new")["state"]; w == "starting" {
		t.Fatal("its first hook ends starting")
	}
}

func TestAnAgentsBackgroundListsItsJobsAndItsStatusNamesThem(t *testing.T) {
	r := newRig(t, "bg", "none")
	r.state(t, "bg", states.Idle, "")
	r.state(t, "none", states.Idle, "")
	r.sess.alive["bg"], r.bg.work["bg"] = true, true
	fg := true
	r.env.Jobs = func(agent string, _ int64) []Job {
		if agent != "bg" {
			return nil
		}
		return []Job{{Kind: "shell", ID: "b1", Label: "check.sh", Since: 4000}, {Kind: "subagent", Label: "review", Since: 4500, Foreground: &fg}}
	}
	if err := r.env.Refresh(); err != nil {
		t.Fatal(err)
	}
	v := r.stored(t, "bg")
	got, _ := json.Marshal(v["background"])
	if string(got) != `[{"id":"b1","kind":"shell","label":"check.sh","since":"1970-01-01T01:06:40Z"},{"foreground":true,"kind":"subagent","label":"review","since":"1970-01-01T01:15:00Z"}]` {
		t.Fatalf("background %s", got)
	}
	if s, _ := v["status"].(map[string]any); s["reason"] != "background" || s["text"] != "check.sh · review" {
		t.Fatalf("status %v", s)
	}
	if v["state"] != "idle" || v["doing"] != nil {
		t.Fatalf("owing nothing it is idle: %v %v", v["state"], v["doing"])
	}
	r.bg.owes["bg"] = true // a task it is doing: it may wait on the work to carry on
	r.env.Doing = func(string) (string, int64, bool) { return "Bash check.sh", 4000, true }
	if err := r.env.Refresh(); err != nil {
		t.Fatal(err)
	}
	if v := r.stored(t, "bg"); v["state"] != "running" || v["doing"] != nil {
		t.Fatalf("owing something it is working, with no turn to show: %v %v", v["state"], v["doing"])
	} else if s, _ := v["status"].(map[string]any); s["state"] != "running" || s["reason"] != "background" || s["text"] != "waiting for check.sh · review" {
		t.Fatalf("owed status %v", s)
	}
	r.bg.owes["bg"], r.env.Doing = false, nil
	if b, _ := json.Marshal(r.stored(t, "none")["background"]); string(b) != "[]" {
		t.Fatalf("nothing running is an empty list: %s", b)
	}
	r.state(t, "bg", states.Running, "") // mid-turn the status is the turn's, though the list still shows the jobs
	r.sess.busy["bg"] = true
	if err := r.env.Refresh(); err != nil {
		t.Fatal(err)
	}
	if s, _ := r.stored(t, "bg")["status"].(map[string]any); s["reason"] != "turn" || s["text"] != "working" {
		t.Fatalf("mid-turn status %v", s)
	}
	r.sess.alive["none"], r.bg.work["none"] = true, true // background work the view has no job for keeps the status's own words
	r.env.Jobs = func(string, int64) []Job { return nil }
	if err := r.env.Refresh(); err != nil {
		t.Fatal(err)
	}
	if s, _ := r.stored(t, "none")["status"].(map[string]any); s["reason"] != "background" || s["text"] == "" {
		t.Fatalf("status %v", s)
	}
}

// Past its turn with its own subagents running, an agent waits for them, whether its row says idle or queued and whatever it owes.
func TestAnAgentWhoseSubagentsRunPastItsTurnWaitsForThem(t *testing.T) {
	r := newRig(t, "idle", "queued")
	r.state(t, "idle", states.Idle, "")
	r.state(t, "queued", states.Queued, "")
	for _, a := range []string{"idle", "queued"} {
		r.sess.alive[a], r.bg.work[a] = true, true
	}
	r.env.Subagents = func(string, int64) string { return "its 2 subagents" }
	r.env.Jobs = func(string, int64) []Job {
		return []Job{{Kind: "subagent", Label: "review"}, {Kind: "subagent", Label: "probe"}}
	}
	if err := r.env.Refresh(); err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{"idle", "queued"} {
		v := r.stored(t, a)
		if s, _ := v["status"].(map[string]any); v["state"] != "running" || s["reason"] != "background" || s["text"] != "waiting for its 2 subagents" {
			t.Fatalf("%s: %v %v", a, v["state"], s)
		}
	}
}

func TestAnAgentsViewListsTheServersItsProcessesListenOn(t *testing.T) {
	r := newRig(t, "web", "none")
	r.state(t, "web", states.Idle, "")
	r.state(t, "none", states.Idle, "")
	r.env.Servers = func(agent string) []procload.Server {
		if agent != "web" {
			return nil
		}
		return []procload.Server{{PID: 7, Port: 5173, Addr: "127.0.0.1", Command: "node vite", Since: 4000, Page: true}}
	}
	if err := r.env.Refresh(); err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(r.stored(t, "web")["servers"])
	if string(got) != `[{"address":"127.0.0.1","command":"node vite","page":true,"pid":7,"port":5173,"since":"1970-01-01T01:06:40Z"}]` {
		t.Fatalf("servers %s", got)
	}
	if b, _ := json.Marshal(r.stored(t, "none")["servers"]); string(b) != "[]" {
		t.Fatalf("no server is an empty list: %s", b)
	}
}

func TestAServerIsShownOnceAndMarksTheJobThatRunsIt(t *testing.T) {
	r := newRig(t, "web")
	r.state(t, "web", states.Idle, "")
	r.env.Servers = func(string) []procload.Server {
		return []procload.Server{{PID: 7, Port: 5173, Addr: "127.0.0.1", Command: "node vite", Since: 4000}, {PID: 8, Port: 9000, Addr: "::1", Command: "x", Since: 4000}}
	}
	r.env.Jobs = func(string, int64) []Job {
		return []Job{{Kind: "shell", ID: "b1", Label: "npm run dev", Since: 3000}, {Kind: "shell", ID: "b2", Label: "sleep 9", Since: 3001}}
	}
	r.env.ServerJobs = func(_ string, jobs []Job, servers []procload.Server) map[int]string {
		if len(jobs) != 2 || len(servers) != 2 {
			t.Fatalf("jobs %v servers %v", jobs, servers)
		}
		return map[int]string{5173: "b1"}
	}
	if err := r.env.Refresh(); err != nil {
		t.Fatal(err)
	}
	v := r.stored(t, "web")
	servers, _ := json.Marshal(v["servers"])
	jobs, _ := json.Marshal(v["background"])
	if !strings.Contains(string(servers), `"job":"b1"`) || strings.Count(string(servers), `"job"`) != 1 {
		t.Fatalf("servers %s", servers)
	}
	if !strings.Contains(string(jobs), `"id":"b1","kind":"shell","label":"npm run dev","server":5173`) || strings.Count(string(jobs), `"server"`) != 1 {
		t.Fatalf("jobs %s", jobs)
	}
}

func TestAnAgentsViewListsItsOpenScreensAndWhetherEachIsInUse(t *testing.T) {
	r := newRig(t, "web", "none")
	r.state(t, "web", states.Idle, "")
	r.state(t, "none", states.Idle, "")
	r.env.Screens = func(agent string) []any {
		if agent != "web" {
			return []any{}
		}
		return []any{map[string]any{"source": "browser", "in_use": true}}
	}
	if err := r.env.Refresh(); err != nil {
		t.Fatal(err)
	}
	if got, _ := json.Marshal(r.stored(t, "web")["screens"]); string(got) != `[{"in_use":true,"source":"browser"}]` {
		t.Fatalf("screens %s", got)
	}
	if b, _ := json.Marshal(r.stored(t, "none")["screens"]); string(b) != "[]" {
		t.Fatalf("no screen is an empty list: %s", b)
	}
}

func TestTheLimitDialogTheDaemonHandlesIsNobodysToAnswer(t *testing.T) {
	session := &NeedsYou{Kind: "usage", Source: "session", Since: 4000, Title: "Usage limit: choose what to do"}
	daemon := &NeedsYou{Kind: "stuck", Source: "daemon", Since: 4000, Title: "Stopped answering"}
	for _, c := range []struct {
		name         string
		need         *NeedsYou
		prompt       bool
		state        string
		owned        bool
		quiet, asked bool
	}{
		{name: "a session's need, handled", need: session, state: states.Running, owned: true, quiet: true, asked: true},
		{name: "a prompt row, handled", prompt: true, state: states.Running, owned: true, quiet: true, asked: true},
		{name: "a need the daemon does not handle", need: session, state: states.Running, asked: true},
		{name: "a prompt row it does not handle", prompt: true, state: states.Running, asked: true},
		{name: "a stalled agent is out of its hands", need: session, state: states.Stalled, owned: true},
		{name: "the daemon's own card stays", need: daemon, state: states.Running, owned: true},
		{name: "the daemon's own card stays over a prompt it hides", need: daemon, prompt: true, state: states.Running, owned: true, asked: true},
		{name: "nothing raised, the screen is not read", state: states.Running, owned: true, quiet: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t, "a")
			r.sess.alive["a"] = true
			r.state(t, "a", c.state, "")
			if c.prompt {
				r.pr.open["a"] = &prompts.Block{Kind: "dialog", Title: "Stop and wait"}
			}
			r.env.NeedsYou = func(string) *NeedsYou { return c.need }
			asked := false
			r.env.LimitDialogOwned = func(string) bool { asked = true; return c.owned }
			r.env.RefreshOne("a")
			v := r.stored(t, "a")
			quiet := v["has_dialog"] == false && v["needs_you"] == nil && v["state"] != "waiting"
			if quiet != c.quiet || asked != c.asked {
				t.Fatalf("quiet %v asked %v: %v", quiet, asked, v)
			}
		})
	}
}

func TestAnOfferToSwitchKeepsTheWaitsStateAndNamesItsAccount(t *testing.T) {
	r := newRig(t, "a")
	if err := db.SetParked(r.env.Q, "a", states.Parked, 9000, string(verdict.ParkWall), "usage"); err != nil {
		t.Fatal(err)
	}
	r.env.LimitWait = func(string, *db.AgentState) *LimitWait {
		return &LimitWait{Account: "alpha", Cause: "usage", Since: 4000, Offer: &NeedsYou{Kind: dialogs.SwitchOffer, Source: "daemon", Since: 4000,
			Title: "No account has room to spare", Text: "beta", Account: "beta"}}
	}
	r.env.RefreshOne("a")
	v := r.stored(t, "a")
	n, _ := v["needs_you"].(map[string]any)
	if v["has_dialog"] != false || v["state"] == "waiting" || n["account"] != "beta" || n["kind"] != "switch_offer" {
		t.Fatalf("%v", v)
	}
	if st := v["status"].(map[string]any); st["reason"] == "you" {
		t.Fatalf("nobody must answer it: %v", st)
	}
}

func TestAnotherNeedHasNoAccountField(t *testing.T) {
	if v := needsView(&NeedsYou{Kind: "usage", Since: 1}).(map[string]any); v["account"] != nil {
		t.Fatalf("%v", v)
	}
}

func TestTheViewCarriesTheAccountSwitchWhileItIsLive(t *testing.T) {
	r := newRig(t, "a")
	r.state(t, "a", states.Running, "")
	r.env.RefreshOne("a")
	if v := r.stored(t, "a"); v["account_switch"] != nil {
		t.Fatalf("none yet: %v", v["account_switch"])
	}
	db.SetSwitch(r.env.Q, db.AccountSwitch{Agent: "a", Cause: "forced", From: "alpha", To: "beta", Phase: db.SwitchStarting, Since: 4990})
	r.env.RefreshOne("a")
	s := r.stored(t, "a")["account_switch"].(map[string]any)
	if s["cause"] != "move" || s["phase"] != "starting" || s["from"] != "alpha" || s["to"] != "beta" || s["until"] != nil || s["since"] != "1970-01-01T01:23:10Z" ||
		s["waits"] != nil {
		t.Fatalf("%v", s)
	}
	db.SetSwitch(r.env.Q, db.AccountSwitch{Agent: "a", Cause: "usage", From: "alpha", Phase: db.SwitchSaving, Waits: "background: shell: vite dev", Since: 4990})
	r.env.RefreshOne("a")
	if s := r.stored(t, "a")["account_switch"].(map[string]any); s["phase"] != "saving" || s["waits"] != "background: shell: vite dev" {
		t.Fatalf("%v", s)
	}
	db.SetParked(r.env.Q, "a", states.Parked, 9000, string(verdict.ParkWall), "usage")
	db.SetSwitch(r.env.Q, db.AccountSwitch{Agent: "a", Cause: "usage", From: "alpha", Phase: db.SwitchWaiting, Since: 4990})
	r.env.LimitWait = func(string, *db.AgentState) *LimitWait {
		return &LimitWait{Account: "alpha", Cause: "usage", Since: 4990, Until: 9000}
	}
	r.env.RefreshOne("a")
	s = r.stored(t, "a")["account_switch"].(map[string]any)
	if s["to"] != nil || s["until"] != "1970-01-01T02:30:00Z" || s["phase"] != "waiting" {
		t.Fatalf("%v", s)
	}
	db.ClearSwitch(r.env.Q, "a")
	r.env.LimitWait = nil
	r.env.RefreshOne("a")
	if v := r.stored(t, "a"); v["account_switch"] != nil {
		t.Fatalf("%v", v["account_switch"])
	}
}

func TestAnOfferStandsOnlyWhenNoOtherNeedDoesButSurvivesTheDialogItsWaitHides(t *testing.T) {
	offer := &NeedsYou{Kind: dialogs.SwitchOffer, Source: "daemon", Since: 4000, Title: "t", Account: "beta"}
	r := newRig(t, "a")
	if err := db.SetParked(r.env.Q, "a", states.Parked, 9000, string(verdict.ParkWall), "usage"); err != nil {
		t.Fatal(err)
	}
	r.env.LimitWait = func(string, *db.AgentState) *LimitWait { return &LimitWait{Account: "alpha", Offer: offer} }
	r.env.NeedsYou = func(string) *NeedsYou { return &NeedsYou{Kind: "permission", Source: "hook", Since: 4000} }
	r.env.RefreshOne("a")
	if n := r.stored(t, "a")["needs_you"].(map[string]any); n["kind"] != "permission" {
		t.Fatalf("%v", n)
	}
	r.env.LimitDialogOwned = func(string) bool { return true }
	r.env.RefreshOne("a")
	if n := r.stored(t, "a")["needs_you"].(map[string]any); n["kind"] != dialogs.SwitchOffer {
		t.Fatalf("%v", n)
	}
}

func TestTheViewSaysSinceWhenADueCompactHasWaitedUntilItRuns(t *testing.T) {
	r := newRig(t, "a")
	r.state(t, "a", states.Running, "")
	waiting := func() any {
		t.Helper()
		r.env.RefreshOne("a")
		return r.stored(t, "a")["compact_waiting_since"]
	}
	if w := waiting(); w != nil {
		t.Fatalf("none due, got %v", w)
	}
	for _, at := range []int64{4990, 5020} { // a later tick keeps the first time
		if err := db.MarkCompactDue(r.env.Q, "a", at, false); err != nil {
			t.Fatal(err)
		}
	}
	if w := waiting(); w != stamp(4990) {
		t.Fatalf("due since 4990, got %v", w)
	}
	if err := db.ClearDeferred(r.env.Q, "a"); err != nil {
		t.Fatal(err)
	}
	if w := waiting(); w != nil {
		t.Fatalf("the compact ran, got %v", w)
	}
}

// A kept move shows the model it names, and none when it names none.
func TestAPendingMoveShowsTheModelItNames(t *testing.T) {
	r := newRig(t, "a")
	r.state(t, "a", states.Idle, "")
	pending := func() map[string]any {
		t.Helper()
		r.env.RefreshOne("a")
		p, _ := r.stored(t, "a")["pending_move"].(map[string]any)
		return p
	}
	if err := db.SetSwitch(r.env.Q, db.AccountSwitch{Agent: "a", Cause: "forced", From: "acct", To: "codex1", Phase: db.SwitchScheduled, Since: 5000}); err != nil {
		t.Fatal(err)
	}
	if p := pending(); p == nil || p["to"] != "codex1" || p["model"] != nil {
		t.Fatalf("no model named: %v", p)
	}
	if err := db.SetMeta(r.env.Q, db.MoveModelMeta("a"), "gpt-5"); err != nil {
		t.Fatal(err)
	}
	if p := pending(); p["model"] != "gpt-5" {
		t.Fatalf("the model named: %v", p)
	}
}

// The view carries what the running session was launched with beside the configured model, and when an owed change reaches it.
const (
	restartAtTurnEnd = true
	noRestart        = false
)

func TestTheViewSaysWhatTheRunningSessionRunsOnAndWhenAChangeReachesIt(t *testing.T) {
	r := newRig(t, "a")
	running := func() map[string]any {
		t.Helper()
		r.env.RefreshOne("a")
		v, _ := r.stored(t, "a")["running"].(map[string]any)
		return v
	}
	r.state(t, "a", states.Running, "")
	if v := running(); v != nil {
		t.Fatalf("no launch record: %v", v)
	}
	rec := `{"values": {"model": "opus", "effort": "high"}, "launched_at": 4000}`
	if err := db.SetLaunchParts(r.env.Q, "a", rec); err != nil {
		t.Fatal(err)
	}
	v := running()
	if v["model"] != "opus" || v["effort"] != "high" || v["since"] != stamp(4000) || len(v["switches"].(map[string]any)) != 0 {
		t.Fatalf("running as configured: %v", v)
	}
	if err := db.SetSettingsOwed(r.env.Q, "a", []string{"model"}, 4990, restartAtTurnEnd); err != nil {
		t.Fatal(err)
	}
	if sw := running()["switches"].(map[string]any); fmt.Sprint(sw) != "map[model:turn_end]" {
		t.Fatalf("a restart owed: %v", sw)
	}
	if err := db.SetSettingsOwed(r.env.Q, "a", []string{"model"}, 4990, noRestart); err != nil {
		t.Fatal(err)
	}
	if sw := running()["switches"].(map[string]any); fmt.Sprint(sw) != "map[model:next_start]" {
		t.Fatalf("a restart that cannot go: %v", sw)
	}
}

func TestAChangePutBackShowsNoSwitch(t *testing.T) {
	r := newRig(t, "a")
	r.state(t, "a", states.Running, "")
	if err := db.SetLaunchParts(r.env.Q, "a", `{"values": {"model": "opus", "effort": "high"}}`); err != nil {
		t.Fatal(err)
	}
	if err := db.SetSettingsOwed(r.env.Q, "a", []string{"model"}, 4990, restartAtTurnEnd); err != nil {
		t.Fatal(err)
	}
	v, err := r.env.runningView("a", "opus", "high")
	if err != nil || len(v.(map[string]any)["switches"].(map[string]any)) != 0 {
		t.Fatalf("%v %v", v, err)
	}
}

// The view says whether the cache has lapsed as a level the lifecycle decides, so a client knows before the next send.
func TestTheViewServesWhetherTheCacheHasLapsed(t *testing.T) {
	r := newRig(t, "a")
	r.state(t, "a", states.Idle, "")
	r.env.RefreshOne("a")
	if got := r.stored(t, "a")["cache_expired"]; got != false {
		t.Fatalf("held: %v", got)
	}
	r.wake.expired = map[string]bool{"a": true}
	r.env.Wakes = r.wake
	r.env.RefreshOne("a")
	if got := r.stored(t, "a")["cache_expired"]; got != true {
		t.Fatalf("lapsed: %v", got)
	}
}

func TestLimitWaitIsSetExactlyWhenTheStatusIsTheWall(t *testing.T) {
	r := newRig(t, "a")
	r.state(t, "a", states.Queued, "")
	r.env.LimitWait = func(string, *db.AgentState) *LimitWait {
		return &LimitWait{Account: "alpha", Cause: "usage", Since: 4000, Until: 9000, Text: "waiting for alpha",
			Accounts: []string{"beta"}, First: &AccountReset{Account: "alpha"}}
	}
	r.env.RefreshOne("a")
	v := r.stored(t, "a")
	want := map[string]any{"account": "alpha", "since": "1970-01-01T01:06:40Z", "until": "1970-01-01T02:30:00Z", "accounts": []any{"beta"},
		"other_tools": []any{}, "first_reset": map[string]any{"account": "alpha", "until": nil}}
	if st := v["status"].(map[string]any); st["reason"] != "wall" || st["until"] != "1970-01-01T02:30:00Z" || !reflect.DeepEqual(v["limit_wait"], want) {
		t.Fatalf("%v %v", st, v["limit_wait"])
	}
	r.load = func(string) hold.List { return busy("9% of memory free, limit 10%") }
	r.env.RefreshOne("a")
	if v := r.stored(t, "a"); v["limit_wait"] != nil || v["account_switch"] != nil || v["status"].(map[string]any)["reason"] != "load" {
		t.Fatalf("outranked: %v", v)
	}
}
