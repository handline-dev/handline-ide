package db

import (
	"context"
	"database/sql"
	"strings"

	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
)

// Notice and digest names.
const (
	NoticeRequester = "sys"
	DigestHead      = "Result digest - "
	Landed          = "landed"
)

const (
	eventRequest = "CASE WHEN json_valid(payload) THEN json_extract(payload, '$.request_id') END"
	eventTask    = "CASE WHEN json_valid(payload) THEN json_extract(payload, '$.task_id') END"
)

func onEvent(expr sqltext.SQL) sqltext.SQL { return sqltext.ReplaceAll(expr, "payload", "e.payload") }

// reasonSQL is what a request closed with: the last reason recorded for it (addReason).
var reasonSQL sqltext.SQL = "(SELECT json_extract(e.payload, '$.reason') FROM events e WHERE e.kind = 'request_reason' AND " + onEvent(eventRequest) +
	" = requests.id ORDER BY e.id DESC LIMIT 1) AS reason"

// leftoverDelivery is a task delivery whose tasks have all ended or are neither owned nor acted on by its target: nothing can be done with
// it, so nothing that hands requests out or counts them reads it.
var leftoverDelivery sqltext.SQL = "(requests.kind = 'task' AND EXISTS (SELECT 1 FROM task_requests l0 WHERE l0.request_id = requests.id) " +
	"AND NOT EXISTS (SELECT 1 FROM task_requests l JOIN tasks t ON t.id = l.task_id " +
	"WHERE l.request_id = requests.id AND t.done_evidence IS NULL AND t.discarded_by IS NULL " +
	"AND requests.target IN (t.owner, " + ActingSQL("t") + ")))"

// heldDeliveries is the task deliveries to the target (?1) that landed unanswered: the task they carry, open, it still holds, kept in its
// queue. They are found from the open tasks it owns, not among every request it was ever sent.
const heldDeliveries = "SELECT " + requestCols + " FROM requests WHERE id IN (SELECT l.request_id FROM tasks t JOIN task_requests l ON l.task_id = t.id " +
	"WHERE t.owner = ?1 AND t.done_evidence IS NULL AND t.discarded_by IS NULL) AND target = ?1 AND state = 'landed' AND kind = 'task' AND queue_order IS NOT NULL"

// Request is one requests row, with the Reason GetRequest adds.
type Request struct {
	ID, TS, ChainDepth                                int64
	Requester, Target, Body, State, Ref               string
	Kind, ChainID, TypedSess, Quote                   sql.NullString
	ParentID, DeliveredAt, TypedAt, LandedAt, SendNow sql.NullInt64
	Notice, ReadAt, StateAt, EdgeOK                   sql.NullInt64
	QueueOrder                                        sql.NullFloat64

	Reason sql.NullString
}

const requestCols = "id, ts, requester, target, body, kind, chain_depth, parent_id, chain_id, state, queue_order, " +
	"delivered_at, typed_at, typed_session, landed_at, send_now, notice, read_at, state_at, edge_ok, ref, quote"

func (r *Request) dest() []any {
	return []any{&r.ID, &r.TS, &r.Requester, &r.Target, &r.Body, &r.Kind, &r.ChainDepth, &r.ParentID,
		&r.ChainID, &r.State, &r.QueueOrder, &r.DeliveredAt, &r.TypedAt, &r.TypedSess, &r.LandedAt, &r.SendNow, &r.Notice, &r.ReadAt,
		&r.StateAt, &r.EdgeOK, &r.Ref, &r.Quote}
}

