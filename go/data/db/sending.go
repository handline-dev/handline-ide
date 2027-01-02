package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
)

// The way of one message to its agent's session, kept on its request: sending is the state while the request is queued, and the
// request's own state says how the way ended. This file is the only writer of sending, send_op, send_note, send_notices, delivered_at,
// typed_at, typed_session and landed_at; the drawing is in data/README.md.

// SendState is where a message is on its way.
type SendState string

// The states. Arrived and withdrawn are read from the request's own state.
const (
	SendWaiting   SendState = ""          // with the daemon
	SendHeld      SendState = "held"      // with its session's port, behind a running turn
	SendSent      SendState = "sent"      // written, not yet seen in the session's record
	SendUnsure    SendState = "unsure"    // written, and its session ended or its time ran out before it was seen
	SendArrived   SendState = "arrived"   // the session has it, or it was settled after it was written
	SendWithdrawn SendState = "withdrawn" // closed before it was written
)

// What send_note says of a message beside its state.
const (
	SendRestarting = "restarting" // it came while its agent restarted
	SendAgain      = "again"      // it was written once to a session that is still up, and its record does not show it
	SendMaybe      = "maybe"      // an earlier write of it may have arrived: no record of that session could be read
	SendStays      = "stays"      // unsure for good: it is not written again by itself
)

type sendEvent string

const (
	sendWritten     sendEvent = "written"     // it is about to be written: recorded first, so a crash after the write finds it
	sendReleased    sendEvent = "released"    // its port is about to write it, after holding it
	sendHeldBack    sendEvent = "held back"   // its port keeps it until the turn ends
	sendNotWritten  sendEvent = "not written" // its port wrote nothing of it
	sendUnconfirmed sendEvent = "unconfirmed" // its session ended, or its time ran out, before it was seen
	sendMissing     sendEvent = "missing"     // the session's record does not have it, or cannot be read
	sendSeen        sendEvent = "seen"        // the session has it
	sendTakenBack   sendEvent = "taken back"  // its request was withdrawn, denied or replaced
	sendCancelled   sendEvent = "cancelled"   // its request was closed as rejected (storedState)
	sendAnswered    sendEvent = "answered"    // its request was closed by its answer
)

// sendStep is what an event does to a message in one state: where it goes, or why nothing happens.
type sendStep struct {
	to      SendState
	refusal string
}

// Scan reads a stored state, NULL as waiting.
func (s *SendState) Scan(stored any) error {
	text, _ := stored.(string)
	*s = SendState(text)
	return nil
}

func goes(to SendState) sendStep     { return sendStep{to: to} }
func refused(why string) sendStep    { return sendStep{refusal: why} }
func (s sendStep) applies() bool     { return s.refusal == "" }
func (s SendState) stored() any      { return NullStr(string(s)) }
func (r *Request) OnItsWay() bool    { return r.Sending != SendWaiting }
func (r *Request) FirstPrompt() bool { return strings.HasPrefix(r.SendOp.String, wakeOp) }

// SendState is where r's message is on its way, its end included.
func (r *Request) SendState() SendState {
	switch {
	case r.State == "queued":
		return r.Sending
	case slices.Contains(sqltext.Strings(neverReachedTarget), r.State):
		return SendWithdrawn
	}
	return SendArrived
}

