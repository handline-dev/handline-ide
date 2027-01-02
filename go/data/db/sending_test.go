package db

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// write records that request rid is written to session s1, in a message of its own.
func write(t *testing.T, q Q, rid int64) {
	t.Helper()
	if ok, err := MarkSent(q, RequestOp(rid), "s1", nil); err != nil || !ok {
		t.Fatalf("request %d is not recorded as written: %v %v", rid, ok, err)
	}
}

var sendStates = []SendState{SendWaiting, SendHeld, SendSent, SendUnsure, SendArrived, SendWithdrawn}

// requestIn is a request in state, by the writers that lead there.
func requestIn(t *testing.T, q Q, state SendState) *Request {
	t.Helper()
	rid := ask(t, q, "a", "b", "hi", "ask")
	op := RequestOp(rid)
	if state == SendWithdrawn {
		if ok, err := CloseIfQueued(q, rid, "withdrawn", ""); err != nil || !ok {
			t.Fatal(ok, err)
		}
	} else if state != SendWaiting {
		write(t, q, rid)
	}
	switch state {
	case SendHeld:
		must(t, MarkHeld(q, op))
	case SendUnsure:
		must(t, MarkUnsure(q, op, ""))
	case SendArrived:
		must(t, MarkLanded(q, rid))
	}
	r, err := GetRequest(q, rid)
	must(t, err)
	if r.SendState() != state {
		t.Fatalf("made %q, want %q", r.SendState(), state)
	}
	return r
}

// The writer of each event, called on a request in any state.
var sendWriters = map[sendEvent]func(q Q, r *Request) error{
	sendWritten: func(q Q, r *Request) error { _, err := MarkSent(q, RequestOp(r.ID), "s1", nil); return err },
	sendReleased: func(q Q, r *Request) error {
		if _, err := MarkHeldSent(q, RequestOp(r.ID), "s1"); !errors.Is(err, ErrSendPending) {
			return err
		}
		return nil
	},
	sendHeldBack:    func(q Q, r *Request) error { return MarkHeld(q, RequestOp(r.ID)) },
	sendNotWritten:  func(q Q, r *Request) error { return MarkUnsent(q, RequestOp(r.ID)) },
	sendUnconfirmed: func(q Q, r *Request) error { return MarkUnsure(q, RequestOp(r.ID), "") },
	sendMissing:     func(q Q, r *Request) error { _, err := MarkMissing(q, r.ID, RequestOp(r.ID), ""); return err },
	sendSeen:        func(q Q, r *Request) error { return MarkLanded(q, r.ID) },
	sendTakenBack:   func(q Q, r *Request) error { _, err := CloseIfQueued(q, r.ID, "withdrawn", ""); return err },
	sendCancelled:   func(q Q, r *Request) error { _, err := CloseIfQueued(q, r.ID, "rejected", ""); return err },
	sendAnswered:    func(q Q, r *Request) error { _, err := CloseIfQueued(q, r.ID, "done", ""); return err },
}

func TestEverySendEventFollowsTheTableInEveryState(t *testing.T) {
	q := open(t)
	if len(sendSteps) != len(sendWriters) {
		t.Fatalf("%d events in the table, %d writers", len(sendSteps), len(sendWriters))
	}
	for event, writer := range sendWriters {
		for _, state := range sendStates {
			step, known := sendSteps[event][state]
			if !known {
				t.Fatalf("%s in %q has no step", event, state)
			}
			before := requestIn(t, q, state)
			must(t, writer(q, before))
			after, err := GetRequest(q, before.ID)
			must(t, err)
			if !step.applies() {
				if *after != *before {
					t.Errorf("%s in %q is refused, and changed the request: %+v to %+v", event, state, before, after)
				}
				continue
			}
			if after.SendState() != step.to {
				t.Errorf("%s in %q leads to %q, want %q", event, state, after.SendState(), step.to)
			}
			if written := step.to == SendSent || step.to == SendUnsure; after.State == "queued" && (after.DeliveredAt.Valid != written || after.TypedAt.Valid != written) {
				t.Errorf("%s in %q leads to %q with delivered %v and typed %v", event, state, step.to, after.DeliveredAt, after.TypedAt)
			}
		}
	}
}

