// Package db is the daemon's statements on its database tables, each run on a database or a transaction.
package db

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/handline/handline/go/kit/jsontext"
	"github.com/handline/handline/go/kit/sqltext"
)

// Q is what a statement runs on: a *sql.DB or a *sql.Tx.
type Q interface {
	Exec(query string, args ...any) (sql.Result, error)
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

// Gate owns a task that watches outside state (a PR's CI or its close); the daemon closes it when that state changes. Not an agent.
const Gate = "gate"

// Now is the clock the statements stamp with; tests replace it.
var Now = defaultNow

func defaultNow() int64 { return time.Now().Unix() }

// KV is one key of an event payload; the keys are written in the order given.
type KV struct {
	K string
	V any
}

// AddEvent appends an event stamped now, with no dedup key, and answers its row id.
func AddEvent(q Q, agent, kind string, payload ...KV) (int64, error) {
	return addEvent(q, agent, "", kind, "", 0, payload)
}

// DeleteEvent takes back the event id, one its writer made a moment ago and finds it was not to stand.
func DeleteEvent(q Q, id int64) error {
	_, err := q.Exec("DELETE FROM events WHERE id = ?", id)
	return err
}

// AddEventFor is AddEvent with the account the event belongs to.
func AddEventFor(q Q, agent, account, kind string, payload ...KV) (int64, error) {
	return addEvent(q, agent, account, kind, "", 0, payload)
}

// AddEventAt is AddEvent stamped ts.
func AddEventAt(q Q, ts int64, agent, kind string, payload ...KV) (int64, error) {
	return addEvent(q, agent, "", kind, "", ts, payload)
}

// AddEventDeduped appends an event once for a dedup key; 0 means a row with the key was already there.
func AddEventDeduped(q Q, agent, kind, dedup string, payload ...KV) (int64, error) {
	return addEvent(q, agent, "", kind, dedup, 0, payload)
}

// AddEventJSON appends an event stamped ts whose payload is already JSON ("" writes none); account "" writes none.
func AddEventJSON(q Q, ts int64, agent, account, kind, payload string) (int64, error) {
	return insertEvent(q, ts, agent, account, kind, "", payload)
}

func addEvent(q Q, agent, account, kind, dedup string, ts int64, payload []KV) (int64, error) {
	p := ""
	if len(payload) > 0 {
		parts := make([]string, len(payload))
		for i, e := range payload {
			parts[i] = jsontext.Spaced(e.K, false, false) + ": " + jsontext.Spaced(e.V, false, false)
		}
		p = "{" + strings.Join(parts, ", ") + "}"
	}
	if ts == 0 {
		ts = Now()
	}
	return insertEvent(q, ts, agent, account, kind, dedup, p)
}

func insertEvent(q Q, ts int64, agent, account, kind, dedup, payload string) (int64, error) {
	res, err := q.Exec("INSERT INTO events(ts, agent, account, kind, payload, dedup_key) VALUES(?,?,?,?,?,?) ON CONFLICT(dedup_key) DO NOTHING",
		ts, agent, NullStr(account), kind, NullStr(payload), NullStr(dedup))
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, nil
	}
	return res.LastInsertId()
}

// Meta is the value under name, and whether the row exists (a stored NULL reads as "", true).
func Meta(q Q, name string) (string, bool, error) {
	var v sql.NullString
	err := q.QueryRow("SELECT value FROM meta WHERE name = ?", name).Scan(&v)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	return v.String, err == nil, err
}

// Metas is Meta of each of names that has a row, by name, in one statement.
func Metas(q Q, names []string) (map[string]string, error) {
	out := map[string]string{}
	if len(names) == 0 {
		return out, nil
	}
	args := make([]any, len(names))
	for i, n := range names {
		args[i] = n
	}
	rows, err := q.Query(string("SELECT name, COALESCE(value, '') FROM meta WHERE name IN ("+sqltext.Marks(len(names))+")"), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name, v string
		if err := rows.Scan(&name, &v); err != nil {
			return nil, err
		}
		out[name] = v
	}
	return out, rows.Err()
}

