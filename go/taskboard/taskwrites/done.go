package taskwrites

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/handline/handline/go/kit/addr"

	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/handoff"
	"github.com/handline/handline/go/taskboard/ownercomments"
	"github.com/handline/handline/go/taskboard/requestref"
	"github.com/handline/handline/go/taskboard/taskresult"
)

var shaLike = regexp.MustCompile(`^[0-9a-fA-F]{4,40}$`)

// doneMethod is task.done: the assignee's, the owner's (who it answers to, the opener unless named) or the founder's call, with exactly one of a merge sha on the repo's default branch, a
// request already answered, or a one-line fact. Done closes the task: a review is the task handed to its reviewer before the done.
func doneMethod(home string, tell Teller, decide CardDecider) func(*rpc.Conn, map[string]any) (any, error) {
	return func(c *rpc.Conn, p map[string]any) (any, error) {
		tid, err := taskID(p)
		if err != nil {
			return nil, err
		}
		var evidence *string
		if v := p["evidence"]; v != nil {
			s, ok := v.(string)
			if ok && strings.TrimSpace(s) == "" && c.Caller.Role == "owner" && p["request"] == nil {
				s = "Done" // the founder needs no evidence
			} else if !ok || strings.TrimSpace(s) == "" {
				return nil, rpc.BadParam("evidence is text and not empty", "evidence")
			}
			evidence = &s
		} else if p["request"] == nil && c.Caller.Role == "owner" {
			evidence = new(string)
			*evidence = "Done"
		}
		var request *int64
		if p["request"] != nil {
			request = new(int64) // resolved in the write's transaction
		}
		if (evidence == nil) == (request == nil) {
			return nil, rpc.BadParam("done takes exactly one of evidence or request", "evidence")
		}
		forceWords, err := optionalBool(p, "reason")
		if err != nil {
			return nil, err
		}
		in := DoneIn{Task: tid}
		if in.Commit, in.Shots, err = resultParams(p); err != nil {
			return nil, err
		}
		given, err := answersParam(p)
		if err != nil {
			return nil, err
		}
		by := c.Caller.Actor()
		branch, err := branchParam(p)
		if err != nil {
			return nil, err
		}
		const takeBranch = true
		decision := branch == "" && in.Commit == "" && len(given) == 0 && (evidence == nil || forceWords || !shaLike.MatchString(*evidence))
		var pass *finishPass
		if decision {
			pass, err = remotePassWithoutChange(c, tid, "")
			if err != nil {
				return nil, err
			}
		}
		var copy *finishCopy
		if pass == nil {
			claiming := branch != "" || in.Commit != "" || evidence != nil && !forceWords && shaLike.MatchString(*evidence)
			copy, err = runnerFinishCopy(c, home, tid, branch, takeBranch, claiming, branch != "" || len(given) > 0)
			if err != nil {
				return nil, err
			}
		}
		defer copy.release()
		var sha, words string
		if evidence != nil {
			if !forceWords && shaLike.MatchString(*evidence) {
				sha = *evidence
			} else {
				words = *evidence
			}
		}
		repo := ""
		if v := p["repo"]; v != nil {
			s, ok := v.(string)
			if !ok {
				return nil, rpc.BadParam("repo is text", "repo")
			}
			repo = s
		}
		if typedIn := repo; repo != "" {
			if repo = doneFolder(c.Server().DB, home, by, typedIn); repo == "" && (sha != "" || in.Commit != "") {
				return nil, rpc.BadParam(fmt.Sprintf("a sha is checked in a folder of a workspace or an agent's worktree: %s is in none", typedIn), "repo")
			}
		}
		var repos []string
		switch {
		case repo != "":
			repos = []string{repo}
		case sha != "" || in.Commit != "":
			repos = team.NewRoster(home).Repos(by)
		}
		if (sha != "" || in.Commit != "") && len(repos) == 0 {
			return nil, rpc.BadParam("a sha is checked against a repo: name one", "repo")
		}
		// git is asked about the sha and the commit here, before the write: the transaction below holds no git process.
		in.Sha, in.Words, in.Request = sha, words, request
		in = in.LookedIn(repos)
		found, readErr, err := readDone(c.Server().DB, home, by, tid, repo, p, len(given) > 0, in, copy)
		if err != nil {
			return nil, err
		}
		repo = in.Repo
		var tests map[string]foundTest // each test answer as the task's change shows it: read before the write
		if len(given) > 0 {
			tests = doneTests(found, readErr, repo, in.looked.full, tid, given)
		}
		shots := make([]finishFile, len(in.Shots))
		for i, s := range in.Shots {
			shots[i] = finishFile{path: s, name: filepath.Base(s), shot: int64(i + 1)}
		}
		w, unwatched, err := mergeWatch(c.Server().DB, home, by, tid, in)
		if err != nil {
			return nil, err
		}
		if w != nil {
			if err := watchReady(w); err != nil { // its host's CLI is not set up here: the done closes now, and says so
				unwatched, w = err.Error(), nil
			}
		}
		var done *DoneResult
		var nextAfter func()
		var decided func()
		var gw gateWait
		var hold *laterHold
		if err := copy.publish(c.Server().DB, tid, found.change.Tip); err != nil {
			return nil, err
		}
		out, committed, err := c.EffectWithStatus(func(tx *sql.Tx) (map[string]any, error) {
			hold = nil
			if err := pass.check(tx, tid); err != nil {
				return nil, err
			}
			if err := copy.checkCurrent(tx, by, tid); err != nil {
				return nil, err
			}
			if found.names {
				if err := found.checkCommitClaims(tx, tid); err != nil {
					return nil, err
				}
			}
			if request != nil {
				var err error
				*request, err = requestref.Resolve(tx, p["request"], requestref.Viewer(c), "request")
				if name, missing := requestref.Missing(err); missing {
					return nil, refusal("no request #" + name)
				}
				if err != nil {
					return nil, err
				}
			}
			answers, why, err := checkAnswers(tx, tid, given, tests, shots)
			if err != nil || why != "" {
				return nil, refusalOr(why, err)
			}
			in.Answers = answers
			if err := found.keepDone(tx, tid); err != nil {
				return nil, err
			}
			if !actor.IsPerson(by) { // open later steps go to their person first; their pass runs this done again as by
				t, err := getTask(tx, tid)
				if err != nil {
					return nil, err
				}
				if t != nil && !t.ended() {
					if err := tempDoneRefusal(tx, by, t); err != nil {
						return nil, err
					}
					if err := mayCloseRefusal(tx, home, by, t); err != nil {
						return nil, err
					}
					if err := waitsRefusal(tx, by, t, sha != "" || in.Commit != ""); err != nil {
						return nil, err
					}
					if sha != "" && in.looked.full == "" {
						return nil, refusal(in.looked.refusal)
					}
					if hold, err = holdDone(tx, home, tell, tid, by, in, w != nil || len(in.Shots) > 0); err != nil {
						return nil, err
					}
					if hold != nil {
						return accepted(hold.said, nil), nil
					}
				}
			}
			if w != nil && len(answers) > 0 {
				return nil, rpc.BadParam("answers go on a done that closes the task now, or on the handoff to the land_by agent: not on one that waits for a merge", "answers")
			}
			if w != nil {
				// the merge will close it with a commit: what would refuse that done refuses this one now
				t, err := getTask(tx, tid)
				if err != nil {
					return nil, err
				}
				if t != nil && !t.ended() { // an ended one is refused by MarkDone, in its words
					if err := mayCloseRefusal(tx, home, by, t); err != nil {
						return nil, err
					}
					if err := waitsRefusal(tx, by, t, true); err != nil {
						return nil, err
					}
					if gw, err = waitOn(tx, home, tell, by, tid, w, mergeWaitTitle(tid, w), landedDeadlineS); err != nil {
						return nil, err
					}
					return accepted(gw.said, map[string]any{"gate": gw.gate}), nil
				}
				w = nil
			}
			if decide != nil && actor.IsPerson(by) && words != "" && in.Commit == "" && len(in.Shots) == 0 {
				handled, said, then, err := decide(tx, tid, by, words)
				if err != nil {
					return nil, err
				}
				if handled {
					decided = then
					return accepted(said, nil), nil
				}
			}
			res, err := MarkDone(tx, home, by, in)
			if err != nil {
				return nil, err
			}
			if tell != nil && res.Owner == by && strings.Contains(res.Said, LetGo) {
				next, after, err := tell.ReserveNext(tx, by)
				if err != nil {
					return nil, err
				}
				if next != "" {
					res.Said = strings.Replace(res.Said, LetGo, next, 1)
				}
				nextAfter = after
				res.NextReserved = true
			}
			done = res
			if unwatched != "" {
				return accepted(res.Said+"; its pull request's merge is not watched ("+unwatched+")", nil), nil
			}
			return accepted(res.Said, nil), nil
		})
		if err != nil && !committed {
			copy.undo()
		}
		if err == nil && nextAfter != nil {
			nextAfter()
		}
		if err == nil && hold != nil {
			hold.tell(tell, tid, by)
			return out, nil
		}
		if err == nil && w != nil {
			gw.tell(tell, tid)
			return out, nil
		}
		if err == nil && done != nil && done.Keep != nil {
			if kerr := done.Keep(); kerr != nil {
				return nil, fmt.Errorf("task T%d is done, but its screenshots could not be put in place: %w", tid, kerr)
			}
		}
		if err == nil && decided != nil {
			decided()
		}
		if err == nil && done != nil && tell != nil {
			done.Tell(tell, tid, by)
		}
		return out, err
	}
}

