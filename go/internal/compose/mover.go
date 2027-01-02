package compose

import (
	"database/sql"
	"strings"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/words"
	"github.com/handline/handline/go/scheduler/lifecycle"
	"github.com/handline/handline/go/scheduler/staymove"
	"github.com/handline/handline/go/scheduler/tick"
	"github.com/handline/handline/go/taskboard/supervisor"
)

// newMover is the handoff and the move over what the daemon owns: the usage readings, the note, and the structured sessions.
func (p *Parts) newMover(m *lifecycle.Manager, uenv *usage.Env, env *supervisor.Env) *lifecycle.Mover {
	tu := tickUsage{p: p, u: uenv}
	ho := func() interface {
		Hold(agent, kind string, now int64) (bool, error)
		NoteText(agent string) (string, error)
	} {
		return p.LC.Handoff
	}
	mover := &lifecycle.Mover{M: m, E: lifecycle.MoveEnv{
		Reading: func(q db.Q, agent string) (string, string, bool) {
			r, ok, err := team.ReadAccount(q.(*sql.DB), agent, func() string { return uenv.ReportedAccount(agent) })
			if err != nil || !ok {
				return "", "", false
			}
			return r.Account, r.Source, true
		},
		Windows: func(acct, agent string) lifecycle.Windows {
			st := uenv.ReadAs(acct, agent)
			return lifecycle.Windows{ShortReset: st.Short.Reset, LongReset: st.Long.Reset, ShortS: float64(st.Short.Minutes * 60)}
		},
		ColdStartPct: func(q db.Q) *float64 {
			pct, ok, err := usage.ColdStartPct(q)
			if err != nil || !ok {
				return nil
			}
			return &pct
		},
		AtLimit: func(q db.Q, agent string) (int64, bool) {
			return tu.limitAt(q, agent)
		},
		NoteHold: func(_ db.Q, agent, kind string, at int64) bool {
			hold, _ := ho().Hold(agent, kind, at)
			return hold
		},
		NoteWritten: func(agent string) bool {
			text, err := ho().NoteText(agent)
			return err == nil && text != ""
		},
		LimitDialogOpen: p.limitDialogOpen,
		BackgroundWork: func(q db.Q, agent string) lifecycle.Background {
			if ok, _ := env.HasBackgroundWork(q, agent); !ok {
				return lifecycle.Background{}
			}
			if p.turns != nil {
				var said, lines []string
				for _, j := range p.turns.Running(agent) {
					said, lines = append(said, jobWords(j)), append(lines, j.Name)
				}
				if len(said) > 0 {
					return lifecycle.Background{Words: strings.Join(said, ", "), Lines: strings.Join(lines, ", ")}
				}
			}
			return lifecycle.Background{Words: "unnamed jobs", Lines: "unnamed jobs"}
		},
		ContextUse: func(q db.Q, agent string) (int, int) {
			acct := m.Agents.CurrentAccount(q, agent)
			st := tickUsage{p: p, u: uenv, roster: p.LC.roster}.ReadForAgent(agent, acct)
			if st.TrustedCtxUsed == nil {
				return -1, 0
			}
			return *st.TrustedCtxUsed, tickUsage{p: p, u: uenv, roster: p.LC.roster}.ContextLimit(agent, st.ModelID, st.ContextWindow)
		},
		MeasureForget: func(q db.Q, agent string) { _ = usage.ForgetColdStart(q, agent) },
		StayOrMove:    staymove.Decide,
		WakeAfter:     tick.WakeAfter,
		ApplyEndModel: func(q db.Q, agent, model, by string) ([]sessionstate.EndModelChange, string, error) {
			return applyEndModel(q, m.Home, agent, model, by)
		},
	}}
	mover.BindClose()
	return mover
}

// jobWords names a background job as a person reads it: its description, or the program and first word of the shell line it ran.
func jobWords(j turns.Job) string {
	if j.Command != "" {
		if w := words.Command(j.Command); w != "" {
			return w
		}
	}
	return strings.TrimPrefix(j.Name, j.Type+": ")
}
