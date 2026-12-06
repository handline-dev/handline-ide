package taskwrites

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/protocol/rpc"
)

// RegisterReviewLevels serves how much of an agent's work of each kind the founder looks at (agent.review); setting.set sets it by
// ReviewSet.
func RegisterReviewLevels(s *rpc.Server, home string) {
	s.Register("agent.review", rpc.Method{Handler: reviewGet(home), Read: true})
}

func agentParam(p map[string]any) (string, error) {
	a, _ := p["agent"].(string)
	if actor.KindOf(a) != actor.Agent {
		return "", badParam("agent names an agent", "agent")
	}
	return a, nil
}

// ReviewSet sets an agent's level at one kind of work (params agent, work, level; was, when given, is the level the change was judged against, and a level moved since refuses it). offer is the step-down offer standing for warning id,
// as reads.Env.WarningAbout gives it: setting the level it offers answers it Yes. record keeps who changed it, in the same transaction;
// nil keeps nothing.
func ReviewSet(home string, offer func(id string) (map[string]any, error), record func(q db.Q, agent, work, by string) error) func(*rpc.Conn, map[string]any) (any, error) {
	return func(c *rpc.Conn, p map[string]any) (any, error) {
		agent, err := agentParam(p)
		if err != nil {
			return nil, err
		}
		work, _ := p["work"].(string)
		if !slices.Contains(db.Works, work) {
			return nil, badParam("work is contract, screen, daemon or docs", "work")
		}
		level, _ := p["level"].(string)
		if !slices.Contains(db.Levels, level) {
			return nil, badParam("level is every, one_in_two, one_in_three, one_in_five or never", "level")
		}
		if work == db.WorkContract && level != db.LevelEvery {
			return nil, refusal("contract and data work is always looked at: its level stays every")
		}
		me := c.Caller.Actor()
		was, err := offered(c, offer, agent, work, level)
		if err != nil {
			return nil, fmt.Errorf("review level: %w", err)
		}
		return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
			agent, err := db.LevelAgent(tx, agent) // a temp's level is its agent's
			if err != nil {
				return nil, err
			}
			model, err := team.NewRosterOn(tx, home).Model(agent)
			if err != nil {
				return nil, err
			}
			now, err := db.ReviewLevel(tx, agent, work, model)
			if err != nil {
				return nil, err
			}
			if was, ok := p["was"].(string); ok && was != now.Level { // the change was judged against was
				return nil, refusal(fmt.Sprintf("%s's %s level changed to %s meanwhile: set it again", addr.Ref(agent), work, now.Level))
			}
			if now.Level == level {
				return accepted(fmt.Sprintf("%s's %s work is checked at %s already", addr.Ref(agent), work, level), nil), nil
			}
			if err := db.SetReviewLevel(tx, agent, work, model, level, me, "set", 0); err != nil {
				return nil, err
			}
			if record != nil {
				if err := record(tx, agent, work, me); err != nil {
					return nil, err
				}
			}
			if err := db.AddWarningAnswer(tx, me, db.AnswerYes, was); err != nil {
				return nil, err
			}
			return accepted(fmt.Sprintf("%s's %s work is checked at %s from now", addr.Ref(agent), work, level), nil), nil
		})
	}
}

// offered is the step-down offer on the founder's turn for agent's work when level is the level it offers, else nil.
func offered(c *rpc.Conn, offer func(id string) (map[string]any, error), agent, work, level string) (map[string]any, error) {
	agent, err := db.LevelAgent(c.Server().DB, agent)
	if err != nil {
		return nil, err
	}
	was, err := offer(db.ReviewOfferPrefix + agent + ":" + work)
	if err != nil || was == nil {
		return nil, err
	}
	if r, _ := was["review"].(map[string]any); r == nil || r["offered"] != level {
		return nil, nil
	}
	return was, nil
}

func reviewGet(home string) func(*rpc.Conn, map[string]any) (any, error) {
	return func(c *rpc.Conn, p map[string]any) (any, error) {
		agent, err := agentParam(p)
		if err != nil {
			return nil, err
		}
		q := c.Server().DB
		if agent, err = db.LevelAgent(q, agent); err != nil { // a temp's ladder is its agent's
			return nil, err
		}
		model, err := team.NewRosterOn(q, home).Model(agent)
		if err != nil {
			return nil, err
		}
		works, err := db.AgentWorks(q, agent)
		if err != nil {
			return nil, err
		}
		ladder := make([]any, 0, len(works))
		for _, w := range works {
			l, err := db.ReviewLevel(q, agent, w, model)
			if err != nil {
				return nil, err
			}
			rec, err := db.ReviewRecord(q, agent, model, l)
			if err != nil {
				return nil, err
			}
			last := rec[max(0, len(rec)-db.StepAfter):]
			looks := make([]any, 0, len(last))
			for _, k := range last {
				var miss any
				if k.Miss != "" {
					miss = k.Miss
				}
				var title string // sent here so the app lists the looks without a task.get each
				if err := q.QueryRow("SELECT title FROM tasks WHERE id = ?", k.Task).Scan(&title); err != nil && !errors.Is(err, sql.ErrNoRows) {
					return nil, err
				}
				looks = append(looks, map[string]any{"task": k.Task, "title": title, "ok_first": k.OKFirst(), "miss": miss, "at": time.Unix(k.At, 0).UTC().Format(time.RFC3339)})
			}
			var next any
			if yes, _ := db.LearnedEnough(l, rec); yes {
				next = db.LevelDown(l.Level)
			}
			ladder = append(ladder, map[string]any{"work": w, "level": l.Level, "record": looks, "looks": len(rec), "suggested": next})
		}
		lessons, err := db.LiveLessons(q, agent)
		if err != nil {
			return nil, err
		}
		return map[string]any{"agent": agent, "ladder": ladder, "lessons": len(lessons)}, nil
	}
}
