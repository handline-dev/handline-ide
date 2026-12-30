// Package slowspells is the table of the spells of slow requests the slowness watch records (go/internal/slowwatch). A spell lives in
// the database, so a restart neither repeats nor loses it.
package slowspells

import (
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/handline/handline/go/data/db"
)

// The causes a spell can name.
const (
	CauseBusy     = "busy"
	CauseLocked   = "locked"
	CauseHandline = "handline"
)

// Program is one process by its executable's name, never its arguments, which can hold a secret.
type Program struct {
	Name string  `json:"name"`
	CPU  float64 `json:"cpu"`
}

// Method is one method's calls in a minute.
type Method struct {
	Method string `json:"method"`
	N      int    `json:"n"`
	AvgMs  int64  `json:"avg_ms"`
	MaxMs  int64  `json:"max_ms"`
}

// Snapshot is what the machine was doing in one slow minute. Locked counts the calls refused for a locked database from the first
// slow minute to this one; DaemonCPU is the share of one core the daemon used, in percent.
type Snapshot struct {
	At        int64     `json:"at"`
	Load      float64   `json:"load"`
	Cores     int       `json:"cores"`
	DaemonCPU int       `json:"daemon_cpu_pct"`
	Ticks     string    `json:"slow_tick"`
	Locked    int       `json:"locked"`
	Top       []Program `json:"top"`
	Methods   []Method  `json:"methods"`
}

// Spell is one spell of slow requests. Seconds, Causes and Programs are those of the latest slow minute; Quiet is a spell that opened
// too soon after one that was told, so it sends no notice.
type Spell struct {
	ID       int64    `json:"id"`
	Started  int64    `json:"started_at"`
	LastSlow int64    `json:"last_slow_at"`
	Ended    int64    `json:"ended_at"`
	Quiet    bool     `json:"quiet"`
	Seconds  float64  `json:"seconds"`
	Causes   []string `json:"causes"`
	Programs []string `json:"programs"`
	Start    Snapshot `json:"start"`
	Worst    Snapshot `json:"worst"`
	Latest   Snapshot `json:"latest"`
	// WorstSeconds is Seconds as it was in Worst.
	WorstSeconds float64 `json:"worst_seconds"`
	Profile      string  `json:"profile"`
}

// Current is the spell that is on, ok false when none is.
func Current(q db.Q) (Spell, bool, error) {
	var (
		id   int64
		data string
	)
	err := q.QueryRow("SELECT id, data FROM slow_spells WHERE ended_at IS NULL ORDER BY id DESC LIMIT 1").Scan(&id, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return Spell{}, false, nil
	}
	if err != nil {
		return Spell{}, false, err
	}
	s, err := decode(id, data)
	return s, err == nil, err
}

// List is every spell kept, the newest first.
func List(q db.Q) ([]Spell, error) {
	rows, err := q.Query("SELECT id, data FROM slow_spells ORDER BY id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Spell
	for rows.Next() {
		var (
			id   int64
			data string
		)
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		s, err := decode(id, data)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func decode(id int64, data string) (Spell, error) {
	var s Spell
	err := json.Unmarshal([]byte(data), &s)
	s.ID = id
	return s, err
}

// Insert keeps a new spell, and answers its id.
func Insert(q db.Q, s Spell) (int64, error) {
	data, err := json.Marshal(s)
	if err != nil {
		return 0, err
	}
	res, err := q.Exec("INSERT INTO slow_spells(data) VALUES (?)", string(data))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Save keeps s as it stands, over its row; a spell with Ended set is no longer on.
func Save(q db.Q, s Spell) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	var ended any
	if s.Ended != 0 {
		ended = s.Ended
	}
	_, err = q.Exec("UPDATE slow_spells SET ended_at = ?, data = ? WHERE id = ?", ended, string(data), s.ID)
	return err
}

// Delete drops the spell of id.
func Delete(q db.Q, id int64) error {
	_, err := q.Exec("DELETE FROM slow_spells WHERE id = ?", id)
	return err
}
