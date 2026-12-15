package taskwrites

import (
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
)

// An agent records a person's "OK, merge" on a Ready task only from a comment of theirs it names as the evidence: the daemon checks
// the comment, never its words. The OK is any person's on the board.

// okEvidence is the comment an agent's task.ok names as a person's OK; 0 for a person's own, who names none.
func okEvidence(p map[string]any, by string) (int64, error) {
	_, given := p["comment"]
	if actor.IsPerson(by) {
		if given {
			return 0, badParam("comment is for an agent recording your OK from your comment", "comment")
		}
		return 0, nil
	}
	if !given {
		return 0, refusal("Approve is a person's: an agent records it only from their comment (--comment <id>)")
	}
	n, ok := rpc.AsInt(p["comment"])
	if !ok || n <= 0 {
		return 0, badParam("comment must be a comment's number", "comment")
	}
	return n, nil
}

// readyFromComment is task tid's review and the person whose OK comment mid is, refused unless the task is Ready now, by owns it or made
// it Ready, and comment mid is on it from a person who may approve it (mayApprove), written after the newest Ready.
func readyFromComment(tx *sql.Tx, tid int64, by string, mid int64) (*db.Review, string, error) {
	t, err := openTask(tx, tid)
	if err != nil {
		return nil, "", err
	}
	r, err := db.TaskReview(tx, tid)
	if err != nil {
		return nil, "", err
	}
	if r == nil || !r.Ready {
		return nil, "", refusal(fmt.Sprintf("T%d is not Ready: only a person's comment on a Ready task can be taken as their approval", tid))
	}
	if by != t.Owner && by != r.By {
		return nil, "", refusal(fmt.Sprintf("T%d is not yours: only the agent that made it Ready records a person's OK", tid))
	}
	author, _, err := commentOf(tx, tid, mid)
	if err != nil {
		return nil, "", err
	}
	if why, err := approveRefusal(tx, tid, author); err != nil || why != "" {
		if err != nil {
			return nil, "", err
		}
		return nil, "", refusal(fmt.Sprintf("comment %d is not an approval: %s", mid, why))
	}
	if mid <= r.Comment {
		return nil, "", refusal(fmt.Sprintf("comment %d came before T%d was Ready: only a comment on this result is their approval", mid, tid))
	}
	return r, author, nil
}

// approveRefusal is why who may not approve task tid, or "": any person on the board approves it, not only the one its turn is on.
func approveRefusal(tx *sql.Tx, tid int64, who string) (string, error) {
	if !actor.IsPerson(who) {
		return fmt.Sprintf("Approve on T%d is a person's", tid), nil
	}
	return confirmRefusal(tx, tid, who, "approve")
}

// okFields are what an OK keeps beside the change it was given for: for an agent's, who recorded it and the founder's comment it named.
func okFields(r *db.Review, by string, evidence int64) []db.KV {
	out := changeFields(r.Content, r.Tip)
	if evidence != 0 {
		out = append(out, db.KV{K: "by", V: by}, db.KV{K: "evidence", V: evidence})
	}
	return out
}

// confirmedHandOff is handOffTold for the hand-on of a confirming act (Approve, Send back), whose caller its own check let through: any
// person on the board, not only the task's person or an owner.
func confirmedHandOff(tx *sql.Tx, tell Teller, tid int64, by, to, note, told string, agents []string, system bool, more ...kv) (Handover, *Asked, error) {
	t, err := getTask(tx, tid)
	if err != nil {
		return Handover{}, nil, err
	}
	if t == nil {
		return Handover{}, nil, refusal(fmt.Sprintf("no task T%d", tid))
	}
	return handOn(tx, tell, t, by, to, note, told, agents, system, more...)
}