// doneFolder is the folder git is asked in for a done typed in dir: the workspace's folder, the pool's worktree or by's own worktree that
// dir is or is inside; "" when it is in none. Git runs what a repository's config names, so it is asked in no folder a caller only names.
func doneFolder(q db.Q, home, by, dir string) string {
	var known []string
	if r := team.NewRoster(home); r.DB != nil {
		known, _ = team.OpenFolders(r.DB) // unread, none is known
	}
	if recorded, _ := db.RecordedWorktree(q, by); recorded != "" {
		known = append(known, handoff.WorktreePath(recorded))
	}
	return team.Holding(known, dir)
}

// CardDecider ends a person's own decision task through its card while that card is still queued, so the asker is told their words.
// handled is false for any other task, which MarkDone then ends; then runs once the call has committed.
type CardDecider func(tx *sql.Tx, tid int64, by, words string) (handled bool, said string, then func(), err error)

// DoneIn is what MarkDone is given: exactly one of Sha (checked against Repo's default branch), Request (already answered) or Words.
type DoneIn struct {
	Task       int64
	Sha, Words string
	Request    *int64
	Repo       string
	// Commit is the sha the work was done at (it need not have landed); Shots are absolute paths of PNG files. Both are optional.
	Commit string
	Shots  []string
	// TurnPassed is a review turn's pass closing the task (task.turn.pop): its turn's event says pass, not cleared.
	TurnPassed bool
	// Answers are the done lines it answers, checked (checkAnswers): kept on its mark_task_done event.
	Answers []db.LineAnswer
	// looked is what git said of Sha and Commit in Repo, when the caller asked before its transaction (Looked); nil has MarkDone ask.
	looked *shaLook
}

