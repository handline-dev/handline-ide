package sessionstate

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/rowstate"
)

const (
	EndBegan     = "began"
	EndChanged   = "changed"
	EndDropped   = "dropped"
	EndNow       = true
	EndAfterTurn = false
)

// End is the single session end under way for an agent. Rev is the claim on its next step.
type End struct {
	Agent, ID, Step, Why, AskedBy, Next        string
	Rev, StepAt, Deadline, Began               int64
	SessionID, Terminal, ResumeSession, CutOff string
	PID, PIDStart                              int64
	Start, NextAccount, NextDevice, NextModel  string
	Applied                                    string
	LaunchRev                                  int64
	RecordGap                                  sql.NullString
}

const endColumns = "agent, id, rev, step, step_at, deadline, why, asked_by, next, session_id, terminal, record_gap, pid, pid_start, start, next_account, next_device, next_model, resume_session, began, cut_off, applied, launch_rev"

// OnlyNamesAccount is an end made for an agent with no session to close: it keeps the account its next wake starts it on, and owes no
// start of its own.
func (e End) OnlyNamesAccount() bool {
	return e.Step == "starting" && e.NextAccount != "" && e.Start == "" && e.SessionID == "" && e.Terminal == ""
}

type endScanner interface{ Scan(...any) error }

func scanEnd(row endScanner) (*End, error) {
	var end End
	err := row.Scan(&end.Agent, &end.ID, &end.Rev, &end.Step, &end.StepAt, &end.Deadline, &end.Why, &end.AskedBy, &end.Next,
		&end.SessionID, &end.Terminal, &end.RecordGap, &end.PID, &end.PIDStart, &end.Start, &end.NextAccount, &end.NextDevice, &end.NextModel, &end.ResumeSession, &end.Began, &end.CutOff, &end.Applied, &end.LaunchRev)
	return &end, err
}

// HandoffFinish is the state and history written when a handoff end is finished.
type HandoffFinish struct {
	Observed      *db.AgentState
	HookMark      int64
	Park          bool
	AllowRunning  bool
	WakeAt        int64
	Reason        verdict.ParkReason
	Detail        string
	History       string
	ForceDegraded bool
	Failure       *Cause
	Work          func(db.Q) error
}

// FinishHandoffEnd parks and records a handoff only if both the end and the session observed by the caller still match.
func FinishHandoffEnd(q db.Q, observed End, finish HandoffFinish) (finished bool, err error) {
	err = db.AtOnce(q, func(tx db.Q) error {
		if finish.Park || finish.Observed != nil {
			row, err := db.GetAgentState(tx, observed.Agent)
			if err != nil || row == nil || finish.Observed == nil || *row != *finish.Observed || recordedRunning(row) && !finish.AllowRunning {
				return err
			}
			if changed, err := db.HookAfter(tx, observed.Agent, finish.HookMark); err != nil || changed {
				return err
			}
		}
		deleted, err := DeleteEnd(tx, observed)
		if err != nil || !deleted {
			return err
		}
		if observed.RecordGap.Valid || finish.ForceDegraded {
			outcome, detail := "done", finish.History
			if finish.ForceDegraded {
				outcome = "degraded"
			} else if observed.RecordGap.String != "" {
				outcome = "degraded"
				detail = strings.Trim(observed.RecordGap.String+"; "+detail, "; ")
			}
			if len([]rune(detail)) > 300 {
				detail = string([]rune(detail)[:300])
			}
			err = db.FinishHandoff(tx, observed.ID, observed.Agent, observed.SessionID, observed.Why, observed.Began+HandoffDeadlineS, outcome, detail)
			if err != nil {
				return err
			}
		}
		if finish.Park {
			if err := HandedOff(tx, observed.Agent, finish.WakeAt, finish.Reason, finish.Detail); err != nil {
				return err
			}
		}
		if finish.Failure != nil {
			if _, _, err := Failed(tx, observed.Agent, *finish.Failure); err != nil {
				return err
			}
		}
		if finish.Work != nil {
			if err := finish.Work(tx); err != nil {
				return err
			}
		}
		finished = true
		return nil
	})
	return finished, err
}

