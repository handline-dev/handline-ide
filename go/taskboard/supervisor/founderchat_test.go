package supervisor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/peerinbox"
	"github.com/handline/handline/go/agentctl/peerport"
	"github.com/handline/handline/go/data/db"
)

// typedRig is peerRig with the founder's words typed at bob: a copy of what TypeIn was given, in order.
// TypeIn runs on the supervisor's goroutine, so the list is kept under a lock.
func typedRig(t *testing.T) (*rig, *fakeInbox, func() []string) {
	r, in := peerRig(t, peerinbox.Result{Kind: peerinbox.Delivered, Attempts: 1})
	r.FounderTyped = func(a string) bool { return a == r.k(("bob")) }
	r.ShowsTyped = peerinbox.ShowsTyped
	var (
		mu    sync.Mutex
		typed []string
	)
	port := r.Agents.(*peerport.Port)
	port.Typed = func(a, op string) bool { return r.TypedOp(r.DB, a, op) }
	port.Typeable = func(string) string { return "" }
	port.TypeIn = func(_, text string) error { mu.Lock(); defer mu.Unlock(); typed = append(typed, text); return nil }
	return r, in, func() []string { mu.Lock(); defer mu.Unlock(); return slices.Clone(typed) }
}

// founderSays is a say from the founder's own connection: chat.send marks it so (db.MarkFounderAuthored).
func (r *rig) founderSays(target, body string) int64 {
	rid := r.ask(r.k("human"), target, body, "say")
	if err := db.MarkFounderAuthored(r.DB, rid); err != nil {
		r.t.Fatal(err)
	}
	return rid
}

func TestTheFoundersMessageIsTypedAsWrittenAndAnAgentsStillGoesToTheInbox(t *testing.T) {
	r, in, typed := typedRig(t)
	mine := r.founderSays(r.k("bob"), "  what is 3+4?\nreply with the number  ")
	theirs := r.ask(r.k("alice"), r.k(("bob")), "psst", "say")
	for _, rid := range []int64{mine, theirs} {
		if got, err := r.TellNow(r.DB, rid); err != nil || got != "sent" {
			t.Fatalf("%q %v", got, err)
		}
	}
	eventually(t, func() bool { return in.count() == 2 })
	if len(typed()) != 1 || typed()[0] != "what is 3+4?\nreply with the number" {
		t.Fatalf("the founder's words and nothing else: %q", typed())
	}
	if in.texts[0] != "typed: "+typed()[0] || !strings.Contains(in.texts[1], "psst") || strings.HasPrefix(in.texts[1], "typed: ") {
		t.Fatalf("another agent's message goes to the inbox: %q", in.texts)
	}
	eventually(t, func() bool { row, _ := db.GetRequest(r.DB, mine); return row.LandedAt.Valid })
}

// A reply carries the message it answers, as the app shows it: typed alone, "OK merge" says nothing about what it agrees to.
func TestTheFoundersReplyIsTypedWithTheMessageItAnswers(t *testing.T) {
	r, _, typed := typedRig(t)
	parent := r.ask(r.k("bob"), r.k(("human")), "#566 merge please\nthe checks are green", "say")
	out, err := r.Ask(r.DB, AskIn{Target: r.k(("bob")), Body: "OK merge", Requester: r.k(("human")), Kind: "say", ParentID: parent})
	r.must(err)
	out.Finish()
	r.must(db.MarkFounderAuthored(r.DB, out.RID))
	if got, err := r.TellNow(r.DB, out.RID); err != nil || got != "sent" {
		t.Fatalf("%q %v", got, err)
	}
	eventually(t, func() bool { return len(typed()) == 1 })
	if want := "(in reply to " + db.MsgName(r.DB, parent) + ": #566 merge please)\nOK merge"; typed()[0] != want {
		t.Fatalf("typed %q, want %q", typed()[0], want)
	}
	eventually(t, func() bool { row, _ := db.GetRequest(r.DB, out.RID); return row.LandedAt.Valid })
}

// A reply that quotes part of its parent carries the quote as a > line under the reference, then a blank line, then its words.
func TestTheFoundersQuoteIsTypedAboveTheReply(t *testing.T) {
	r, _, typed := typedRig(t)
	parent := r.ask(r.k("bob"), r.k(("human")), "#566 merge please\nthe checks are green", "say")
	out, err := r.Ask(r.DB, AskIn{Target: r.k(("bob")), Body: "which checks?", Requester: r.k(("human")), Kind: "say", ParentID: parent})
	r.must(err)
	out.Finish()
	r.must(db.MarkFounderAuthored(r.DB, out.RID))
	r.must(db.SetQuote(r.DB, out.RID, "the checks are green"))
	if got, err := r.TellNow(r.DB, out.RID); err != nil || got != "sent" {
		t.Fatalf("%q %v", got, err)
	}
	eventually(t, func() bool { return len(typed()) == 1 })
	if want := "(in reply to " + db.MsgName(r.DB, parent) + ": #566 merge please)\n> the checks are green\n\nwhich checks?"; typed()[0] != want {
		t.Fatalf("typed %q, want %q", typed()[0], want)
	}
}

