package taskwrites

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/handline/handline/go/kit/addr"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/attachments"
)

// Asked is the answer to a handoff's ask. A refusal has OK false and its writes (a denied row) stand. After runs once the transaction has
// committed (the telling) and answers a line for the reply.
type Asked struct {
	OK    bool
	Msg   string
	RID   int64
	After func() string
	// Reask is a push that rewrote the founder's open question instead of putting a turn on: nothing moved.
	Reask bool
}

// AskReq is a task's delivery to be routed. Kind "" is the routing edge's own; NoCard keeps a request to the founder from raising a decision
// card (task.new opens its own task); Notify types the target after the commit, which a handoff leaves to HandedOver.
type AskReq struct {
	From, To, Body, Kind string
	NoCard, Notify       bool
	// System is the daemon's own step, such as the time box's handoff: no team edge is checked. Only code in the daemon sets it, never a caller.
	System bool
	Within func(rid int64) error
}

// Handover is a handoff that committed.
type Handover struct {
	Task         int64
	By, From, To string
	Title        string
	RID          int64
	WasCurrent   bool // the old owner held it as its current task
	Retired      []func()
	After        func() string
}

// handoffRefusal is why the task may not go to `to`, or "": anyone hands an open task on, with a note (its asker takes it back so).
func handoffRefusal(t *task, to string, agents []string) string {
	switch {
	case t.done() || t.DiscardedBy.Valid && t.DiscardedBy.String != "":
		return fmt.Sprintf("task T%d is already finished - nothing to hand over", t.ID)
	case to != actor.OwnerKey && !contains(agents, to):
		return "no agent named " + to
	case to == t.Acting:
		return fmt.Sprintf("T%d is already %s's", t.ID, addr.Ref(to))
	case to == t.Owner:
		return fmt.Sprintf("T%d is %s's already, under its turns: pass or send back the turns above it (`hl task pass` or `hl task back`)", t.ID, addr.Ref(to))
	}
	return ""
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// handoffMethod is task.handoff: anyone passes a task along with a note, the history keeping who. The ask to the new owner, the move and the
// record of the result are one transaction, so a crash between them leaves nothing half done and a retry needs no intent to find its way.
func handoffMethod(home string, tell Teller) func(*rpc.Conn, map[string]any) (any, error) {
	return func(c *rpc.Conn, p map[string]any) (any, error) {
		tid, err := taskID(p)
		if err != nil {
			return nil, err
		}
		note, ok := p["note"].(string)
		if p["note"] != nil && !ok {
			return nil, badParam("note is text", "note")
		}
		to, err := text(p, "to")
		if err != nil {
			return nil, err
		}
		agents := paths.ListAgents(home)
		if to != actor.OwnerKey && !contains(agents, to) {
			e := rpc.NotFoundError("no agent named " + to)
			e.Data = map[string]any{"what": "agent", "name": to}
			return nil, e
		}
		paths, err := attachments.FilePaths(p)
		if err != nil {
			return nil, err
		}
		rep, err := reportOf(p)
		if err != nil {
			return nil, err
		}
		freshEyes, err := optText(p, "fresh_eyes")
		if err != nil {
			return nil, err
		}
		sum, err := summaryOf(p)
		if err != nil {
			return nil, err
		}
		given, err := answersParam(p)
		if err != nil {
			return nil, err
		}
		me := c.Caller.Actor()
		said := strings.TrimSpace(textsafe.Text(note))
		toFounder := actor.IsPerson(to) && me != actor.OwnerKey // an agent's handoff to the founder is the founder's turn, hung on the note as a comment
		if toFounder && said == "" {
			return nil, badParam("a handoff to the founder says what they decide, and what you recommend", "note")
		}
		reviewFlow := team.ReviewFlow(home)
		var works []string    // the kinds of work a finish held back for the founder is, from its commits: read before the write
		var screen screenRead // and its change, when it goes to the land_by agent
		if !actor.IsPerson(me) && !actor.IsPerson(to) {
			works = TaskWorks(home, me, tid)
			screen = readScreen(c.Server().DB, home, me, tid, to)
			if why := foldRefusal(c.Server().DB, home, me, tid, screen); why != "" {
				return nil, refusal(why)
			}
		}
		var tests map[string]foundTest // each test answer as the change shows it: read before the write
		if len(given) > 0 {
			if actor.IsPerson(me) || actor.IsPerson(to) || !goesToLandBy(c.Server().DB, tid, to) {
				return nil, badParam("answers go with a finish: the handoff to the land_by agent, or hl task done", "answers")
			}
			tests = finishTests(home, me, tid, screen, given)
		}
		store := attachments.New(home)
		files, err := store.AddFiles(c.Server().DB, home, me, false, paths) // read before the write: a video is large; one never linked is swept
		if err != nil {
			return nil, err
		}
		attached := make([]finishFile, len(files))
		for i, f := range files {
			attached[i] = finishFile{path: paths[i], name: f.Name, attachment: f.ID}
		}
		var (
			h       Handover
			asked   *Asked
			msg     string
			comment int64
			landBy  string // a finish held back from it: Ready for the founder
			skip    bool   // ... or not held back: its review level lets it go on without the founder
			auto    bool   // ... or a fix to a screen with its record, or the OK'd change rebased: an automatic OK
			notAuto string // why a screen finish is Ready for the founder
			level   string
			model   string
			judged  string // the kind of work whose level judged the finish
			hold    *laterHold
			replace bool // a newer finish of a task Ready now: the Ready moves to it, and only the founder answers it
		)
		out, err := c.Effect(func(tx *sql.Tx) (map[string]any, error) {
			hold = nil
			if err := claimImages(tx, home, me, said, "", "note"); err != nil {
				return nil, err
			}
			var err error
			if landBy, replace, err = readyFor(tx, tid, me, to, reviewFlow, screen); err != nil {
				return nil, err
			}
			if landBy != "" && said == "" {
				return nil, refusal(fmt.Sprintf("T%d goes to the founder before %s, so say in note what you did; they read it as its result",
					tid, addr.Ref(landBy)))
			}
			if why, err := summaryRefusal(tx, tid, me, to, landBy, sum); err != nil || why != "" {
				if err == nil {
					err = refusal(why)
				}
				return nil, err
			}
			answers, why, err := checkAnswers(tx, tid, given, tests, attached)
			if err != nil || why != "" {
				return nil, refusalOr(why, err)
			}
			maySkip := false
			more := db.AnswersKV(answers) // what the Ready keeps of the lines it answers, of the change and, for a screen finish, of its record
			if landBy != "" {
				if model, err = team.NewRosterOn(tx, home).Model(me); err != nil {
					return nil, err
				}
				more = append(append(more, changeFields(screen.change.ID, screen.change.Tip)...), sum.fields()...)
				if d := landNote(screen, tid, said); d != "" {
					more = append(more, db.KV{K: "delivery", V: d})
				}
				if replace {
					more = append(more, db.KV{K: db.ReadyReplaces, V: true})
				}
				if screen.screen { // review levels do not judge screen work: only a fix with its record goes on without the founder
					judged = db.WorkScreen
					if replace {
						notAuto = "it replaces the result they are looking at"
					} else if auto, notAuto, err = screenAuto(tx, tid, screen, freshEyes, files); err != nil {
						return nil, err
					}
					sf, err := screenFields(tx, tid, screen, freshEyes)
					if err != nil {
						return nil, err
					}
					more = append(more, sf...)
				} else if !replace {
					if auto, err = keptOK(tx, tid, screen); err != nil {
						return nil, err
					} else if !auto {
						if maySkip, skip, level, judged, err = skipsFounder(tx, tid, me, rep, works, model); err != nil {
							return nil, err
						}
					}
				}
			}
			held := ""
			if screen.read && !toFounder && landBy == "" {
				if held, err = okHeld(tx, tid, screen); err != nil {
					return nil, err
				}
			}
			if len(files) > 0 && held != "" {
				return nil, badParam(held+": hand it off with no files", "files")
			}
			if len(files) > 0 && !toFounder && landBy == "" {
				return nil, badParam("files go with a note the founder reads: a handoff to them, or a story's sub-task finished", "files")
			}
			if toFounder || landBy != "" { // the task stays the agent's
				if ok, err := hasTask(tx, tid); err != nil || !ok {
					if err != nil {
						return nil, err
					}
					return nil, refusal(fmt.Sprintf("no task T%d", tid))
				}
				if comment, err = db.AddComment(tx, tid, me, said); err != nil {
					return nil, err
				}
				if err := store.AttachComment(tx, comment, files); err != nil {
					return nil, err
				}
				switch {
				case skip || auto:
					why, kv := fmt.Sprintf("review level %s", level), []db.KV(nil)
					if auto {
						why, kv = autoWhy(screen), []db.KV{{K: "why", V: "fix"}}
						if screen.kept {
							kv[0].V = "rebase"
						}
					}
					if err = db.AddReady(tx, tid, me, landBy, comment, append(rep.fields(skip, works, model, judged), more...)...); err == nil {
						err = db.AddVerdict(tx, tid, db.AutoVerdictBy, db.VerdictOK, 0, append(kv, changeFields(screen.change.ID, screen.change.Tip)...)...)
					}
					if err == nil {
						h, asked, err = handOff(tx, tell, tid, me, landBy, fmt.Sprintf("Approved without the founder (%s). %s", why, said)+landNote(screen, tid, said), agents, false)
					}
				default:
					if h, asked, err = pushTurn(tx, tell, tid, me, actor.OwnerKey, said, comment, "", ""); err == nil && landBy != "" && asked.OK && (!asked.Reask || replace) {
						err = db.AddReady(tx, tid, me, landBy, comment, append(rep.fields(maySkip, works, model, judged), more...)...)
					}
				}
			} else {
				if !actor.IsPerson(me) { // open later steps go to their person first, and their pass hands it on with this note
					if hold, err = holdHandoff(tx, tell, tid, me, to, said+landNote(screen, tid, said), agents); err != nil {
						return nil, err
					}
					if hold != nil && len(answers) > 0 { // the pass hands on the note alone
						hold = nil
						return nil, refusal(fmt.Sprintf("T%d has steps open for a person first, and a held handoff keeps no answers: hand it off without them, and answer at the done", tid))
					}
					if hold != nil {
						return accepted(hold.said, nil), nil
					}
				}
				var kept []kv // a finish to the land_by agent that makes no Ready keeps its answers on the handoff
				for _, f := range db.AnswersKV(answers) {
					kept = append(kept, kv{f.K, f.V})
				}
				h, asked, err = handOff(tx, tell, tid, me, to, said+landNote(screen, tid, said), agents, notSystem, kept...)
			}
			if err != nil {
				return nil, err
			}
			if !asked.OK {
				if skip || auto { // all of it rolls back, the automatic OK too: the task stays the worker's, its finish to be tried again
					return nil, refusal(asked.Msg)
				}
				return nil, &rpc.CommitThen{Err: refusal(asked.Msg)}
			}
			msg = asked.Msg
			if asked.Reask && !replace { // already on the founder's turn: it moved to this note, nothing is handed over
				return accepted(fmt.Sprintf("T%d: %s", tid, msg), nil), nil
			}
			if skip {
				msg = fmt.Sprintf("T%d goes to %s without the founder (your review level is %s); the founder can still send it back", tid, addr.Ref(landBy), level)
				return accepted(msg, nil), nil
			}
			if auto {
				msg = fmt.Sprintf("T%d goes to %s with an automatic approval (%s); the founder can still send it back", tid, addr.Ref(landBy), autoWhy(screen))
				return accepted(msg, nil), nil
			}
			if landBy != "" {
				msg = fmt.Sprintf("T%d is Ready for the founder (comment %d): \"Approve\" hands it to %s, \"Send back\" returns it to you", tid, comment, addr.Ref(landBy))
				if notAuto != "" {
					msg += "; it waits for them: " + notAuto
				}
				return accepted(msg, nil), nil
			}
			if held != "" {
				return accepted(held+": "+msg, nil), nil
			}
			return accepted(fmt.Sprintf("T%d handed to %s: %s", tid, addr.Ref(to), msg), nil), nil
		})
		if asked != nil && !asked.OK && asked.After != nil {
			asked.After() // the refusal's writes stood: what follows them still runs
		}
		if err != nil {
			return nil, err
		}
		if hold != nil {
			hold.tell(tell, tid, me)
			return out, nil
		}
		if !asked.Reask {
			h.After = asked.After
			if tail := tell.HandedOver(h); tail != "" {
				out["said"] = out["said"].(string) + "\n" + tail
			}
		}
		if comment != 0 {
			told := said
			if landBy != "" {
				told = sum.leads(said)
			}
			if lines := store.FileLines(files); lines != "" {
				told += "\n" + lines
			}
			tell.CommentChanged(tid, comment, me, "added", told, false, nil)
		}
		return out, nil
	}
}

// handOff routes task tid to `to` in tx and, once the ask is allowed, moves it (moveTask). A refusal is the error; asked.OK false is a denied
// ask, whose writes stand. The caller runs asked.After and tell.HandedOver after the commit.
func handOff(tx *sql.Tx, tell Teller, tid int64, by, to, note string, agents []string, system bool, more ...kv) (Handover, *Asked, error) {
	return handOffTold(tx, tell, tid, by, to, note, note, agents, system, more...)
}

// handOffTold is handOff whose delivery says told where handOff says the note; more is kept on its task_handoff event.
func handOffTold(tx *sql.Tx, tell Teller, tid int64, by, to, note, told string, agents []string, system bool, more ...kv) (Handover, *Asked, error) {
	t, err := getTask(tx, tid)
	if err != nil {
		return Handover{}, nil, err
	}
	if t == nil {
		return Handover{}, nil, refusal(fmt.Sprintf("no task T%d", tid))
	}
	if to, err = paths.TakesTask(tx, to, tid); err != nil {
		return Handover{}, nil, err
	}
	if top, err := givesToTop(tx, t, by, to); err != nil {
		return Handover{}, nil, err
	} else if top && tell != nil {
		return giveToTop(tx, tell, t, by, told, more...)
	}
	if why := handoffRefusal(t, to, agents); why != "" {
		return Handover{}, nil, refusal(why)
	}
	if in, err := db.InStack(tx, tid, to); err != nil {
		return Handover{}, nil, err
	} else if in {
		return Handover{}, nil, refusal(fmt.Sprintf("%s already has a turn on T%d", addr.Ref(to), tid))
	}
	if tell == nil {
		return Handover{}, nil, fmt.Errorf("task.handoff needs the supervisor to route its ask")
	}
	h := Handover{Task: tid, By: by, From: t.Acting, To: to, Title: t.Title}
	asked, err := tell.TaskAsk(tx, AskReq{From: by, To: to, Kind: "task", System: system, Body: fmt.Sprintf("T%d handed to you by %s: %s\n\n%s", tid, addr.Ref(by), t.Title, told),
		Within: func(rid int64) error {
			h.RID = rid
			return moveTask(tx, tell, &h, note, more...)
		}})
	return h, asked, err
}

// givesToTop is whether by's handoff of task t to `to` gives it to the agent on its one turn, which t's owner or the founder put there: a
// turn meant as a handoff. A deeper stack, a person's turn or one whose pass runs something keeps the refusal.
func givesToTop(tx *sql.Tx, t *task, by, to string) (bool, error) {
	if to != t.Acting || to == t.Owner || actor.IsPerson(to) || by != t.Owner && by != actor.OwnerKey || t.done() || t.DiscardedBy.String != "" {
		return false, nil
	}
	turns, err := db.Turns(tx, t.ID)
	if err != nil || len(turns) != 1 {
		return false, err
	}
	u := turns[0]
	return u.OnPass == "" && (u.By == t.Owner || u.By == actor.OwnerKey), nil
}

// giveToTop moves no delivery to the front, and its say is a plain one, not a notice.
const (
	notTypedNow = false
	notNotice   = false
)

// notSystem is handOff's system for an agent's own handoff, which its team's edges are checked for.
const notSystem = false

// giveToTop makes task t its top turn's agent's own: the turn goes and the owner waits on nothing. The agent already acts on it, so its
// delivery is a say, not a task that stops what it does.
func giveToTop(tx *sql.Tx, tell Teller, t *task, by, told string, more ...kv) (Handover, *Asked, error) {
	h := Handover{Task: t.ID, By: by, From: t.Owner, To: t.Acting, Title: t.Title}
	err := shiftTask(tx, tell, &h, "handed to "+h.To, notTypedNow, func() error {
		if _, err := db.ClearTurns(tx, t.ID, by, ""); err != nil {
			return err
		}
		if err := db.EditTask(tx, t.ID, by, db.TaskEdit{Owner: &h.To}); err != nil {
			return err
		}
		return addEvent(tx, by, "task_handoff", append([]kv{{"task_id", t.ID}, {"from", h.From}, {"to", h.To}, {"note", told},
			{"at", float64(time.Now().UnixNano()) / 1e9}}, more...)...)
	})
	if err != nil {
		return h, nil, err
	}
	say := fmt.Sprintf("T%d handed to you by %s: %s\n\nIt is yours now, no longer a turn: there is nothing to pass back to %s.", t.ID, addr.Ref(by),
		t.Title, addr.Ref(h.From))
	if told != "" {
		say += "\n\n" + told
	}
	if h.RID, err = addSay(tx, h.To, say, notNotice); err != nil {
		return h, nil, err
	}
	return h, &Asked{OK: true, Msg: fmt.Sprintf("it already acts on T%d, which is its own now", t.ID)}, nil
}

// moveTask is what follows an allowed ask, in its transaction: the old owner's open requests close, the task changes hands (or, with turns
// on it, its top turn does) and links the delivery; more is kept on its event.
func moveTask(tx *sql.Tx, tell Teller, h *Handover, note string, more ...kv) error {
	return shiftTask(tx, tell, h, "handed to "+h.To, true, func() error {
		replaced, err := db.ReplaceTopTurn(tx, h.Task, h.To)
		if err != nil {
			return err
		}
		if !replaced {
			if err := db.EditTask(tx, h.Task, h.By, db.TaskEdit{Owner: &h.To}); err != nil {
				return err
			}
		}
		at := float64(time.Now().UnixNano()) / 1e9
		return addEvent(tx, h.By, "task_handoff", append([]kv{{"task_id", h.Task}, {"from", h.From}, {"to", h.To}, {"note", note},
			{"request_id", h.RID}, {"at", at}}, more...)...)
	})
}

// shiftTask moves who acts on task h.Task from h.From to h.To in tx, change being the write that does it (a new owner, a turn pushed or
// popped): h.From's open requests for it close (why) and its slot frees, and h.To gets the task as its delivery h.RID (none for the
// founder), typed at once (now) or at the front of its queue.
func shiftTask(tx *sql.Tx, tell Teller, h *Handover, why string, now bool, change func() error) error {
	reqs, err := taskRequests(tx, h.Task)
	if err != nil {
		return err
	}
	for _, r := range reqs {
		if r.State == "queued" && r.Target == h.From && r.ID != h.RID {
			told, err := tell.HandoffRetire(tx, r.ID, why)
			if err != nil {
				return err
			}
			if told != nil {
				h.Retired = append(h.Retired, told)
			}
		}
	}
	if err := db.EndHeld(tx, h.Task, h.From); err != nil {
		return err
	}
	if err := change(); err != nil {
		return err
	}
	if h.RID != 0 {
		if err := db.LinkRequest(tx, h.Task, h.RID); err != nil {
			return err
		}
		if now {
			if _, err := db.MarkSendNow(tx, h.RID); err != nil { // typed on arrival, whatever its holder is doing
				return err
			}
		} else if err := db.PromoteToFront(tx, h.RID); err != nil {
			return err
		}
	}
	if cur, held, err := db.CurrentTask(tx, h.From); err != nil {
		return err
	} else if held && cur == h.Task {
		h.WasCurrent = true
		if err := db.SetCurrentTask(tx, h.From, 0, false); err != nil {
			return err
		}
	}
	if actor.IsPerson(h.To) { // a task the founder acts on is asked of them, so it is queued; a draft its opener asks them on stays one
		if asked, err := draftAsked(tx, h.Task); err != nil || asked {
			return err
		}
		_, err := db.SetTaskQueued(tx, h.Task, h.By)
		return err
	}
	if _, held, err := db.CurrentTask(tx, h.To); err != nil {
		return err
	} else if !held {
		return db.SetCurrentTask(tx, h.To, h.Task, true)
	}
	return nil
}

// HandOffAsDaemon hands task tid to `to` on the daemon's own account, with the note: the timebox's step when a holder leaves a task unchanged
// after it was asked to act.
func HandOffAsDaemon(d *sql.DB, home string, tell Teller, tid int64, to, note string) error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	h, asked, err := handOff(tx, tell, tid, "daemon", to, note, paths.ListAgents(home), true)
	if err == nil && !asked.OK {
		err = fmt.Errorf("handing T%d to %s was refused: %s", tid, to, asked.Msg)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		tx.Rollback()
		return err
	}
	if asked.After != nil {
		h.After = asked.After
	}
	tell.HandedOver(h)
	return nil
}
