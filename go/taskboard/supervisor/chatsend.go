package supervisor

import (
	"strconv"
	"strings"

	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/taskboard/attachments"
)

// Where a message from chat.send to a structured agent is on its way into the CLI (contract x-delivery), as its request keeps it.

// ChatReceipt is Receipt in the contract: State is queued, sent, confirmed or unknown.
type ChatReceipt struct{ State, UUID string }

// StructuredAgent says whether messages to agent are delivered through a structured session.
func (e *Env) StructuredAgent(agent string) bool { return e.structuredAgent(agent) }

// ReceiptOf is the receipt of the message row to a structured agent. ok is false for a message that has none: a terminal agent's, or one the
// person took back.
func (e *Env) ReceiptOf(row *db.Request) (r ChatReceipt, ok bool) {
	if !e.structuredAgent(row.Target) {
		return r, false
	}
	return ReceiptFor(row)
}

// ReceiptFor is where row's message is: queued, sent, confirmed, or unknown for one that is not written again by itself. ok is false for one
// its sender took back, and for one the agent got some other way than a write of its own.
func ReceiptFor(row *db.Request) (r ChatReceipt, ok bool) {
	op := row.SendOp.String
	if op == "" && row.State == "queued" {
		op = db.RequestOp(row.ID)
	}
	r.UUID = delivery.UUIDFor(op)
	switch state := row.SendState(); {
	case op == "" || state == db.SendWithdrawn:
		return ChatReceipt{}, false
	case state == db.SendWaiting || state == db.SendHeld:
		r.State = string(delivery.Queued)
	case state == db.SendUnsure && row.SendNote.String == db.SendStays:
		r.State = Unknown
	case state == db.SendArrived:
		r.State = string(delivery.Confirmed)
	default:
		r.State = string(delivery.Sent)
	}
	return r, true
}

// Unknown is the receipt of a message written and never seen to arrive, which the daemon does not write again by itself.
const Unknown = "unknown"

// SendChat sends the message row to its structured agent under delivery d and answers the receipt. With no live session nothing is written:
// the receipt is queued and the usual delivery, which starts the session, tells the agent.
func (e *Env) SendChat(q db.Q, row *db.Request, d delivery.Delivery) (r ChatReceipt, ok bool, err error) {
	if !e.structuredAgent(row.Target) {
		return r, false, nil
	}
	if e.Agents.Live(row.Target) {
		if _, err := e.tellStructured(q, row, d); err != nil {
			return r, false, err
		}
		row, err = db.GetRequest(q, row.ID)
		if err != nil || row == nil {
			return r, false, err
		}
	}
	r, ok = e.ReceiptOf(row)
	return r, ok, nil
}

// PromoteHeld writes row's held message now. ok is false when it is not held (written already, or taken back); the receipt is then what it is.
func (e *Env) PromoteHeld(q db.Q, row *db.Request) (r ChatReceipt, ok bool, err error) {
	defer Catch(&err)
	if row.Sending == db.SendHeld && e.Agents.Live(row.Target) {
		receipt, err := e.Agents.Promote(row.Target, row.SendOp.String)
		if err != nil {
			return r, false, err
		}
		ok = receipt.State == delivery.Sent || receipt.State == delivery.Confirmed
	}
	r, has := e.ReceiptOf(must(db.GetRequest(q, row.ID)))
	return r, ok && has, nil
}

// imageLines is the path lines that follow a message's body when an agent is told of it: the images of the message (those its text names,
// then those it was sent with), then for a task's request those the comments it brings name, and its TaskNotes.
func (e *Env) imageLines(q db.Q, row *db.Request) string {
	var comments []string
	notes := ""
	if row.Kind.String == "task" {
		if t := taskOf(q, row); t != nil {
			comments = must(db.DeliveryCommentTexts(q, t.ID, row.Target, row.ID, db.CommentCap))
			if e.TaskNotes != nil {
				notes = must(e.TaskNotes(q, row.Target, t.ID))
			}
		}
	}
	lines := attachments.New(e.Home).MessageLines(q, row.ID, row.Body, comments...)
	if notes != "" {
		lines = strings.TrimSpace(lines + "\n" + notes)
	}
	return lines
}

// DaemonOp is the operation of a message the daemon wrote in its own words, with no one quoted.
const DaemonOp = "daemon:"

// AuthorsOfOp are the names that wrote the text a send operation carries, and whether the operation is one whose text is known: the
// requesters of request:<ids>, the requester whose request cancelled:<id> closed, and none for
// nothing for DaemonOp. Any other operation is not known, a notice:<n> (a digest of results, which quote agents) among them, and so is a
// request from the task board, whose notices carry an agent's words under its own name, or one that cannot be read.
func AuthorsOfOp(q db.Q, op string) (authors []string, known bool) {
	kind, _, _ := strings.Cut(op, ":")
	var rids []int64
	switch kind {
	case "daemon":
		return nil, true
	case "request":
		rids = db.OpRequests(op)
	case "cancelled":
		n, err := strconv.ParseInt(strings.TrimPrefix(op, "cancelled:"), 10, 64)
		if err != nil {
			return nil, false
		}
		rids = []int64{n}
	default:
		return nil, false
	}
	if len(rids) == 0 {
		return nil, false
	}
	for _, rid := range rids {
		row, err := db.GetRequest(q, rid)
		if err != nil || row == nil {
			return nil, false
		}
		if row.Requester == db.NoticeRequester {
			return nil, false
		}
		authors = append(authors, row.Requester)
	}
	return authors, true
}