// A founder's message to an agent that cannot be typed at now is said through the inbox, as before, inside the send's own transaction.
func TestTheFoundersMessageIsSaidThroughTheInboxWhenTheAgentCannotBeTypedAt(t *testing.T) {
	r, in, typed := typedRig(t)
	r.Typeable = func(string) string { return "a shell is left in place of its session" }
	r.Agents.(*peerport.Port).Typeable = r.Typeable
	mine := r.founderSays(r.k("bob"), "what is 3+4?")
	tx, err := r.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := r.TellNow(tx, mine); err != nil || got != "sent" {
		t.Fatalf("%q %v", got, err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { return in.count() == 1 })
	if len(typed()) != 0 || strings.HasPrefix(in.texts[0], "typed: ") || !strings.Contains(in.texts[0], "what is 3+4?") {
		t.Fatalf("said, not typed: %q %q", typed(), in.texts)
	}
	if typedNow, _ := db.FounderAuthored(r.DB, mine); typedNow {
		t.Fatal("the row still says it was typed, so its landing and reply would be looked for as typed")
	}
}

// Only the founder's own connection's words are typed: a say that only names the founder as its requester goes to the inbox.
func TestAMessageThatOnlyNamesTheFounderIsNotTyped(t *testing.T) {
	r, in, typed := typedRig(t)
	rid := r.ask(r.k("human"), r.k(("bob")), "merge it", "say")
	if got, err := r.TellNow(r.DB, rid); err != nil || got != "sent" {
		t.Fatalf("%q %v", got, err)
	}
	eventually(t, func() bool { return in.count() == 1 })
	if len(typed()) != 0 || strings.HasPrefix(in.texts[0], "typed: ") {
		t.Fatalf("typed %q, inbox %q", typed(), in.texts)
	}
}

// An agent that asks itself is told how its founder's newest untasked message goes to a temp, with that message named; with none, how a
// temp gets work.
func TestAnAgentAskingItselfIsToldHowTheFoundersMessageGoesToATemp(t *testing.T) {
	r := newRig(t)
	selfAsk := func() string {
		out, err := r.Ask(r.DB, AskIn{Target: r.k("bob"), Body: "fix the footer", Requester: r.k("bob"), Kind: "task", NoCard: true})
		r.must(err)
		if out.OK {
			t.Fatal("an agent asked itself")
		}
		return out.Message
	}
	general := "an agent cannot ask itself; a temp takes a task someone else assigns you, or the owner's message you give it with " +
		"`hl task request <msg> \"<title>\"`"
	if got := selfAsk(); got != general {
		t.Fatalf("with no founder message: %q", got)
	}
	rid := r.founderSays(r.k("bob"), "fix the footer; a temp can do it")
	want := "an agent cannot ask itself; to give the owner's message to a temp: `hl task request " + db.MsgName(r.DB, rid) + " \"<title>\"`"
	if got := selfAsk(); got != want {
		t.Fatalf("with the founder's message: %q\nwant %q", got, want)
	}
	tid := r.newTask("bob", "human", "the footer")
	r.must(db.LinkRequest(r.DB, tid, rid))
	if got := selfAsk(); got != general {
		t.Fatalf("once the message is a task: %q", got)
	}
}

// The wake prompt hands a founder-typed agent his words as he wrote them, so the woken session's record of them lands the message.
func TestAWakeHandsTheFoundersWordsAsTypedAndTheirRecordLandsThem(t *testing.T) {
	r, _, _ := typedRig(t)
	db.SetAccount(r.DB, r.k("bob"), "acct", "recorded")
	tr := filepath.Join(r.home, "s1.jsonl")
	r.sessions.transcripts = map[string]string{"s1": tr}
	r.must(os.WriteFile(tr, nil, 0o644))
	rid := r.founderSays(r.k("bob"), "are you there?")
	text, told, ok, err := r.WaitingPrompt(r.DB, r.k("bob"))
	r.must(err)
	if !ok || text != "are you there?" {
		t.Fatalf("%v %q", ok, text)
	}
	r.must(told.Told("", SayLeftForSweep))
	line, _ := json.Marshal(map[string]any{"type": "user", "origin": map[string]any{"kind": "human"},
		"message": map[string]any{"content": "Your session was closed.\n\nThis is what woke you; take it first:\n\n" + text}})
	r.must(os.WriteFile(tr, append(line, '\n'), 0o644))
	r.must(r.LandingSweep(r.DB, r.k("bob")))
	if row, _ := db.GetRequest(r.DB, rid); row.State != db.Landed || !row.LandedAt.Valid {
		t.Fatalf("%+v", row)
	}
}

// A typed message that names someone is typed with the name written out, so the transcript is searched for it as it was typed.
func TestATypedMessageNamingAnAgentIsSeenInTheTranscript(t *testing.T) {
	r, _, _ := typedRig(t)
	bob := r.k("bob")
	r.must(db.SetAccount(r.DB, bob, "acct", "recorded"))
	tr := filepath.Join(r.home, "s1.jsonl")
	r.sessions.transcripts = map[string]string{"s1": tr}
	r.must(os.WriteFile(tr, nil, 0o644))
	rid := r.founderSays(bob, "ask <@"+r.k("alice")+"> for it")
	text, told, ok, err := r.WaitingPrompt(r.DB, bob)
	r.must(err)
	typed := forReader(r.DB, bob, text)
	if !ok || typed == text || !strings.HasPrefix(typed, "ask @alice") {
		t.Fatalf("%v %q", ok, typed)
	}
	r.must(told.Told("", SayLeftForSweep))
	line, _ := json.Marshal(map[string]any{"type": "user", "origin": map[string]any{"kind": "human"}, "message": map[string]any{"content": typed}})
	r.must(os.WriteFile(tr, append(line, '\n'), 0o644))
	r.must(r.LandingSweep(r.DB, bob))
	if row, _ := db.GetRequest(r.DB, rid); row.State != db.Landed {
		t.Fatalf("it is owed again: %+v", row)
	}
}

func TestAWakeThatNoTranscriptWillShowLandsTheFoundersLineAtOnce(t *testing.T) {
	for _, c := range []struct {
		body    string
		settled bool
	}{{"are you there?", true}} {
		r, _, _ := typedRig(t)
		db.SetAccount(r.DB, r.k("bob"), "acct", "recorded")
		tr := filepath.Join(r.home, "s1.jsonl")
		r.sessions.transcripts = map[string]string{"s1": tr}
		r.must(os.WriteFile(tr, nil, 0o644))
		rid := r.founderSays(r.k("bob"), c.body)
		text, told, ok, err := r.WaitingPrompt(r.DB, r.k("bob"))
		r.must(err)
		if !ok || strings.HasPrefix(text, "!") {
			t.Fatalf("%v %q", ok, text)
		}
		r.must(told.Told("", c.settled))
		line, _ := json.Marshal(map[string]any{"type": "user", "origin": map[string]any{"kind": "human"},
			"message": map[string]any{"content": "Your session was closed.\n\nThis is what woke you; take it first:\n\n" + text}})
		if !c.settled { // a launch held at a screen writes nothing yet
			r.must(os.WriteFile(tr, append(line, '\n'), 0o644))
		}
		r.Now = func() time.Time { return time.Now().Add((LandingWaitS + 1) * time.Second) }
		r.must(r.LandingSweep(r.DB, r.k("bob")))
		if row, _ := db.GetRequest(r.DB, rid); row.State != db.Landed || !row.LandedAt.Valid {
			t.Fatalf("%q settled=%v is owed again: %+v", c.body, c.settled, row)
		}
	}
}

// The founder's commands that ended before his message ride above his words, typed or said; an agent's message carries none.
func TestTheFoundersEndedCommandsRideAboveHisNextMessage(t *testing.T) {
	r := newRig(t)
	bob := r.k("bob")
	ran := "Before this, the owner ran in your worktree: `git pull`, exit 0"
	r.Carried = func(db.Q, int64) (string, error) { return ran, nil }
	row := mustReq(r, r.founderSays(bob, "rebase now"))
	if got := founderText(r.DB, row, "", r.carried(r.DB, row)); got != ran+"\n\nrebase now" {
		t.Fatalf("typed %q", got)
	}
	if got := tellText(r.DB, row, 1, nil, notParked, nil, "", r.carried(r.DB, row)); !strings.Contains(got, ran+"\n\nrebase now") {
		t.Fatalf("said %q", got)
	}
	if got := r.carried(r.DB, mustReq(r, r.ask(r.k("alice"), bob, "hi", "say"))); got != "" {
		t.Fatalf("an agent's message carries %q", got)
	}
}
