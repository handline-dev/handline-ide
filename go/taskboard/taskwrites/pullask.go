package taskwrites

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/watch"
)

// A task whose done names its pull request waits on a gate until the pull request is merged. Three things in that wait are the owner's:
// a pull request the host says can be merged now (its Approve merges it, at the head commit that was looked at and no other), a pull
// request whose CI failed past the tries an agent is given, and a review by a person who may write to the repository, or a close by
// anyone, that asks for work. Each is a Ready on the task, with the owner's turn on top, that says which (db.PullAsk).

// The kinds of ask a Ready about a pull request makes: Approve merges it (AskMerge), or hands the task back to its agent to fix it
// (AskFix).
const (
	AskMerge = "merge"
	AskFix   = "fix"
)

// MergeTries is how many times CI that fails on a pull request goes back to the agent that opened it; the next failure is the owner's.
const MergeTries = 3

// MergePull merges pull request number of repo at head. It is the one place the daemon merges, as this machine's gh login; a test sets
// it.
var MergePull = func(ctx context.Context, repo string, number int64, head string) error {
	gh, _ := watch.Vendors["github"].(*watch.GitHub)
	if gh == nil {
		return fmt.Errorf("no reader of GitHub in this daemon")
	}
	return gh.MergePull(ctx, repo, number, head)
}

// mergeWait is how long one merge may take.
const mergeWait = 60 * time.Second

// PullAsk is what the gate puts before the owner: ask is its kind, text what the owner reads (the comment on the task), why one line
// of it for the task's note.
type PullAsk struct {
	db.PullAsk
	Text string
}

// AskOnPull puts a Ready about a pull request on task tid, with the owner's turn on top, as the agent acting on it. Nothing is
// written, and ok is false, when the task is not an agent's to ask for now (ended, a person's or another's turn) or when this very
// ask (kind and head) is already open or was answered by an OK.
func AskOnPull(tx *sql.Tx, home string, tell Teller, tid int64, ask PullAsk) (h Handover, ok bool, err error) {
	t, err := getTask(tx, tid)
	if err != nil || t == nil || t.ended() {
		return Handover{}, false, err
	}
	r, err := db.TaskReview(tx, tid)
	if err != nil {
		return Handover{}, false, err
	}
	if r != nil && r.Pull != nil && r.Pull.Kind == ask.Kind && r.Pull.Head == ask.Head && r.Pull.Number == ask.Number &&
		(r.Ready || r.Answered && r.OK) {
		return Handover{}, false, nil
	}
	renew := r != nil && r.Ready && r.Pull != nil && r.Pull.Kind == ask.Kind // its newer head replaces the open ask
	if actor.IsPerson(t.Acting) && !renew || t.Acting == db.Gate {
		return Handover{}, false, nil
	}
	by := t.Acting
	if renew {
		turns, err := db.Turns(tx, tid)
		if err != nil || len(turns) == 0 {
			return Handover{}, false, err
		}
		by = r.By
	}
	person, err := addr.Decider(tx, tid)
	if err != nil {
		return Handover{}, false, err
	}
	comment, err := db.AddComment(tx, tid, by, ask.Text)
	if err != nil {
		return Handover{}, false, err
	}
	var asked *Asked
	h, asked, err = pushTurn(tx, home, tell, tid, by, person, ask.Text, comment, "", "")
	if err != nil || !asked.OK {
		return Handover{}, false, err
	}
	if err := db.AddReady(tx, tid, by, by, comment, ask.Fields()...); err != nil {
		return Handover{}, false, err
	}
	return h, true, nil
}

// mergeFor is the merge an Approve on task tid asks for, from its Ready as the database has it now: nil when the Ready is no merge.
func mergeFor(q db.Q, tid int64) (*db.PullAsk, error) {
	r, err := db.TaskReview(q, tid)
	if err != nil || r == nil || !r.Ready || r.Pull == nil || r.Pull.Kind != AskMerge {
		return nil, err
	}
	return r.Pull, nil
}

// mergeApproved merges the pull request an Approve is for, at the head the owner was shown. The host refuses when the pull request has a
// newer commit; that refusal is the owner's answer, and the next look at the gate asks again for the new head.
func mergeApproved(ask *db.PullAsk) error {
	ctx, cancel := context.WithTimeout(context.Background(), mergeWait)
	defer cancel()
	if err := MergePull(ctx, ask.Repo, ask.Number, ask.Head); err != nil {
		return refusal(fmt.Sprintf("pull request %d of %s was not merged at %s: %s; the task stays Ready, and a pull request that moved is asked about again with its new head",
			ask.Number, ask.Repo, shortID(ask.Head), strings.Join(strings.Fields(err.Error()), " ")))
	}
	return nil
}

// mergeBefore merges the pull request an Approve on tid is for, when its Ready is a merge, once the Approve is known to be allowed (the
// same checks as its write makes, read now with nothing written): git and gh run here, never while the write holds the database. nil
// for an Approve that is no merge.
func mergeBefore(c *rpc.Conn, tid int64, me string, evidence int64, shown int64) (*db.PullAsk, error) {
	ask, err := mergeFor(c.Server().DB, tid)
	if err != nil || ask == nil {
		return nil, err
	}
	tx, err := c.Server().DB.BeginTx(context.Background(), nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var r *db.Review
	if evidence == 0 {
		r, err = readyTask(tx, tid, me, db.VerdictOK)
	} else {
		r, _, err = readyFromComment(tx, tid, me, evidence)
	}
	if err == nil {
		err = staleReady(r, shown)
	}
	if err != nil {
		return nil, err
	}
	return ask, mergeApproved(ask)
}

// endMergeGate ends the gate that waits for the merge of the pull request a Send back is about, so the task is its agent's again: its
// next done, with the pull request, opens a new one. A Ready that is no merge's has none.
func endMergeGate(tx *sql.Tx, home string, tid int64, r *db.Review) error {
	if r.Pull == nil || r.Pull.Kind != AskMerge {
		return nil
	}
	blockers, err := db.TaskBlockers(tx, tid)
	if err != nil {
		return err
	}
	for _, b := range blockers {
		if b.Owner != db.Gate {
			continue
		}
		if _, err := MarkDone(tx, home, db.Gate, DoneIn{Task: b.ID, Words: "sent back by the owner, so its pull request is not merged"}); err != nil {
			return err
		}
		if err := db.SetWatchResult(tx, b.ID, string(watch.Failed)); err != nil {
			return err
		}
	}
	return nil
}

// tellFix tells the agent whose pull request the owner approved a fix of, with text (what they saw and the review it quotes). The
// owner's turn is already off, so the task is the agent's again: nothing is handed over.
func tellFix(tx *sql.Tx, tid int64, agent, text string) (told, error) {
	to, err := paths.LearnsAs(tx, agent)
	if err != nil {
		return told{}, err
	}
	say := fmt.Sprintf("T%d is yours again: %s", tid, text)
	rid, err := addSay(tx, to, say, notNotice)
	if err != nil {
		return told{}, err
	}
	return told{RID: rid, To: to, Text: say}, nil
}
