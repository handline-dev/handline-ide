package db

import (
	"fmt"
	"testing"
)

func TestTriesEndAtTheLimitAndStartAgainOnlyWhenSomeoneActsOnTheTask(t *testing.T) {
	q := open(t)
	tid, err := NewTask(q, "work", "a1", "a2", 0, DefaultPriority, "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	rid, err := AddRequest(q, NewRequest{Requester: "a2", Target: "a1", Body: "work", Kind: "task"})
	if err != nil {
		t.Fatal(err)
	}
	chase := Chase{Task: tid, Agent: "a1", Cause: "task_timeout"}
	try := func() Verdict {
		t.Helper()
		said, _, err := CountTry(q, chase, "still past", 500)
		if err != nil {
			t.Fatal(err)
		}
		return said
	}
	got := []Verdict{try(), try(), try(), try(), try()}
	if want := []Verdict{TryNow, TryNow, TryNow, TryStop, TryNothing}; [5]Verdict(got) != [5]Verdict(want) {
		t.Fatalf("%v", got)
	}
	if why, _, ok, err := StoppedOn(q, tid, "a1"); err != nil || !ok || why != "still past" {
		t.Fatalf("%q %v %v", why, ok, err)
	}
	if _, _, ok, _ := StoppedOn(q, tid, "a"); ok {
		t.Fatal("another agent's")
	}
	// the daemon's own events and comments are not someone acting
	for _, actor := range []string{"daemon", NoticeRequester, Gate} {
		if _, err := AddEvent(q, actor, "comment_add", KV{"task_id", tid}); err != nil {
			t.Fatal(err)
		}
	}
	if said := try(); said != TryNothing {
		t.Fatalf("the daemon started it again: %v", said)
	}
	// a progress note on the request the task is worked for is someone acting too
	if err := LinkRequest(q, tid, rid); err != nil {
		t.Fatal(err)
	}
	note := fmt.Sprintf("progress:%d", rid)
	if err := SetMeta(q, note, "step 1"); err != nil {
		t.Fatal(err)
	}
	if said := try(); said != TryNow {
		t.Fatalf("a progress note did not start it again: %v", said)
	}
	if err := ClearMeta(q, note); err != nil {
		t.Fatal(err)
	}
	if tries, err := TriesOf(q, chase); err != nil || tries.N != 1 {
		t.Fatalf("a cleared note started it again: %+v %v", tries, err)
	}
	try()
	try()
	try()
	if _, err := AddEvent(q, "a2", "comment_add", KV{"task_id", tid}); err != nil {
		t.Fatal(err)
	}
	if _, _, ok, _ := StoppedOn(q, tid, "a1"); ok {
		t.Fatal("still shown stopped")
	}
	if said := try(); said != TryNow {
		t.Fatalf("not started again: %v", said)
	}
	if err := UncountTry(q, chase); err != nil {
		t.Fatal(err)
	}
	if tries, err := TriesOf(q, chase); err != nil || tries.N != 0 {
		t.Fatalf("%+v %v", tries, err)
	}
}

func TestTheGapAfterEachTryIsLonger(t *testing.T) {
	if !(Tries{}).Due(100, 5) || (Tries{N: 2, At: 1000}).Due(100, 1199) || !(Tries{N: 2, At: 1000}).Due(100, 1200) {
		t.Fatal("gaps")
	}
}
