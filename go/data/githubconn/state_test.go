package githubconn

import (
	"testing"

	"github.com/handline/handline/go/data/github"
)

func TestEveryStateAndEventHasAStepOrRefusal(t *testing.T) {
	for _, row := range []Row{
		{State: NotConnected}, {State: Connected, Conn: "1-aa", Last: 1},
		{State: Refused, Conn: "1-aa", Last: 1}, {State: Disconnecting, Conn: "1-aa", Last: 1},
	} {
		for _, test := range []struct {
			event   Event
			allowed bool
		}{
			{Event{Kind: Connect, Attempt: "2-bb"}, row.State != Disconnecting},
			{Event{Kind: Cancel, Attempt: "2-bb"}, false},
			{Event{Kind: Disconnect}, row.State == Connected || row.State == Refused},
			{Event{Kind: Report}, true},
		} {
			_, err := Step(row, test.event)
			if (err == nil) != test.allowed {
				t.Errorf("%s + %s: %v", row.State, test.event.Kind, err)
			}
		}
		row.Attempt, row.AttemptAt, row.Last = "2-bb", 9, 2
		if _, err := Step(row, Event{Kind: Cancel, Attempt: "2-bb"}); err != nil {
			t.Fatalf("%s cancel: %v", row.State, err)
		}
		if _, err := Step(row, Event{Kind: Connect, Attempt: "3-cc"}); err == nil {
			t.Fatalf("%s began twice", row.State)
		}
	}
}

func TestReportsFenceCancelledAndDisconnectedLogins(t *testing.T) {
	old := github.Who{ID: 4, Login: "old", Conn: "4-aa"}
	newer := github.Who{ID: 5, Login: "new", Conn: "5-bb"}
	row := Row{State: Connected, Conn: old.Conn, ID: old.ID, Login: old.Login, Last: 4}
	started, err := Step(row, Event{Kind: Connect, Attempt: newer.Conn, At: 10})
	if err != nil {
		t.Fatal(err)
	}
	disconnecting, err := Step(started.Row, Event{Kind: Disconnect})
	if err != nil || !disconnecting.Drop || disconnecting.Through != 5 {
		t.Fatalf("disconnect %+v %v", disconnecting, err)
	}
	unread, err := Step(disconnecting.Row, Event{Kind: Report, Unread: true})
	if err != nil || unread.Row.State != Disconnecting || !unread.Drop || unread.Through != 5 {
		t.Fatalf("unreadable %+v %v", unread, err)
	}
	for _, who := range []github.Who{old, newer} {
		got, err := Step(disconnecting.Row, Event{Kind: Report, Present: true, Who: who})
		if err != nil || got.Row.State != Disconnecting || !got.Drop || got.Through != 5 {
			t.Fatalf("report %+v: %+v %v", who, got, err)
		}
	}
	empty, err := Step(disconnecting.Row, Event{Kind: Report})
	if err != nil || empty.Row.State != NotConnected || empty.Row.Conn != "" {
		t.Fatalf("empty %+v %v", empty, err)
	}
	late, err := Step(empty.Row, Event{Kind: Report, Present: true, Who: newer})
	if err != nil || late.Row.State != NotConnected || !late.Drop || late.Through != 5 {
		t.Fatalf("late %+v %v", late, err)
	}
}

func TestMissingAndUnknownReportsKeepTheRightIdentity(t *testing.T) {
	who := github.Who{ID: 7, Login: "person", Conn: "7-aabb"}
	row := Row{State: Connected, Conn: who.Conn, ID: who.ID, Login: who.Login, Last: 7}
	unread, err := Step(row, Event{Kind: Report, Unread: true})
	if err != nil || unread.Row != row || unread.Drop {
		t.Fatalf("unreadable %+v %v", unread, err)
	}
	absent, err := Step(row, Event{Kind: Report})
	if err != nil || absent.Row.State != NotConnected || absent.Row.Conn != who.Conn {
		t.Fatalf("absent %+v %v", absent, err)
	}
	back, err := Step(absent.Row, Event{Kind: Report, Present: true, Who: who})
	if err != nil || back.Row.State != Connected || back.Drop {
		t.Fatalf("back %+v %v", back, err)
	}
	legacy := who
	legacy.Conn = ""
	kept, err := Step(row, Event{Kind: Report, Present: true, Who: legacy, Legacy: true})
	if err != nil || kept.Row.Conn != who.Conn || kept.Drop {
		t.Fatalf("legacy %+v %v", kept, err)
	}
	unknown := github.Who{ID: 9, Login: "other", Conn: "9-aabb"}
	adopted, err := Step(row, Event{Kind: Report, Present: true, Who: unknown})
	if err != nil || adopted.Row.Conn != unknown.Conn || adopted.Row.Last != 9 {
		t.Fatalf("adopted %+v %v", adopted, err)
	}
	if _, err := Step(adopted.Row, Event{Kind: Connect, Attempt: "10-ab"}); err != nil {
		t.Fatal(err)
	}
}
