package taskwrites

import (
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
)

// An agent records the founder's "OK, merge" on a Ready task only from a comment of theirs it names as the evidence: the daemon checks
// the comment, never its words.

// okEvidence is the comment an agent's task.ok names as the founder's OK; 0 for the founder's own, who names none.
func okEvidence(p map[string]any, by string) (int64, error) {
	_, given := p["comment"]
	if by != actor.OwnerKey && actor.IsPerson(by) {
		return 0, refusal("Approve is the founder's")
	}
	if by == actor.OwnerKey {
		if given {
			return 0, badParam("comment is for an agent recording your OK from your comment", "comment")
		}
		return 0, nil
	}
	if !given {
		return 0, refusal("Approve is the founder's: an agent records it only from their comment (--comment <id>)")
	}
	n, ok := rpc.AsInt(p["comment"])
	if !ok || n <= 0 {
		return 0, badParam("comment must be a comment's number", "comment")
	}
	return n, nil
}

// readyFromComment is task tid's review, refused unless the task is Ready now, by owns it or made it Ready, and comment mid is the
// founder's on it, written after the newest Ready.
func readyFromComment(tx *sql.Tx, tid int64, by string, mid int64) (*db.Review, error) {
	t, err := openTask(tx, tid)
	if err != nil {
		return nil, err
	}
	r, err := db.TaskReview(tx, tid)
	if err != nil {
		return nil, err
	}
	if r == nil || !r.Ready {
		return nil, refusal(fmt.Sprintf("T%d is not Ready: only the founder's comment on a Ready task can be taken as their approval", tid))
	}
	if by != t.Owner && by != r.By {
		return nil, refusal(fmt.Sprintf("T%d is not yours: only the agent that made it Ready records the founder's OK", tid))
	}
	author, _, err := commentOf(tx, tid, mid)
	if err != nil {
		return nil, err
	}
	if author != actor.OwnerKey {
		return nil, refusal(fmt.Sprintf("comment %d is not the founder's: only their own comment is their approval", mid))
	}
	if mid <= r.Comment {
		return nil, refusal(fmt.Sprintf("comment %d came before T%d was Ready: only a comment on this result is their approval", mid, tid))
	}
	return r, nil
}

// okFields are what an OK keeps beside the change it was given for: for an agent's, who recorded it and the founder's comment it named.
func okFields(r *db.Review, by string, evidence int64) []db.KV {
	out := changeFields(r.Content, r.Tip)
	if evidence != 0 {
		out = append(out, db.KV{K: "by", V: by}, db.KV{K: "evidence", V: evidence})
	}
	return out
}