// sendSteps is every event in every state.
var sendSteps = map[sendEvent]map[SendState]sendStep{
	sendWritten: {SendWaiting: goes(SendSent), SendHeld: refused("its port has it"), SendSent: refused("written already"), SendUnsure: refused("it may have arrived"),
		SendArrived: refused("it arrived"), SendWithdrawn: refused("it was taken back")},
	sendReleased: {SendWaiting: refused("no port has it"), SendHeld: goes(SendSent), SendSent: refused("written already"), SendUnsure: refused("it may have arrived"),
		SendArrived: refused("it arrived"), SendWithdrawn: refused("it was taken back")},
	sendHeldBack: {SendWaiting: refused("no port has it"), SendHeld: refused("held already"), SendSent: goes(SendHeld), SendUnsure: refused("it may have arrived"),
		SendArrived: refused("it arrived"), SendWithdrawn: refused("it was taken back")},
	sendNotWritten: {SendWaiting: refused("no port has it"), SendHeld: goes(SendWaiting), SendSent: goes(SendWaiting), SendUnsure: refused("it may have arrived"),
		SendArrived: refused("it arrived"), SendWithdrawn: refused("it was taken back")},
	sendUnconfirmed: {SendWaiting: refused("no port has it"), SendHeld: refused("it was not written"), SendSent: goes(SendUnsure), SendUnsure: goes(SendUnsure),
		SendArrived: refused("it arrived"), SendWithdrawn: refused("it was taken back")},
	sendMissing: {SendWaiting: refused("no port has it"), SendHeld: refused("it was not written"), SendSent: refused("it may still show"), SendUnsure: goes(SendWaiting),
		SendArrived: refused("it arrived"), SendWithdrawn: refused("it was taken back")},
	sendSeen: {SendWaiting: goes(SendArrived), SendHeld: goes(SendArrived), SendSent: goes(SendArrived), SendUnsure: goes(SendArrived),
		SendArrived: refused("it arrived"), SendWithdrawn: refused("it was taken back")},
	sendTakenBack: {SendWaiting: goes(SendWithdrawn), SendHeld: goes(SendWithdrawn), SendSent: goes(SendWithdrawn), SendUnsure: goes(SendWithdrawn),
		SendArrived: refused("it arrived"), SendWithdrawn: refused("it was taken back")},
	sendCancelled: {SendWaiting: goes(SendWithdrawn), SendHeld: goes(SendWithdrawn), SendSent: goes(SendArrived), SendUnsure: goes(SendArrived),
		SendArrived: refused("it arrived"), SendWithdrawn: refused("it was taken back")},
	sendAnswered: {SendWaiting: goes(SendArrived), SendHeld: goes(SendArrived), SendSent: goes(SendArrived), SendUnsure: goes(SendArrived),
		SendArrived: refused("it arrived"), SendWithdrawn: refused("it was taken back")},
}

// An operation is one write of a message: what it is, the requests it tells the agent about, and after # which try it is, from the second
// on, so a port that answers a repeated operation from the first write takes the next try as a new one.
const (
	requestOp = "request:"
	wakeOp    = "wake:" // the first prompt of a session that was started for it
)

// RequestOp is the first operation that tells an agent about these requests.
func RequestOp(rids ...int64) string {
	parts := make([]string, len(rids))
	for i, rid := range rids {
		parts[i] = itoa(rid)
	}
	return requestOp + strings.Join(parts, ",")
}

// NextOp is the operation of the next write of rows as one message.
func NextOp(rows ...*Request) string {
	rids, tries := make([]int64, len(rows)), 0
	for i, r := range rows {
		rids[i], tries = r.ID, max(tries, opTry(r.SendOp.String))
	}
	op := RequestOp(rids...)
	if tries > 0 {
		op += "#" + strconv.Itoa(tries+1)
	}
	return op
}

// WakeOp is the operation that gives r to a session as its first prompt.
func WakeOp(r *Request) string { return wakeOp + strings.TrimPrefix(NextOp(r), requestOp) }

// OpRequests are the requests an operation tells its agent about.
func OpRequests(op string) []int64 {
	kind, list, _ := strings.Cut(op, ":")
	if kind+":" != requestOp && kind+":" != wakeOp {
		return nil
	}
	list, _, _ = strings.Cut(list, "#")
	var rids []int64
	for _, part := range strings.Split(list, ",") {
		if rid, err := strconv.ParseInt(part, 10, 64); err == nil {
			rids = append(rids, rid)
		}
	}
	return rids
}

func opTry(op string) int {
	if op == "" {
		return 0
	}
	_, try, _ := strings.Cut(op, "#")
	n, _ := strconv.Atoi(try)
	return max(n, 1)
}