// shaLook is what git says of a done's Sha and Commit in its Repo: what the refusals and the kept result are made of. Asking takes
// several git processes, each with its own time limit, in a repo the caller names, so it is done with no transaction open.
type shaLook struct {
	sha, commit, repo string // what was asked: an answer is used only for the same question
	// full is the whole sha Sha names when the repo's default branch reaches it; else refusal says why not, as the caller is told.
	full, refusal string
	// commitFull is the whole sha Commit names, "" with commitWhy when it names none, and commitOnBase whether branch, the default
	// branch, reaches it.
	commitFull, commitWhy, branch string
	commitOnBase                  bool
}

// Looked is in with its Sha and Commit looked up in Repo now. A caller runs it before it opens the transaction it hands MarkDone, which
// then runs no git while the database is held; for an in that was not looked up, MarkDone asks git itself, in the transaction.
func (in DoneIn) Looked() DoneIn {
	in.looked = lookUp(in)
	return in
}

// LookedIn is in looked up in the first of repos that holds its sha (its commit when it names no sha), kept as its Repo: an agent's own
// folder first, then the other folders of its workspace. Found in none, it is the first one's answer, naming the folders looked in.
func (in DoneIn) LookedIn(repos []string) DoneIn {
	if len(repos) == 0 {
		return in.Looked()
	}
	var first DoneIn
	for i, r := range repos {
		in.Repo = r
		got := in.Looked()
		if lk := got.looked; in.Sha != "" && lk.full != "" || in.Sha == "" && lk.commitFull != "" {
			return got
		}
		if i == 0 {
			first = got
		}
	}
	if len(repos) > 1 {
		lk := *first.looked
		looked := "; looked in " + strings.Join(repos, ", ")
		if lk.refusal != "" {
			lk.refusal += looked
		}
		if lk.commitWhy != "" {
			lk.commitWhy += looked
		}
		first.looked = &lk
	}
	return first
}

