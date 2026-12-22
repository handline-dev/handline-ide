// Package memorydream compacts registered agents' idle memory folders.
package memorydream

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/taskboard/rulesfold"
)

type Daily struct {
	DB   *sql.DB
	Home string
	Now  func() time.Time
	Log  func(string, ...any)

	Model   func(person string) (rulesfold.Model, bool)
	Context func(agent string) (role, canon string, err error)
	// Idle holds an agent's memory against launch preparation and runner sync until
	// release. It returns nil while a session can still be using the folder.
	Idle func(agent string) (release func(), err error)
}

type candidate struct {
	person, agent string
	before        snapshot
	offset        int
}

type batch struct {
	candidate
	input material
	next  int
}

// Run checks one person's memory folders on the rules fold's background pass.
func (daily *Daily) Run(ctx context.Context, person string) error {
	now := daily.Now()
	attempt := "memory-dream:person:" + person
	at, found, err := db.CursorUpdated(daily.DB, attempt)
	if err != nil || found && now.Sub(time.Unix(at, 0)) < rulesfold.Every {
		return err
	}
	home, err := os.OpenRoot(daily.Home)
	if err != nil {
		return err
	}
	defer home.Close()
	candidates, err := daily.due(ctx, home, person, now)
	if err != nil || len(candidates) == 0 {
		return err
	}
	model, ok := daily.Model(person)
	if !ok {
		return nil
	}
	var batches []batch
	var inputs []material
	for _, candidate := range candidates {
		picked, err := daily.pick(home, candidate, inputs)
		if err != nil {
			daily.Log("memory dream %s input: %v", candidate.agent, err)
		}
		if picked.input.Agent == "" {
			continue
		}
		batches = append(batches, picked)
		inputs = append(inputs, picked.input)
	}
	if len(batches) == 0 {
		return nil
	}
	batches, err = daily.claim(ctx, attempt, person, batches)
	if err != nil || len(batches) == 0 {
		return err
	}
	inputs = inputs[:0]
	for _, picked := range batches {
		inputs = append(inputs, picked.input)
	}
	message, err := promptFor(inputs)
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	answer, err := model(ctx, message, schema)
	if err != nil {
		return errors.New("memory model call failed")
	}
	var parsed struct {
		Plans []plan `json:"plans"`
	}
	if len(answer) > 2*budget || json.Unmarshal(answer, &parsed) != nil {
		return errors.New("memory model returned an invalid plan")
	}
	return daily.finish(ctx, home, daily.Now(), batches, parsed.Plans)
}

// claim rechecks who owns each folder and records the attempt in one write. It
// leaves the stamp and batch position alone until a plan is applied.
func (daily *Daily) claim(ctx context.Context, attempt, person string, batches []batch) ([]batch, error) {
	tx, err := daily.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	now := daily.Now()
	at, found, err := db.CursorUpdated(tx, attempt)
	if err != nil || found && now.Sub(time.Unix(at, 0)) < rulesfold.Every {
		return nil, err
	}
	eligible := batches[:0]
	for _, picked := range batches {
		owns, err := belongsTo(tx, picked.agent, person)
		if err != nil {
			return nil, err
		}
		if !owns {
			continue
		}
		mark, previous, err := team.ReadMemoryDreamMark(tx, picked.agent)
		if err != nil {
			return nil, err
		}
		if previous != 0 && now.Sub(time.Unix(previous, 0)) < rulesfold.Every {
			continue
		}
		if err := team.SaveMemoryDreamMark(tx, picked.agent, mark, now.Unix()); err != nil {
			return nil, err
		}
		eligible = append(eligible, picked)
	}
	if len(eligible) == 0 {
		return nil, nil
	}
	if err := db.TouchCursor(tx, attempt, now.Unix()); err != nil {
		return nil, err
	}
	return eligible, tx.Commit()
}

func (daily *Daily) finish(ctx context.Context, home *os.Root, now time.Time, batches []batch, plans []plan) error {
	results := map[string][]plan{}
	for _, plan := range plans {
		results[plan.Agent] = append(results[plan.Agent], plan)
	}
	for _, batch := range batches {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		options := results[batch.agent]
		if len(options) != 1 {
			daily.Log("memory dream %s: expected one plan for the agent", batch.agent)
			continue
		}
		if err := daily.apply(home, batch, options[0], now); err != nil {
			daily.Log("memory dream %s: %v", batch.agent, err)
		}
	}
	return nil
}

