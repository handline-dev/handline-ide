package heal

import (
	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/states"
)

const (
	// ReopenS is the gap after the card before the first new round; each round doubles it.
	ReopenS = 10 * 60
	// MaxRounds is how many times the card is tried again after the first ladder: a fault that stays ends at the card, for a person.
	MaxRounds = 4
)

func roundKey(agent string) string   { return "heal_round:" + agent }
func cardAtKey(agent string) string  { return "heal_card_at:" + agent }
func blockedKey(agent string) string { return "heal_blocked:" + agent }

// cardKept is whether the card is up on a stop reopen is still in charge of: its ladder and rounds are not forgotten while the stop lasts.
func (h *Healer) cardKept(q db.Q, agent string, step int64) (bool, error) {
	if step < cardStep {
		return false, nil
	}
	row, err := db.GetAgentState(q, agent)
	if err != nil || row == nil || row.State != states.Stalled || verdict.ParseStuckKind(row.StopKind.String) != verdict.StuckStuck {
		return false, err
	}
	return true, nil
}

// reopenGap is the wait after the card before round (1-based) may start: ReopenS, doubling each round.
func reopenGap(round int64) int64 { return ReopenS << (round - 1) }

// reopen starts a new ladder on a stopped agent whose card is up, after a gap that doubles each round and for MaxRounds rounds: when what
// held it at the card (the device, the account) has ended, or work other than a notice has reached it since. The stop record stays, so a
// ladder that fails again ends at the card with its tries kept.
func (h *Healer) reopen(q db.Q, agent string, now int64) (bool, error) {
	row, err := db.GetAgentState(q, agent)
	if err != nil || row == nil || row.State != states.Stalled || verdict.ParseStuckKind(row.StopKind.String) != verdict.StuckStuck {
		return false, err
	}
	round, err := db.Cursor(q, roundKey(agent))
	if err != nil || round >= MaxRounds {
		return false, err
	}
	cardAt, err := db.Cursor(q, cardAtKey(agent))
	if err != nil || cardAt == 0 || now-cardAt < reopenGap(round+1) {
		return false, err
	}
	blocked, err := db.Cursor(q, blockedKey(agent))
	if err != nil {
		return false, err
	}
	why, seen := "", int64(0)
	if blocked != 0 && !h.held(q, agent) {
		why = "what held it has ended"
	} else if seen, err = h.newWork(q, agent); err != nil {
		return false, err
	} else if seen != 0 {
		why = "new work reached it"
	}
	if why == "" {
		return false, nil
	}
	changed, err := sessionstate.RetryIf(q, row, "tried again: "+why, func(tx db.Q) error {
		if seen != 0 {
			if err := db.SetCursor(tx, db.UnstallCursor(agent), seen); err != nil {
				return err
			}
		}
		for _, k := range []string{stepKey(agent), atKey(agent), quietKey(agent), cardAtKey(agent), blockedKey(agent)} {
			if err := db.ClearCursor(tx, k); err != nil {
				return err
			}
		}
		return db.SetCursor(tx, roundKey(agent), round+1)
	})
	if err != nil || !changed {
		return false, err
	}
	h.logf("%s: stopped answering; %s, so round %d starts", agent, why, round+1)
	return true, nil
}

// newWork is the newest request other than a notice queued for agent since it stalled, 0 when none.
func (h *Healer) newWork(q db.Q, agent string) (int64, error) {
	seen, err := db.Cursor(q, db.UnstallCursor(agent))
	if err != nil {
		return 0, err
	}
	queued, err := db.QueuedFor(q, agent)
	if err != nil {
		return 0, err
	}
	var newest int64
	for _, r := range queued {
		if r.ID > seen && r.Notice.Int64 == 0 {
			newest = max(newest, r.ID)
		}
	}
	return newest, nil
}
