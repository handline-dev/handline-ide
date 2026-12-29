package sim

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/handline/handline/go/kit/peer"
)

// MaxSpan is the longest a swipe may take or hold.
const MaxSpan = 30 * time.Second

// Pace is how a swipe moves: For is the time from its first point to its last, Hold how long the finger stays on the last point before it
// lifts. Zero is the platform's usual quick swipe, no hold.
type Pace struct{ For, Hold time.Duration }

func (p Pace) check() error {
	for _, s := range []struct {
		name string
		d    time.Duration
	}{{"--for", p.For}, {"--hold", p.Hold}} {
		if s.d < 0 || s.d > MaxSpan {
			return fmt.Errorf("%s is from 0 to %s, not %s", s.name, MaxSpan, s.d)
		}
	}
	return nil
}

// Recording is a screen recording under way on a device.
type Recording struct {
	File     string `json:"file"`
	Pid      int    `json:"pid"`                 // the background program that records (iOS) or holds adb's screenrecord (Android)
	PidStart string `json:"pid_start,omitempty"` // its start time, so a reused pid is not taken for it
	Remote   string `json:"remote,omitempty"`    // Android: the file on the device until it is pulled
	At       int64  `json:"at"`
}

func (r *Recording) running() bool {
	p, ok := peer.Lookup(r.Pid)
	return ok && (r.PidStart == "" || p.Start == r.PidStart)
}

// waitEnd waits for the recording's program to end, up to d.
func (r *Recording) waitEnd(d time.Duration) bool {
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if !r.running() {
			return true
		}
	}
	return !r.running()
}

// spawn starts a program in the background in its own session, its output to log, and gives its pid.
func (e *Env) spawn(log, name string, args ...string) (int, error) {
	if e.Spawn != nil {
		return e.Spawn(log, name, args...)
	}
	if err := os.MkdirAll(filepath.Dir(log), 0o755); err != nil {
		return 0, err
	}
	f, err := os.Create(log)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	cmd := exec.CommandContext(context.Background(), name, args...)
	cmd.Stdout, cmd.Stderr = f, f
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := cmd.Process.Pid
	_ = cmd.Process.Release()
	return pid, nil
}

func (e *Env) recordLog(b *Booted) string {
	return e.dir("logs", "record-"+strings.ReplaceAll(b.ID, "/", "_")+".log")
}

// Record starts recording the device's screen to file and returns; one recording per device.
func (e *Env) Record(b *Booted, file string) error {
	var held Booted // another hl sim may have started one since this hold was read
	if data, err := os.ReadFile(e.statePath(b.Platform, b.ID)); err == nil && json.Unmarshal(data, &held) == nil && held.Record != nil {
		b.Record = held.Record
	}
	if b.Record != nil {
		return fmt.Errorf("%s is already recording to %s (hl sim record stop ends it)", b.Name, b.Record.File)
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	r, err := e.backend(b.Platform).startRecord(b, file)
	if err != nil {
		return err
	}
	b.Record = r
	if err := e.save(b); err != nil {
		_, _ = e.backend(b.Platform).stopRecord(b, r)
		b.Record = nil
		return err
	}
	return nil
}

// StopRecord ends the recording and gives the file once it is complete, and a note when the recording ended before it was asked to.
func (e *Env) StopRecord(b *Booted) (file, note string, err error) {
	if b.Record == nil {
		return "", "", fmt.Errorf("%s is not recording (hl sim record <file.mp4> starts one)", b.Name)
	}
	file = b.Record.File
	note, err = e.EndRecording(b)
	return file, note, err
}

// EndRecording ends the recording b has, if any, keeping its file.
func (e *Env) EndRecording(b *Booted) (string, error) {
	if b.Record == nil {
		return "", nil
	}
	note, err := e.backend(b.Platform).stopRecord(b, b.Record)
	b.Record = nil
	if serr := e.save(b); err == nil {
		err = serr
	}
	return note, err
}

// OpenURL opens url on the device.
func (e *Env) OpenURL(b *Booted, url string) error { return e.backend(b.Platform).openURL(b, url) }

// StopApp stops a running app.
func (e *Env) StopApp(b *Booted, app string) error { return e.backend(b.Platform).stopApp(b, app) }

// Uninstall removes app with its data.
func (e *Env) Uninstall(b *Booted, app string) error {
	if err := e.backend(b.Platform).uninstall(b, app); err != nil {
		return err
	}
	if b.App == app {
		b.App = ""
		return e.save(b)
	}
	return nil
}

// Appearance sets the device to light or dark.
func (e *Env) Appearance(b *Booted, to string) error {
	if to != "light" && to != "dark" {
		return fmt.Errorf("appearance is light or dark, not %q", to)
	}
	return e.backend(b.Platform).appearance(b, to)
}

// finished is the recording's file once it is complete: there, and not empty.
func finished(file string) error {
	if st, err := os.Stat(file); err != nil || st.Size() == 0 {
		return fmt.Errorf("the recording left no file at %s", file)
	}
	return nil
}

func (e *Env) startedLine(r *Recording, log, ready string) error {
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		data, _ := os.ReadFile(log)
		if ready != "" && strings.Contains(string(data), ready) {
			return nil
		}
		if !r.running() {
			return fmt.Errorf("the recording ended at once: %s", strings.TrimSpace(string(data)))
		}
	}
	return errors.New("the recording did not start in 15 seconds")
}

