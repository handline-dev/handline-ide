package reads

import (
	"database/sql"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ViewCache keeps the last viewFields one daemon built, so the reads that follow one change (the stream's agents look, then each
// client's agents.list and agent.get) build them once. Built fields are kept while no table they are read from changed (table_changes)
// and for at most viewKeep, which bounds what a clock alone moves (a pause that ends at its until). The zero value is ready.
type ViewCache struct {
	// building is held while one read builds, so the reads that miss together after a change wait for that one build.
	building sync.Mutex
	mu       sync.Mutex
	key      string
	at       time.Time
	f        *viewFields
}

const viewKeep = 5 * time.Second

// viewTables are the tables viewFields reads.
const viewTables = "'agent_state', 'cursors', 'events', 'meta', 'prefs', 'requests', 'task_blocks', 'task_requests', 'task_turns', 'tasks'"

// viewKey is the change counts of viewTables for person; "" when they cannot be read, which keeps nothing.
func viewKey(q *sql.DB, person string) string {
	rows, err := q.Query("SELECT name, n FROM table_changes WHERE name IN (" + viewTables + ") ORDER BY name")
	if err != nil {
		return ""
	}
	defer rows.Close()
	var b strings.Builder
	b.WriteString(person)
	seen := 0
	for rows.Next() {
		var name string
		var n int64
		if rows.Scan(&name, &n) != nil {
			return ""
		}
		b.WriteString("/" + name + "=" + strconv.FormatInt(n, 10))
		seen++
	}
	if rows.Err() != nil || seen != strings.Count(viewTables, ",")+1 {
		return "" // a table not counted would never say it changed
	}
	return b.String()
}

// get is the fields kept under key, or nil.
func (c *ViewCache) get(key string, now time.Time) *viewFields {
	if c == nil || key == "" {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.f == nil || c.key != key || now.Sub(c.at) >= viewKeep || now.Before(c.at) {
		return nil
	}
	return c.f
}

func (c *ViewCache) put(key string, at time.Time, f *viewFields) {
	if c == nil || key == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.key, c.at, c.f = key, at, f
}
