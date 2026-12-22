package team

import (
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/handline/handline/go/data/db"
)

// MemoryDreamMark records the last observed folder and where its next batch begins.
type MemoryDreamMark struct {
	Stamp  int64
	Offset int
}

// ReadMemoryDreamMark reads agent's memory progress and its last attempt time.
func ReadMemoryDreamMark(q db.Q, agent string) (MemoryDreamMark, int64, error) {
	var value string
	var at int64
	var mark MemoryDreamMark
	err := q.QueryRow("SELECT value, updated FROM meta WHERE name = ?", memoryDreamKey(agent)).Scan(&value, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return mark, 0, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(value), &mark)
	}
	return mark, at, err
}

// SaveMemoryDreamMark records agent's memory progress and attempt time.
func SaveMemoryDreamMark(q db.Q, agent string, mark MemoryDreamMark, at int64) error {
	value, err := json.Marshal(mark)
	if err != nil {
		return err
	}
	return db.SetMetaAt(q, memoryDreamKey(agent), string(value), at)
}

func memoryDreamKey(agent string) string { return "memory-dream:agent:" + agent }