// SetMeta sets a meta row; an empty value writes NULL.
func SetMeta(q Q, name, value string) error {
	var v any
	if value != "" {
		v = value
	}
	_, err := q.Exec("INSERT INTO meta(name, value, updated) VALUES(?,?,?) ON CONFLICT(name) DO UPDATE SET value=excluded.value, updated=excluded.updated",
		name, v, Now())
	return err
}

// MetaNames is the meta names that start with prefix, read by the name's index as a range.
func MetaNames(q Q, prefix string) ([]string, error) {
	rows, err := q.Query("SELECT name FROM meta WHERE name >= ? AND name < ?", prefix, prefix+"\U0010FFFF")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// KeptAnswerIDs is the request ids of the write answers kept under base: base itself and each base-<more>.
func KeptAnswerIDs(q Q, base string) ([]string, error) {
	rows, err := q.Query("SELECT request_id FROM write_effects WHERE request_id = ? OR request_id >= ? AND request_id < ?", base, base+"-", base+".")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ClearExpiredMeta removes rows under prefix whose values are Unix expiry times at or before now.
func ClearExpiredMeta(q Q, prefix string, now int64) error {
	_, err := q.Exec("DELETE FROM meta WHERE name >= ? AND name < ? AND CAST(value AS INTEGER) <= ?", prefix, prefix+"\U0010FFFF", now)
	return err
}

// SetMetaAt is SetMeta stamped at.
func SetMetaAt(q Q, name, value string, at int64) error {
	_, err := q.Exec("INSERT INTO meta(name, value, updated) VALUES(?,?,?) ON CONFLICT(name) DO UPDATE SET value=excluded.value, updated=excluded.updated",
		name, NullStr(value), at)
	return err
}

// SetMetaIfNone writes the meta row under name only when there is none.
func SetMetaIfNone(q Q, name, value string) error {
	_, err := q.Exec("INSERT OR IGNORE INTO meta(name, value, updated) VALUES(?, ?, ?)", name, value, Now())
	return err
}

// SetMetaIfBlank is SetMeta of a row that has no value, or only spaces, or none.
func SetMetaIfBlank(q Q, name, value string) error {
	_, err := q.Exec(`INSERT INTO meta(name, value, updated) VALUES(?, ?, ?)
		ON CONFLICT(name) DO UPDATE SET value = excluded.value, updated = excluded.updated WHERE trim(COALESCE(meta.value, '')) = ''`,
		name, value, Now())
	return err
}

// ReplaceMetaIf replaces the JSON value under name, its stamp left as it was, only while the stored JSON holds each of fields (a key
// and its value): a compare-and-set. It answers whether it replaced it.
func ReplaceMetaIf(q Q, name, value string, fields ...KV) (bool, error) {
	return replaceMeta(q, "value = ?", []any{value}, name, fields)
}

// ReplaceMetaIfAt is ReplaceMetaIf stamped at.
func ReplaceMetaIfAt(q Q, at int64, name, value string, fields ...KV) (bool, error) {
	return replaceMeta(q, "value = ?, updated = ?", []any{value, at}, name, fields)
}

func replaceMeta(q Q, set sqltext.SQL, args []any, name string, fields []KV) (bool, error) {
	var where sqltext.SQL = "name = ?"
	args = append(args, name)
	for _, f := range fields {
		where += " AND json_extract(value, '$.' || ?) = ?"
		args = append(args, f.K, f.V)
	}
	res, err := q.Exec(string("UPDATE meta SET "+set+" WHERE "+where), args...)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// ClearMeta deletes the meta row under name.
func ClearMeta(q Q, name string) error {
	_, err := q.Exec("DELETE FROM meta WHERE name = ?", name)
	return err
}

// AgentProgressKey is the meta name of an agent's progress note when it has no request or task in hand.
func AgentProgressKey(agent string) string { return "progress-agent:" + agent }

// Cursor is the row id under name, 0 when unset.
func Cursor(q Q, name string) (int64, error) {
	var id int64
	err := q.QueryRow("SELECT row_id FROM cursors WHERE name = ?", name).Scan(&id)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return id, err
}

// LockCursor waits for an earlier writer before a transaction reads this cursor.
func LockCursor(q Q, name string) error {
	_, err := q.Exec("UPDATE cursors SET row_id = row_id WHERE name = ?", name)
	return err
}

// SetCursor writes the row id under name, stamped now.
func SetCursor(q Q, name string, id int64) error {
	_, err := q.Exec("INSERT INTO cursors(name, row_id, updated) VALUES(?,?,?) ON CONFLICT(name) DO UPDATE SET row_id=excluded.row_id, updated=excluded.updated",
		name, id, Now())
	return err
}

// SetCursorAt is SetCursor stamped at.
func SetCursorAt(q Q, name string, id, at int64) error {
	_, err := q.Exec("INSERT INTO cursors(name, row_id, updated) VALUES(?,?,?) ON CONFLICT(name) DO UPDATE SET row_id=excluded.row_id, updated=excluded.updated",
		name, id, at)
	return err
}

// SetCursorIfNone writes the row id under name, stamped at, only when there is no cursor of the name.
func SetCursorIfNone(q Q, name string, id, at int64) error {
	_, err := q.Exec("INSERT INTO cursors(name, row_id, updated) VALUES(?, ?, ?) ON CONFLICT(name) DO NOTHING", name, id, at)
	return err
}

// RaiseCursor moves the row id under name up to id, never back, stamped now.
func RaiseCursor(q Q, name string, id int64) error {
	_, err := q.Exec("INSERT INTO cursors(name, row_id, updated) VALUES(?,?,?) ON CONFLICT(name) DO UPDATE SET "+
		"row_id=MAX(row_id, excluded.row_id), updated=excluded.updated", name, id, Now())
	return err
}

// MoveCursor sets the row id under name to to while it is still from, stamped now.
func MoveCursor(q Q, name string, from, to int64) error {
	_, err := moveCursor(q, name, from, to)
	return err
}

// TryMoveCursor returns whether the cursor was still at from and was moved to to.
func TryMoveCursor(q Q, name string, from, to int64) (bool, error) {
	result, err := moveCursor(q, name, from, to)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count > 0, err
}

func moveCursor(q Q, name string, from, to int64) (sql.Result, error) {
	return q.Exec("UPDATE cursors SET row_id = ?, updated = ? WHERE name = ? AND row_id = ?", to, Now(), name, from)
}

// TouchCursor stamps the cursor under name at without moving its row id; a new one starts at 0.
func TouchCursor(q Q, name string, at int64) error {
	_, err := q.Exec("INSERT INTO cursors(name, row_id, updated) VALUES(?, 0, ?) ON CONFLICT(name) DO UPDATE SET updated = excluded.updated", name, at)
	return err
}

// CursorUpdated is when the cursor was last written, and whether it is set.
func CursorUpdated(q Q, name string) (int64, bool, error) {
	var at int64
	err := q.QueryRow("SELECT updated FROM cursors WHERE name = ?", name).Scan(&at)
	if err == sql.ErrNoRows {
		return 0, false, nil
	}
	return at, err == nil, err
}

// CursorsWithPrefix is every cursor whose name starts with prefix: its row id by name.
func CursorsWithPrefix(q Q, prefix string) (map[string]int64, error) {
	rows, err := q.Query("SELECT name, row_id FROM cursors WHERE name >= ? AND name < ?", prefix, prefix+"\U0010FFFF")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var name string
		var id int64
		if err := rows.Scan(&name, &id); err != nil {
			return nil, err
		}
		out[name] = id
	}
	return out, rows.Err()
}

// ClearCursor deletes the cursor under name.
func ClearCursor(q Q, name string) error {
	_, err := q.Exec("DELETE FROM cursors WHERE name = ?", name)
	return err
}

// ClearCursorAt deletes the cursor only while it is at id and reports whether it did so.
func ClearCursorAt(q Q, name string, id int64) (bool, error) {
	result, err := q.Exec("DELETE FROM cursors WHERE name = ? AND row_id = ?", name, id)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count > 0, err
}

// MarkToldAhead records that request rid was told to agent out of turn. The marks of requests not in keep are dropped.
func MarkToldAhead(q Q, agent string, rid int64, keep []int64) error {
	rows, err := q.Query("SELECT name, row_id FROM cursors WHERE name LIKE ? ESCAPE '\\'", sqltext.LikePrefix("ahead:"+agent+":"))
	if err != nil {
		return err
	}
	var drop []string
	for rows.Next() {
		var name string
		var id int64
		if err := rows.Scan(&name, &id); err != nil {
			rows.Close()
			return err
		}
		kept := false
		for _, k := range keep {
			kept = kept || k == id
		}
		if !kept {
			drop = append(drop, name)
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	for _, name := range drop {
		if err := ClearCursor(q, name); err != nil {
			return err
		}
	}
	return SetCursor(q, aheadKey(agent, rid), rid)
}

func aheadKey(agent string, rid int64) string { return "ahead:" + agent + ":" + itoa(rid) }

// ToldAhead is whether request rid is marked as told to agent out of turn (MarkToldAhead).
func ToldAhead(q Q, agent string, rid int64) (bool, error) {
	id, err := Cursor(q, aheadKey(agent, rid))
	return id == rid, err
}

// ForgetToldAhead drops the out-of-turn mark of request rid.
func ForgetToldAhead(q Q, agent string, rid int64) error { return ClearCursor(q, aheadKey(agent, rid)) }

// ForgetTold drops what agent was told, so the head is announced again to whatever session runs next.
func ForgetTold(q Q, agent string) error {
	if _, err := q.Exec("DELETE FROM cursors WHERE name = ? OR name LIKE ? ESCAPE '\\'", "notify:"+agent, sqltext.LikePrefix("ahead:"+agent+":")); err != nil {
		return err
	}
	_, err := q.Exec("UPDATE agent_state SET notified_session = NULL WHERE agent = ?", agent)
	return err
}

// NotifiedSession is the session agent's queue head was last typed into, "" when none is recorded.
func NotifiedSession(q Q, agent string) (string, error) {
	return textOf(q, "SELECT notified_session FROM agent_state WHERE agent = ?", agent)
}

// NameToldSession fills in the session a told request went to when its launch names itself only afterwards, so the name arriving does
// not read as a new session that has to be told again. Only the newest prepared launch's name counts.
func NameToldSession(q Q, agent, launch, session string) error {
	if launch == "" || session == "" {
		return nil
	}
	_, err := q.Exec("UPDATE agent_state SET notified_session = ?1 WHERE agent = ?2 AND notified_session IS NULL "+
		"AND EXISTS (SELECT 1 FROM cursors WHERE name = 'notify:' || ?2 AND row_id > 0) "+
		"AND ?3 = (SELECT json_extract(payload, '$.launch') FROM events WHERE agent = ?2 AND kind = ?4 AND json_valid(payload) ORDER BY id DESC LIMIT 1)",
		session, agent, launch, SessionPreparedKind)
	return err
}

// SetNotifiedSession records the session agent's queue head was typed into; "" writes NULL.
func SetNotifiedSession(q Q, agent, session string) error {
	var s any
	if session != "" {
		s = session
	}
	_, err := q.Exec("UPDATE agent_state SET notified_session = ? WHERE agent = ?", s, agent)
	return err
}
