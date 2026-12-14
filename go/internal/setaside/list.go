// Package setaside lists what a board set aside by an outranked master holds that the current board lacks, and puts picks back.
// Both boards are one up to the restore of the copy, then each wrote rows from the same next ids: per table, the newest set-aside row
// the current board holds too (same id, time and writer) is the split, and every row above it came after. The split's time is the
// newest of those rows' times; a done recorded there from then on that the current board lacks is listed too.
package setaside

import (
	"database/sql"
	"math"
	"time"

	"github.com/handline/handline/go/data/asideboard"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
)

// Row is a set-aside board's row (asideboard.Read).
type Row = asideboard.Row

// The tables a Source pages through.
const (
	Tasks    = asideboard.Tasks
	Comments = asideboard.Comments
	Requests = asideboard.Requests
)

// Source is a set-aside board: Read and DonesSince where it lies, on this machine or over a runner's link.
type Source interface {
	Rows(table string, before int64, limit int) ([]Row, error)
	Dones(since, after int64, limit int) ([]Row, error)
}

// Local is a Source on a board file this process opened.
type Local struct{ DB *sql.DB }

func (l Local) Rows(table string, before int64, limit int) ([]Row, error) {
	return asideboard.Read(l.DB, table, before, limit)
}
func (l Local) Dones(since, after int64, limit int) ([]Row, error) {
	return asideboard.DonesSince(l.DB, since, after, limit)
}

// Page is how many rows a Source is asked for at once, and Reach how many of a table are read at most looking for the split; requests,
// written far more often and read without their text but a person's, have their own.
var (
	Page          = 200
	Reach         = 20000
	RequestsPage  = 1000
	RequestsReach = 200000
)

// Item kinds.
const (
	KindTask    = "task"
	KindComment = "comment"
	KindDone    = "done"
	KindSay     = "say"
)

// Item is one thing the set-aside board holds that the current board lacks.
type Item struct {
	Kind      string `json:"kind"`
	ID        int64  `json:"id"` // its id on the set-aside board; a done's is its task's
	At        string `json:"at"`
	Who       string `json:"who"`
	To        string `json:"to,omitempty"`   // a task's owner, a message's receiver
	Task      int64  `json:"task,omitempty"` // its task on the set-aside board; none for a message
	TaskTitle string `json:"task_title,omitempty"`
	TaskHere  *int64 `json:"task_here"` // that task on the current board: the same one, or the one it was put back as; nil while it is not there
	Text      string `json:"text"`

	row Row
}

// Split is where the two boards part: the newest row of each table both hold, and the newest of those rows' times.
type Split struct {
	At       string `json:"at"`
	Tasks    int64  `json:"tasks"`
	Comments int64  `json:"comments"`
	Requests int64  `json:"requests"`

	at int64
}

// Listing is what List answers.
type Listing struct {
	Split Split  `json:"split"`
	Items []Item `json:"items"`
}

// List is what src holds written after the split that cur lacks, oldest first, less what was put back from board, or refused, before (PutBack).
func List(cur *sql.DB, src Source, board string) (Listing, error) {
	var l Listing
	var tasks, comments, requests []Row
	var err error
	for _, t := range []struct {
		table string
		after *[]Row
		split *int64
	}{{Tasks, &tasks, &l.Split.Tasks}, {Comments, &comments, &l.Split.Comments}, {Requests, &requests, &l.Split.Requests}} {
		var at float64
		if *t.after, *t.split, at, err = splitOf(cur, src, board, t.table); err != nil {
			return l, err
		}
		l.Split.at = max(l.Split.at, int64(math.Floor(at)))
	}
	l.Split.At = stamp(float64(l.Split.at))
	done, err := asideboard.PutBackOf(cur, board)
	if err != nil {
		return l, err
	}
	here := func(task int64) *int64 {
		if task <= l.Split.Tasks {
			return &task
		}
		if id, ok := done[asideboard.Key{Kind: KindTask, ID: task}]; ok && id != 0 { // 0: refused
			return &id
		}
		return nil
	}
	add := func(kind string, r Row, task int64, text string) {
		if _, ok := done[asideboard.Key{Kind: kind, ID: r.ID}]; ok {
			return
		}
		it := Item{Kind: kind, ID: r.ID, At: stamp(r.At), Who: r.Who, To: r.To, Task: task, TaskTitle: r.Title, Text: text, row: r}
		if task != 0 {
			it.TaskHere = here(task)
		}
		l.Items = append(l.Items, it)
	}
	for i := len(tasks) - 1; i >= 0; i-- {
		add(KindTask, tasks[i], tasks[i].ID, tasks[i].Body)
	}
	for i := len(comments) - 1; i >= 0; i-- {
		add(KindComment, comments[i], comments[i].Task, comments[i].Body)
	}
	dones, err := allDones(src, l.Split.at)
	if err != nil {
		return l, err
	}
	for _, r := range dones {
		if r.ID <= l.Split.Tasks {
			at, err := asideboard.DoneAt(cur, r.ID)
			if err != nil {
				return l, err
			}
			if at.Valid && float64(at.Int64) == r.At {
				continue
			}
		}
		add(KindDone, r, r.ID, r.Body)
	}
	for i := len(requests) - 1; i >= 0; i-- {
		if r := requests[i]; r.Kind == "say" && actor.IsPerson(r.Who) {
			add(KindSay, r, 0, r.Body)
		}
	}
	if l.Items == nil {
		l.Items = []Item{}
	}
	return l, nil
}

// splitOf pages through table of src from its newest row to the first one cur holds too: the rows above it, newest first, its id and
// its time. A table cur shares no row of is read whole, all of it after the split; one with more than its reach of rows above any
// shared row is refused, as a board that is not a copy of this one.
func splitOf(cur *sql.DB, src Source, board, table string) (after []Row, id int64, at float64, err error) {
	page, reach := Page, Reach
	if table == Requests {
		page, reach = RequestsPage, RequestsReach
	}
	before := int64(0)
	for {
		rows, err := src.Rows(table, before, page)
		if err != nil {
			return nil, 0, 0, err
		}
		if len(rows) == 0 {
			return after, 0, 0, nil
		}
		for _, r := range rows {
			shared, err := holds(cur, board, table, r)
			if err != nil {
				return nil, 0, 0, err
			}
			if shared {
				return after, r.ID, r.At, nil
			}
			after = append(after, r)
		}
		if len(after) >= reach {
			return nil, 0, 0, rpc.Refused("that board shares no point with this one in its newest rows: it is not a board this one was copied from", "board", "")
		}
		before = rows[len(rows)-1].ID
	}
}

// allDones is every done of src from since on, page by page.
func allDones(src Source, since int64) ([]Row, error) {
	var out []Row
	after := int64(0)
	for {
		rows, err := src.Dones(since, after, Page)
		if err != nil || len(rows) == 0 {
			return out, err
		}
		out = append(out, rows...)
		after = rows[len(rows)-1].ID
	}
}

// holds is whether cur has r (asideboard.Holds).
func holds(cur *sql.DB, board, table string, r Row) (bool, error) {
	return asideboard.Holds(cur, board, table, r.ID, r.At, r.Who, r.Task, r.To)
}

func stamp(at float64) string { return time.Unix(int64(math.Floor(at)), 0).UTC().Format(time.RFC3339) }