func requestRows(q Q, query sqltext.SQL, args ...any) ([]*Request, error) {
	rows, err := q.Query(string(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Request
	for rows.Next() {
		r := &Request{}
		if err := rows.Scan(r.dest()...); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetRequest is the request with id rid, nil when there is no such request.
func GetRequest(q Q, rid int64) (*Request, error) {
	r := &Request{}
	err := q.QueryRow(string("SELECT "+requestCols+", "+reasonSQL+" FROM requests WHERE id = ?"), rid).Scan(append(r.dest(), &r.Reason)...)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return r, err
}

// GetRequests is the requests with ids that exist, without their closing reason.
func GetRequests(q Q, ids []int64) ([]*Request, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	return requestRows(q, "SELECT "+requestCols+" FROM requests WHERE id IN ("+sqltext.Marks(len(ids))+")", args...)
}

// IsStillQueued is whether request rid exists and is still queued.
func IsStillQueued(q Q, rid int64) (bool, error) {
	r, err := GetRequest(q, rid)
	return r != nil && r.State == "queued", err
}

// TellsNow is whether the request is told ahead of the queue (a say always, anything else once marked send-now).
func (r *Request) TellsNow() bool { return r.Kind.String == "say" || r.SendNow.Valid }

// addReason records what a request closed with.
func addReason(q Q, rid int64, text string) error {
	_, err := AddEvent(q, "", "request_reason", KV{"request_id", rid}, KV{"reason", text})
	return err
}

// NewRequest is what AddRequest takes; empty strings and zero pointers write NULL.
type NewRequest struct {
	Requester, Target, Body string
	Kind, ChainID           string
	ChainDepth              int64
	ParentID                int64  // 0: none
	State                   string // "": queued
	Verdict                 string
	Notice                  bool
	// Asks makes it a notice that asks its target to act (notice 3): its digest is typed at an idle target's prompt too.
	Asks bool
}

// NoticeAsks is the notice level of a notice that asks its target to act.
const NoticeAsks = 3

// AddRequest writes a request and answers its id. A notice, or a say to the founder, is born landed. Its edge_ok is 1: the writers
// check who may ask whom.
func AddRequest(q Q, n NewRequest) (int64, error) {
	state := n.State
	if state == "" {
		state = "queued"
	}
	now := Now()
	var landedAt, notice, parent any
	switch {
	case n.Asks:
		notice = NoticeAsks
	case n.Notice:
		notice = 1
	}
	landed := (notice != nil || actor.IsPerson(n.Target) && n.Kind == "say") && state == "queued"
	if landed || state == "done" {
		state = Landed
	}
	if landed {
		landedAt = now
	}
	if n.ParentID != 0 {
		parent = n.ParentID
	}
	table, err := store.NewRequestTable(q, n.Requester, n.Target, n.Kind) // a person's chat with an agent is kept in the person's store
	if err != nil {
		return 0, err
	}
	rid, err := store.TakeRequestID(q) // one id across the board and the stores
	if err != nil {
		return 0, err
	}
	_, err = q.Exec(string(sqltext.ReplaceAll("INSERT INTO @table(id, ts, requester, target, body, kind, chain_depth, parent_id, state, chain_id, edge_ok, landed_at, state_at, notice) "+
		"VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)", "@table", table)),
		rid, now, n.Requester, n.Target, n.Body, NullStr(n.Kind), n.ChainDepth, parent, state,
		NullStr(n.ChainID), 1, landedAt, now, notice)
	if err != nil {
		return 0, err
	}
	if n.Verdict != "" {
		if err := addReason(q, rid, n.Verdict); err != nil {
			return 0, err
		}
	}
	if n.ChainID == "" { // a request with no parent starts its own chain, named after itself
		if _, err := store.ExecRequests(q, "UPDATE @requests SET chain_id = ? WHERE id = ?", itoa(rid), rid); err != nil {
			return 0, err
		}
	}
	_, err = store.ExecRequests(q, "UPDATE @requests SET queue_order = ? WHERE id = ?", rid, rid)
	return rid, err
}

// storedState is the state a close with this intent leaves ("done" is answered, so landed; "rejected" is landed
// if it had been delivered, else withdrawn).
func storedState(q Q, rid int64, intent string) (string, error) {
	switch intent {
	case "done", Landed:
		return Landed, nil
	case "rejected":
		var delivered, landed sql.NullInt64
		err := q.QueryRow("SELECT delivered_at, landed_at FROM requests WHERE id = ?", rid).Scan(&delivered, &landed)
		if err == nil && (delivered.Int64 != 0 || landed.Int64 != 0) {
			return Landed, nil
		}
		if err != nil && err != sql.ErrNoRows {
			return "", err
		}
		return "withdrawn", nil
	}
	return intent, nil
}

// neverReachedTarget are the states a request leaves 'queued' for without reaching its target.
var neverReachedTarget = []sqltext.SQL{"denied", "withdrawn", "replaced"}

// ChainMembers is the asks of a chain that reached their target.
func ChainMembers(q Q, chainID string) ([]*Request, error) {
	return requestRows(q, "SELECT "+requestCols+" FROM requests WHERE chain_id = ? AND state NOT IN ("+sqltext.Marks(len(neverReachedTarget))+") ORDER BY id",
		kindArgs([]any{chainID}, sqltext.Strings(neverReachedTarget))...)
}

// QueuedFor is what the target has in line, by queue_order.
func QueuedFor(q Q, target string) ([]*Request, error) {
	return requestRows(q, "SELECT "+requestCols+" FROM requests WHERE target = ?1 AND state = 'queued' AND NOT "+leftoverDelivery+
		" UNION ALL "+heldDeliveries+" AND NOT "+leftoverDelivery+" ORDER BY queue_order, id", target)
}

// QueuedAwaiting is the requests queued for target that nothing has closed or landed, oldest first: the rows the stuck findings read.
func QueuedAwaiting(q Q, target string) ([]*Request, error) {
	return requestRows(q, "SELECT "+requestCols+" FROM requests WHERE state = 'queued' AND NOT "+leftoverDelivery+" AND target = ? ORDER BY ts", target)
}

// UndeliveredFor is the queued requests the target has never been shown.
func UndeliveredFor(q Q, target string) ([]*Request, error) {
	return requestRows(q, "SELECT "+requestCols+" FROM requests WHERE target = ? AND state = 'queued' AND NOT "+leftoverDelivery+" AND delivered_at IS NULL ORDER BY queue_order, id", target)
}

func firstOf(rows []*Request, err error, keep func(*Request) bool) (*Request, error) {
	if err != nil {
		return nil, err
	}
	var live []*Request
	for _, r := range rows {
		if keep(r) {
			live = append(live, r)
		}
	}
	if len(live) == 0 {
		return nil, nil
	}
	return live[0], nil
}

// HeadOfQueue is the one request the target is meant to be working on, or nil. A say is never this. skip is a
// request id to leave out (0: none).
func HeadOfQueue(q Q, target string, skip int64) (*Request, error) {
	rows, err := QueuedFor(q, target)
	return firstOf(rows, err, func(r *Request) bool { return r.Kind.String != "say" && r.ID != skip })
}

// PromoteToFront moves a queued request ahead of the other undelivered requests queued for its target, never ahead of one delivered.
func PromoteToFront(q Q, rid int64) error {
	var target string
	err := q.QueryRow("SELECT target FROM requests WHERE id = ? AND state = 'queued'", rid).Scan(&target)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	var floor sql.NullFloat64
	if err := q.QueryRow("SELECT MIN(queue_order) FROM requests WHERE target = ? AND state = 'queued' AND delivered_at IS NULL", target).Scan(&floor); err != nil {
		return err
	}
	order := float64(rid)
	if floor.Valid {
		order = floor.Float64 - 1
	}
	_, err = store.ExecRequests(q, "UPDATE @requests SET queue_order = ? WHERE id = ?", order, rid)
	return err
}

// UnreachedCount is how much is still owed the agent because it has not reached it.
func UnreachedCount(q Q, agent string) (int, error) {
	u, err := UndeliveredFor(q, agent)
	return len(u), err
}

// QueueDepth is how many requests target has in line (QueuedFor).
func QueueDepth(q Q, target string) (int, error) {
	rows, err := QueuedFor(q, target)
	return len(rows), err
}

// OpenAskIDs is what the agent asked that nobody has answered.
func OpenAskIDs(q Q, requester string) ([]int64, error) {
	return IDs(q, "SELECT id FROM requests WHERE requester = ? AND state = 'queued' ORDER BY id", requester)
}

// IDs is the first column of each row as an id.
func IDs(q Q, query sqltext.SQL, args ...any) ([]int64, error) {
	return column[int64](q, query, args...)
}

// column is the one column a read gives.
func column[T any](q Q, query sqltext.SQL, args ...any) ([]T, error) {
	rows, err := q.Query(string(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []T
	for rows.Next() {
		var value T
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		out = append(out, value)
	}
	return out, rows.Err()
}

// MarkRead records that person has in front of them each of these that is to them, once.
func MarkRead(q Q, person string, rids []int64) error {
	for _, id := range rids {
		if _, err := store.ExecRequests(q, "UPDATE @requests SET read_at = COALESCE(read_at, ?) WHERE id = ? AND target = ?", Now(), id, person); err != nil {
			return err
		}
	}
	return nil
}

// MarkReadBy marks request rid read by target, the agent it was told to, once.
func MarkReadBy(q Q, rid int64, target string) error {
	_, err := store.ExecRequests(q, "UPDATE @requests SET read_at = COALESCE(read_at, ?) WHERE id = ? AND target = ?", Now(), rid, target)
	return err
}

// PendingNotices is the notices the target has not been shown, oldest first.
func PendingNotices(q Q, target string) ([]*Request, error) {
	return requestRows(q, "SELECT "+requestCols+" FROM requests WHERE target = ? AND notice >= 1 AND state = 'landed' AND delivered_at IS NULL AND NOT EXISTS (SELECT 1 FROM wake_launches w, json_each(w.notices) n WHERE w.agent = requests.target AND n.value = requests.id) ORDER BY id", target)
}

// NoticeWaiting is one agent with a notice waiting and when its oldest unshown notice landed.
type NoticeWaiting struct {
	Agent string
	Since int64
}

// AgentsWithNotices is every agent with a landed notice not yet shown, by agent, with when its oldest landed.
func AgentsWithNotices(q Q) ([]NoticeWaiting, error) {
	rows, err := q.Query(string("SELECT target, MIN(landed_at) FROM requests WHERE notice >= 1 AND state = 'landed' AND delivered_at IS NULL AND NOT " + actor.PersonSQL("target") + " GROUP BY target ORDER BY target"))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []NoticeWaiting
	for rows.Next() {
		var n NoticeWaiting
		var since sql.NullInt64
		if err := rows.Scan(&n.Agent, &since); err != nil {
			return nil, err
		}
		n.Since = since.Int64
		out = append(out, n)
	}
	return out, rows.Err()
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

// MarkNoticesShown records that these notices went out inside a typed delivery to session.
func MarkNoticesShown(q Q, rids []int64, session string) error {
	for _, id := range rids {
		if _, err := store.ExecRequests(q, "UPDATE @requests SET delivered_at = COALESCE(delivered_at, ?), typed_at = ?, typed_session = ? WHERE id = ? AND notice >= 1 AND state = 'landed'",
			Now(), Now(), NullStr(session), id); err != nil {
			return err
		}
	}
	return nil
}

// MarkFounderAuthored records that the request's words are the founder's own. Only chat.send calls it, and only for a connection whose
// proven role is founder: never from a name, the text, or a requester an agent can write.
func MarkFounderAuthored(q Q, rid int64) error {
	_, err := store.ExecRequests(q, "UPDATE @requests SET founder_auth = 1 WHERE id = ?", rid)
	return err
}

// SetQuote keeps the words of its parent a message quotes (chat.send quote), delivered as a > block above its body.
func SetQuote(q Q, rid int64, quote string) error {
	_, err := store.ExecRequests(q, "UPDATE @requests SET quote = ? WHERE id = ?", quote, rid)
	return err
}

// SetAnswersPrompt records that message rid answered the question of prompt row prompt.
func SetAnswersPrompt(q Q, rid, prompt int64) error {
	_, err := store.ExecRequests(q, "UPDATE @requests SET answers_prompt = ? WHERE id = ?", prompt, rid)
	return err
}

// MarkFounderSaid records that a founder's own message is said through the inbox, not typed: its agent could not be typed at.
func MarkFounderSaid(q Q, rid int64) error {
	_, err := store.ExecRequests(q, "UPDATE @requests SET founder_auth = 2 WHERE id = ? AND founder_auth = 1", rid)
	return err
}

// UntaskedFounderMessage is the ref of the founder's newest own message to agent since since that no task was made from: what
// task.request would turn into work; "" for none.
func UntaskedFounderMessage(q Q, agent string, since int64) (string, error) {
	var ref string
	err := q.QueryRow("SELECT COALESCE(ref, '') FROM requests r WHERE r.target = ? AND r.kind = 'say' AND r.founder_auth >= 1 AND r.ts >= ? "+
		"AND r.state NOT IN ('denied', 'withdrawn', 'replaced') AND NOT EXISTS (SELECT 1 FROM tasks t WHERE t.from_request = r.id) "+
		"AND NOT EXISTS (SELECT 1 FROM task_requests l WHERE l.request_id = r.id) ORDER BY r.ts DESC, r.id DESC LIMIT 1", agent, since).Scan(&ref)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return ref, err
}

// FounderAuthored is whether MarkFounderAuthored marked the request and it is typed, not said (MarkFounderSaid).
func FounderAuthored(q Q, rid int64) (bool, error) {
	var v int
	err := q.QueryRow("SELECT founder_auth FROM requests WHERE id = ?", rid).Scan(&v)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return v == 1, err
}

// MarkDelivered records that a queued request was shown to its target, once. False when it was withdrawn or replaced first.
func MarkDelivered(q Q, rid int64) (bool, error) {
	res, err := store.ExecRequests(q, "UPDATE @requests SET delivered_at = COALESCE(delivered_at, ?) WHERE id = ? AND state = 'queued'", Now(), rid)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return false, nil
	}
	var target string
	if err := q.QueryRow("SELECT target FROM requests WHERE id = ?", rid).Scan(&target); err != nil {
		return false, err
	}
	// Only work ends the idle spell's progress note: a task request linked to a task. A say, FYI or founder ping leaves it.
	var linked int
	if err := q.QueryRow("SELECT COUNT(*) FROM requests r JOIN task_requests l ON l.request_id = r.id WHERE r.id = ? AND r.kind = 'task'", rid).Scan(&linked); err != nil {
		return false, err
	}
	if linked > 0 {
		if err := SetMeta(q, AgentProgressKey(target), ""); err != nil {
			return false, err
		}
	}
	if actor.IsPerson(target) { // a person has no transcript to land in: drawn is delivered
		return true, StampTaskDelivered(q, rid)
	}
	return true, holdDelivered(q, rid, target)
}

// HoldHead makes an eligible queue head current when the agent's way is free.
func HoldHead(q Q, agent string) error {
	return holdHead(q, agent, nil)
}

func holdHead(q Q, agent string, afterRead func()) error {
	const setCurrent = true
	id, err := eligibleHead(q, agent)
	if err != nil || id == 0 {
		return err
	}
	if database, ok := q.(*sql.DB); ok {
		if afterRead != nil {
			afterRead()
		}
		return holdHeadTx(database, agent)
	}
	return SetCurrentTask(q, agent, id, setCurrent)
}

func holdHeadTx(database *sql.DB, agent string) error {
	const setCurrent = true
	tx, err := database.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	id, err := eligibleHead(tx, agent)
	if err != nil {
		return err
	}
	if id != 0 {
		if err := SetCurrentTask(tx, agent, id, setCurrent); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func eligibleHead(q Q, agent string) (int64, error) {
	if free, err := wayFree(q, agent); err != nil || !free {
		return 0, err
	}
	head, err := EffectiveTaskHead(q, agent)
	if err != nil || head == nil {
		return 0, err
	}
	tasks, err := TasksForRequest(q, head.ID)
	if err != nil {
		return 0, err
	}
	for _, task := range tasks {
		if task.Acting != agent || task.Ended() {
			continue
		}
		waits, err := TaskWaits(q, task.ID)
		if err != nil {
			return 0, err
		}
		if waits {
			continue
		}
		return task.ID, nil
	}
	return 0, nil
}

// holdDelivered makes the task rid delivers its agent's current one when wayFree.
func holdDelivered(q Q, rid int64, agent string) error {
	if free, err := wayFree(q, agent); err != nil || !free {
		return err
	}
	var tid int64
	err := q.QueryRow("SELECT t.id FROM tasks t JOIN task_requests l ON l.task_id = t.id JOIN requests r ON r.id = l.request_id "+
		"WHERE r.id = ? AND r.kind = 'task' AND t.owner = ? AND t.done_evidence IS NULL AND t.discarded_by IS NULL LIMIT 1", rid, agent).Scan(&tid)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	return SetCurrentTask(q, agent, tid, true)
}

// ClearDelivered undoes MarkDelivered for a request whose typing failed.
func ClearDelivered(q Q, rid int64) error {
	_, err := store.ExecRequests(q, "UPDATE @requests SET delivered_at = NULL WHERE id = ? AND state = 'queued'", rid)
	return err
}

// ClearDeliveredWhileHeld clears the request's delivery stamp only while its send cursor still holds it.
func ClearDeliveredWhileHeld(q Q, rid int64, cursor string, held, writing int64) error {
	_, err := store.ExecRequests(q, "UPDATE @requests SET delivered_at = NULL WHERE id = ? AND state = 'queued' "+
		"AND EXISTS (SELECT 1 FROM cursors WHERE name = ? AND row_id IN (?, ?))", rid, cursor, held, writing)
	return err
}

// MarkTyped records that the send went through into session's terminal; not delivered until MarkLanded. The CLI's echo can land the
// request before the send records its typing: a landed request is stamped only when it has no typing yet.
func MarkTyped(q Q, rid int64, session string) error {
	_, err := store.ExecRequests(q, "UPDATE @requests SET typed_at = ?, typed_session = ? WHERE id = ? AND (landed_at IS NULL OR typed_at IS NULL)", Now(), NullStr(session), rid)
	return err
}

// MarkLanded records that the receiving session's transcript holds the request.
func MarkLanded(q Q, rid int64) error {
	now := Now()
	if _, err := store.ExecRequests(q, "UPDATE @requests SET landed_at = COALESCE(landed_at, ?) WHERE id = ?", now, rid); err != nil {
		return err
	}
	if err := StampTaskDelivered(q, rid); err != nil {
		return err
	}
	res, err := store.ExecRequests(q, ("UPDATE @requests SET state = 'landed', state_at = ? WHERE id = ? AND state = 'queued' AND NOT " + actor.PersonSQL("target")), now, rid)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n > 0 {
		if err := refreshSentOfRequest(q, rid); err != nil { // no longer queued, so its task may be sent no more
			return err
		}
	}
	return settleSendLedger(q, rid)
}

// MarkSeenLanded is MarkLanded for a request whose text was seen in the session's transcript. Seen is handed over, whichever path saw it: a
// retype clears delivered_at, and a prompt the CLI queued mid-turn lands without the delivery stamping it again. A notice waits for its
// digest, so its delivered_at stays its own. typed_at is left to a late MarkTyped, which also records the session.
func MarkSeenLanded(q Q, rid int64) error {
	if err := MarkLanded(q, rid); err != nil {
		return err
	}
	_, err := store.ExecRequests(q, ("UPDATE @requests SET delivered_at = COALESCE(delivered_at, ?) WHERE id = ? AND COALESCE(notice, 0) = 0 AND NOT " + actor.PersonSQL("target")), Now(), rid)
	return err
}

// settleSendLedger drops the send ledger entry of each message that carried rid once every request it carried has landed, been read or
// left the queue: the message's fate is known, and an entry kept until its session ends only makes that end report it as unknown.
func settleSendLedger(q Q, rid int64) error {
	rows, err := q.Query("SELECT name FROM cursors WHERE name LIKE 'send:%:request:%' AND "+
		"',' || substr(name, instr(name, ':request:') + 9) || ',' LIKE '%,' || ? || ',%'", rid)
	if err != nil {
		return err
	}
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return err
		}
		names = append(names, n)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, n := range names {
		ids := "," + n[strings.Index(n, ":request:")+9:] + ","
		var open int
		if err := q.QueryRow("SELECT count(*) FROM requests WHERE ? LIKE '%,' || id || ',%' AND state = 'queued' AND landed_at IS NULL AND read_at IS NULL",
			ids).Scan(&open); err != nil {
			return err
		}
		if open == 0 {
			if _, err := q.Exec("DELETE FROM cursors WHERE name = ?", n); err != nil {
				return err
			}
		}
	}
	return nil
}

// AwaitingLanding is the requests typed at target that its transcript has not shown yet.
func AwaitingLanding(q Q, target string) ([]*Request, error) {
	return requestRows(q, "SELECT "+requestCols+" FROM requests WHERE target = ? AND state = 'queued' AND typed_at IS NOT NULL AND landed_at IS NULL ORDER BY queue_order, id", target)
}

// OweAgain marks a typed line the transcript never showed as owed again.
func OweAgain(q Q, rid int64) error {
	_, err := store.ExecRequests(q, "UPDATE @requests SET delivered_at = NULL, typed_at = NULL, typed_session = NULL WHERE id = ? AND state = 'queued' AND landed_at IS NULL", rid)
	return err
}

// MarkSendNow marks a request to be told as soon as the target can be typed at. False when delivered, closed or missing.
func MarkSendNow(q Q, rid int64) (bool, error) {
	res, err := store.ExecRequests(q, "UPDATE @requests SET send_now = COALESCE(send_now, ?) WHERE id = ? AND state = 'queued' AND delivered_at IS NULL", Now(), rid)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// SendNowPending is the marked requests for target not yet shown to it, in the order pressed.
func SendNowPending(q Q, target string) ([]*Request, error) {
	return requestRows(q, "SELECT "+requestCols+" FROM requests WHERE target = ? AND state = 'queued' AND NOT "+leftoverDelivery+
		" AND (send_now IS NOT NULL OR kind = 'say') AND delivered_at IS NULL ORDER BY COALESCE(send_now, ts), id", target)
}

// FounderPending is people's requests to target not yet shown to it, oldest first.
func FounderPending(q Q, target string) ([]*Request, error) {
	return requestRows(q, "SELECT "+requestCols+" FROM requests WHERE target = ? AND "+actor.PersonSQL("requester")+" AND NOT "+leftoverDelivery+
		" AND state = 'queued' AND delivered_at IS NULL ORDER BY queue_order, id", target)
}

// RetireIfUndelivered moves a still-queued, undelivered request to a terminal state, atomically. A notice is born landed, not queued:
// a withdrawal of one that is still waiting (in no digest and in no delivery) is taken back the same way.
func RetireIfUndelivered(q Q, rid int64, state, verdict string) (bool, error) {
	took, err := closeWhere(q, rid, state, verdict, " AND delivered_at IS NULL")
	if took || err != nil || state != "withdrawn" {
		return took, err
	}
	return withdrawUndeliveredNotice(q, rid, verdict)
}

func withdrawUndeliveredNotice(q Q, rid int64, verdict string) (bool, error) {
	res, err := store.ExecRequests(q, "UPDATE @requests SET state = 'withdrawn', state_at = ?, queue_order = NULL WHERE id = ? AND notice >= 1 AND state = 'landed' AND delivered_at IS NULL",
		Now(), rid)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, nil
	}
	if verdict != "" {
		if err := addReason(q, rid, verdict); err != nil {
			return false, err
		}
	}
	return true, refreshSentOfRequest(q, rid)
}

// CloseIfQueued closes a request still open, delivered or not, atomically, keeping verdict as
// the reason it closed with; true only if this call closed it.
func CloseIfQueued(q Q, rid int64, state, verdict string) (bool, error) {
	return closeWhere(q, rid, state, verdict, "")
}

// closeWhere closes request rid if it is still queued and matches the condition and, which binds no parameters.
func closeWhere(q Q, rid int64, state, verdict string, and sqltext.SQL) (bool, error) {
	stored, err := storedState(q, rid, state)
	if err != nil {
		return false, err
	}
	// State landed carries landed_at: a typed row closed before the sweep confirmed it landed by its typing, so a reply since counts as its answer.
	res, err := store.ExecRequests(q, ("UPDATE @requests SET state = ?1, state_at = ?2, queue_order = NULL, " +
		"landed_at = CASE WHEN ?1 = 'landed' AND NOT " + actor.PersonSQL("target") + " THEN COALESCE(landed_at, typed_at) ELSE landed_at END " +
		"WHERE id = ?3 AND state = 'queued'" + and), stored, Now(), rid)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, nil
	}
	if err := settleSendLedger(q, rid); err != nil {
		return false, err
	}
	if verdict != "" {
		if err := addReason(q, rid, verdict); err != nil {
			return false, err
		}
	}
	return true, refreshSentOfRequest(q, rid)
}

// ClosedUnder is whether the request was closed out from under its target rather than answered by it.
func ClosedUnder(q Q, rid int64) (bool, error) { return RequestHasEvent(q, "closed_under", rid) }

// RequestHasEvent: an event of kind names the request.
func RequestHasEvent(q Q, kind string, rid int64) (bool, error) {
	var one int
	err := q.QueryRow("SELECT 1 FROM events WHERE kind = ? AND "+eventRequest+" = ? LIMIT 1", kind, rid).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

// StandingDenial is the id of an identical ask already refused inside the window, 0 for none.
func StandingDenial(q Q, requester, target, body string, since int64) (int64, error) {
	var id int64
	err := q.QueryRow("SELECT id FROM requests WHERE requester = ? AND target = ? AND body = ? AND state = 'denied' AND ts >= ? ORDER BY id DESC LIMIT 1",
		requester, target, body, since).Scan(&id)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return id, err
}

// Notice is a say the board wrote for its target in a transaction, to be told after the commit.
type Notice struct {
	RID       int64
	To, Text  string
	Unblocked int64 // the task an "unblocked" say is about
}

// ReopenLanded puts a landed request back to queued: the one undo of landing, for a message the person may still cancel.
func ReopenLanded(q Q, rid int64) (bool, error) {
	res, err := store.ExecRequests(q, "UPDATE @requests SET state = 'queued', state_at = ? WHERE id = ? AND state = 'landed'", Now(), rid)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// TakeBackSay takes back say rid while it is queued and undelivered: withdrawn, or, when a notice digest was folded into it
// (SayNowWithNotices), cut to that digest, which stays queued. It answers whether it changed the request.
func TakeBackSay(q Q, rid int64) (bool, error) {
	var body string
	err := q.QueryRow("SELECT body FROM requests WHERE id = ? AND state = 'queued' AND delivered_at IS NULL", rid).Scan(&body)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	const open = "id = ? AND state = 'queued' AND delivered_at IS NULL"
	var res sql.Result
	if at := strings.Index(body, "\n\n"+DigestHead); at >= 0 {
		res, err = store.ExecRequests(q, "UPDATE @requests SET body = ? WHERE "+open, body[at+2:], rid)
	} else {
		res, err = store.ExecRequests(q, "UPDATE @requests SET state = 'withdrawn', state_at = ?, queue_order = NULL WHERE "+open, Now(), rid)
	}
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
