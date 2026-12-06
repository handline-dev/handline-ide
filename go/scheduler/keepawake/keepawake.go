// Package keepawake keeps the machine from idle sleep while the founder wants agents to run: caffeinate -i -s held by the daemon. -i
// stops idle sleep but has no effect in a dark wake (a wake with the display off), which goes back to sleep; -s, valid on AC only, also
// holds a dark wake. Closing the lid still sleeps the machine unless an external display and AC are connected: no assertion an app can
// take prevents that.
package keepawake

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"syscall"
	"time"

	"github.com/handline/handline/go/accounts/usage"
)

// Key is the config.yaml key, and the modes it takes: off (the default), on (held while the daemon runs) and working (held while an
// agent is mid-turn, released when the last one stops).
const (
	Key     = "keep_awake"
	Off     = "off"
	On      = "on"
	Working = "working"
)

// Sync's working argument: whether an agent is mid-turn.
const (
	AgentWorking = true
	NoneWorking  = false
)

// ModeOf is the configured mode; anything else reads as off.
func ModeOf(cfg usage.Config) string {
	switch s, _ := cfg[Key].(string); s {
	case On, Working:
		return s
	}
	return Off
}

// Lock is a held sleep lock: Release gives it up, and Alive says whether the process holding it still runs.
type Lock struct {
	Release func()
	Alive   func() bool
}

// Bridged is how long the hold a stopping daemon leaves behind lasts: longer than a restart or an update takes to start the next daemon,
// which takes its own lock at start. A quit cannot be told from a restart, so a quit keeps the machine awake this long too.
const Bridged = 2 * time.Minute

// Holder holds the sleep lock while Sync says it is wanted. Start takes the lock; nil runs caffeinate. A lock whose process died (it was
// killed) is dropped and taken again at the next Sync. Bridge holds the machine awake for a while on its own; nil runs caffeinate -t.
type Holder struct {
	Start  func() (*Lock, error)
	Bridge func(time.Duration) error
	Log    func(string)

	mu     sync.Mutex
	lock   *Lock
	since  time.Time // when lock was taken
	failed bool
}

// Holding is whether the lock is held now.
func (h *Holder) Holding() bool {
	held, _ := h.State()
	return held
}

// State is whether the lock is held now, and since when.
func (h *Holder) State() (held bool, since time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.lock == nil || !h.lock.Alive() {
		return false, time.Time{}
	}
	return true, h.since
}

// Sync holds the lock when mode wants it (on, or working with an agent mid-turn) and releases it otherwise.
func (h *Holder) Sync(mode string, working bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	want := mode == On || (mode == Working && working)
	if h.lock != nil && !h.lock.Alive() {
		h.lock = nil
	}
	switch {
	case want && h.lock == nil && !h.failed:
		start := h.Start
		if start == nil {
			start = caffeinate
		}
		lock, err := start()
		if err != nil {
			h.failed = true // once, not at every tick
			if h.Log != nil {
				h.Log(fmt.Sprintf("keep-awake: not held: %v", err))
			}
			return
		}
		h.lock, h.since = lock, time.Now()
	case !want && h.lock != nil:
		h.lock.Release()
		h.lock = nil
	}
	if !want {
		h.failed = false
	}
}

// HandOver is the daemon's stop: a lock held now is replaced by a bridge that outlives this process for d, so the machine does not
// sleep between this daemon and the next.
func (h *Holder) HandOver(d time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.lock == nil || !h.lock.Alive() {
		h.lock = nil
		return
	}
	bridge := h.Bridge
	if bridge == nil {
		bridge = caffeinateFor
	}
	if err := bridge(d); err != nil && h.Log != nil {
		h.Log(fmt.Sprintf("keep-awake: no hold across the restart: %v", err))
	}
	h.lock = nil // its caffeinate ends with this process, after the bridge holds
}

// caffeinateFor holds the sleep lock for d in a session of its own, so it outlives this daemon.
func caffeinateFor(d time.Duration) error {
	if runtime.GOOS != "darwin" {
		return nil
	}
	cmd := exec.CommandContext(context.Background(), "caffeinate", "-i", "-s", "-t", fmt.Sprint(int(d.Seconds())))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }() // reaped if this process outlives it (a dev restart execs in place)
	return nil
}

// caffeinate holds the sleep lock until released or until this daemon exits (-w), so a killed daemon leaves none behind.
func caffeinate() (*Lock, error) {
	if runtime.GOOS != "darwin" {
		return nil, fmt.Errorf("only macOS has caffeinate")
	}
	cmd := exec.CommandContext(context.Background(), "caffeinate", "-i", "-s", "-w", fmt.Sprint(os.Getpid()))
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	died := make(chan struct{})
	go func() { _ = cmd.Wait(); close(died) }()
	return &Lock{
		Release: func() { _ = cmd.Process.Kill(); <-died },
		Alive: func() bool {
			select {
			case <-died:
				return false
			default:
				return true
			}
		}}, nil
}