// look is git's answers for in: the ones it carries when they answer the shas and the repo it has now, else asked here.
func (in DoneIn) look() *shaLook {
	if lk := in.looked; lk != nil && lk.sha == in.Sha && lk.commit == in.Commit && lk.repo == in.Repo {
		return lk
	}
	return lookUp(in)
}

func lookUp(in DoneIn) *shaLook {
	lk := &shaLook{sha: in.Sha, commit: in.Commit, repo: in.Repo}
	if in.Sha == "" && in.Commit == "" {
		return lk
	}
	if err := gitrun.Reach(in.Repo); err != nil {
		lk.refusal, lk.commitWhy = fmt.Sprintf("%s cannot be read now: %v", in.Repo, err), err.Error()
		return lk
	}
	base := gitrun.BaseOf(in.Repo)
	lk.branch = base.Branch
	if in.Sha != "" {
		var why string
		if lk.full, why = shaOnBase(in.Repo, in.Sha, base); lk.full == "" {
			if why != "" {
				why = " (" + why + ")"
			}
			if gitrun.HasOrigin(in.Repo) {
				// The check reads what the clone holds and fetches nothing: a merge made on the remote shows after the caller's own fetch.
				why += "; if it was merged on origin, run `git fetch origin` and try again"
			}
			lk.refusal = fmt.Sprintf("%s is not an ancestor of %s%s", in.Sha, base.Branch, why)
		}
	}
	if in.Commit != "" {
		lk.commitFull, lk.commitOnBase, lk.commitWhy = commitIn(in.Repo, in.Commit, base)
	}
	return lk
}

// tempDoneRefusal refuses a temp's done of a task whose result goes to a person: the temp hands it to its agent, who reports.
func tempDoneRefusal(tx *sql.Tx, by string, t *task) error {
	from, err := paths.HiredFrom(tx, by)
	if err != nil || from == "" {
		return err
	}
	to, err := asker(tx, t)
	if err != nil || !actor.IsPerson(t.Owner) && !actor.IsPerson(to) {
		return err
	}
	return refusal(fmt.Sprintf("%s reports to %s only: hand T%d to it (hl task handoff T%d %s '<the result>'), and it reports to the owner",
		addr.For(tx, by, by), addr.For(tx, by, from), t.ID, t.ID, addr.For(tx, by, from)))
}

// mayCloseRefusal refuses a done of t by who may not mark it done.
func mayCloseRefusal(tx *sql.Tx, home string, by string, t *task) error {
	if ok, err := mayClose(tx, home, by, t); err != nil || ok {
		return err
	}
	return refusal(fmt.Sprintf("task T%d can only be marked done by its assignee (%s), owner (%s), its parent's owner, the task's person or an owner", t.ID, addr.Ref(t.Owner), addr.Ref(t.reporter())))
}

