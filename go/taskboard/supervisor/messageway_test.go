package supervisor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/kit/actor"
)

// written is a write that started, in what a port reports of one it could not see through.
const written = true

// unreadRig is bob with a live session s1, whose transcript cannot be read.
func unreadRig(t *testing.T) (*rig, *fakeAgents) {
	r, agents := structuredRig(t)
	r.must(db.SetAccount(r.DB, r.k("bob"), "acct", "recorded"))
	r.must(sessiontest.Set(r.DB, r.k("bob"), "IDLE", 0, "%bob"))
	return r, agents
}

// wayRig is unreadRig with a transcript to read.
func wayRig(t *testing.T) (*rig, *fakeAgents) {
	r, agents := unreadRig(t)
	r.sessions.transcripts = map[string]string{"s1": filepath.Join(r.home, "s1.jsonl")}
	r.must(os.WriteFile(r.sessions.transcripts["s1"], nil, 0o600))
	return r, agents
}

// shows adds text to bob's transcript as a prompt his session took.
func (r *rig) shows(text string) {
	r.t.Helper()
	line, err := json.Marshal(map[string]any{"type": "user", "message": map[string]any{"content": text}})
	r.must(err)
	r.must(os.WriteFile(r.sessions.transcripts["s1"], append(line, '\n'), 0o600))
}

func (r *rig) way(rid int64, want db.SendState) *db.Request {
	r.t.Helper()
	row := mustReq(r, rid)
	if row.SendState() != want {
		r.t.Fatalf("request %d is %q, want %q: %+v", rid, row.SendState(), want, row)
	}
	return row
}

// tick is one step of the daemon's tick for bob, after seconds.
func (r *rig) tick(seconds int64) {
	r.t.Helper()
	r.clock += seconds
	r.must(r.LandingSweep(r.DB, r.k("bob")))
	r.must(r.TellUndelivered(r.DB, r.k("bob")))
}

// A written message its session never shows is written again, and not a third time while that session is up.
func TestAMessageItsSessionNeverShowsIsWrittenAgain(t *testing.T) {
	r, agents := wayRig(t)
	rid := r.ask(r.k("alice"), r.k("bob"), "psst", "say")
	r.tick(0)
	r.tick(LandingWaitS - 1)
	r.way(rid, db.SendSent)
	r.tick(1)
	r.way(rid, db.SendSent)
	if len(agents.sent) != 2 || agents.sent[0].op == agents.sent[1].op || agents.sent[0].text != agents.sent[1].text {
		t.Fatalf("not written again as it was: %+v", agents.sent)
	}
	for range 3 {
		r.tick(LandingWaitS)
	}
	if row := r.way(rid, db.SendUnsure); row.SendNote.String != db.SendStays || len(agents.sent) != 2 {
		t.Fatalf("%+v, %d writes", row, len(agents.sent))
	}
	if told := must(db.PendingNotices(r.DB, r.k("alice"))); len(told) != 1 || !strings.Contains(told[0].Body, "was written twice") {
		t.Fatalf("its sender is not told once: %+v", told)
	}
	r.sessions.live, r.sessions.transcripts["s2"] = "s2", r.sessions.transcripts["s1"]
	r.tick(1)
	if r.way(rid, db.SendSent); len(agents.sent) != 3 {
		t.Fatalf("the next session does not get it: %d writes", len(agents.sent))
	}
}

func TestAMessageWrittenIntoATurnHasUntilThatTurnEnds(t *testing.T) {
	r, agents := wayRig(t)
	rid := r.ask(r.k("alice"), r.k("bob"), "psst", "say")
	r.tick(0)
	r.must(sessiontest.Set(r.DB, r.k("bob"), "RUNNING", 0, "%bob"))
	r.tick(10 * LandingWaitS)
	r.way(rid, db.SendSent)
	r.turnEnded("bob", r.clock)
	r.must(sessiontest.Set(r.DB, r.k("bob"), "IDLE", 0, "%bob"))
	r.tick(LandingWaitS - 1)
	r.way(rid, db.SendSent)
	if r.tick(1); len(agents.sent) != 2 {
		t.Fatalf("%d writes", len(agents.sent))
	}
}

