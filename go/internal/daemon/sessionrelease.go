package daemon

import (
	"context"
	"sync"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/proposalwrites"
	"github.com/handline/handline/go/kit/paths"
)

func (d *Daemon) sessionReleaseLock(agent string) *sync.Mutex {
	lock, _ := d.sessionReleaseLocks.LoadOrStore(agent, &sync.Mutex{})
	return lock.(*sync.Mutex)
}

func (d *Daemon) accountTurnEnded(agent string, end db.TurnEnd) error {
	if end.Kind != "Stop" && end.Kind != "StopFailure" {
		return nil
	}
	tx, err := d.db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	current, err := db.EndsCurrentTurn(tx, agent, end)
	if err != nil || !current {
		return err
	}
	if end.Kind == "Stop" {
		err = team.ModelWorked(tx, d.cfg.Home, agent)
	} else {
		_, payload, found, readErr := db.LastEvent(tx, agent, "StopFailure")
		if readErr != nil {
			return readErr
		}
		eventLaunch, _ := payload["handline_launch"].(string)
		if !found || eventLaunch != end.Launch {
			return nil
		}
		if err = recordRefusal(tx, d.cfg.Home, agent); err == nil {
			err = stopOnMissingModel(tx, d.cfg.Home, agent)
		}
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (d *Daemon) turnEnded(agent string, end db.TurnEnd) {
	lock := d.sessionReleaseLock(agent)
	lock.Lock()
	current, err := db.EndsCurrentTurn(d.db, agent, end)
	if err != nil || !current {
		lock.Unlock()
		if err != nil {
			d.cfg.Log("session: checking %s's launch: %v", agent, err)
		}
		return
	}
	var tell func()
	if end.Kind == "SessionEnd" {
		tell = d.releaseSession(agent)
	} else {
		d.screenEnv().EndControl(agent)
		d.screens.Unstop(agent)
		_, tell = d.leases.EndAgent(agent, "", holdsOnly, "the turn ended")
	}
	if key, err := paths.AgentKeyIn(d.db, agent); err != nil || key == "" {
		d.cfg.Log("carry: %s's turn: no agent key: %v", agent, err)
	} else if end.Kind == "Stop" {
		if err := db.EndCarry(d.db, key, time.Now().Unix()); err != nil {
			d.cfg.Log("carry: %s's turn: %v", agent, err)
		}
	}
	proposalwrites.TurnEnded(agent)
	lock.Unlock()
	if err := d.accountTurnEnded(agent, end); err != nil {
		d.cfg.Log("model refusals: %s's turn: %v", agent, err)
	}
	tell()
	if end.Kind == "Stop" || end.Kind == "StopFailure" {
		if act := d.env().ActNow; act != nil {
			act(agent)
		}
	}
}

func (d *Daemon) releaseSession(agent string) func() {
	d.screenEnv().EndControl(agent)
	d.screens.Unstop(agent)
	_, tell := d.leases.EndAgent(agent, "", allLeases, "the session ended")
	d.webtabs.Ended(agent)
	return tell
}

func (d *Daemon) releasePreparedSession(agent string) {
	lock := d.sessionReleaseLock(agent)
	lock.Lock()
	tell := d.releaseSession(agent)
	lock.Unlock()
	d.mu.Lock()
	if d.closing {
		d.mu.Unlock()
		return
	}
	d.wg.Add(1)
	d.mu.Unlock()
	go func() {
		defer d.wg.Done()
		tell()
	}()
}
