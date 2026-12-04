package db

import "database/sql"

// ReviewFacts are every agent's kinds of work and newest level at each, read at once: what AgentWorks and ReviewLevel answer for one
// agent, for a read that answers them for every agent.
type ReviewFacts struct {
	hiredFrom map[string]string
	works     map[string]map[string]bool
	levels    map[string]map[string]levelRow
}

type levelRow struct {
	at    LevelAt
	model string
}

// ReadReviewFacts reads the facts in three queries.
func ReadReviewFacts(q Q) (*ReviewFacts, error) {
	f := &ReviewFacts{hiredFrom: map[string]string{}, works: map[string]map[string]bool{}, levels: map[string]map[string]levelRow{}}
	if err := eachRow(q, func(r *sql.Rows) error {
		var key, from string
		if err := r.Scan(&key, &from); err != nil {
			return err
		}
		f.hiredFrom[key] = from
		return nil
	}, "SELECT 'a' || id, hired_from FROM agents WHERE COALESCE(hired_from, '') != ''"); err != nil {
		return nil, err
	}
	if err := eachRow(q, func(r *sql.Rows) error {
		var agent, work string
		var ready bool
		if err := r.Scan(&agent, &work, &ready); err != nil {
			return err
		}
		if ready { // a temp's Ready counts for its agent; a level is stored under the agent already
			agent = f.LevelAgent(agent)
		}
		if f.works[agent] == nil {
			f.works[agent] = map[string]bool{}
		}
		f.works[agent][work] = true
		return nil
	}, "SELECT r.agent, j.value, 1 FROM events r, json_each(r.payload, '$.works') j WHERE r.kind = ? AND json_valid(r.payload) "+
		"UNION SELECT agent, work, 0 FROM review_levels", ReadyKind); err != nil {
		return nil, err
	}
	if err := eachRow(q, func(r *sql.Rows) error {
		var agent, model string
		l := LevelAt{}
		if err := r.Scan(&agent, &l.Work, &l.Level, &l.Row, &l.After, &model); err != nil {
			return err
		}
		if f.levels[agent] == nil {
			f.levels[agent] = map[string]levelRow{}
		}
		f.levels[agent][l.Work] = levelRow{l, model}
		return nil
	}, "SELECT agent, work, level, id, after_event, model FROM review_levels r WHERE id = "+
		"(SELECT MAX(id) FROM review_levels WHERE agent = r.agent AND work = r.work)"); err != nil {
		return nil, err
	}
	return f, nil
}

func eachRow(q Q, each func(*sql.Rows) error, query string, args ...any) error {
	rows, err := q.Query(query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := each(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// LevelAgent is LevelAgent.
func (f *ReviewFacts) LevelAgent(agent string) string {
	if from := f.hiredFrom[agent]; from != "" {
		return from
	}
	return agent
}

// Works is AgentWorks.
func (f *ReviewFacts) Works(agent string) []string {
	seen := f.works[f.LevelAgent(agent)]
	var out []string
	for _, w := range Works {
		if seen[w] {
			out = append(out, w)
		}
	}
	return out
}

// Level is ReviewLevel.
func (f *ReviewFacts) Level(agent, work, model string) LevelAt {
	if r, ok := f.levels[f.LevelAgent(agent)][work]; ok && work != WorkContract && r.model == model {
		return r.at
	}
	return LevelAt{Work: work, Level: LevelEvery}
}