// ClaimEnd gives a recovery caller a new revision only while the end it observed is still current.
func ClaimEnd(q db.Q, observed End) (*End, error) {
	result, err := q.Exec("UPDATE session_ends SET rev = rev + 1 WHERE agent = ? AND id = ? AND rev = ?", observed.Agent, observed.ID, observed.Rev)
	if err != nil {
		return nil, err
	}
	count, err := result.RowsAffected()
	if err != nil || count == 0 {
		return nil, err
	}
	observed.Rev++
	return &observed, nil
}

// AdvanceEnd claims a permitted next step and commits its database work in the same transaction.
// A nil result means the observed revision lost; work is then not called.
func AdvanceEnd(q db.Q, observed End, next string, at, deadline int64, gap *string, work func(db.Q) error) (end *End, err error) {
	if !allowedEndStep(observed.Step, next) {
		return nil, fmt.Errorf("session end cannot move from %s to %s", observed.Step, next)
	}
	if gap != nil && (observed.Step != "saving_note" || next != "ending") {
		return nil, fmt.Errorf("session end can record a gap only after capture")
	}
	err = db.AtOnce(q, func(tx db.Q) error {
		result, err := tx.Exec("UPDATE session_ends SET step = ?, step_at = ?, deadline = ?, record_gap = CASE WHEN ? THEN ? ELSE record_gap END, rev = rev + 1 WHERE agent = ? AND id = ? AND rev = ? AND step = ?",
			next, at, deadline, gap != nil, gap, observed.Agent, observed.ID, observed.Rev, observed.Step)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil || count == 0 {
			return err
		}
		if err := writeEndStep(tx, observed.Agent, next, observed.Why); err != nil {
			return err
		}
		if work != nil {
			if err := work(tx); err != nil {
				return err
			}
		}
		observed.Step, observed.StepAt, observed.Deadline = next, at, deadline
		if gap != nil {
			observed.RecordGap = sql.NullString{String: *gap, Valid: true}
		}
		observed.Rev++
		end = &observed
		return nil
	})
	return end, err
}

func writeEndStep(q db.Q, agent, name, why string) error {
	// A settings switch asks for its note with the session still open and working, so the agent's word stays what it is.
	if name != "saving_note" && name != "starting" || booked(why, name) {
		return nil
	}
	row, err := db.GetAgentState(q, agent)
	if err != nil {
		return err
	}
	event := handoffBegun
	if name == "starting" {
		event = endStarting
	}
	step := decide(event, row)
	if step.refusal != "" {
		return fmt.Errorf("session end: %s", step.refusal)
	}
	return write(q, agent, step.state, 0, "", why)
}

func allowedEndStep(from, to string) bool {
	switch from {
	case "waiting_turn":
		return to == "stopping_turn" || to == "saving_note"
	case "stopping_turn":
		return to == "saving_note" || to == "ending"
	case "saving_note":
		return to == "ending"
	case "ending":
		return to == "starting"
	}
	return false
}

// ExpireHandoffEnd moves a timed-out note capture on and counts its failure only if it still owns the observed revision.
func ExpireHandoffEnd(q db.Q, observed End, at, retryAt int64, what string) (outcome string, tries int64, err error) {
	if observed.Step != "saving_note" {
		return "", 0, nil
	}
	var stopped *db.AgentState
	race := errors.New("a turn started")
	failure := func(tx db.Q) error {
		row, err := db.GetAgentState(tx, observed.Agent)
		if err != nil {
			return err
		}
		if decide(handoffTimedOut, row).refusal != "" {
			return race
		}
		why := fmt.Sprintf("handoff timed out at step '%s'", observed.Step)
		stopped, _, err = Failed(tx, observed.Agent, Cause{Kind: verdict.StuckHandoff, What: what, Why: why})
		if err != nil || stopped.StopNeeded() || stopped.State == rowstate.Stalled {
			return err
		}
		return HandoffTimedOut(tx, observed.Agent, retryAt, why)
	}
	gap := fmt.Sprintf("deadline passed at %d", observed.Deadline)
	end, err := AdvanceEnd(q, observed, "ending", at, observed.Deadline, &gap, failure)
	if errors.Is(err, race) {
		return "running", 0, nil
	}
	if err != nil || end == nil {
		return "", 0, err
	}
	if stopped.StopNeeded() {
		return rowstate.Stalled, stopped.StopTries, nil
	}
	if stopped.State == rowstate.Stalled {
		return "stalled", 0, nil
	}
	return rowstate.Degraded, 0, nil
}