// The facts of a message's way have one writer, sending.go: no other file sets them.
func TestOnlyTheSendingFileWritesAMessagesWay(t *testing.T) {
	statement := regexp.MustCompile(`(?s)UPDATE (?:@|board_)?requests SET (.*?) WHERE`)
	column := regexp.MustCompile(`\b(sending|send_op|send_note|send_notices|delivered_at|typed_at|typed_session|landed_at) = `)
	writers := 0
	must(t, filepath.WalkDir("../..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		text, err := os.ReadFile(path)
		for _, found := range statement.FindAllStringSubmatch(string(text), -1) {
			if !column.MatchString(found[1]) {
				continue
			}
			writers++
			if filepath.Base(path) != "sending.go" {
				t.Errorf("%s writes the way of a message: %s", path, found[1])
			}
		}
		return err
	}))
	if writers == 0 {
		t.Fatal("no writer was found: the test reads nothing")
	}
}

// A message is written only as a whole: one request taken back while the port held it drops the message, and the rest wait again with the
// notices that were folded into it.
func TestAHeldMessageWithARequestTakenBackIsNotWritten(t *testing.T) {
	q := open(t)
	first, second := ask(t, q, "a", "b", "one", "ask"), ask(t, q, "a", "b", "two", "ask")
	notice, err := AddRequest(q, NewRequest{Requester: NoticeRequester, Target: "b", Body: "n", Kind: "say", Notice: true})
	must(t, err)
	op := RequestOp(first, second)
	if ok, err := MarkSent(q, op, "s1", []int64{notice}); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if _, err := MarkHeldSent(q, op, "s1"); !errors.Is(err, ErrSendPending) {
		t.Fatalf("a hold not recorded yet: %v", err)
	}
	must(t, MarkHeld(q, op))
	if owed, _ := PendingNotices(q, "b"); len(owed) != 0 {
		t.Fatalf("the notice of a held message is owed: %+v", owed)
	}
	if ok, err := CloseIfQueued(q, second, "withdrawn", ""); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if ok, err := MarkHeldSent(q, op, "s1"); err != nil || ok {
		t.Fatalf("written with a request taken back: %v %v", ok, err)
	}
	if r, _ := GetRequest(q, first); r.SendState() != SendWaiting || NextOp(r) != RequestOp(first)+"#2" {
		t.Fatalf("the other request: %+v, next %s", r, NextOp(r))
	}
	if owed, _ := PendingNotices(q, "b"); len(owed) != 1 || owed[0].ID != notice {
		t.Fatalf("the notice is not owed again: %+v", owed)
	}
}

// A say that was written cannot be taken back, so the digest in it does not go a second time.
func TestAWrittenSayIsNotTakenBack(t *testing.T) {
	q := open(t)
	for _, body := range []string{"a reminder", "a reminder\n\n" + DigestHead + "1 result"} {
		rid := ask(t, q, "a", "b", body, "say")
		write(t, q, rid)
		took, err := TakeBackSay(q, rid)
		must(t, err)
		if r, _ := GetRequest(q, rid); took || r.SendState() != SendSent || r.Body != body {
			t.Fatalf("took %v: %+v", took, r)
		}
	}
}

// What an older write's port says changes nothing of a newer one, but a late echo is the message all the same.
func TestAnOlderWritesReportChangesNothing(t *testing.T) {
	q := open(t)
	rid := ask(t, q, "a", "b", "hi", "say")
	write(t, q, rid)
	must(t, MarkUnsent(q, RequestOp(rid)))
	r, _ := GetRequest(q, rid)
	again := NextOp(r)
	if ok, err := MarkSent(q, again, "s2", nil); err != nil || !ok || again == RequestOp(rid) {
		t.Fatal(again, ok, err)
	}
	must(t, MarkUnsent(q, RequestOp(rid)))
	must(t, MarkUnsure(q, RequestOp(rid), ""))
	if r, _ := GetRequest(q, rid); r.SendState() != SendSent || r.SendOp.String != again || r.TypedSess.String != "s2" {
		t.Fatalf("%+v", r)
	}
	if rids := OpRequests(again); len(rids) != 1 || rids[0] != rid {
		t.Fatal(rids)
	}
}
