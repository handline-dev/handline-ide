package nodes

import (
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/protocol/rpc"
)

// endUnnamed ends the sessions placed on node that its beat names no more. since is when the beat before this one was heard: this
// one was made after that one was answered, so a session opened before since is in it for as long as the runner holds it. One opened
// later, or being opened now, is left for a later beat, and so is one the board still holds open at a terminal there.
func (r *Registry) endUnnamed(c *rpc.Conn, node string, sessions []runner.BeatSession, since time.Time) {
	opened, err := team.SessionsOpenedOn(r.DB, node)
	if err != nil {
		r.log("nodes: %s: the sessions it no longer names could not be read: %v", node, err)
		return
	}
	for _, o := range opened {
		agent := o.Agent
		if o.Since >= since.Unix() {
			continue
		}
		if slices.ContainsFunc(sessions, func(s runner.BeatSession) bool { return s.Agent == agent }) {
			continue
		}
		ended, err := r.endOne(c, node, agent, since)
		if err != nil {
			r.log("nodes: %s: %s's session, which it no longer names, was not ended: %v", node, agent, err)
		} else if ended {
			r.forget(agent)
			r.log("nodes: %s: %s's session ended there (the runner no longer names it)", node, agent)
		}
	}
}

// endOne ends agent's session on node if it is still the one opened before since and no new one is being opened.
func (r *Registry) endOne(c *rpc.Conn, node, agent string, since time.Time) (ended bool, err error) {
	err = r.onCurrentLink(c, node, func(q db.Q) error {
		tx, ok := q.(*sql.Tx)
		if !ok {
			return errors.New("ending a session needs a transaction")
		}
		r.mu.Lock()
		_, opening := r.opening[node][agent]
		r.mu.Unlock()
		if opening {
			return nil
		}
		opened, err := team.SessionsOpenedOn(tx, node)
		if err != nil || !slices.ContainsFunc(opened, func(o team.OpenedSession) bool { return o.Agent == agent && o.Since < since.Unix() }) {
			return err
		}
		row, err := db.GetAgentState(tx, agent)
		if err != nil {
			return err
		}
		if row != nil && !row.Closed() {
			if on, _, _ := term.OnRunner(row.Terminal.String); on == node {
				return nil // the reconciler records how it ended first, with what a wake resumes
			}
		}
		ended = true
		return DropTaskSession(tx, agent, node)
	})
	return ended && err == nil, err
}