// ---- iOS

func (i *ios) openURL(b *Booted, url string) error {
	_, err := i.e.runOut("xcrun", "simctl", "openurl", b.ID, url)
	return err
}

func (i *ios) stopApp(b *Booted, app string) error {
	_, err := i.e.runOut("xcrun", "simctl", "terminate", b.ID, app)
	return err
}

func (i *ios) uninstall(b *Booted, app string) error {
	_, err := i.e.runOut("xcrun", "simctl", "uninstall", b.ID, app)
	return err
}

func (i *ios) appearance(b *Booted, to string) error {
	_, err := i.e.runOut("xcrun", "simctl", "ui", b.ID, "appearance", to)
	return err
}

func (i *ios) startRecord(b *Booted, file string) (*Recording, error) {
	log := i.e.recordLog(b)
	pid, err := i.e.spawn(log, "xcrun", "simctl", "io", b.ID, "recordVideo", "--codec=h264", "--force", file)
	if err != nil {
		return nil, err
	}
	r := &Recording{File: file, Pid: pid, At: time.Now().Unix()}
	if p, ok := peer.Lookup(pid); ok {
		r.PidStart = p.Start
	}
	if err := i.e.startedLine(r, log, "Recording started"); err != nil {
		_ = syscall.Kill(pid, syscall.SIGINT)
		return nil, err
	}
	return r, nil
}

func (i *ios) stopRecord(b *Booted, r *Recording) (string, error) {
	note := ""
	if r.running() {
		_ = syscall.Kill(r.Pid, syscall.SIGINT) // simctl finishes the file before it exits
		if !r.waitEnd(30 * time.Second) {
			_ = syscall.Kill(r.Pid, syscall.SIGKILL)
			return "", fmt.Errorf("the recording did not finish in 30 seconds; %s may be incomplete", r.File)
		}
	} else {
		note = "the recording had already ended on its own"
	}
	return note, finished(r.File)
}

// ---- Android

func (a *android) shell(b *Booted, cmd string) (string, error) { return a.adb(b.Serial, "shell", cmd) }

func (a *android) openURL(b *Booted, url string) error {
	out, err := a.shell(b, "am start -a android.intent.action.VIEW -d "+"'"+strings.ReplaceAll(url, "'", `'\''`)+"'")
	if err == nil && strings.Contains(out, "Error") {
		err = fmt.Errorf("am start %s: %s", url, out)
	}
	return err
}

func (a *android) stopApp(b *Booted, app string) error {
	_, err := a.adb(b.Serial, "shell", "am", "force-stop", app)
	return err
}

func (a *android) uninstall(b *Booted, app string) error {
	out, err := a.adb(b.Serial, "uninstall", app)
	if err == nil && !strings.Contains(out, "Success") {
		err = fmt.Errorf("uninstall %s: %s", app, out)
	}
	return err
}

