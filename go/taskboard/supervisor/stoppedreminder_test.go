package supervisor

import (
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
)

func TestStoppedTaskReminderAtTenMinutes(t *testing.T) {
	for _, closed := range []bool{false, true} {
		t.Run(map[bool]string{false: "open", true: "closed"}[closed], func(t *testing.T) {
			r := newRig(t)
			r.agentUp("bob")
			request := r.task("bob", r.k("alice"), "work")
			_, err := r.DeliverQueued(r.DB, r.k("bob"))
			r.must(err)
			tasks, err := db.TasksForRequest(r.DB, request)
			r.must(err)
			const held = true
			r.must(db.SetCurrentTask(r.DB, r.k("bob"), tasks[0].ID, held))
			if closed {
				r.must(sessiontest.Close(r.DB, r.k("bob"), ""))
			}
			sent, err := r.NudgeStoppedTask(r.DB, r.k("bob"), r.clock+NudgeAfterS-1)
			r.must(err)
			if sent {
				t.Fatal("reminded before ten minutes")
			}
			sent, err = r.NudgeStoppedTask(r.DB, r.k("bob"), r.clock+NudgeAfterS)
			r.must(err)
			if !sent {
				t.Fatal("no reminder at ten minutes")
			}
			sent, err = r.NudgeStoppedTask(r.DB, r.k("bob"), r.clock+NudgeAfterS+1)
			r.must(err)
			if sent {
				t.Fatal("reminded twice in one idle spell")
			}
		})
	}
}

func TestStoppedReminderCountsOnlyLandedRemindersWithoutTaskWork(t *testing.T) {
	r := newRig(t)
	r.agentUp("bob")
	head := r.task("bob", r.k("alice"), "work")
	_, err := r.DeliverQueued(r.DB, r.k("bob"))
	r.must(err)
	tasks, err := db.TasksForRequest(r.DB, head)
	r.must(err)
	const held = true
	r.must(db.SetCurrentTask(r.DB, r.k("bob"), tasks[0].ID, held))
	for count := int64(1); count <= 3; count++ {
		r.clock += NudgeAfterS
		sent, err := r.NudgeStoppedTask(r.DB, r.k("bob"), r.clock)
		r.must(err)
		if !sent {
			t.Fatalf("reminder %d was not queued", count)
		}
		rid, err := db.Cursor(r.DB, "stopped_reminder:"+r.k("bob"))
		r.must(err)
		r.must(db.MarkLanded(r.DB, rid))
		r.clock++
		r.turnEnded("bob", r.clock)
		_, err = r.NudgeStoppedTask(r.DB, r.k("bob"), r.clock)
		r.must(err)
		if got := r.nudgeCount(r.DB, r.k("bob"), head); got != count {
			t.Fatalf("after reminder %d: count %d", count, got)
		}
	}
	_, err = db.AddComment(r.DB, tasks[0].ID, r.k("bob"), "on it")
	r.must(err)
	if got := r.nudgeCount(r.DB, r.k("bob"), head); got != 0 {
		t.Fatalf("task work did not reset reminders: %d", got)
	}
}

func TestTaskWorkBeforeReminderSettlementDoesNotCountTheOldReminder(t *testing.T) {
	r := newRig(t)
	r.agentUp("bob")
	head := r.task("bob", r.k("alice"), "work")
	_, err := r.DeliverQueued(r.DB, r.k("bob"))
	r.must(err)
	tasks, err := db.TasksForRequest(r.DB, head)
	r.must(err)
	const held = true
	r.must(db.SetCurrentTask(r.DB, r.k("bob"), tasks[0].ID, held))
	r.clock += NudgeAfterS
	sent, err := r.NudgeStoppedTask(r.DB, r.k("bob"), r.clock)
	r.must(err)
	if !sent {
		t.Fatal("reminder was not queued")
	}
	rid, err := db.Cursor(r.DB, "stopped_reminder:"+r.k("bob"))
	r.must(err)
	r.must(db.MarkLanded(r.DB, rid))
	_, err = db.AddComment(r.DB, tasks[0].ID, r.k("bob"), "on it")
	r.must(err)
	r.clock++
	r.turnEnded("bob", r.clock)
	_, err = r.NudgeStoppedTask(r.DB, r.k("bob"), r.clock)
	r.must(err)
	if got := r.nudgeCount(r.DB, r.k("bob"), head); got != 0 {
		t.Fatalf("old reminder counted after work: %d", got)
	}
}

