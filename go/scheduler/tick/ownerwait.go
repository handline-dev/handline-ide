package tick

import "github.com/handline/handline/go/data/db"

const (
	ownerWaitStarted = true
	ownerWaitEnded   = false
)

func ownerWaitEvent(q db.Q, task int64, agent string, on bool, now int64) {
	must(db.AddEventAt(q, now, agent, "owner_wait", db.KV{K: "task_id", V: task}, db.KV{K: "on", V: on}))
}
