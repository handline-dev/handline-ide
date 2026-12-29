package rpc

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/handline/handline/go/kit/jsontext"
	"github.com/handline/handline/go/kit/policy"
)

const (
	// ReplyKeep is how long a write's reply and effects are kept for a retry.
	ReplyKeep    = policy.ReplyKeep
	requestIDMax = 128
)

// retryLocks hold one lock per writer and request id while a write with it runs, so a retry waits for the first and none runs twice.
// Unrelated writes never share one: a handler that holds a lock of its own and dispatches a write would otherwise deadlock with a
// write that shares the dispatched write's lock and waits for that handler's lock.
var (
	retryMu    sync.Mutex
	retryLocks = map[string]*retryLock{}
)

type retryLock struct {
	sync.Mutex
	users int
}

// lockRequest takes the lock of writer's request rid; the func it returns gives it back.
func lockRequest(writer, rid string) (unlock func()) {
	key := writer + "\x00" + rid
	retryMu.Lock()
	l := retryLocks[key]
	if l == nil {
		l = &retryLock{}
		retryLocks[key] = l
	}
	l.users++
	retryMu.Unlock()
	l.Lock()
	return func() {
		l.Unlock()
		retryMu.Lock()
		if l.users--; l.users == 0 {
			delete(retryLocks, key)
		}
		retryMu.Unlock()
	}
}

// paramsKey is a digest of the params without their request id: a retry is told apart by it, and a hook's payload of hundreds of
// kilobytes is not written into the table that keeps it.
func paramsKey(params map[string]any) string {
	rest := make(map[string]any, len(params))
	for k, v := range params {
		if k != "request_id" {
			rest[k] = v
		}
	}
	const sortKeys, ensureASCII = true, false
	return digest(jsontext.Spaced(rest, sortKeys, ensureASCII))
}

func digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func differentCall(rid string) *Error {
	return BadRequestError(fmt.Sprintf("request_id %q was used for a different call", rid), "request_id", BadRequest)
}

