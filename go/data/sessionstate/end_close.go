package sessionstate

import (
	"fmt"
	"strings"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/rowstate"
)

// keepStopRecord is LiftIf leaving the stop record open.
const keepStopRecord = false

// PlanEndMove reserves the destination before closing the session.
func PlanEndMove(q db.Q, observed End, account, model string) (end *End, err error) {
	if (observed.Step != "ending" && observed.Step != "starting") || observed.PID != 0 || account == "" {
		return nil, nil
	}
	err = atomically(q, func(tx db.Q) error {
		current, err := CurrentEnd(tx, observed.Agent)
		if err != nil || current == nil || current.ID != observed.ID || current.Rev != observed.Rev || current.Step != observed.Step || current.PID != 0 {
			return err
		}
		applied := current.Applied
		if current.NextModel != model {
			if err := restoreEndModel(tx, *current); err != nil {
				return err
			}
			applied = ""
		}
		result, err := tx.Exec(`UPDATE session_ends SET rev=rev+1, next='fresh', next_account=?, next_model=?, applied=?
			WHERE agent=? AND id=? AND rev=? AND step=? AND pid=0`, account, model, applied, current.Agent, current.ID, current.Rev, current.Step)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil || count == 0 {
			return err
		}
		current.Rev++
		current.Next, current.NextAccount, current.NextModel, current.Applied = "fresh", account, model, applied
		end = current
		return nil
	})
	return end, err
}

// CompleteEndStart finishes the decision that launched, or keeps a newer decision to end that session.
func CompleteEndStart(q db.Q, agent string, launched *End, at int64, keepMove func(db.Q, End) error, session string) (stop bool, err error) {
	err = atomically(q, func(tx db.Q) error {
		end, err := CurrentEnd(tx, agent)
		if err != nil || end == nil || end.Step != "starting" {
			return err
		}
		if launched != nil && end.ID == launched.ID && end.Rev == launched.Rev {
			if _, err := tx.Exec("UPDATE session_ends SET applied='' WHERE agent=? AND id=? AND rev=?", end.Agent, end.ID, end.Rev); err != nil {
				return err
			}
			_, err = DeleteEnd(tx, *end)
			return err
		}
		if end.Next != "nothing" {
			return dropSuperseded(tx, *end, keepMove)
		}
		result, err := tx.Exec(`UPDATE session_ends SET step='ending', step_at=?, deadline=?,
			terminal=COALESCE((SELECT terminal FROM agent_state WHERE agent=?),''),
			session_id=?, rev=rev+1
			WHERE agent=? AND id=? AND rev=? AND step='starting'`, at, at+HandoffDeadlineS, end.Agent, session, end.Agent, end.ID, end.Rev)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		stop = count == 1 && end.Next == "nothing"
		return err
	})
	return stop, err
}

// dropSuperseded drops an end a newer decision replaced while its start ran, keeping a person's move for after the start.
func dropSuperseded(q db.Q, end End, keepMove func(db.Q, End) error) error {
	if end.AskedBy != "daemon" && end.NextAccount != "" {
		if keepMove == nil {
			return fmt.Errorf("a newer move cannot be kept")
		}
		if err := keepMove(q, end); err != nil {
			return err
		}
	}
	_, err := DeleteEnd(q, end)
	return err
}