// Each way a message is seen to arrive, whoever delivers it.
func TestEachWayAMessageIsSeenToArrive(t *testing.T) {
	for name, see := range map[string]func(r *rig, agents *fakeAgents, rid int64){
		"the session's echo": func(r *rig, agents *fakeAgents, _ int64) {
			r.must(r.SessionConfirmed(r.DB, r.k("bob"), agents.sent[0].op))
		},
		"the transcript": func(r *rig, agents *fakeAgents, _ int64) { r.shows(agents.sent[0].text) },
		"the transcript of Codex": func(r *rig, agents *fakeAgents, _ int64) {
			line, err := json.Marshal(map[string]any{"type": "response_item", "payload": map[string]any{"type": "message", "role": "user",
				"content": []any{map[string]any{"type": "input_text", "text": agents.sent[0].text}}}})
			r.must(err)
			r.must(os.WriteFile(r.sessions.transcripts["s1"], append(line, '\n'), 0o600))
		},
		"the agent reads it": func(r *rig, _ *fakeAgents, rid int64) {
			r.must(db.MarkReadBy(r.DB, rid, r.k("bob")))
		},
		"a late echo of a write given up": func(r *rig, agents *fakeAgents, _ int64) {
			r.must(r.SessionNotDelivered(agents.sent[0].op, written))
			r.must(r.SessionConfirmed(r.DB, r.k("bob"), agents.sent[0].op))
		},
	} {
		t.Run(name, func(t *testing.T) {
			r, agents := wayRig(t)
			rid := r.ask(r.k("alice"), r.k("bob"), "psst", "say")
			r.tick(0)
			see(r, agents, rid)
			r.tick(10 * LandingWaitS)
			if row := r.way(rid, db.SendArrived); len(agents.sent) != 1 || !row.DeliveredAt.Valid || !row.LandedAt.Valid {
				t.Fatalf("%d writes, %+v", len(agents.sent), row)
			}
		})
	}
}

// The tasks told in one message are each found in the transcript by their own line.
func TestEachRequestOfABatchIsSeenInTheTranscript(t *testing.T) {
	r, agents := wayRig(t)
	one, two := r.ask(r.k("alice"), r.k("bob"), "first job", "task"), r.ask(r.k("alice"), r.k("bob"), "second job", "task")
	_, err := r.DeliverQueued(r.DB, r.k("bob"))
	r.must(err)
	if len(agents.sent) != 1 || agents.sent[0].op != db.RequestOp(one, two) {
		t.Fatalf("%+v", agents.sent)
	}
	r.shows(agents.sent[0].text)
	r.tick(LandingWaitS)
	r.way(one, db.SendArrived)
	r.way(two, db.SendArrived)
}

// With no record to look in, a message is written once more under a line that says so, and then counts as arrived.
func TestAMessageWhoseSessionHasNoRecordIsWrittenOnceMoreWithALine(t *testing.T) {
	r, agents := unreadRig(t)
	rid := r.ask(r.k("alice"), r.k("bob"), "psst", "say")
	r.tick(0)
	if r.tick(unreadWaitS - 1); len(agents.sent) != 1 {
		t.Fatalf("written again while a port may still see it: %d", len(agents.sent))
	}
	r.tick(1)
	if r.way(rid, db.SendSent); len(agents.sent) != 2 || !strings.HasPrefix(agents.sent[1].text, maybeReadBefore) {
		t.Fatalf("%+v", agents.sent)
	}
	r.tick(unreadWaitS)
	if r.way(rid, db.SendArrived); len(agents.sent) != 2 {
		t.Fatalf("%d writes", len(agents.sent))
	}
}

// A command that was typed may have run, so it is never typed again by itself.
func TestATypedCommandIsNeverWrittenAgain(t *testing.T) {
	r, agents := wayRig(t)
	r.FounderTyped = func(string) bool { return true }
	rid := r.ask(actor.OwnerKey, r.k("bob"), "!make deploy", "say")
	r.must(db.MarkFounderAuthored(r.DB, rid))
	r.tick(0)
	r.tick(LandingWaitS)
	r.must(sessiontest.Close(r.DB, r.k("bob"), ""))
	r.tick(LandingWaitS)
	if row := r.way(rid, db.SendUnsure); row.SendNote.String != db.SendStays || len(agents.sent) != 1 {
		t.Fatalf("%+v, %d writes", row, len(agents.sent))
	}
}