// sendTo takes request rid where e leads, when it is in a state e applies in; op, unless "", is the write e speaks of, and a report on an
// older one changes nothing. set is what the new state keeps.
func sendTo(q Q, e sendEvent, rid int64, op string, set sqltext.SQL, args ...any) (bool, error) {
	var to SendState
	var from []any
	for state, step := range sendSteps[e] {
		if step.applies() {
			to, from = step.to, append(from, string(state))
		}
	}
	values := append([]any{to.stored()}, args...)
	values = append(append(values, rid, op, op), from...)
	res, err := store.ExecRequests(q, "UPDATE @requests SET sending = ?, "+set+
		" WHERE id = ? AND state = 'queued' AND (? = '' OR send_op = ?) AND COALESCE(sending, '') IN ("+sqltext.Marks(len(from))+")", values...)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// AtOnce runs f in one transaction: q's own when it is one, else a new one.
func AtOnce(q Q, f func(Q) error) error {
	database, ok := q.(*sql.DB)
	if !ok {
		return f(q)
	}
	tx, err := database.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}

var errNotWaiting = errors.New("a request of the message is not waiting any more")

// MarkSent records that op is about to be written into session, with notices folded into it. False, and nothing recorded, when one of its
// requests is not waiting any more.
func MarkSent(q Q, op, session string, notices []int64) (bool, error) {
	rids := OpRequests(op)
	folded, err := json.Marshal(notices)
	if err != nil {
		return false, err
	}
	err = AtOnce(q, func(q Q) error {
		rows, err := GetRequests(q, rids)
		if err != nil {
			return err
		}
		for _, r := range rows {
			if r.State != "queued" || r.OnItsWay() {
				return errNotWaiting
			}
		}
		if len(rows) < len(rids) || len(rids) == 0 {
			return errNotWaiting
		}
		for _, rid := range rids {
			if ok, err := sendTo(q, sendWritten, rid, "", "send_op = ?, send_notices = ?, delivered_at = ?, typed_at = ?, typed_session = ?",
				op, string(folded), Now(), Now(), NullStr(session)); err != nil {
				return err
			} else if !ok {
				return errNotWaiting
			}
			if err := handedOver(q, rid); err != nil {
				return err
			}
		}
		return markNotices(q, notices, Now(), session)
	})
	if errors.Is(err, errNotWaiting) {
		return false, nil
	}
	return err == nil, err
}

// handedOver is what a request's first sight of its agent does beside it: a task ends the idle spell's progress note, and is the agent's
// current one when its way is free.
func handedOver(q Q, rid int64) error {
	var target string
	err := q.QueryRow("SELECT r.target FROM requests r WHERE r.id = ? AND r.kind = 'task' AND EXISTS (SELECT 1 FROM task_requests l WHERE l.request_id = r.id)", rid).Scan(&target)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := SetMeta(q, AgentProgressKey(target), ""); err != nil {
		return err
	}
	return holdDelivered(q, rid, target)
}

// MarkHeld records that the port keeps op until the running turn ends.
func MarkHeld(q Q, op string) error {
	for _, rid := range OpRequests(op) {
		if _, err := sendTo(q, sendHeldBack, rid, op, "delivered_at = NULL, typed_at = NULL"); err != nil {
			return err
		}
	}
	return nil
}

// ErrSendPending says a held write came before its hold was recorded: ask again.
var ErrSendPending = errors.New("the queued send is still being recorded")

// MarkHeldSent takes op, which the port held, for its write: false when a request of it was closed since, and then the port drops the
// message and the requests left in it wait again. Asking and taking are one statement, committed before the write.
func MarkHeldSent(q Q, op, session string) (bool, error) {
	err := AtOnce(q, func(q Q) error {
		for _, rid := range OpRequests(op) {
			if ok, err := sendTo(q, sendReleased, rid, op, "delivered_at = ?, typed_at = ?, typed_session = ?", Now(), Now(), NullStr(session)); err != nil {
				return err
			} else if !ok {
				return errNotWaiting
			}
		}
		return nil
	})
	if !errors.Is(err, errNotWaiting) {
		return err == nil, err
	}
	rows, err := GetRequests(q, OpRequests(op))
	if err != nil {
		return false, err
	}
	for _, r := range rows {
		if r.SendState() == SendSent && r.SendOp.String == op {
			return false, ErrSendPending
		}
	}
	return false, MarkUnsent(q, op)
}

// MarkPrompted records that session took r as its first prompt: its wait counts from now.
func MarkPrompted(q Q, rid int64, session string) error {
	_, err := store.ExecRequests(q, "UPDATE @requests SET typed_at = ?, typed_session = ? WHERE id = ? AND sending = 'sent'", Now(), NullStr(session), rid)
	return err
}

// MarkUnsent records that nothing of op was written: its requests wait again.
func MarkUnsent(q Q, op string) error {
	return AtOnce(q, func(q Q) error {
		for _, rid := range OpRequests(op) {
			if _, err := waitAgain(q, sendNotWritten, rid, op, "send_note = send_note"); err != nil {
				return err
			}
		}
		return nil
	})
}

// MarkMissing records that the session's record does not show request rid of op, or, with note SendMaybe, that it cannot be read: the
// request waits to be written again.
func MarkMissing(q Q, rid int64, op, note string) (took bool, err error) {
	err = AtOnce(q, func(q Q) error {
		took, err = waitAgain(q, sendMissing, rid, op, "send_note = ?", NullStr(note))
		return err
	})
	return took && err == nil, err
}

// waitAgain takes request rid back to waiting, and with it what its write left: the notices folded into it are owed again, and it does not
// count as told.
func waitAgain(q Q, e sendEvent, rid int64, op string, note sqltext.SQL, args ...any) (took bool, err error) {
	r, folded, err := foldedInto(q, rid)
	if err != nil || r == nil {
		return false, err
	}
	took, err = sendTo(q, e, rid, op, "delivered_at = NULL, typed_at = NULL, typed_session = NULL, send_notices = NULL, "+note, args...)
	if err != nil || !took {
		return false, err
	}
	if err := markNotices(q, folded, 0, ""); err != nil {
		return false, err
	}
	if told, err := Cursor(q, "notify:"+r.Target); err != nil {
		return false, err
	} else if told == rid { // a task head is told again only when the cursor is void
		return true, ForgetTold(q, r.Target)
	}
	return true, ClearCursor(q, aheadKey(r.Target, rid))
}

// foldedInto is request rid and the notices folded into its last write.
func foldedInto(q Q, rid int64) (*Request, []int64, error) {
	r, err := GetRequest(q, rid)
	if err != nil || r == nil {
		return nil, nil, err
	}
	var raw sql.NullString
	if err := q.QueryRow("SELECT send_notices FROM requests WHERE id = ?", rid).Scan(&raw); err != nil || raw.String == "" {
		return r, nil, err
	}
	var folded []int64
	return r, folded, json.Unmarshal([]byte(raw.String), &folded)
}

// markNotices records that these notices went out to session at at, or, with at 0, that they did not.
func markNotices(q Q, rids []int64, at int64, session string) error {
	var when any
	if at != 0 {
		when = at
	}
	for _, rid := range rids {
		if _, err := store.ExecRequests(q, "UPDATE @requests SET delivered_at = ?, typed_at = ?, typed_session = ? WHERE id = ? AND notice >= 1 AND state = 'landed'",
			when, when, NullStr(session), rid); err != nil {
			return err
		}
	}
	return nil
}

// MarkUnsure records that op was written and not seen in time; note SendStays says it is not written again by itself.
func MarkUnsure(q Q, op, note string) error {
	for _, rid := range OpRequests(op) {
		if _, err := sendTo(q, sendUnconfirmed, rid, op, "send_note = COALESCE(?, send_note)", NullStr(note)); err != nil {
			return err
		}
	}
	return nil
}

// MarkLanded records that the session has request rid, whichever way it was seen. A notice waits for its digest and a person has no session,
// so their delivered_at stays its own.
func MarkLanded(q Q, rid int64) error {
	now := Now()
	if _, err := store.ExecRequests(q, "UPDATE @requests SET landed_at = COALESCE(landed_at, ?) WHERE id = ? AND state NOT IN ("+sqltext.Quoted(neverReachedTarget)+")", now, rid); err != nil {
		return err
	}
	if err := StampTaskDelivered(q, rid); err != nil {
		return err
	}
	res, err := store.ExecRequests(q, "UPDATE @requests SET state = 'landed', state_at = ?1, sending = NULL, send_note = NULL, send_notices = NULL, "+
		"delivered_at = COALESCE(delivered_at, ?1), typed_at = CASE WHEN sending IS NOT NULL THEN COALESCE(typed_at, ?1) ELSE typed_at END "+
		"WHERE id = ?2 AND state = 'queued' AND NOT "+actor.PersonSQL("target"), now, rid)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	return refreshSentOfRequest(q, rid) // no longer queued, so its task may be sent no more
}

// closeWhere closes request rid, and its way with it, if it is still queued and matches the condition and, which binds no parameters. Held,
// its message was not written, so the notices folded into it are owed again.
func closeWhere(q Q, rid int64, state, verdict string, and sqltext.SQL) (bool, error) {
	stored, err := storedState(q, rid, state)
	if err != nil {
		return false, err
	}
	before, folded, err := foldedInto(q, rid)
	if err != nil || before == nil {
		return false, err
	}
	// State landed carries landed_at: a typed row closed before the sweep confirmed it landed by its typing, so a reply since counts as its answer.
	res, err := store.ExecRequests(q, ("UPDATE @requests SET state = ?1, state_at = ?2, queue_order = NULL, sending = NULL, send_note = NULL, send_notices = NULL, " +
		"landed_at = CASE WHEN ?1 = 'landed' AND NOT " + actor.PersonSQL("target") + " THEN COALESCE(landed_at, typed_at) ELSE landed_at END " +
		"WHERE id = ?3 AND state = 'queued'" + and), stored, Now(), rid)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, nil
	}
	if before.Sending == SendHeld {
		if err := markNotices(q, folded, 0, ""); err != nil {
			return false, err
		}
	}
	if verdict != "" {
		if err := addReason(q, rid, verdict); err != nil {
			return false, err
		}
	}
	return true, refreshSentOfRequest(q, rid)
}

