package runner

// The Mac app around a cluster engine (docs/several-machines.md): app.json from its shell goes up in the heartbeat, and the
// answer's app_update comes back to the shell in app-update.json.

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// App is the Mac app around this runner, as its shell wrote it.
type App struct {
	Version string `json:"version"`
	Ready   string `json:"ready,omitempty"` // the newer version its update channel offers (installing it downloads it first), "" for none
	// Channel is the update channel it uses, Own its build's own; both "" for a build that reads no updates or an app that quit.
	Channel string `json:"channel,omitempty"`
	Own     string `json:"own,omitempty"`
	// Progress is how much of its update download is done, 0 to 100, while it downloads or holds a downloaded update; nil otherwise.
	Progress *int `json:"progress,omitempty"`
}

// AppUpdate is the master's release, which the app runs when it runs an older one, never one of its own channel's nor one newer than
// the master's: Install says when (InstallNow, InstallIdle, InstallDue, or "" at a person's Update).
type AppUpdate struct {
	Version string `json:"version"`
	Install string `json:"install,omitempty"`
}

// When an app installs the master's release: at once (its row's Update); by itself once no agent turn runs here and no window of it is
// open; or by itself once no agent turn runs here, windows open or not, as its Handline is too old for the master's. The runner keeps
// idle and due as "" while a turn runs.
const (
	InstallNow  = "now"
	InstallIdle = "idle"
	InstallDue  = "due"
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

// appWatchEvery is how often the heartbeat looks at app.json for a moved download percent, which the app writes in steps of 5.
const appWatchEvery = time.Second

// appProgressOf is the download percent the app around the runner of home told, -1 for none.
func appProgressOf(home string) int {
	if a := appOf(home); a != nil && a.Progress != nil {
		return *a.Progress
	}
	return -1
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
