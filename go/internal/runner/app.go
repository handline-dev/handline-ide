package runner

// The Mac app around a cluster engine (docs/several-machines.md): app.json from its shell goes up in the heartbeat, and the
// answer's app_update comes back to the shell in app-update.json.

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// App is the Mac app around this runner, as its shell wrote it.
type App struct {
	Version string `json:"version"`
	Ready   string `json:"ready,omitempty"` // the newer version its update channel offers (installing it downloads it first), "" for none
	// Channel is the update channel it uses, Own its build's own; both "" for a build that reads no updates or an app that quit.
	Channel string       `json:"channel,omitempty"`
	Own     string       `json:"own,omitempty"`
	Update  *AppUpdating `json:"update,omitempty"` // its update in progress, nil when none runs
	// May is its may_install: whether an update may start by itself now (its switch is on and no window of it is open); nil when it
	// does not say.
	May *bool `json:"may_install,omitempty"`
}

// MayInstall is whether an update may start by itself on the machine of a: yes with no app there (a server) or one that does not say.
func (a *App) MayInstall() bool { return a == nil || a.May == nil || *a.May }

// The phases of a Mac app's update. PhaseRestarting is past the download, so its fraction is 1.
const (
	PhasePreparing   = "preparing"
	PhaseDownloading = "downloading"
	PhaseInstalling  = "installing"
	PhaseRestarting  = "restarting"
)

// updatePhases is the phases in the order an update goes through them.
var updatePhases = []string{PhasePreparing, PhaseDownloading, PhaseInstalling, PhaseRestarting}

// AppUpdating is a Mac app's update in progress: Phase one of the four, and Fraction how far that phase is (0 to 1) when known.
type AppUpdating struct {
	Phase    string   `json:"phase"`
	Fraction *float64 `json:"fraction,omitempty"`
}

// Valid is whether u is one the contract allows: a known phase, and a fraction, when given, from 0 to 1.
func (u *AppUpdating) Valid() bool {
	return PhaseOrder(u.Phase) >= 0 && (u.Fraction == nil || *u.Fraction >= 0 && *u.Fraction <= 1)
}

// PhaseOrder is where phase comes among an update's, from 0; -1 for one not known.
func PhaseOrder(phase string) int { return slices.Index(updatePhases, phase) }

// UpdatingOf is v, an rpc param (its numbers json.Number or float64), as an AppUpdating, false when it is not a valid one.
func UpdatingOf(v any) (*AppUpdating, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, false
	}
	for k := range m {
		if k != "phase" && k != "fraction" {
			return nil, false
		}
	}
	phase, _ := m["phase"].(string)
	u := &AppUpdating{Phase: phase}
	if f, given := m["fraction"]; given && f != nil {
		var x float64
		switch n := f.(type) {
		case float64:
			x = n
		case json.Number:
			var err error
			if x, err = n.Float64(); err != nil {
				return nil, false
			}
		default:
			return nil, false
		}
		u.Fraction = &x
	}
	return u, u.Valid()
}

// AppUpdate is the master's release, which the app runs when it runs an older one, never one of its own channel's nor one newer than
// the master's: Install says when (InstallNow, InstallIdle, or "" at a person's Update).
type AppUpdate struct {
	Version string `json:"version"`
	Install string `json:"install,omitempty"`
}

// When an app installs the master's release: at once (its row's Update), or by itself once no agent turn runs here and the app allows
// it. The runner keeps idle as "" while a turn runs.
const (
	InstallNow  = "now"
	InstallIdle = "idle"
)

// AppFile is where the shell writes App; AppUpdateFile is where the runner keeps the master's AppUpdate for it.
func AppFile(home string) string       { return filepath.Join(home, "app.json") }
func AppUpdateFile(home string) string { return filepath.Join(home, "app-update.json") }

// appOf is the app around the runner of home, nil when there is none.
func appOf(home string) *App {
	var a App
	b, err := os.ReadFile(AppFile(home))
	if err != nil || json.Unmarshal(b, &a) != nil || a.Version == "" {
		return nil
	}
	return &a
}

// appLookEvery is how often the shell's App file is read for a change.
const appLookEvery = time.Second

// watchApp has a heartbeat go at once when the shell's file changes: the master says what the last one said, so an app that finished
// its update would show at its old percent until the next.
func (r *Runner) watchApp() {
	defer r.wg.Done()
	t := time.NewTicker(appLookEvery)
	defer t.Stop()
	was, _ := os.ReadFile(AppFile(r.cfg.Home))
	for {
		select {
		case <-r.stop:
			return
		case <-t.C:
		}
		if is, _ := os.ReadFile(AppFile(r.cfg.Home)); !bytes.Equal(was, is) {
			was = is
			r.beatSoon()
		}
	}
}

// appAsk is the master's latest app_update, kept so a turn starting or ending here writes the shell's file again at once.
type appAsk struct {
	mu  sync.Mutex
	ask *AppUpdate // nil for none
}

// keepAppUpdate keeps the answer's app_update for the shell, or removes the one kept when the answer names none: the file says what
// the latest answer said, so a master no longer reached or an Update no longer asked is not acted on.
func (r *Runner) keepAppUpdate(raw any) {
	var u AppUpdate
	b, err := json.Marshal(raw)
	r.app.mu.Lock()
	defer r.app.mu.Unlock()
	if raw == nil || err != nil || json.Unmarshal(b, &u) != nil || u.Version == "" {
		r.app.ask = nil
	} else {
		r.app.ask = &u
	}
	r.writeAppUpdate()
}

// appTurnChanged writes the shell's file again once a turn here started or ended, so an install by itself neither goes in mid-turn
// nor waits for the next heartbeat answer.
func (r *Runner) appTurnChanged() {
	r.app.mu.Lock()
	defer r.app.mu.Unlock()
	if r.app.ask != nil && r.app.ask.Install != InstallNow && r.app.ask.Install != "" {
		r.writeAppUpdate()
	}
}

// writeAppUpdate writes the kept ask for the shell, an install by itself held back as none while an agent turn runs here; r.app.mu is
// held.
func (r *Runner) writeAppUpdate() {
	file := AppUpdateFile(r.cfg.Home)
	if r.app.ask == nil {
		if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
			r.cfg.Log("runner: %s was not cleared: %v", filepath.Base(file), err)
		}
		return
	}
	u := *r.app.ask
	if u.Install != InstallNow && r.turnRuns() {
		u.Install = ""
	}
	b, _ := json.Marshal(u)
	if was, err := os.ReadFile(file); err == nil && bytes.Equal(was, b) {
		return
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		r.cfg.Log("runner: %s was not kept: %v", filepath.Base(file), err)
		return
	}
	if err := os.Rename(tmp, file); err != nil {
		r.cfg.Log("runner: %s was not kept: %v", filepath.Base(file), err)
	}
}
