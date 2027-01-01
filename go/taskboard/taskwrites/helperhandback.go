package taskwrites

import (
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/paths"
)

func readHelperTip(q db.Q, home, by, to string, tid int64, copy *finishCopy) (finishRead, error) {
	origin, err := paths.StandsInFor(q, by)
	if err != nil || origin == "" || origin != to {
		return finishRead{}, err
	}
	return readTip(q, home, by, tid, copy)
}

// helperHandbackRefusal gives a helper one reminder to finish its own work.
func helperHandbackRefusal(tx *sql.Tx, tell Teller, tid int64, by, to string, hasCommit bool) (string, error) {
	origin, err := paths.StandsInFor(tx, by)
	if err != nil || origin == "" || origin != to || hasCommit {
		return "", err
	}
	atWork, ok := tell.(interface{ AtWork(string) bool })
	if !ok || !atWork.AtWork(origin) {
		return "", nil
	}
	task, err := getTask(tx, tid)
	if err != nil || task == nil || task.Acting != by || openRefusal(task, tid) != "" {
		return "", err
	}
	key := fmt.Sprintf("helper:handback:%d:%s", tid, by)
	seen, err := db.Cursor(tx, key)
	if err != nil || seen != 0 {
		return "", err
	}
	if err := db.SetCursor(tx, key, 1); err != nil {
		return "", err
	}
	return "Your agent is busy. Do the task here; if you cannot go on, record what it waits on, or hand it back again with the reason.", nil
}