// The prompt of a start whose session has no record here arrived once that session took a prompt.
func TestAStartsPromptArrivesWithTheFirstPromptItsSessionTakes(t *testing.T) {
	r, _ := unreadRig(t)
	bob := r.k("bob")
	rid := r.ask(r.k("alice"), bob, "psst", "say")
	_, told, ok, err := r.waitingPrompt(bob)
	r.must(err)
	if !ok {
		t.Fatal("nothing waits")
	}
	must(db.AddEvent(r.DB, bob, db.SessionPreparedKind))
	r.must(told.finish("s1"))
	r.tick(1)
	r.way(rid, db.SendSent)
	must(db.AddEvent(r.DB, bob, "UserPromptSubmit"))
	r.tick(1)
	r.way(rid, db.SendArrived)
}

// A daemon that starts goes on from where each message was.
func TestARestartGoesOnFromTheStoredState(t *testing.T) {
	restart := func(r *rig, agents *fakeAgents) (rewatched []string) {
		agents.seen, agents.state = nil, delivery.Sent // the new daemon's port knows nothing
		r.must(r.ResumeSends(r.DB, r.k("bob"), func(op string) { rewatched = append(rewatched, op) }))
		return rewatched
	}
	t.Run("held", func(t *testing.T) {
		r, agents := wayRig(t)
		agents.state = delivery.Queued
		rid := r.ask(r.k("alice"), r.k("bob"), "psst", "say")
		r.tick(0)
		if row := r.way(rid, db.SendHeld); row.DeliveredAt.Valid {
			t.Fatalf("held and delivered: %+v", row)
		}
		restart(r, agents)
		if r.way(rid, db.SendSent); len(agents.sent) != 2 || agents.sent[1].d != delivery.Queue {
			t.Fatalf("%+v", agents.sent)
		}
	})
	t.Run("sent", func(t *testing.T) {
		r, agents := wayRig(t)
		rid := r.ask(r.k("alice"), r.k("bob"), "psst", "say")
		r.tick(0)
		if watched := restart(r, agents); len(watched) != 1 || watched[0] != agents.sent[0].op {
			t.Fatalf("its echo is not looked for: %v", watched)
		}
		r.tick(1)
		if r.way(rid, db.SendSent); len(agents.sent) != 1 {
			t.Fatalf("written again at the restart: %d", len(agents.sent))
		}
		r.shows(agents.sent[0].text)
		r.tick(1)
		r.way(rid, db.SendArrived)
	})
	t.Run("unsure", func(t *testing.T) {
		r, agents := wayRig(t)
		rid := r.ask(r.k("alice"), r.k("bob"), "psst", "say")
		r.tick(0)
		r.must(r.SessionNotDelivered(agents.sent[0].op, written))
		r.way(rid, db.SendUnsure)
		restart(r, agents)
		r.tick(1)
		r.way(rid, db.SendUnsure)
		if r.tick(LandingWaitS); len(agents.sent) != 2 {
			t.Fatalf("%d writes", len(agents.sent))
		}
	})
}

// A port that held a message for a session that ended has nothing to write any more: the next session's first prompt takes it.
func TestAHeldMessageGoesToTheNextSessionOnce(t *testing.T) {
	r, agents := wayRig(t)
	agents.state = delivery.Queued
	bob := r.k("bob")
	rid := r.ask(r.k("alice"), bob, "psst", "say")
	r.tick(0)
	held := agents.sent[0].op
	r.must(sessiontest.Close(r.DB, bob, ""))
	_, _, ok, err := r.waitingPrompt(bob)
	r.must(err)
	if row := r.way(rid, db.SendSent); !ok || !row.FirstPrompt() {
		t.Fatalf("the start does not carry it: %v %+v", ok, row)
	}
	wrote := false
	r.must(r.WriteHeld(bob, held, func() error { wrote = true; return nil }))
	if wrote {
		t.Fatal("the port wrote what the first prompt took")
	}
}

func TestAHeldWriteIsRecordedBeforeItIsMadeAndHeldAgainWhenItFails(t *testing.T) {
	r, agents := wayRig(t)
	agents.state = delivery.Queued
	rid := r.ask(r.k("alice"), r.k("bob"), "psst", "say")
	r.tick(0)
	op := agents.sent[0].op
	if err := r.WriteHeld(r.k("bob"), op, func() error { r.way(rid, db.SendSent); return delivery.ErrNotWritten }); err == nil {
		t.Fatal("the refusal is swallowed")
	}
	r.way(rid, db.SendHeld)
	r.must(r.WriteHeld(r.k("bob"), op, func() error { return nil }))
	r.way(rid, db.SendSent)
}