// MarkCameRestarting notes that request rid came while its agent restarted.
func MarkCameRestarting(q Q, rid int64) error {
	_, err := store.ExecRequests(q, "UPDATE @requests SET send_note = ? WHERE id = ? AND state = 'queued' AND sending IS NULL AND send_note IS NULL", SendRestarting, rid)
	return err
}

// MarkNoticesDigested marks these landed notices delivered, once.
func MarkNoticesDigested(q Q, rids []int64) error {
	for _, id := range rids {
		if _, err := store.ExecRequests(q, "UPDATE @requests SET delivered_at = COALESCE(delivered_at, ?) WHERE id = ? AND notice >= 1 AND state = 'landed'", Now(), id); err != nil {
			return err
		}
	}
	return nil
}

// OnTheWayTo is the messages with target's session or its port: held, sent or unsure.
func OnTheWayTo(q Q, target string) ([]*Request, error) {
	return requestRows(q, "SELECT "+requestCols+" FROM requests WHERE target = ? AND state = 'queued' AND sending IS NOT NULL ORDER BY queue_order, id", target)
}

// PromptedSinceLaunch is whether the agent's latest launch has taken a prompt, as its hooks report it.
func PromptedSinceLaunch(q Q, agent string) (bool, error) {
	var prompted bool
	err := q.QueryRow("SELECT EXISTS (SELECT 1 FROM events WHERE agent = ?1 AND kind = 'UserPromptSubmit' AND id > "+
		"(SELECT MAX(id) FROM events WHERE agent = ?1 AND kind = ?2))", agent, SessionPreparedKind).Scan(&prompted)
	return prompted, err
}
