package sessionstate

import (
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/storetest"
)

func str(value string) *string { return &value }

func TestEndModelRestorationAndProjection(t *testing.T) {
	for _, edited := range []bool{false, true} {
		t.Run(map[bool]string{false: "unchanged", true: "edited later"}[edited], func(t *testing.T) {
			q := storetest.Open(t)
			if _, err := q.Exec("INSERT INTO workspaces(id,name,folder,created_at) VALUES(1,'w','/work',1)"); err != nil {
				t.Fatal(err)
			}
			if _, err := q.Exec("INSERT INTO agents(id,workspace,name,owner,created_at,model,vendor,account) VALUES(1,1,'agent','p1',1,'old','one','pinned')"); err != nil {
				t.Fatal(err)
			}
			end, _, err := AskEnd(q, End{Agent: "a1", ID: "first", Step: "starting", StepAt: 100, Why: "forced", AskedBy: "p1", Next: "fresh", NextAccount: "other", NextModel: "new"}, EndNow)
			if err != nil || end == nil {
				t.Fatalf("ask: %+v %v", end, err)
			}
			end, err = ApplyEndModel(q, *end, func(tx db.Q) ([]EndModelChange, error) {
				_, err := tx.Exec("UPDATE agents SET model='new',vendor='two',account=NULL WHERE id=1")
				return []EndModelChange{{ID: 1, Column: "model", Was: str("old"), Now: str("new")}, {ID: 1, Column: "vendor", Was: str("one"), Now: str("two")}, {ID: 1, Column: "account", Was: str("pinned")}}, err
			})
			if err != nil || end == nil || end.Applied == "" {
				t.Fatalf("apply: %+v %v", end, err)
			}
			if edited {
				if _, err := q.Exec("UPDATE agents SET model='person' WHERE id=1"); err != nil {
					t.Fatal(err)
				}
			}
			var projected string
			if err := WithoutEndModel(q, *end, func(tx db.Q) error {
				return tx.QueryRow("SELECT model FROM agents WHERE id=1").Scan(&projected)
			}); err != nil {
				t.Fatal(err)
			}
			want := "old"
			if edited {
				want = "person"
			}
			if projected != want {
				t.Fatalf("projection %q, want %q", projected, want)
			}
			var actual string
			if err := q.QueryRow("SELECT model FROM agents WHERE id=1").Scan(&actual); err != nil || actual == "old" && !edited {
				t.Fatalf("projection escaped transaction: %q %v", actual, err)
			}
			stop := End{Agent: "a1", ID: "stop", Step: "starting", StepAt: 101, Why: "stop", AskedBy: "p1", Next: "nothing"}
			end, outcome, err := AskEnd(q, stop, EndNow)
			if err != nil || outcome != EndChanged || end.Applied != "" {
				t.Fatalf("stop: %+v %s %v", end, outcome, err)
			}
			if err := q.QueryRow("SELECT model FROM agents WHERE id=1").Scan(&actual); err != nil || actual != want {
				t.Fatalf("restored: %q want %q: %v", actual, want, err)
			}
			var vendor string
			var account *string
			if err := q.QueryRow("SELECT vendor,account FROM agents WHERE id=1").Scan(&vendor, &account); err != nil {
				t.Fatal(err)
			}
			if !edited && (vendor != "one" || account == nil || *account != "pinned") || edited && (vendor != "two" || account != nil) {
				t.Fatalf("restoration was not all-or-nothing: vendor=%q account=%v", vendor, account)
			}
		})
	}
}

func TestEndLaunchFenceAndWinningStart(t *testing.T) {
	q := storetest.Open(t)
	if _, err := q.Exec("INSERT INTO workspaces(id,name,folder,created_at) VALUES(1,'w','/work',1)"); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO agents(id,workspace,name,owner,created_at,model) VALUES(1,1,'agent','p1',1,'old')"); err != nil {
		t.Fatal(err)
	}
	end, _, err := AskEnd(q, End{Agent: "a1", ID: "first", Step: "starting", StepAt: 100, Why: "forced", AskedBy: "p1", Next: "fresh", NextModel: "new"}, EndNow)
	if err != nil || end == nil {
		t.Fatalf("ask: %+v %v", end, err)
	}
	end, err = ApplyEndModel(q, *end, func(tx db.Q) ([]EndModelChange, error) {
		_, err := tx.Exec("UPDATE agents SET model='new' WHERE id=1")
		return []EndModelChange{{ID: 1, Column: "model", Was: str("old"), Now: str("new")}}, err
	})
	if err != nil || end == nil {
		t.Fatalf("apply: %+v %v", end, err)
	}
	if marked, err := MarkEndLaunch(q, *end); err != nil || !marked {
		t.Fatalf("mark: %v %v", marked, err)
	}
	if stop, err := CompleteEndStart(q, "a1", end, 101, nil, ""); err != nil || stop {
		t.Fatalf("finish: %v %v", stop, err)
	}
	var model string
	if err := q.QueryRow("SELECT model FROM agents WHERE id=1").Scan(&model); err != nil || model != "new" {
		t.Fatalf("winner model: %q %v", model, err)
	}
	if current, err := CurrentEnd(q, "a1"); err != nil || current != nil {
		t.Fatalf("end: %+v %v", current, err)
	}
}