// waitsRefusal refuses a done of t while something holds it: open children, or blockers for anyone but the founder; and, for a done
// that lands a commit, a review the workspace asks for that it lacks.
func waitsRefusal(tx *sql.Tx, by string, t *task, landsCommit bool) error {
	part, kids, err := storyPartAndChildren(tx, t.ID)
	if err != nil {
		return err
	}
	if len(kids) > 0 && (!part.Valid || actor.IsPerson(by) || part.String == "done") {
		return openChildrenRefusal(tx, t.ID, kids)
	}
	blockers, err := taskBlockers(tx, t.ID)
	if err != nil {
		return err
	}
	if len(blockers) > 0 && !actor.IsPerson(by) {
		var waits []int64
		for _, b := range blockers {
			waits = append(waits, b.ID)
		}
		return refusal(fmt.Sprintf("task T%d is waiting on %s - it is done only once they are", t.ID, taskList(waits)))
	}
	if landsCommit {
		if why, err := reviewMissing(tx, by, t); err != nil || why != "" {
			if err == nil {
				err = refusal(why)
			}
			return err
		}
	}
	return nil
}

// DoneResult is what a MarkDone leaves for the telling that follows the commit. Finished is false when only a leftover request of an
// already done task was settled.
type DoneResult struct {
	Said         string
	Owner        string
	Told         []db.Notice
	Finished     bool
	StoryFreed   []string
	NextReserved bool
	// Keep puts the task's screenshots in place; the caller runs it once the end has committed. nil when there are none.
	Keep func() error
}

// Tell advances only the agents freed by an own-part finish, or applies ordinary done telling.
func (r *DoneResult) Tell(tell Teller, tid int64, by string) {
	if r.NextReserved {
		tell.DoneReserved(tid, by, r.Owner, r.Told, r.Finished)
	} else {
		tell.Done(tid, by, r.Owner, r.Told, r.Finished)
	}
	if len(r.StoryFreed) > 0 {
		tell.Edited(Edited{Task: tid, By: by, Freed: r.StoryFreed})
	}
}

