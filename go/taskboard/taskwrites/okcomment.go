package taskwrites

import (
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// okMethod is task.ok, "OK, merge": the founder's turn on a Ready task comes off, and the task goes to the land_by agent it waited for,
// with the assignee's result as the note, as the assignee's own handoff would have. Its assignee records it so from the founder's comment.
func okMethod(home string, tell Teller) func(*rpc.Conn, map[string]any) (any, error) {
	return func(c *rpc.Conn, p map[string]any) (any, error) {
		tid, err := taskID(p)
		if err != nil {
			return nil, err
		}
		me := c.Caller.Actor()
		evidence, err := okEvidence(p, me)
		if err != nil {
			return nil, err
		}
		approvalNote, err := optText(p, "note")
		if err != nil {
			return nil, err
		}
		if approvalNote != "" && evidence != 0 {
			return nil, rpc.BadParam("only the person approving can add a note", "note")
		}
		shown, err := readyShown(p)
		if err != nil {
			return nil, err
		}
		merge, err := mergeBefore(c, tid, me, evidence, shown)
		if err != nil {
			return nil, err
		}
		var (
			h        Handover
			asked    *Asked
			comment  int64
			delivery told
			fixTold  told
		)
		out, err := c.Effect(func(tx *sql.Tx) (map[string]any, error) {
			var r *db.Review
			approver := me
			if evidence == 0 {
				r, err = readyTask(tx, tid, me, db.VerdictOK)
			} else {
				r, approver, err = readyFromComment(tx, tid, me, evidence)
			}
			if err == nil {
				err = staleReady(r, shown)
			}
			if err != nil {
				return nil, err
			}
			_, result, err := commentOf(tx, tid, r.Comment)
			if err != nil {
				return nil, err
			}
			if _, _, _, err := db.PopTurn(tx, tid, approver, db.TurnPass, "", 0, 0); err != nil {
				return nil, err
			}
			if approvalNote != "" {
				comment, delivery, err = addApprovalNote(tx, home, tid, approver, r.By, approvalNote)
				if err != nil {
					return nil, err
				}
			}
			if err := db.AddVerdict(tx, tid, approver, db.VerdictOK, comment, okFields(r, me, evidence)...); err != nil {
				return nil, err
			}
			if merge != nil { // merged above, at the head they were shown: the task's gate closes it when it sees the merge
				return accepted(fmt.Sprintf("T%d is approved: pull request %d of %s is merged at %s; the task closes with its merge commit", tid, merge.Number, merge.Repo,
					shortID(merge.Head)), nil), nil
			}
			note := okNote(r, approver, evidence) + result + r.Delivery
			if r.Pull != nil && r.Pull.Kind == AskFix { // the task is its agent's again with the turn off: it is told, not handed
				if fixTold, err = tellFix(tx, tid, r.By, note); err != nil {
					return nil, err
				}
				return accepted(fmt.Sprintf("T%d is approved: %s is told to fix its pull request", tid, addr.Ref(r.By)), nil), nil
			}
			if h, asked, err = confirmedHandOff(tx, tell, tid, me, r.LandBy, note, note, paths.ListAgents(home), teamRouted); err != nil {
				return nil, err
			}
			if !asked.OK { // all of it rolls back: the task stays Ready
				return nil, refusal(asked.Msg)
			}
			return accepted(fmt.Sprintf("T%d is approved: handed to %s to merge", tid, addr.Ref(r.LandBy)), nil), nil
		})
		if err != nil {
			return nil, err
		}
		if comment != 0 && c.Caller.Role == "owner" {
			keepOwners(c.Server().DB, home, tid, comment, me, out)
		}
		if asked != nil { // a merge hands the task to no one
			h.After = asked.After
			tell.HandedOver(h)
		}
		if comment != 0 {
			tell.Notified([]told{delivery})
		}
		if fixTold.RID != 0 {
			tell.Notified([]told{fixTold})
		}
		return out, nil
	}
}

// addApprovalNote keeps the person's comment and queues it for the agent whose result was approved.
func addApprovalNote(tx *sql.Tx, home string, tid int64, by, finisher, note string) (int64, told, error) {
	if err := claimImages(tx, home, by, note, "", "note"); err != nil {
		return 0, told{}, err
	}
	comment, err := db.AddComment(tx, tid, by, note)
	if err != nil {
		return 0, told{}, err
	}
	to, err := paths.LearnsAs(tx, finisher)
	if err != nil {
		return 0, told{}, err
	}
	text := fmt.Sprintf("T%d approved by %s (comment %d): %s", tid, addr.Ref(by), comment, note)
	rid, err := addSay(tx, to, text, notNotice)
	if err != nil {
		return 0, told{}, err
	}
	if err := db.LinkCommentTell(tx, comment, to, rid); err != nil {
		return 0, told{}, err
	}
	return comment, told{RID: rid, To: to, Text: text}, nil
}

// An agent records a person's "OK, merge" on a Ready task only from a comment of theirs it names as the evidence: the daemon checks
// the comment, never its words. The OK is any person's on the board.

// okEvidence is the comment an agent's task.ok names as a person's OK; 0 for a person's own, who names none.
func okEvidence(p map[string]any, by string) (int64, error) {
	_, given := p["comment"]
	if actor.IsPerson(by) {
		if given {
			return 0, rpc.BadParam("comment is for an agent recording your OK from your comment", "comment")
		}
		return 0, nil
	}
	if !given {
		return 0, refusal("Approve is a person's: an agent records it only from their comment (--comment <id>)")
	}
	n, ok := rpc.AsInt(p["comment"])
	if !ok || n <= 0 {
		return 0, rpc.BadParam("comment must be a comment's number", "comment")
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
