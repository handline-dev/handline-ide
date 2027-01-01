package runner

import (
	"path/filepath"
	"time"

	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/hooks"
	"github.com/handline/handline/go/internal/sessionrecord"
	"github.com/handline/handline/go/kit/lock"
	"github.com/handline/handline/go/kit/peer"
	"github.com/handline/handline/go/kit/proctree"
)

func (r *Runner) passTurnFence(agent string, waiting map[string]time.Time, logged map[string]bool) bool {
	hold := lock.TryHookFence(r.cfg.Home, agent)
	if hold != nil {
		hold.Release()
		return true
	}
	if waiting[agent].IsZero() {
		waiting[agent] = time.Now()
	}
	if !logged[agent] && time.Since(waiting[agent]) >= 10*time.Second {
		r.cfg.Log("runner: %s: waiting for its hook to finish before reporting its turn", agent)
		logged[agent] = true
	}
	return false
}

func (r *Runner) prepareTurns(saved map[string]session) {
	r.turns = &turns.Tracker{Log: r.cfg.Log, Lines: r.transcriptLines, SubLines: r.subagentTranscriptLines}
	r.turns.OnEnd(r.sessionPid, nil)
	r.turns.OnChange(r.tellTurn)
	r.hooks = &hooks.Recorder{Home: r.cfg.Home, Log: r.cfg.Log, Turns: r.turns, BeforeForward: r.observeLoginHook, Forward: r.sendHook}
	r.hooks.FailedTurns = runnerTurns{team.HooklessAccounts{Home: r.cfg.AccountsHome}}
	for agent, session := range saved {
		if session.Launch != "" {
			r.turns.Prepared(agent, session.Launch)
		}
	}
	r.recoverSavedTurns(saved, time.Now())
}

func (r *Runner) keepLaunch(agent string, before session, dir, memory string, env any) (session, bool, error) {
	r.mu.Lock()
	current, ok := r.sessions[agent]
	previousLaunch := current.Launch
	var err error
	if ok && current.same(before) {
		current.Agent, current.Memory, current.MemoryUnknown = dir, memory, false
		current.Launch = launchFromEnv(env)
		r.sessions[agent] = current
		err = r.save()
	} else {
		ok = false
	}
	r.mu.Unlock()
	if ok && r.turns != nil && previousLaunch != current.Launch {
		r.turns.Prepared(agent, current.Launch)
		r.turns.Refresh(agent)
	}
	return current, ok, err
}

const noLiveProcess = false

type idleRecord struct {
	pid            int
	session, start string
	since          time.Time
}

const (
	recordIdleSettle = 10 * time.Second
	recordTurnEvery  = 5 * time.Second
)

// recoverSavedTurns reads only the process tree and session records of the sessions this runner recovered at startup.
func (r *Runner) recoverSavedTurns(saved map[string]session, now time.Time) {
	parents := proctree.Parents()
	for agent, original := range saved {
		if !r.turns.NeedsRecovery(agent) {
			r.clearRecordIdle(agent)
			continue
		}
		r.mu.Lock()
		current, held := r.sessions[agent]
		r.mu.Unlock()
		if !held || !current.same(original) || current.Launch != original.Launch || current.Stopped {
			r.clearRecordIdle(agent)
			continue
		}
		if parents == nil || r.cfg.Term == nil || original.Folder == "" {
			r.clearRecordIdle(agent)
			r.recoverCurrent(agent, original, turns.Unknown, noLiveProcess)
			continue
		}
		pane := r.cfg.Term.PanePid(original.Handle)
		if pane <= 0 {
			r.clearRecordIdle(agent)
			r.recoverCurrent(agent, original, turns.Unknown, noLiveProcess)
			continue
		}
		mine := func(pid int) bool { return proctree.Under(parents, pid, pane) }
		newest := r.findSessionRecord(original.Folder, mine)
		state := turns.Unknown
		r.mu.Lock()
		if r.recordIdle == nil {
			r.recordIdle = make(map[string]idleRecord)
		}
		idle := r.recordIdle[agent]
		if newest.Status == "idle" {
			process, ok := peer.Lookup(newest.Pid)
			if !ok || newest.SessionID == "" {
				delete(r.recordIdle, agent)
				idle = idleRecord{}
			} else if idle.pid != newest.Pid || idle.session != newest.SessionID || idle.start != process.Start || idle.since.IsZero() {
				idle = idleRecord{pid: newest.Pid, session: newest.SessionID, start: process.Start, since: now}
				r.recordIdle[agent] = idle
			}
		} else {
			delete(r.recordIdle, agent)
		}
		r.mu.Unlock()
		switch newest.Status {
		case "busy":
			state = turns.Working
		case "idle":
			if !idle.since.IsZero() && now.Sub(idle.since) >= recordIdleSettle {
				state = turns.Idle
			}
		}
		r.recoverCurrent(agent, original, state, newest.Pid != 0)
	}
}

func (r *Runner) findSessionRecord(folder string, mine func(int) bool) sessionrecord.Record {
	var newest sessionrecord.Record
	unreadable := false
	for _, account := range AccountFolders(r.cfg.AccountsHome) {
		if team.AccountVendor(r.cfg.AccountsHome, account) != team.DefaultVendor {
			continue
		}
		configs, _ := team.SessionConfigDirs(r.cfg.AccountsHome, account)
		for _, config := range configs {
			record, found := sessionrecord.Find(filepath.Join(config, team.SessionRecordsDir(team.DefaultVendor)), folder, mine)
			if found == sessionrecord.Unknown {
				unreadable = true
			}
			if found == sessionrecord.Found && (newest.Pid == 0 || record.UpdatedAt > newest.UpdatedAt) {
				newest = record
			}
		}
	}
	if unreadable {
		return sessionrecord.Record{}
	}
	return newest
}

func (r *Runner) recoverCurrent(agent string, original session, state turns.State, live bool) {
	r.mu.Lock()
	current, held := r.sessions[agent]
	changed := false
	if held && current.same(original) && current.Launch == original.Launch && !current.Stopped {
		_, changed = r.turns.RecoverQuiet(agent, state, live, original.Launch)
	}
	r.mu.Unlock()
	if changed {
		r.turns.Refresh(agent)
	}
}

func (r *Runner) clearRecordIdle(agent string) {
	r.mu.Lock()
	delete(r.recordIdle, agent)
	r.mu.Unlock()
}

func (r *Runner) watchSavedTurns(saved map[string]session) {
	defer r.wg.Done()
	ticker := time.NewTicker(recordTurnEvery)
	defer ticker.Stop()
	for {
		select {
		case <-r.stop:
			return
		case now := <-ticker.C:
			r.recoverSavedTurns(saved, now)
		}
	}
}