func TestPendingReminderIsTakenBackWhenTaskWaitsOnAnAsk(t *testing.T) {
	r := newRig(t)
	r.agentUp("bob")
	head := r.task("bob", r.k("alice"), "work")
	_, err := r.DeliverQueued(r.DB, r.k("bob"))
	r.must(err)
	tasks, err := db.TasksForRequest(r.DB, head)
	r.must(err)
	const held = true
	r.must(db.SetCurrentTask(r.DB, r.k("bob"), tasks[0].ID, held))
	r.Agents = deafAgents{r.Agents.(*sessionAgents)}
	r.clock += NudgeAfterS
	_, err = r.NudgeStoppedTask(r.DB, r.k("bob"), r.clock)
	r.must(err)
	rid, err := db.Cursor(r.DB, "stopped_reminder:"+r.k("bob"))
	r.must(err)
	ask := r.ask("bob", r.k("alice"), "question", "ask")
	r.must(db.LinkRequest(r.DB, tasks[0].ID, ask))
	_, err = r.NudgeForgottenResolve(r.DB, r.k("bob"), mustState(r, r.k("bob")), r.clock)
	r.must(err)
	request, err := db.GetRequest(r.DB, rid)
	r.must(err)
	if request == nil || request.State == "queued" {
		t.Fatalf("reminder was not taken back: %+v", request)
	}
}

func TestReminderAndItsCountAreAtomic(t *testing.T) {
	for _, failCount := range []bool{false, true} {
		t.Run(map[bool]string{false: "queue", true: "count"}[failCount], func(t *testing.T) {
			r := newRig(t)
			r.agentUp("bob")
			head := r.task("bob", r.k("alice"), "work")
			_, err := r.DeliverQueued(r.DB, r.k("bob"))
			r.must(err)
			tasks, err := db.TasksForRequest(r.DB, head)
			r.must(err)
			const held = true
			r.must(db.SetCurrentTask(r.DB, r.k("bob"), tasks[0].ID, held))
			r.clock += NudgeAfterS
			if failCount {
				sent, err := r.NudgeStoppedTask(r.DB, r.k("bob"), r.clock)
				r.must(err)
				if !sent {
					t.Fatal("reminder not queued")
				}
				rid, err := db.Cursor(r.DB, "stopped_reminder:"+r.k("bob"))
				r.must(err)
				r.must(db.MarkLanded(r.DB, rid))
				_, err = r.DB.Exec("CREATE TRIGGER fail_reminder BEFORE INSERT ON cursors WHEN NEW.name LIKE 'stopped_reminder_counted:%' BEGIN SELECT RAISE(ABORT, 'stop'); END")
				r.must(err)
			} else {
				_, err = r.DB.Exec("CREATE TRIGGER fail_reminder BEFORE INSERT ON cursors WHEN NEW.name LIKE 'stopped_reminder_task:%' BEGIN SELECT RAISE(ABORT, 'stop'); END")
				r.must(err)
			}
			_, err = r.NudgeStoppedTask(r.DB, r.k("bob"), r.clock)
			if err == nil {
				t.Fatal("the injected write failure was lost")
			}
			if got := r.nudgeCount(r.DB, r.k("bob"), head); got != 0 {
				t.Fatalf("count survived rollback: %d", got)
			}
			if !failCount {
				var count int
				r.must(r.DB.QueryRow("SELECT COUNT(*) FROM requests WHERE body LIKE 'T1 (%' AND requester = ?", db.NoticeRequester).Scan(&count))
				if count != 0 {
					t.Fatalf("queued reminder survived rollback: %d", count)
				}
			}
		})
	}
}