// EndStartedStop claims a starting end for a Stop or logout before closing its session.
func EndStartedStop(q db.Q, end End, at int64) (bool, error) {
	result, err := q.Exec(`UPDATE session_ends SET step='ending', step_at=?, deadline=?,
		terminal=COALESCE((SELECT terminal FROM agent_state WHERE agent=?),''), rev=rev+1
		WHERE agent=? AND id=? AND rev=? AND step='starting' AND next='nothing'`, at, at+HandoffDeadlineS, end.Agent, end.Agent, end.ID, end.Rev)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

// KeepEndProcess commits the process proof before its terminal is closed.
// A nil result means the caller lost the revision it observed.
func KeepEndProcess(q db.Q, observed End, pid, pidStart, deadline int64, session, terminal, resume, cutOff string) (*End, error) {
	if observed.Step != "ending" || pid < 0 {
		return nil, fmt.Errorf("session end is not ready to close")
	}
	if pid == 0 {
		deadline = observed.Began + HandoffDeadlineS
	}
	result, err := q.Exec(`UPDATE session_ends SET rev=rev+1, pid=?, pid_start=?, deadline=?, session_id=?, terminal=?, resume_session=?, cut_off=?
		WHERE agent=? AND id=? AND rev=? AND step='ending' AND pid=0`, pid, pidStart, deadline, session, terminal, resume, cutOff,
		observed.Agent, observed.ID, observed.Rev)
	if err != nil {
		return nil, err
	}
	count, err := result.RowsAffected()
	if err != nil || count == 0 {
		return nil, err
	}
	observed.Rev++
	observed.PID, observed.PIDStart, observed.Deadline = pid, pidStart, deadline
	observed.SessionID, observed.Terminal, observed.ResumeSession, observed.CutOff = session, terminal, resume, cutOff
	return &observed, nil
}

// ReleaseEndProcess clears the proof when the terminal was proved to remain open.
func ReleaseEndProcess(q db.Q, observed End) (*End, error) {
	deadline := observed.Began + HandoffDeadlineS
	result, err := q.Exec(`UPDATE session_ends SET rev=rev+1, pid=0, pid_start=0, resume_session='', cut_off='', deadline=?
		WHERE agent=? AND id=? AND rev=? AND step='ending'`, deadline, observed.Agent, observed.ID, observed.Rev)
	if err != nil {
		return nil, err
	}
	count, err := result.RowsAffected()
	if err != nil || count == 0 {
		return nil, err
	}
	observed.Rev++
	observed.PID, observed.PIDStart, observed.Deadline, observed.ResumeSession = 0, 0, deadline, ""
	observed.CutOff = ""
	return &observed, nil
}

// ForgetEndResume drops only the resume held beside a still-ending process.
func ForgetEndResume(q db.Q, observed End) (*End, error) {
	result, err := q.Exec(`UPDATE session_ends SET rev=rev+1, resume_session='' WHERE agent=? AND id=? AND rev=? AND step='ending'`,
		observed.Agent, observed.ID, observed.Rev)
	if err != nil {
		return nil, err
	}
	count, err := result.RowsAffected()
	if err != nil || count == 0 {
		return nil, err
	}
	observed.Rev++
	observed.ResumeSession = ""
	return &observed, nil
}

// TellEndProcess records the one notice for a process that outlived its terminal.
func TellEndProcess(q db.Q, observed End, work func(db.Q) error) (end *End, err error) {
	if observed.PID == 0 || observed.Deadline == 0 {
		return nil, nil
	}
	err = atomically(q, func(tx db.Q) error {
		result, err := tx.Exec(`UPDATE session_ends SET rev=rev+1, deadline=0
			WHERE agent=? AND id=? AND rev=? AND step='ending' AND pid=? AND pid_start=?`,
			observed.Agent, observed.ID, observed.Rev, observed.PID, observed.PIDStart)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil || count == 0 {
			return err
		}
		if work != nil {
			if err := work(tx); err != nil {
				return err
			}
		}
		observed.Rev++
		observed.Deadline = 0
		end = &observed
		return nil
	})
	return end, err
}

// CloseEnd applies the current decision once the caller has proved its process or terminal gone.
// A wait reading belongs to a revision: a newer wait must be measured again.
func CloseEnd(q db.Q, proof End, at, wake int64, reason verdict.ParkReason, detail string, closeWork func(db.Q, End) error, parkWork func(db.Q, End) error) (end *End, won bool, err error) {
	err = atomically(q, func(tx db.Q) error {
		current, err := CurrentEnd(tx, proof.Agent)
		if err != nil || current == nil || current.ID != proof.ID || current.Step != "ending" || current.PID != proof.PID || current.PIDStart != proof.PIDStart {
			return err
		}
		if current.Next == "wait" && current.Rev != proof.Rev {
			return nil
		}
		if err := Ended(tx, current.Agent, current.ResumeSession, "session closed while idle"); err != nil {
			return err
		}
		if err := keepCutOff(tx, *current); err != nil {
			return err
		}
		if closeWork != nil {
			if err := closeWork(tx, *current); err != nil {
				return err
			}
		}
		if err := finishClosedHandoff(tx, *current); err != nil {
			return err
		}
		claimed, err := releaseClosedProof(tx, current)
		if err != nil || !claimed {
			return err
		}
		row, err := db.GetAgentState(tx, current.Agent)
		if err != nil {
			return err
		}
		end, won, err = followEndNext(tx, *current, row, at, wake, reason, detail, parkWork)
		return err
	})
	return end, won, err
}

// keepCutOff adds to the handoff record what the close cut off.
func keepCutOff(q db.Q, end End) error {
	if end.CutOff == "" {
		return nil
	}
	record, err := db.GetHandoff(q, end.Agent)
	if err != nil {
		return err
	}
	return db.SetHandoff(q, end.Agent, record+end.CutOff)
}

// finishClosedHandoff writes the history line of an end that captured a handoff.
func finishClosedHandoff(q db.Q, end End) error {
	if !end.RecordGap.Valid {
		return nil
	}
	outcome, history := "done", end.RecordGap.String
	switch {
	case end.Why == "stop":
		outcome, history = "degraded", "stopped by a person"
	case end.Why == "logout":
		outcome, history = "degraded", "its account was logged out"
	case history != "":
		outcome = "degraded"
	}
	history = strings.TrimSpace(history)
	if len([]rune(history)) > 300 {
		history = string([]rune(history)[:300])
	}
	return db.FinishHandoff(q, end.ID, end.Agent, end.SessionID, end.Why, end.Began+HandoffDeadlineS, outcome, history)
}

// releaseClosedProof clears the proof of a session now gone; false when the revision was lost.
func releaseClosedProof(q db.Q, current *End) (bool, error) {
	result, err := q.Exec(`UPDATE session_ends SET rev=rev+1, pid=0, pid_start=0, resume_session='', cut_off='', deadline=0, record_gap=NULL, launch_rev=0
		WHERE agent=? AND id=? AND rev=?`, current.Agent, current.ID, current.Rev)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	if err != nil || count == 0 {
		return false, err
	}
	current.Rev++
	current.PID, current.PIDStart, current.Deadline, current.ResumeSession = 0, 0, 0, ""
	current.CutOff = ""
	current.LaunchRev = 0
	current.RecordGap.Valid = false
	return true, nil
}

// followEndNext does what the end says follows the close: a start, a wait, or nothing. end is the start it leaves, won whether the
// caller's decision was carried out.
func followEndNext(q db.Q, current End, row *db.AgentState, at, wake int64, reason verdict.ParkReason, detail string, parkWork func(db.Q, End) error) (end *End, won bool, err error) {
	if row != nil && row.State == rowstate.Stalled {
		if current.Why != "restart" || current.AskedBy == "daemon" {
			won, err = DeleteEnd(q, current)
			return nil, won, err
		}
		if _, err := LiftIf(q, row, "its stalled session was ended by a restart", keepStopRecord); err != nil {
			return nil, false, err
		}
	}
	switch current.Next {
	case "fresh", "resume":
		end, err = AdvanceEnd(q, current, "starting", at, 0, nil, nil)
		return end, err == nil && end != nil, err
	case "wait":
		if err := HandedOff(q, current.Agent, wake, reason, detail); err != nil {
			return nil, false, err
		}
		if parkWork != nil {
			if err := parkWork(q, current); err != nil {
				return nil, false, err
			}
		}
	case "nothing":
		if current.Why == "stop" {
			end, err = AdvanceEnd(q, current, "starting", at, 0, nil, nil)
			return end, err == nil && end != nil, err
		}
		if row != nil && row.State == rowstate.Handoff {
			if err := HandoffEnded(q, current.Agent, "session ended"); err != nil {
				return nil, false, err
			}
		}
	default:
		return nil, false, fmt.Errorf("unknown session end next %q", current.Next)
	}
	won, err = DeleteEnd(q, current)
	return nil, won, err
}