func (a *android) appearance(b *Booted, to string) error {
	night := "no"
	if to == "dark" {
		night = "yes"
	}
	_, err := a.adb(b.Serial, "shell", "cmd", "uimode", "night", night)
	return err
}

func (a *android) startRecord(b *Booted, file string) (*Recording, error) {
	adb, err := a.tool("platform-tools", "adb")
	if err != nil {
		return nil, err
	}
	remote := fmt.Sprintf("/sdcard/hl-record-%d.mp4", time.Now().UnixNano())
	pid, err := a.e.spawn(a.e.recordLog(b), adb, "-s", b.Serial, "shell", "screenrecord", "--time-limit", "180", remote)
	if err != nil {
		return nil, err
	}
	r := &Recording{File: file, Pid: pid, Remote: remote, At: time.Now().Unix()}
	if p, ok := peer.Lookup(pid); ok {
		r.PidStart = p.Start
	}
	time.Sleep(1500 * time.Millisecond) // screenrecord says nothing when it starts: it is still there after a moment
	if !r.running() {
		data, _ := os.ReadFile(a.e.recordLog(b))
		return nil, fmt.Errorf("the recording ended at once: %s", strings.TrimSpace(string(data)))
	}
	return r, nil
}

func (a *android) stopRecord(b *Booted, r *Recording) (string, error) {
	note := ""
	if r.running() {
		_, _ = a.shell(b, "kill -2 $(pidof screenrecord)") // it writes the end of the file, then exits
		if !r.waitEnd(30 * time.Second) {
			return "", errors.New("the recording did not finish in 30 seconds")
		}
	} else {
		note = "the recording ended on its own: Android's screenrecord stops at 3 minutes"
	}
	if _, err := a.adb(b.Serial, "pull", r.Remote, r.File); err != nil {
		return note, err
	}
	_, _ = a.adb(b.Serial, "shell", "rm", r.Remote)
	return note, finished(r.File)
}

// holdSwipe is a swipe whose finger stays on its last point: motionevent, which Android 12 added to input.
func (a *android) holdSwipe(b *Booted, x1, y1, x2, y2 float64, p Pace) error {
	if out, _ := a.shell(b, "input 2>&1; true"); !strings.Contains(out, "motionevent") {
		return errors.New("--hold is not supported on this Android: its input has no motionevent (Android 12 and later have it)")
	}
	steps := 10
	span := p.For
	if span == 0 {
		span = 300 * time.Millisecond
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "input motionevent DOWN %s %s", itoa(x1), itoa(y1))
	for s := 1; s <= steps; s++ {
		fmt.Fprintf(&sb, "; sleep %.3f; input motionevent MOVE %s %s", span.Seconds()/float64(steps),
			itoa(x1+(x2-x1)*float64(s)/float64(steps)), itoa(y1+(y2-y1)*float64(s)/float64(steps)))
	}
	fmt.Fprintf(&sb, "; sleep %.3f; input motionevent UP %s %s", p.Hold.Seconds(), itoa(x2), itoa(y2))
	_, err := a.shell(b, sb.String())
	return err
}

// Swipe drags from (x1, y1) to (x2, y2), or across the screen in a direction ("up" moves the content up, as a finger does).
func (e *Env) Swipe(b *Booted, dir string, x1, y1, x2, y2 float64, p Pace) error {
	if err := p.check(); err != nil {
		return err
	}
	be := e.backend(b.Platform)
	if dir != "" {
		root, err := be.tree(b)
		if err != nil {
			return err
		}
		w, h := Screen(root)
		cx, cy := w/2, h/2
		switch dir {
		case "up":
			x1, y1, x2, y2 = cx, h*0.7, cx, h*0.3
		case "down":
			x1, y1, x2, y2 = cx, h*0.3, cx, h*0.7
		case "left":
			x1, y1, x2, y2 = w*0.8, cy, w*0.2, cy
		case "right":
			x1, y1, x2, y2 = w*0.2, cy, w*0.8, cy
		default:
			return fmt.Errorf("a direction is up, down, left or right, not %q", dir)
		}
	}
	return be.swipe(b, x1, y1, x2, y2, p)
}