func TestStartedSessionKeepsTheNewerEnd(t *testing.T) {
	for _, next := range []string{"nothing", "fresh"} {
		t.Run(next, func(t *testing.T) {
			q := storetest.Open(t)
			end, _, err := AskEnd(q, End{Agent: "a", ID: "first", Step: "starting", StepAt: 100, Why: "restart", AskedBy: "p1", Next: "resume"}, EndNow)
			if err != nil || end == nil {
				t.Fatalf("ask: %+v %v", end, err)
			}
			if marked, err := MarkEndLaunch(q, *end); err != nil || !marked {
				t.Fatalf("mark: %v %v", marked, err)
			}
			requested := End{Agent: "a", ID: "new", Step: "starting", StepAt: 101, Why: "stop", AskedBy: "p1", Next: next, NextAccount: "other"}
			if next == "fresh" {
				requested.Why = "forced"
			}
			newer, outcome, err := AskEnd(q, requested, EndNow)
			if err != nil || outcome != EndChanged {
				t.Fatalf("replace: %+v %s %v", newer, outcome, err)
			}
			if marked, err := MarkEndLaunch(q, *end); err != nil || marked {
				t.Fatalf("stale mark: %v %v", marked, err)
			}
			kept := ""
			stop, err := CompleteEndStart(q, "a", end, 102, func(_ db.Q, newer End) error { kept = newer.NextAccount; return nil }, "")
			if err != nil || stop != (next == "nothing") {
				t.Fatalf("finish: %v %v", stop, err)
			}
			current, err := CurrentEnd(q, "a")
			if next == "nothing" && (err != nil || current == nil || current.Step != "ending" || current.Next != next) {
				t.Fatalf("newer stop: %+v %v", current, err)
			}
			if next == "fresh" && (err != nil || current != nil || kept != "other") {
				t.Fatalf("newer move: %+v kept=%q %v", current, kept, err)
			}
		})
	}
}

func TestReplacementUsesEndIdentityAcrossStepChanges(t *testing.T) {
	q := storetest.Open(t)
	end, _, err := AskEnd(q, End{Agent: "a", ID: "first", Step: "saving_note", StepAt: 100, Why: "context", AskedBy: "daemon", Next: "wait"}, EndNow)
	if err != nil || end == nil {
		t.Fatalf("ask: %+v %v", end, err)
	}
	newer, err := ClaimEnd(q, *end)
	if err != nil || newer == nil {
		t.Fatalf("claim: %+v %v", newer, err)
	}
	requested := End{Agent: "a", ID: "other", Step: "ending", StepAt: 101, Why: "forced", AskedBy: "p1", Next: "fresh", NextAccount: "account"}
	changed, outcome, err := ReplaceEndByIDWith(q, *end, requested, nil)
	if err != nil || outcome != EndChanged || changed == nil || changed.NextAccount != "account" {
		t.Fatalf("same identity: %+v %s %v", changed, outcome, err)
	}
	if deleted, err := DeleteEnd(q, *changed); err != nil || !deleted {
		t.Fatalf("delete: %v %v", deleted, err)
	}
	if changed, outcome, err := ReplaceEndByIDWith(q, *end, requested, nil); err != nil || changed != nil || outcome != "" {
		t.Fatalf("finished end reopened: %+v %s %v", changed, outcome, err)
	}
}

func TestWakeLaunchAndEndMarkCommitTogether(t *testing.T) {
	q := storetest.Open(t)
	end, _, err := AskEnd(q, End{Agent: "a", ID: "first", Step: "starting", StepAt: 100, Why: "restart", AskedBy: "p1", Next: "fresh"}, EndNow)
	if err != nil || end == nil {
		t.Fatalf("end: %+v %v", end, err)
	}
	launch := db.WakeLaunch{Agent: "a", ID: "wake", Request: 123, Notices: "[]", At: 101}
	if kept, err := BeginWakeLaunch(q, launch, end); err != nil || !kept {
		t.Fatalf("begin: %v %v", kept, err)
	}
	current, err := CurrentEnd(q, "a")
	if err != nil || current.LaunchRev != end.Rev {
		t.Fatalf("mark: %+v %v", current, err)
	}
	if _, err := q.Exec("UPDATE session_ends SET launch_rev=0 WHERE agent='a'"); err != nil {
		t.Fatal(err)
	}
	if kept, err := BeginWakeLaunch(q, db.WakeLaunch{Agent: "a", ID: "other", Notices: "[]", At: 102}, end); err != nil || kept {
		t.Fatalf("duplicate: %v %v", kept, err)
	}
	current, err = CurrentEnd(q, "a")
	if err != nil || current.LaunchRev != 0 {
		t.Fatalf("duplicate left a mark: %+v %v", current, err)
	}
	stored, err := db.WakeLaunchOf(q, "a")
	if err != nil || stored == nil || stored.ID != "wake" || stored.Request != 123 {
		t.Fatalf("stored launch: %+v %v", stored, err)
	}
	if deleted, err := db.DeleteWakeLaunch(q, "a", "other"); err != nil || deleted {
		t.Fatalf("wrong delete: %v %v", deleted, err)
	}
	if deleted, err := db.DeleteWakeLaunch(q, "a", "wake"); err != nil || !deleted {
		t.Fatalf("delete: %v %v", deleted, err)
	}
}

func TestAStopBeforeWakeReservationPreventsTheLaunch(t *testing.T) {
	q := storetest.Open(t)
	end, _, err := AskEnd(q, End{Agent: "a", ID: "stop", Step: "starting", StepAt: 1, Why: "stop", AskedBy: "p1", Next: "nothing"}, EndNow)
	if err != nil || end == nil {
		t.Fatalf("stop=%+v err=%v", end, err)
	}
	if kept, err := BeginWakeLaunch(q, db.WakeLaunch{Agent: "a", ID: "wake", Notices: "[]", At: 2}, nil); err != nil || kept {
		t.Fatalf("wake kept=%v err=%v", kept, err)
	}
	if launch, err := db.WakeLaunchOf(q, "a"); err != nil || launch != nil {
		t.Fatalf("wake=%+v err=%v", launch, err)
	}
}