// MarkDone marks a task done in the caller's transaction: a refusal is the error, nothing is written then. The caller hands the
// result to Teller.Done once it has committed.
func MarkDone(tx *sql.Tx, home, by string, in DoneIn) (*DoneResult, error) {
	tid, sha, words, request := in.Task, in.Sha, in.Words, in.Request
	t, err := getTask(tx, tid)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, refusal(fmt.Sprintf("no task T%d", tid))
	}
	if t.DiscardedBy.Valid && t.DiscardedBy.String != "" {
		return nil, refusal(fmt.Sprintf("task T%d is already discarded (%s)", tid, addr.Ref(t.DiscardedBy.String)))
	}
	if t.done() {
		return settleAlreadyDone(tx, home, by, t)
	}
	if err := mayCloseRefusal(tx, home, by, t); err != nil {
		return nil, err
	}
	in.looked = in.look() // already asked by a caller that used Looked; else git is asked here, as it always was
	mark, via, err := doneMark(tx, sha, words, request, in.looked)
	if err != nil {
		return nil, err
	}
	if err := waitsRefusal(tx, by, t, sha != "" || in.Commit != ""); err != nil {
		return nil, err
	}
	result, finalize, err := doneResult(tx, home, by, t, in, via, mark)
	if err != nil {
		return nil, err
	}
	part, children, err := storyPartAndChildren(tx, tid)
	if err != nil {
		return nil, err
	}
	if part.String == "open" && !actor.IsPerson(by) && len(children) > 0 {
		return finishStoryPart(tx, by, t, in, mark, result, finalize)
	}
	var storyFreed []string
	if part.Valid {
		if storyFreed, err = unblockStoryWork(tx, tid, by); err != nil {
			return nil, err
		}
	}
	from, err := state(tx, t)
	if err != nil {
		return nil, err
	}
	letGo := false
	if !in.TurnPassed { // a pass closes the task for its agent, who let it go before
		if letGo, err = lettingGo(tx, by, tid); err != nil {
			return nil, err
		}
	}
	won, err := db.MarkTaskDone(tx, tid, mark)
	if err != nil {
		return nil, err
	}
	if !won {
		return nil, refusal(fmt.Sprintf("task T%d was marked done by someone else just now", tid))
	}
	if t.Parent.Valid {
		freed, err := db.SyncStoryAncestors(tx, t.Parent.Int64, by)
		if err != nil {
			return nil, err
		}
		storyFreed = append(storyFreed, freed...)
	}
	if part.Valid {
		if err := (db.Story{Q: tx}).Finish(tid); err != nil {
			return nil, err
		}
	}
	_ = ownercomments.Forget(home, tid) // one left behind approves nothing while the task is closed; a close is never held up by it
	if letGo {
		if err := clearProgress(tx, by, tid); err != nil {
			return nil, err
		}
	}
	ev := []kv{{"task_id", tid}, {"done", mark}, {"from", from}}
	for _, f := range db.AnswersKV(in.Answers) {
		ev = append(ev, kv{f.K, f.V})
	}
	if err := addEvent(tx, by, "mark_task_done", ev...); err != nil {
		return nil, err
	}
	if !result.Empty() {
		if part.Valid && result.Commit == "" {
			old, err := taskresult.Get(tx, tid)
			if err != nil {
				return nil, err
			}
			result.Commit, result.Branch, result.Landed = old.Commit, old.Branch, old.Landed
		}
		if err := taskresult.Save(tx, tid, result); err != nil {
			return nil, err
		}
	}
	var also []string
	top := ""
	if in.TurnPassed {
		top = db.TurnPass
	}
	stack, err := clearStack(tx, tid, by, top)
	if err != nil {
		return nil, err
	}
	if len(stack) > 0 { // ended under turns: everyone on the stack hears it, the owner below them too
		also = append(append(also, stack...), t.Owner)
	}
	notes, err := endTask(tx, home, tid, by, t, doneText(tid, by, mark), delivery.Failed(mark), also)
	if err != nil {
		return nil, err
	}
	said := fmt.Sprintf("task T%d done (%s)", tid, mark)
	if letGo {
		said += "\n" + LetGo
	}
	return &DoneResult{Said: said, Owner: t.Acting, Told: notes, Finished: true, StoryFreed: storyFreed, Keep: finalize}, nil
}

// settleAlreadyDone closes a delivery left queued after a task ended by another path.
func settleAlreadyDone(tx *sql.Tx, home, by string, t *task) (*DoneResult, error) {
	reqs, err := taskRequests(tx, t.ID)
	if err != nil {
		return nil, err
	}
	for _, r := range reqs {
		if r.State != "queued" {
			continue
		}
		if ok, err := leftoverSettler(tx, home, by, t); err != nil {
			return nil, err
		} else if ok {
			notes, err := endTask(tx, home, t.ID, by, t, doneText(t.ID, by, t.DoneEvidence.String), delivery.Failed(t.DoneEvidence.String), nil)
			if err != nil {
				return nil, err
			}
			return &DoneResult{Said: fmt.Sprintf("task T%d is already done (%s); its leftover request is settled", t.ID, t.DoneEvidence.String), Owner: t.Owner, Told: notes}, nil
		}
	}
	return nil, refusal(fmt.Sprintf("task T%d is already done (%s)", t.ID, t.DoneEvidence.String))
}

func doneMark(tx *sql.Tx, sha, words string, request *int64, looked *shaLook) (string, string, error) {
	if sha != "" {
		if looked.full == "" {
			return "", "", refusal(looked.refusal)
		}
		return looked.full, "sha", nil
	}
	if request == nil {
		return words, "reason", nil
	}
	var state string
	if err := tx.QueryRowContext(context.Background(), "SELECT state FROM requests WHERE id = ?", *request).Scan(&state); err == sql.ErrNoRows {
		return "", "", refusal("no such message")
	} else if err != nil {
		return "", "", err
	}
	if state == "queued" {
		return "", "", refusal(fmt.Sprintf("request %s is still queued - not answered yet", db.MsgName(tx, *request)))
	}
	return fmt.Sprintf("request %s", db.MsgName(tx, *request)), "request", nil
}