func (daily *Daily) due(ctx context.Context, home *os.Root, person string, now time.Time) ([]candidate, error) {
	agents, err := team.AgentsOfPerson(ctx, daily.DB, person)
	if err != nil {
		return nil, err
	}
	var candidates []candidate
	for _, agent := range agents {
		learner, err := paths.LearnsAs(daily.DB, agent)
		if err != nil {
			return nil, err
		}
		if learner != agent {
			continue
		}
		mark, at, err := team.ReadMemoryDreamMark(daily.DB, agent)
		if err != nil {
			return nil, err
		}
		if at != 0 && now.Sub(time.Unix(at, 0)) < rulesfold.Every {
			continue
		}
		before, err := daily.inspect(home, agent)
		if err != nil {
			daily.Log("memory dream %s: %v", agent, err)
			continue
		}
		if len(before.files) == 0 && before.index == "" {
			continue
		}
		offset := 0
		if mark.Stamp == before.stamp {
			offset = mark.Offset
			if offset == 0 && len(before.index) <= 4<<10 {
				continue
			}
		}
		candidates = append(candidates, candidate{person, agent, before, offset})
	}
	slices.SortStableFunc(candidates, func(a, b candidate) int {
		return cmp.Compare(len(b.before.index), len(a.before.index))
	})
	return candidates, nil
}

func (daily *Daily) inspect(home *os.Root, agent string) (snapshot, error) {
	release, err := daily.Idle(agent)
	if err != nil || release == nil {
		return snapshot{}, err
	}
	defer release()
	root, err := agentMemory(home, agent)
	if errors.Is(err, fs.ErrNotExist) {
		return snapshot{}, nil
	}
	if err != nil {
		return snapshot{}, err
	}
	defer root.Close()
	return scan(root)
}

func belongsTo(q db.Q, agent, person string) (bool, error) {
	owned, err := team.AgentOwnedBy(q, agent, person)
	if err != nil || !owned {
		return false, err
	}
	learner, err := paths.LearnsAs(q, agent)
	return learner == agent, err
}

func (daily *Daily) apply(home *os.Root, picked batch, output plan, now time.Time) error {
	role, canon, err := daily.Context(picked.agent)
	if err != nil {
		return err
	}
	if role != picked.input.Role || canon != picked.input.Canon {
		return errors.New("role or rules changed while the memory plan was being made")
	}
	release, err := daily.Idle(picked.agent)
	if err != nil || release == nil {
		return err
	}
	defer release()
	if eligible, err := belongsTo(daily.DB, picked.agent, picked.person); err != nil || !eligible {
		return err
	}
	root, err := agentMemory(home, picked.agent)
	if err != nil {
		return err
	}
	defer root.Close()
	current, err := scan(root)
	if err != nil || current.stamp != picked.before.stamp {
		return err
	}
	change, err := validate(picked.input, current, output)
	if err != nil {
		return err
	}
	if err := publish(root, current, change, now, root.Rename); err != nil {
		return err
	}
	after, err := scan(root)
	if err != nil {
		return err
	}
	next := picked.next - len(change.archive)
	if next >= len(after.files) {
		next = 0
	}
	if err := team.SaveMemoryDreamMark(daily.DB, picked.agent, team.MemoryDreamMark{Stamp: after.stamp, Offset: next}, now.Unix()); err != nil {
		return err
	}
	daily.Log("memory dream %s: index %d -> %d bytes", picked.agent, len(current.index), len(after.index))
	return nil
}

func agentMemory(home *os.Root, agent string) (*os.Root, error) {
	agents, err := openMemory(home, "agents")
	if err != nil {
		return nil, err
	}
	defer agents.Close()
	agentDir, err := openMemory(agents, agent)
	if err != nil {
		return nil, err
	}
	defer agentDir.Close()
	root, err := openMemory(agentDir, "memory")
	if err != nil {
		return nil, fmt.Errorf("open memory: %w", err)
	}
	return root, nil
}
