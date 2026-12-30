package tick

import (
	"testing"

	"github.com/handline/handline/go/data/db"
)

func TestOwnerWaitPausesOnceResumesAndClosesOnHandoff(t *testing.T) {
	tk, _, box, ports := timebox(t)
	task := newTask(t, tk, "a", "boss", 100)
	ports.doing[task] = true
	ports.ownerWait = map[string]bool{}
	box.SweepTaskTimeouts(tk, 1000)
	ports.ownerWait["a"] = true
	box.SweepTaskTimeouts(tk, 1040)
	box.SweepTaskTimeouts(tk, 1500)
	row, _ := db.GetTask(tk.Q, task)
	if row.TimeoutAt.Valid || len(ports.batched) != 0 || countEvents(t, tk, "a", "owner_wait") != 1 {
		t.Fatalf("waiting must pause once without a notice: %+v %v", row, ports.batched)
	}
	ports.ownerWait["a"] = false
	box.SweepTaskTimeouts(tk, 1500)
	row, _ = db.GetTask(tk.Q, task)
	if row.TimeoutAt.Int64 != 1560 || countEvents(t, tk, "a", "owner_wait") != 2 {
		t.Fatalf("resuming must retain 60 seconds: %+v", row)
	}
	ports.ownerWait["a"] = true
	box.SweepTaskTimeouts(tk, 1510)
	if _, err := tk.Q.Exec("UPDATE tasks SET owner = 'b' WHERE id = ?", task); err != nil {
		t.Fatal(err)
	}
	box.SweepTaskTimeouts(tk, 1520)
	if countEvents(t, tk, "a", "owner_wait") != 4 || len(must(db.OwnerWaitsOn(tk.Q))) != 0 {
		t.Fatal("handoff must close the old holder's wait")
	}
}
