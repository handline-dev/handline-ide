package runner

// The Mac app around a cluster engine (docs/several-machines.md): app.json from its shell goes up in the heartbeat, and the
// answer's app_update and app_channel come back to the shell in app-update.json and app-channel.json.

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
)

// App is the Mac app around this runner, as its shell wrote it.
type App struct {
	Version string `json:"version"`
	Ready   string `json:"ready,omitempty"` // the newer version its update channel offers (installing it downloads it first), "" for none
	// Channel is the update channel it uses, Own its build's own; both "" for a build that reads no updates or an app that quit.
	Channel string `json:"channel,omitempty"`
	Own     string `json:"own,omitempty"`
}

// AppUpdate is the version the master has the app install, and whether it was Auto (the shell then waits until no window is open)
// rather than its row's Update.
type AppUpdate struct {
	Version string `json:"version"`
	Auto    bool   `json:"auto"`
}

// AppChannel is the update channel the master has the app use: Pick, or "" for its build's own.
type AppChannel struct {
	Pick string `json:"pick"`
}

// AppFile is where the shell writes App; AppUpdateFile and AppChannelFile are where the runner keeps the master's AppUpdate and
// AppChannel for it.
func AppFile(home string) string        { return filepath.Join(home, "app.json") }
func AppUpdateFile(home string) string  { return filepath.Join(home, "app-update.json") }
func AppChannelFile(home string) string { return filepath.Join(home, "app-channel.json") }

// appOf is the app around the runner of home, nil when there is none.
func appOf(home string) *App {
	var a App
	b, err := os.ReadFile(AppFile(home))
	if err != nil || json.Unmarshal(b, &a) != nil || a.Version == "" {
		return nil
	}
	return &a
}

// keepAppUpdate keeps the answer's app_update for the shell, or removes the one kept when the answer names none: the file says what the
// latest answer said, so a version installed meanwhile or an Update no longer asked is not acted on.
func (r *Runner) keepAppUpdate(raw any) {
	var u AppUpdate
	r.keepForApp(AppUpdateFile(r.cfg.Home), raw, &u, func() bool { return u.Version != "" })
}

// keepAppChannel keeps the answer's app_channel for the shell as keepAppUpdate does app_update.
func (r *Runner) keepAppChannel(raw any) {
	var c AppChannel
	r.keepForApp(AppChannelFile(r.cfg.Home), raw, &c, func() bool { return true })
}

// keepForApp writes raw, read into v and valid by ok, to file whole, or removes file when raw is none or not valid.
func (r *Runner) keepForApp(file string, raw, v any, ok func() bool) {
	if b, err := json.Marshal(raw); raw == nil || err != nil || json.Unmarshal(b, v) != nil || !ok() {
		if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
			r.cfg.Log("runner: %s was not cleared: %v", filepath.Base(file), err)
		}
		return
	}
	b, _ := json.Marshal(v)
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
