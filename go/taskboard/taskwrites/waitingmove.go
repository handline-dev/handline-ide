package taskwrites

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
)

// CommitWaitingDeviceMove transfers a waiting task without touching its agent's session.
func CommitWaitingDeviceMove(tx *sql.Tx, tell Teller, in DeviceMove) (DeviceMoved, error) {
	task, err := db.GetTask(tx, in.Task)
	if err != nil {
		return DeviceMoved{}, err
	}
	if err := checkWaitingMove(tx, task, in); err != nil {
		return DeviceMoved{}, err
	}
	if _, _, _, _, err := workrefs.Current(tx, task.ID); err != nil {
		return DeviceMoved{}, err
	}
	copy, err := workrefs.CurrentRow(tx, task.ID)
	if err != nil {
		return DeviceMoved{}, err
	}
	if copy.Folder == "" {
		copy.SHA = ""
	}
	if !in.SourceOffline && copy.ReportedSHA != "" && copy.ReportedSHA != copy.SHA {
		return DeviceMoved{}, refusal("the source reported newer work while the task was moving; try again")
	}
	heldCopy := copy
	if heldCopy.SHA == "" {
		heldCopy, err = workrefs.Previous(tx, task.ID, in.Claim)
		if err != nil {
			return DeviceMoved{}, err
		}
	}
	if in.Note != "" {
		in.Note = moveCopyNote(in, heldCopy.SHA, heldCopy.CopiedAt)
	}
	moved, err := db.MoveTask(tx, task.ID, in.From, in.To, in.Claim, "", in.Person)
	if err != nil {
		return DeviceMoved{}, err
	}
	if !moved {
		return DeviceMoved{}, refusal("the task moved already")
	}
	if err := workrefs.Close(tx, task.ID, in.Claim, copy.SHA, in.At); err != nil {
		return DeviceMoved{}, err
	}
	if _, _, _, _, err := workrefs.Current(tx, task.ID); err != nil {
		return DeviceMoved{}, err
	}
	out := DeviceMoved{Holder: task.Acting}
	if !in.WaitingCurrent {
		out, err = sendWaitingToHelper(tx, tell, task, in)
		if err != nil {
			return out, err
		}
	}
	if in.Note != "" {
		out.Comment, err = db.AddComment(tx, task.ID, "daemon", in.Note)
		if err != nil {
			return out, err
		}
	}
	err = addEvent(tx, in.Person, "task_device_moved", kv{"task_id", task.ID}, kv{"from", in.From}, kv{"to", in.To}, kv{"claim", in.Claim + 1}, kv{"at", float64(time.Now().UnixNano()) / 1e9})
	return out, err
}

func checkWaitingMove(tx *sql.Tx, task *db.Task, in DeviceMove) error {
	if task == nil || task.Ended() || task.Acting != in.Holder || !actor.IsPerson(in.Person) || task.QueuedBy.String == "" {
		return refusal("the waiting task changed while it was moving")
	}
	person := task.RunAs.String
	if person == "" {
		var err error
		person, err = addr.OwnerOf(tx, task.Acting)
		if err != nil {
			return err
		}
	}
	if person != in.Person {
		return refusal("Only the person this agent works for can send a task that is still waiting.")
	}
	waits, err := db.TaskWaits(tx, task.ID)
	if err != nil {
		return err
	}
	if waits {
		return refusal("the task waits on another task")
	}
	current, held, err := db.CurrentTask(tx, task.Acting)
	if err != nil {
		return err
	}
	if in.WaitingCurrent != (held && current == task.ID) || in.WaitingCurrent && team.HasTerminal(tx, task.Acting) {
		return refusal("the task started while it was moving")
	}
	if in.WaitingCurrent {
		unstarted, err := workrefs.Unstarted(tx, task.ID, task.Claim)
		if err != nil {
			return err
		}
		if !unstarted {
			return refusal("the task started while it was moving")
		}
	}
	return nil
}

func sendWaitingToHelper(tx *sql.Tx, tell Teller, task *db.Task, in DeviceMove) (DeviceMoved, error) {
	origin, err := paths.HiredFrom(tx, task.Acting)
	if err != nil {
		return DeviceMoved{}, err
	}
	if origin == "" {
		origin = task.Acting
	}
	helper, err := team.NewSeat(tx, origin, in.At)
	if err != nil {
		return DeviceMoved{}, err
	}
	if err := team.SetHiredFor(tx, helper, task.ID); err != nil {
		return DeviceMoved{}, err
	}
	handover := Handover{Task: task.ID, By: in.Person, From: task.Acting, To: helper, Title: task.Title}
	_, _, brief, err := db.TaskBrief(tx, task.ID)
	if err != nil {
		return DeviceMoved{}, err
	}
	body := fmt.Sprintf("T%d moved to you: %s\n\n%s\n\n%s", task.ID, task.Title, team.TempInstructions(origin), brief)
	if in.Note != "" {
		body += "\n\n" + in.Note
	}
	asked, err := tell.TaskAsk(tx, AskReq{From: in.Person, To: helper, Kind: "task", System: true,
		Body: body,
		Within: func(rid int64) error {
			handover.RID = rid
			const deliverNow = false
			return moveTaskWithDelivery(tx, tell, &handover, in.Note, deliverNow)
		}})
	if err != nil {
		return DeviceMoved{}, err
	}
	if !asked.OK {
		return DeviceMoved{}, refusal(asked.Msg)
	}
	if _, err := db.AddEvent(tx, origin, db.HiredEventKind, db.KV{K: "seat", V: helper}, db.KV{K: "task_id", V: task.ID}); err != nil {
		return DeviceMoved{}, err
	}
	return DeviceMoved{Holder: helper, Handover: &handover, Asked: asked}, nil
}
