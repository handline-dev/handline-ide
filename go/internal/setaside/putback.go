package setaside

import (
	"context"
	"database/sql"
	"errors"

	"github.com/handline/handline/go/data/asideboard"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

// Result is what became of an item: the row it is on this board, or why it was not put back.
type Result struct {
	Kind  string `json:"kind"`
	ID    int64  `json:"id"`
	NewID int64  `json:"new_id,omitempty"`
	Why   string `json:"why,omitempty"`
}

// DoneText leads a done put back, which comes back as a comment on its task: the task's state stays the current board's own.
const DoneText = "Done on the set-aside board: "

// PutBack enters every item List finds on cur as new rows, each as written there by its writer at its time: a task as a draft for its
// owner (nobody is asked until it is queued), a comment under its task, a done as a comment on its task, a person's message as a message
// delivered and read. Tasks go first, so a comment goes under the task it became; a comment or a done whose task is not on this board is
// refused. Each item is its own write, kept in put_back; a refused one is kept there with no row, so it is not tried again.
func PutBack(cur *sql.DB, src Source, board string) (put, refused []Result, err error) {
	l, err := List(cur, src, board)
	if err != nil {
		return nil, nil, err
	}
	return PutBackListed(cur, board, l)
}

// PutBackListed is PutBack of l, what List found on board: it writes only cur, so a caller can hold its writes for it alone.
func PutBackListed(cur *sql.DB, board string, l Listing) (put, refused []Result, err error) {
	became := map[int64]int64{} // a task put back by this call: its new id
	put, refused = []Result{}, []Result{}
	for _, it := range l.Items {
		r := Result{Kind: it.Kind, ID: it.ID}
		task := it.TaskHere
		if id, ok := became[it.Task]; ok && task == nil {
			task = &id
		}
		if it.Kind != KindTask && it.Kind != KindSay && task == nil {
			r.Why = "its task is not on this board"
		} else if r.NewID, err = enter(cur, board, it, task); errors.As(err, new(*rpc.Error)) {
			r.Why = err.Error()
		} else if err != nil {
			return put, refused, err
		}
		if r.Why != "" {
			if _, err := asideboard.KeepPutBack(cur, board, asideboard.Key{Kind: it.Kind, ID: it.ID}, 0); err != nil {
				return put, refused, err
			}
			refused = append(refused, r)
			continue
		}
		if it.Kind == KindTask {
			became[it.ID] = r.NewID
		}
		put = append(put, r)
	}
	return put, refused, nil
}

func enter(cur *sql.DB, board string, it Item, task *int64) (int64, error) {
	tx, err := cur.BeginTx(context.Background(), nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	r := it.row
	var id int64
	switch it.Kind {
	case KindTask:
		prio, expects := r.Priority, r.Expects
		if prio == 0 {
			prio = db.DefaultPriority
		}
		if expects == "" {
			expects = "report"
		}
		if id, _, err = taskwrites.OpenTask(tx, nil, r.Who, taskwrites.NewIn{Owner: r.To, Title: r.Title, Body: r.Body, Prio: prio,
			Expects: expects, Draft: true}); err == nil {
			err = db.SetWrittenAt(tx, "tasks", id, r.At)
		}
	case KindComment, KindDone:
		body := r.Body
		if it.Kind == KindDone {
			body = DoneText + body
		}
		if id, err = db.AddComment(tx, *task, r.Who, body); err == nil {
			err = db.SetWrittenAt(tx, "task_comments", id, r.At)
		}
	case KindSay:
		if id, err = db.AddRequest(tx, db.NewRequest{Requester: r.Who, Target: r.To, Body: r.Body, Kind: "say", State: "done"}); err == nil {
			err = db.SetWrittenAt(tx, "requests", id, r.At)
		}
	}
	if err != nil {
		return 0, err
	}
	if kept, err := asideboard.KeepPutBack(tx, board, asideboard.Key{Kind: it.Kind, ID: it.ID}, id); err != nil {
		return 0, err
	} else if !kept { // another put-back of it went first
		return 0, rpc.Refused("put back already", "board", "")
	}
	return id, tx.Commit()
}