// AskEnd installs one end or changes the end under way according to who asked and the cause's priority.
func AskEnd(q db.Q, requested End, now bool) (end *End, outcome string, err error) {
	if requested.Agent == "" || requested.ID == "" || requested.AskedBy == "" || requested.Why == "" {
		return nil, "", fmt.Errorf("session end is missing its identity or cause")
	}
	err = db.AtOnce(q, func(tx db.Q) error {
		if !booked(requested.Why, requested.Step) {
			if err := DropSwitch(tx, requested.Agent); err != nil {
				return err
			}
		}
		inserted, err := InsertEnd(tx, requested)
		if err != nil {
			return err
		}
		if inserted {
			if !requested.OnlyNamesAccount() { // a kept account is no step of a session: the agent's state stays as it was
				if err := writeEndStep(tx, requested.Agent, requested.Step, requested.Why); err != nil {
					return err
				}
			}
			requested.Rev = 1
			if requested.Began == 0 {
				requested.Began = requested.StepAt
			}
			end, outcome = &requested, EndBegan
			return nil
		}
		current, err := CurrentEnd(tx, requested.Agent)
		if err != nil || current == nil {
			return err
		}
		end, outcome = current, EndDropped
		if current.OnlyNamesAccount() && restarts(requested.Why) {
			end, outcome, err = oweStartWithMove(tx, *current, requested)
			return err
		}
		if !endWins(*current, requested) {
			return nil
		}
		if err := restoreEndModel(tx, *current); err != nil {
			return err
		}
		step, stepAt := current.Step, current.StepAt
		if now && requested.AskedBy != "daemon" && step == "waiting_turn" {
			step, stepAt = "stopping_turn", requested.StepAt
		}
		result, err := tx.Exec(`UPDATE session_ends SET rev = rev + 1, step = ?, step_at = ?, why = ?, asked_by = ?, next = ?,
			start = ?, next_account = ?, next_device = ?, next_model = ?, applied = '' WHERE agent = ? AND id = ? AND rev = ?`, step, stepAt,
			requested.Why, requested.AskedBy, requested.Next, requested.Start, requested.NextAccount, requested.NextDevice, requested.NextModel,
			current.Agent, current.ID, current.Rev)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil || count == 0 {
			return err
		}
		current.Rev++
		current.Step, current.StepAt = step, stepAt
		current.Why, current.AskedBy, current.Next = requested.Why, requested.AskedBy, requested.Next
		current.Start, current.NextAccount, current.NextDevice = requested.Start, requested.NextAccount, requested.NextDevice
		current.NextModel = requested.NextModel
		current.Applied = ""
		outcome = EndChanged
		return nil
	})
	return end, outcome, err
}

// oweStartWithMove adds a restart to a closed agent's owed move: the wake that takes the move is the restart's too. The move keeps its
// account, cause and asker.
func oweStartWithMove(tx db.Q, current, requested End) (*End, string, error) {
	result, err := tx.Exec("UPDATE session_ends SET rev = rev + 1, start = ? WHERE agent = ? AND id = ? AND rev = ?",
		requested.Start, current.Agent, current.ID, current.Rev)
	if err != nil {
		return nil, "", err
	}
	count, err := result.RowsAffected()
	if err != nil || count == 0 {
		return &current, EndDropped, err
	}
	current.Rev, current.Start = current.Rev+1, requested.Start
	return &current, EndChanged, writeEndStep(tx, current.Agent, current.Step, requested.Why)
}