// runWrite runs a write once per request id. The reply
// of a success is kept a day; a retry with the same id and params gets it back marked replayed and repeats nothing.
// Refusals and errors are not kept, so a retry is judged again.
// sentKey is paramsKey of the params as the call sent them, before their who words were resolved: a retry is the same call though a
// word it named has since come to mean another key or none (an agent made, retired or renamed).
func (c *Conn) runWrite(name string, m Method, params map[string]any, sentKey string) (any, error) {
	rid, ok := params["request_id"].(string)
	if !ok || rid == "" || len([]rune(rid)) > requestIDMax {
		return nil, BadRequestError(fmt.Sprintf("%s is a write: it takes a request_id, a string of 1 to %d characters", name, requestIDMax),
			"request_id", BadRequest)
	}
	db, actor, writer := c.srv.DB, c.Caller.Actor(), c.Caller.Writer()
	if m.Unkept {
		out, err := m.Handler(c, params)
		if err == nil && !m.OwnEvent {
			err = c.srv.writeEvent(actor, c.Caller, name, rid, time.Now().Unix())
		}
		return out, err
	}
	defer lockRequest(writer, rid)()
	cutoff := time.Now().Add(-ReplyKeep).Unix()
	pkey := sentKey
	var method, kept, reply string
	err := db.QueryRow("SELECT method, params, reply FROM rpc_replies WHERE caller = ? AND request_id = ? AND ts > ?",
		writer, rid, cutoff).Scan(&method, &kept, &reply)
	switch {
	case err == nil:
		if method != name || kept != pkey {
			return nil, differentCall(rid)
		}
		return replayed(c, m, reply)
	case err != sql.ErrNoRows:
		return nil, err
	}
	var result string
	err = db.QueryRow("SELECT method, result_json FROM write_effects WHERE caller = ? AND request_id = ? AND created_at > ?",
		writer, rid, cutoff).Scan(&method, &result)
	switch {
	case err == nil: // the write landed and the daemon died before its reply was kept: answer, repeat nothing
		if method != name {
			return nil, differentCall(rid)
		}
		return replayed(c, m, result)
	case err != sql.ErrNoRows:
		return nil, err
	}
	out, err := c.inHand(name, rid, m, params)
	if err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	if !m.OwnEvent {
		if err := c.srv.writeEvent(actor, c.Caller, name, rid, now); err != nil {
			return nil, err
		}
	}
	if _, err := db.Exec("DELETE FROM rpc_replies WHERE ts <= ?", now-int64(ReplyKeep.Seconds())); err != nil {
		return nil, err
	}
	if err := dropEffects(db, now-int64(ReplyKeep.Seconds()), "", ""); err != nil { // this call's own stays until its reply is kept
		return nil, err
	}
	b, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	if _, err = db.ExecContext(context.Background(), "INSERT OR REPLACE INTO rpc_replies(caller, request_id, method, params, reply, ts) VALUES(?,?,?,?,?,?)",
		writer, rid, name, pkey, string(b), now); err != nil {
		return nil, err
	}
	if reply, ok := out.(map[string]any); ok && m.Fresh != nil {
		if err := m.Fresh(c, reply); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// inHand runs the write's handler with the write named on c (see Effect), and unnames it however the handler ends: a panic is
// recovered in route, and the connection goes on.
func (c *Conn) inHand(name, rid string, m Method, params map[string]any) (any, error) {
	c.callName, c.callRID = name, rid
	defer func() { c.callName, c.callRID = "", "" }()
	return m.Handler(c, params)
}

// CommitThen is what an Effect function returns to commit its writes and still answer with Err.
type CommitThen struct{ Err error }

func (c *CommitThen) Error() string { return c.Err.Error() }

// Effect runs the effect of the write in hand in one transaction with the record of its result (write_effects):
// a retry after a crash between the two finds the record and answers, and repeats
// nothing. fn gets the transaction and returns the result the caller is told; an error rolls everything back.
func (c *Conn) Effect(fn func(tx *sql.Tx) (map[string]any, error)) (map[string]any, error) {
	out, _, err := c.EffectWithStatus(fn)
	return out, err
}

// EffectWithStatus also reports whether the transaction committed, including a committed refusal.
func (c *Conn) EffectWithStatus(fn func(tx *sql.Tx) (map[string]any, error)) (map[string]any, bool, error) {
	if c.callRID == "" {
		return nil, false, fmt.Errorf("rpc: Effect is for a method registered with Write")
	}
	tx, err := c.srv.DB.Begin()
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()
	out, err := fn(tx)
	if keep, ok := err.(*CommitThen); ok {
		// a refusal whose writes stand (a denied request, a throttle): no record is kept, so a retry is judged again
		if err := tx.Commit(); err != nil {
			return nil, false, err
		}
		return nil, true, keep.Err
	}
	if err != nil {
		return nil, false, err
	}
	b, err := json.Marshal(out)
	if err != nil {
		return nil, false, err
	}
	if _, err := tx.Exec("INSERT OR REPLACE INTO write_effects(caller, request_id, method, result_json, created_at) VALUES(?,?,?,?,?)",
		c.Caller.Writer(), c.callRID, c.callName, string(b), time.Now().Unix()); err != nil {
		return nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return out, true, nil
}

// replayed is a kept reply with replayed set, refreshed by the method when it has a Refresh.
func replayed(c *Conn, method Method, kept string) (any, error) {
	m := map[string]any{}
	if err := json.Unmarshal([]byte(kept), &m); err != nil {
		return nil, err
	}
	m["replayed"] = true
	if method.Refresh != nil {
		if err := method.Refresh(c, m); err != nil {
			return nil, err
		}
	}
	if method.Fresh != nil {
		if err := method.Fresh(c, m); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// writeEvent is the generic event a write leaves when it writes none of its own.
func (s *Server) writeEvent(actor string, caller Caller, name, rid string, now int64) error {
	if s.Event == nil {
		return nil
	}
	payload := jsontext.Spaced(map[string]any{"method": name, "request_id": rid, "actor": caller.ActorInfo()}, false, false)
	return s.Event(now, actor, "rpc_write", payload)
}

// RecordWrite leaves the generic event of a write for a method that took OwnEvent so that some of its calls leave none (a dry run).
func (c *Conn) RecordWrite(name, rid string) error {
	return c.srv.writeEvent(c.Caller.Actor(), c.Caller, name, rid, time.Now().Unix())
}

// Unrecord drops, in tx, the record Effect left of the write in hand: for a method whose effect stood and is taken back in tx, so a retry
// runs the write again.
func (c *Conn) Unrecord(tx *sql.Tx) error {
	const noneByAge = 0
	return dropEffects(tx, noneByAge, c.Caller.Writer(), c.callRID)
}

// dropEffects drops the records made up to before, and caller's of requestID.
func dropEffects(q interface {
	Exec(query string, args ...any) (sql.Result, error)
}, before int64, caller, requestID string) error {
	_, err := q.Exec("DELETE FROM write_effects WHERE created_at <= ? OR (caller = ? AND request_id = ?)", before, caller, requestID)
	return err
}