// doneText is what a task's end says to whoever it tells: "T<n> done by <by>: <evidence on one line>".
func doneText(tid int64, by, evidence string) string {
	return strings.TrimRight(fmt.Sprintf("T%d done by %s: %s", tid, addr.Ref(by), strings.Join(strings.Fields(evidence), " ")), ": ")
}

// leftoverSettler is whether by may settle a done task's leftover request: its assignee, owner, the task's person or an owner.
func leftoverSettler(tx *sql.Tx, home, by string, t *task) (bool, error) {
	if by == t.Owner || by == t.Acting || by == t.reporter() {
		return true, nil
	}
	if !actor.IsPerson(by) {
		return false, nil
	}
	why, err := personRefusal(tx, home, t.ID, by, "settle")
	return why == "", err
}

// mayClose is whether by may mark t done: its assignee, owner, the task's person or an owner, or the owner of its parent task.
func mayClose(tx *sql.Tx, home, by string, t *task) (bool, error) {
	if ok, err := leftoverSettler(tx, home, by, t); err != nil || ok {
		return ok, err
	}
	if t.Parent.Valid {
		p, err := getTask(tx, t.Parent.Int64)
		if err != nil {
			return false, err
		}
		if p != nil && (by == p.Owner || by == p.reporter()) {
			return true, nil
		}
	}
	return false, nil
}

// shaOnBase is the full sha `sha` names in repo when base, its default branch, reaches it (origin's copy of it when the clone has one,
// else the local one), else "" and why. A sha typed by hand that never merged must not mark a task done, so this is asked before
// anything is written, and what is stored is the full sha. It asks only what the clone holds, and fetches nothing: the repo is one the
// caller names, and a fetch there would run what that repo's config says.
func shaOnBase(repo, sha string, base gitrun.Base) (full, why string) {
	r := gitrun.Run(repo, "rev-parse", "--verify", "--quiet", sha+"^{commit}")
	if r.RC < 0 {
		return "", r.Stderr
	}
	if r.RC != 0 {
		return "", "no such commit in this repo"
	}
	full = strings.TrimSpace(r.Stdout)
	if ok, why := base.Reaches(repo, full); !ok {
		if ref := base.Ref(); why == "" && ref != base.Branch {
			why = "checked " + ref + ", which a push there moves" // origin's copy, not the clone's own branch
		}
		return "", textsafe.Oneline(why)
	}
	return full, ""
}

// openChildrenRefusal refuses a parent's done while children are open, naming each child (number, state, assignee, title) and the
// commands that close them, so the one refused can clear them from the refusal itself; data.children carries the same for the app.
func openChildrenRefusal(tx *sql.Tx, tid int64, kids []int64) error {
	lines := []string{fmt.Sprintf("task T%d still has open child tasks - it is done once they are closed:", tid)}
	var children []map[string]any
	for _, id := range kids {
		t, err := db.GetTask(tx, id)
		if err != nil {
			return err
		}
		state, err := db.TaskState(tx, t)
		if err != nil {
			return err
		}
		lines = append(lines, fmt.Sprintf("  T%d  %s  %s  %s", id, state, addr.Ref(t.Owner), t.Title))
		children = append(children, map[string]any{"task": id, "state": state, "assignee": t.Owner, "title": t.Title})
	}
	hint := fmt.Sprintf("close each: `hl task discard T%d \"<reason>\"` for one not needed (a duplicate of T%d, say), or its assignee's `hl task done T%d` for one finished", kids[0], tid, kids[0])
	err := rpc.Refused(strings.Join(append(lines, hint), "\n"), "open_children", hint)
	err.Data["children"] = children
	return err
}