// AskEndWith commits related database work only if this end was accepted.
func AskEndWith(q db.Q, requested End, now bool, work func(db.Q) error) (end *End, outcome string, err error) {
	err = db.AtOnce(q, func(tx db.Q) error {
		end, outcome, err = AskEnd(tx, requested, now)
		if err != nil || outcome != EndBegan && outcome != EndChanged || work == nil {
			return err
		}
		return work(tx)
	})
	return end, outcome, err
}

// ReplaceEndByIDWith accepts a move only while the same end still exists, even if its step changed.
func ReplaceEndByIDWith(q db.Q, observed, requested End, work func(db.Q) error) (end *End, outcome string, err error) {
	err = db.AtOnce(q, func(tx db.Q) error {
		current, err := CurrentEnd(tx, observed.Agent)
		if err != nil || current == nil || current.ID != observed.ID {
			return err
		}
		end, outcome, err = AskEnd(tx, requested, EndNow)
		if err != nil || outcome != EndChanged || work == nil {
			return err
		}
		return work(tx)
	})
	return end, outcome, err
}

// ReplaceEnd changes only an end already observed; it never opens another if that end has finished.
func ReplaceEnd(q db.Q, observed, requested End) (*End, error) {
	var end *End
	err := db.AtOnce(q, func(tx db.Q) error {
		current, err := CurrentEnd(tx, observed.Agent)
		if err != nil || current == nil || current.ID != observed.ID || current.Rev != observed.Rev {
			return err
		}
		var outcome string
		end, outcome, err = AskEnd(tx, requested, EndNow)
		if outcome != EndChanged {
			end = nil
		}
		return err
	})
	return end, err
}

// BeginHandoffEnd starts a handoff only while the session and hook cursor used to judge it are unchanged.
func BeginHandoffEnd(q db.Q, observed *db.AgentState, hookMark int64, requested End, detail string) (end *End, outcome string, err error) {
	if observed == nil || requested.Agent != observed.Agent || requested.Step != "saving_note" {
		return nil, EndDropped, nil
	}
	err = db.AtOnce(q, func(tx db.Q) error {
		row, err := db.GetAgentState(tx, observed.Agent)
		if err != nil || row == nil || *row != *observed {
			return err
		}
		if changed, err := db.HookAfter(tx, observed.Agent, hookMark); err != nil || changed {
			return err
		}
		if result := decide(handoffBegun, row); result.refusal != "" {
			return nil
		}
		end, outcome, err = AskEnd(tx, requested, EndAfterTurn)
		if err != nil || outcome != EndBegan {
			return err
		}
		if requested.NextAccount != "" {
			if err := db.ClearSwitch(tx, requested.Agent); err != nil {
				return err
			}
			if err := db.SetMeta(tx, db.MoveModelMeta(requested.Agent), ""); err != nil {
				return err
			}
		}
		return write(tx, observed.Agent, rowstate.Handoff, 0, "", detail)
	})
	if outcome == "" && err == nil {
		outcome = EndDropped
	}
	return end, outcome, err
}

// restarts is whether why starts the session again with nothing else to settle: a Restart, or changed settings.
func restarts(why string) bool { return why == "restart" || why == SettingsWhy }

func endWins(current, requested End) bool {
	if current.Step == "starting" && current.Next != "nothing" && restarts(requested.Why) {
		return false
	}
	if requested.AskedBy != "daemon" {
		return true
	}
	if current.AskedBy != "daemon" {
		return false
	}
	return endPriority(requested.Why) > endPriority(current.Why)
}

func endPriority(why string) int {
	switch why {
	case "usage", "usage_7d", "usage_early", "login", "credits", "ended", "paused":
		return 4
	case "context", "context_full", "compact_asked":
		return 3
	case "settings", "mode":
		return 2
	case "idle":
		return 1
	default:
		return 0
	}
}
