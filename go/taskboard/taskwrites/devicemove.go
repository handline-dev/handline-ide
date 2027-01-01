package taskwrites

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
)

// DeviceMove is the already-authorized, prepared move of a task.
type DeviceMove struct {
	Task, Claim            int64
	From, To, Person, Note string
	Holder                 string
	FromName               string
	Edits                  string
	SourceOffline          bool
	WaitingCurrent         bool
	FromSession            bool
	Self                   string
	At                     int64
}

// DeviceMoved is what the caller tells after committing the transaction.
type DeviceMoved struct {
	Holder   string
	Handover *Handover
	Asked    *Asked
	Comment  int64
}

// CommitDeviceMove changes the claim, fences the old session and transfers the holder as one transaction.
// The caller checks the person's authority and both devices, and rolls the transaction back on any error.
func CommitDeviceMove(tx *sql.Tx, tell Teller, dropSession func(*sql.Tx, string, string) error, in DeviceMove) (DeviceMoved, error) {
	t, err := getTask(tx, in.Task)
	if err != nil {
		return DeviceMoved{}, err
	}
	if t == nil || t.done() || t.DiscardedBy.Valid || actor.KindOf(t.Acting) != actor.Agent {
		return DeviceMoved{}, refusal("the task is not held by a working agent")
	}
	if t.Acting != in.Holder {
		return DeviceMoved{}, refusal("the task holder changed while it was moving")
	}
	current, held, err := db.CurrentTask(tx, t.Acting)
	if err != nil {
		return DeviceMoved{}, err
	}
	if !held || current != in.Task {
		return DeviceMoved{}, refusal("the task is not the agent's current task")
	}
	holder, err := team.SeatFor(tx, t.Acting, in.Person, in.At)
	if err != nil {
		return DeviceMoved{}, err
	}
	owner, err := addr.OwnerOf(tx, holder)
	if err != nil {
		return DeviceMoved{}, err
	}
	runAs := ""
	if holder == t.Acting && owner != in.Person {
		runAs = in.Person
	}
	_, _, _, _, err = workrefs.Current(tx, in.Task)
	if err != nil {
		return DeviceMoved{}, err
	}
	copy, err := workrefs.CurrentRow(tx, in.Task)
	if err != nil {
		return DeviceMoved{}, err
	}
	if copy.Folder == "" {
		copy.SHA = ""
	}
	heldCopy := copy
	if heldCopy.SHA == "" {
		heldCopy, err = workrefs.Previous(tx, in.Task, in.Claim)
		if err != nil {
			return DeviceMoved{}, err
		}
	}
	in.Note = moveCopyNote(in, heldCopy.SHA, heldCopy.CopiedAt)
	var moved bool
	if in.FromSession {
		moved, err = db.MoveTaskFromSession(tx, in.Task, in.Holder, in.From, in.To, in.Self, in.Claim, runAs, in.Person)
	} else {
		moved, err = db.MoveTask(tx, in.Task, in.From, in.To, in.Claim, runAs, in.Person)
	}
	if err != nil {
		return DeviceMoved{}, err
	}
	if !moved {
		return DeviceMoved{}, refusal("the task moved already")
	}
	if err := workrefs.Close(tx, in.Task, in.Claim, copy.SHA, in.At); err != nil {
		return DeviceMoved{}, err
	}
	if in.Edits != "" {
		if err := workrefs.NoteEdits(tx, in.Task, in.Claim, in.Edits); err != nil {
			return DeviceMoved{}, err
		}
	}
	if _, _, _, _, err := workrefs.Current(tx, in.Task); err != nil {
		return DeviceMoved{}, err
	}
	if err := dropSession(tx, t.Acting, in.From); err != nil {
		return DeviceMoved{}, err
	}
	out := DeviceMoved{Holder: holder}
	if holder == t.Acting {
		if err := sessionstate.ForgetConversation(tx, holder); err != nil {
			return out, err
		}
		if err := queueMovedTask(tx, in.Task, holder, t.Title); err != nil {
			return out, err
		}
	} else {
		h := Handover{Task: in.Task, By: in.Person, From: t.Acting, To: holder, Title: t.Title}
		asked, err := tell.TaskAsk(tx, AskReq{From: in.Person, To: holder, Kind: "task", System: true,
			Body: fmt.Sprintf("T%d moved to you: %s\n\n%s", in.Task, t.Title, in.Note),
			Within: func(rid int64) error {
				h.RID = rid
				const deliverNow = false
				return moveTaskWithDelivery(tx, tell, &h, in.Note, deliverNow)
			}})
		if err != nil {
			return out, err
		}
		if !asked.OK {
			return out, refusal(asked.Msg)
		}
		out.Handover, out.Asked = &h, asked
	}
	out.Comment, err = db.AddComment(tx, in.Task, "daemon", in.Note)
	if err != nil {
		return out, err
	}
	err = addEvent(tx, in.Person, "task_device_moved", kv{"task_id", in.Task}, kv{"from", in.From}, kv{"to", in.To}, kv{"claim", in.Claim + 1}, kv{"at", float64(time.Now().UnixNano()) / 1e9})
	return out, err
}

func queueMovedTask(tx *sql.Tx, task int64, holder, title string) error {
	waits, err := db.TaskWaits(tx, task)
	if err != nil || waits {
		return err
	}
	requests, err := db.TaskRequests(tx, task)
	if err != nil {
		return err
	}
	for _, request := range requests {
		if request.Target == holder && request.State == "queued" && !request.DeliveredAt.Valid {
			return nil
		}
	}
	body := fmt.Sprintf("T%d (%s) moved to this device and is still yours: carry on with it.", task, title)
	rid, err := db.AddRequest(tx, db.NewRequest{Requester: db.NoticeRequester, Target: holder, Body: body, Kind: "say"})
	if err != nil {
		return err
	}
	if _, err := db.MarkSendNow(tx, rid); err != nil {
		return err
	}
	if err := db.LinkRequest(tx, task, rid); err != nil {
		return err
	}
	_, err = db.AddEvent(tx, holder, "task_resume_notice", db.KV{K: "task_id", V: task}, db.KV{K: "request_id", V: rid})
	return err
}

func moveCopyNote(in DeviceMove, sha string, copiedAt int64) string {
	if !in.SourceOffline || in.FromName == "" {
		return in.Note
	}
	return in.Note + offlineCopyNote(in.FromName, sha, copiedAt)
}

func offlineCopyNote(name, sha string, copiedAt int64) string {
	if sha == "" {
		return fmt.Sprintf(" Its commits stay on %s.", name)
	}
	if copiedAt != 0 {
		return fmt.Sprintf(" It starts from the copy of %s (%s); later commits stay on %s.", time.Unix(copiedAt, 0).UTC().Format(time.RFC3339), sha, name)
	}
	return fmt.Sprintf(" It starts from %s; later commits stay on %s.", sha, name)
}
