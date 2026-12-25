package actions

import (
	"errors"
	"testing"

	"github.com/handline/handline/go/kit/storetest"
)

func TestAnActionRunsOnceAtATimeForASubjectAndAResendAnswersItsRow(t *testing.T) {
	q := storetest.Open(t)
	row, created, err := Begin(q, "move", "w1", "req-1", "wait", map[string]any{"to": "n2"}, 10)
	if err != nil || !created || row.State != Running || row.Stage != "wait" || row.Facts["to"] != "n2" {
		t.Fatalf("%+v %v %v", row, created, err)
	}
	again, created, err := Begin(q, "move", "w1", "req-1", "wait", nil, 11)
	if err != nil || created || again.ID != row.ID {
		t.Fatalf("a resend: %+v %v %v", again, created, err)
	}
	other, created, err := Begin(q, "move", "w1", "req-2", "wait", nil, 12)
	if !errors.Is(err, ErrRunning) || created || other.ID != row.ID {
		t.Fatalf("a second one for the subject: %+v %v %v", other, created, err)
	}
	if _, created, err := Begin(q, "move", "w2", "", "wait", nil, 12); err != nil || !created {
		t.Fatalf("another subject: %v %v", created, err)
	}
	if err := Stage(q, row.ID, "send", 15); err != nil {
		t.Fatal(err)
	}
	if got, found, err := RunningOf(q, "move", "w1"); err != nil || !found || got.Stage != "send" || got.StageAt != 15 || got.StartedAt != 10 {
		t.Fatalf("the running one: %+v %v %v", got, found, err)
	}
	if got, found, err := ByRequest(q, "move", "req-1"); err != nil || !found || got.ID != row.ID {
		t.Fatalf("by request: %+v %v %v", got, found, err)
	}
	if _, found, _ := ByRequest(q, "move", "req-9"); found {
		t.Fatal("a request that began nothing found a row")
	}
	if ended, err := End(q, row.ID, Failed, "The move stopped.", 20); err != nil || !ended {
		t.Fatal(ended, err)
	}
	if ended, err := End(q, row.ID, Done, "no", 30); err != nil || ended { // a closed action stays as it ended
		t.Fatal(ended, err)
	}
	got, _ := Get(q, row.ID)
	if got.State != Failed || got.Said != "The move stopped." || got.Stage != "send" || got.EndedAt != 20 {
		t.Fatalf("%+v", got)
	}
}

func TestTheLastActionShownIsTheNewestUntilItIsDismissed(t *testing.T) {
	q := storetest.Open(t)
	row, _, _ := Begin(q, "move", "w1", "req-1", "wait", nil, 10)
	_, _ = End(q, row.ID, Failed, "The move stopped.", 20)
	// Once it ended, the subject may begin again; the last one shown is the newest until it is dismissed.
	next, created, err := Begin(q, "move", "w1", "req-3", "wait", nil, 40)
	if err != nil || !created || next.ID == row.ID {
		t.Fatalf("%+v %v %v", next, created, err)
	}
	if last, found, _ := Last(q, "move", "w1"); !found || last.ID != next.ID {
		t.Fatalf("last %+v", last)
	}
	if err := Dismiss(q, next.ID, 41); err != nil { // a running one cannot be dismissed
		t.Fatal(err)
	}
	if last, _, _ := Last(q, "move", "w1"); last.ID != next.ID {
		t.Fatalf("a running action was dismissed: %+v", last)
	}
	_, _ = End(q, next.ID, Done, "moved", 50)
	_ = Dismiss(q, next.ID, 51)
	if last, found, _ := Last(q, "move", "w1"); !found || last.ID != row.ID {
		t.Fatalf("after the dismissal the older one shows: %+v", last)
	}
}

func TestARestartEndsWhatRunsExceptTheKindsThatCarryOn(t *testing.T) {
	q := storetest.Open(t)
	update, _, _ := Begin(q, "update", "n1", "", "download", nil, 1)
	move, _, _ := Begin(q, "move", "w1", "", "send", nil, 1)
	if err := FailRunning(q, 5, "move"); err != nil {
		t.Fatal(err)
	}
	if got, _ := Get(q, update.ID); got.State != Failed || got.Said != "Handline restarted during update." || got.EndedAt != 5 {
		t.Fatalf("%+v", got)
	}
	if got, _ := Get(q, move.ID); got.State != Running {
		t.Fatalf("a move was ended here: %+v", got)
	}
}

