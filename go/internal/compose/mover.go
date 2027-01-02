package compose

import (
	"database/sql"
	"strings"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/words"
	"github.com/handline/handline/go/kit/yamlcompat"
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
	return &lifecycle.Mover{M: m, E: lifecycle.MoveEnv{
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
		WriteModel: func(q db.Q, agent, model, by string) (func() error, string, error) {
			r := team.NewRosterOn(q, m.Home)
			cfg, err := r.Read(agent)
			if err != nil {
				return nil, "", err
			}
			// The pin is on the row of the agent a seat is of, and a seat's read leaves out one it cannot use: put back what that row holds.
			holder, err := paths.KnowsAs(q, agent)
			if err != nil {
				return nil, "", err
			}
			kept, err := r.Read(holder)
			if err != nil {
				return nil, "", err
			}
			// A helper with no tool, model or effort of its own follows its agent's, and the write gives it its own.
			keeper, err := team.SettingTarget(q, settingsreg.Agent, agent, "model")
			if err != nil {
				return nil, "", err
			}
			var was []yamlcompat.Pair // what a model write may change, as the row kept it: nil is none of its own
			for _, k := range []string{"model", "vendor", "effort"} {
				was = append(was, yamlcompat.Pair{Key: k, Val: cfg[k]})
			}
			why, err := settingsreg.WriteField(r, q, agent, agent, "model", model, by, time.Now().Unix())
			if err != nil {
				return nil, why, err
			}
			now, err := r.Read(holder)
			if err != nil {
				return nil, why, err
			}
			keeps, err := team.SettingTarget(q, settingsreg.Agent, agent, "model")
			if err != nil {
				return nil, why, err
			}
			// A person's seat writes to its agent's row before and after, so only a helper that now holds its own follows again.
			follows := keeper != agent && keeps == agent
			if follows {
				was = nil
			}
			if now["account"] != kept["account"] { // the write took the pin
				was = append(was, yamlcompat.Pair{Key: "account", Val: kept["account"]})
			}
			return func() error {
				if err := r.SetKeys(agent, was); err != nil || !follows {
					return err
				}
				_, err := team.ClearToolOwn(q, agent)
				return err
			}, why, nil
		},
	}}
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