// A restart says the kind in the person's words: a kind with an underscore reads as two words.
func TestARestartNamesTheKindInWords(t *testing.T) {
	q := storetest.Open(t)
	start, _, _ := Begin(q, KindAgentStart, "a1", "", "start", nil, 1)
	login, _, _ := Begin(q, KindLogin, "main", "", "waiting", nil, 1)
	if err := FailRunning(q, 5); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[int64]string{start.ID: "Handline restarted during agent start.", login.ID: "Handline restarted during login."} {
		if got, _ := Get(q, id); got.State != Failed || got.Said != want {
			t.Fatalf("%+v, want %q", got, want)
		}
	}
}

// The last of several kinds of a subject is the newest of them; a dismissed one is not shown, and a kind of another subject is not its.
func TestTheLastOfSeveralKindsIsTheNewestNotDismissed(t *testing.T) {
	q := storetest.Open(t)
	start, _, _ := Begin(q, KindAgentStart, "a1", "", "start", nil, 1)
	_, _ = End(q, start.ID, Done, "up", 2)
	take, _, _ := Begin(q, KindContinueChat, "a1", "", "note", nil, 3)
	_, _, _ = Begin(q, KindContinueChat, "a2", "", "note", nil, 4)
	got, found, err := LastOf(q, "a1", KindAgentStart, KindContinueChat)
	if err != nil || !found || got.ID != take.ID {
		t.Fatalf("%+v %v %v", got, found, err)
	}
	if err := Dismiss(q, take.ID, 9); err != nil { // running: not dismissed
		t.Fatal(err)
	}
	_, _ = End(q, take.ID, Failed, "no", 5)
	_ = Dismiss(q, take.ID, 9)
	if got, _, _ := LastOf(q, "a1", KindAgentStart, KindContinueChat); got.ID != start.ID {
		t.Fatalf("a dismissed takeover leaves the start: %+v", got)
	}
	if _, found, _ := LastOf(q, "a3", KindAgentStart); found {
		t.Fatal("another subject's")
	}
}

func TestARunningActionCarriesItsProgressAndWhetherItCanBeCancelled(t *testing.T) {
	q := storetest.Open(t)
	row, _, _ := Begin(q, "move", "w1", "", "wait", nil, 10, Cancellable())
	plain, _, _ := Begin(q, "agent_start", "a1", "", "start", nil, 10)
	if !row.Cancellable || plain.Cancellable || row.Progress != nil || row.Listed()["progress"] != nil {
		t.Fatalf("begin: %+v %+v", row, plain)
	}
	if err := Count(q, row.ID, 3, 0); err != nil { // no total yet: no progress
		t.Fatal(err)
	}
	if got, _ := Get(q, row.ID); got.Progress != nil {
		t.Fatalf("a count with no total: %+v", got.Progress)
	}
	if err := Count(q, row.ID, 99, 10); err != nil { // done is held within of
		t.Fatal(err)
	}
	got, _ := Get(q, row.ID)
	if got.Progress == nil || *got.Progress != (Progress{Done: 10, Of: 10}) {
		t.Fatalf("%+v", got.Progress)
	}
	if listed := got.Listed(); listed["cancellable"] != true || listed["progress"].(map[string]any)["of"] != int64(10) {
		t.Fatalf("%v", listed)
	}
	if err := Stage(q, row.ID, "send", 16); err != nil { // a stage's counts start over
		t.Fatal(err)
	}
	if got, _ := Get(q, row.ID); got.Progress != nil || !got.Cancellable || got.Stage != "send" {
		t.Fatalf("a new stage: %+v", got)
	}
	_ = Count(q, row.ID, 1, 2)
	if err := SetCancellable(q, row.ID, CannotCancel); err != nil {
		t.Fatal(err)
	}
	if got, _ := Get(q, row.ID); got.Cancellable || got.Progress == nil {
		t.Fatalf("past the point of no return: %+v", got)
	}
	_, _ = End(q, row.ID, Cancelled, "The move was cancelled.", 20)
	if got, _ := Get(q, row.ID); got.Progress != nil || got.Listed()["cancellable"] != false || got.Listed()["progress"] != nil {
		t.Fatalf("an ended action counts no more: %+v", got.Listed())
	}
}
