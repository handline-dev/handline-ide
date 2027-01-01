// Package sim is what hl sim does: boot an iOS Simulator or an Android emulator, install and launch an app, read what is on the screen,
// tap, swipe, type, press a button, rotate, take a screenshot, and shut down. iOS is driven by a small XCUITest bundle built from the
// sources in driver/ with Xcode's own tools on first use (the same public API a UI test uses, so nothing is installed beyond Xcode);
// Android by adb. A device an agent booted is recorded under the home so the daemon can shut it down once the agent stops or retires.
package sim

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/handline/handline/go/internal/shrink"
	"github.com/handline/handline/go/kit/peer"
)

// Device is a device that could be booted.
type Device struct {
	Platform string // "ios" or "android"
	ID       string // the simulator's UDID, the emulator's name
	Name     string
	Booted   bool
	BootedAt time.Time // when it last booted, zero when the platform does not say
}

// Booted is a device an agent is using: kept under the home while it is.
type Booted struct {
	Platform string     `json:"platform"`
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	Agent    string     `json:"agent"`
	Adopted  bool       `json:"adopted,omitempty"`   // it was running before the agent's session: left running when the agent stops
	Port     int        `json:"port,omitempty"`      // the iOS driver's port
	Serve    int        `json:"serve,omitempty"`     // the process running the iOS driver
	Serial   string     `json:"serial,omitempty"`    // the adb serial
	App      string     `json:"app,omitempty"`       // the app last launched: the one `tree` and taps are read in
	Booting  int        `json:"booting,omitempty"`   // the hl process still booting it: the hold is a claim until then
	Job      int        `json:"job,omitempty"`       // the background job it was booted under: the hold ends with that process
	JobStart string     `json:"job_start,omitempty"` // the job's start time, so a reused pid is not taken for it
	Record   *Recording `json:"record,omitempty"`    // the screen recording under way
	Since    int64      `json:"since"`
}

// Holder is who holds the device, as hl sim says it: the agent, and "(background)" for a hold made under one of its jobs.
func (b *Booted) Holder() string {
	if b.Job > 0 {
		return b.Agent + " (background)"
	}
	return b.Agent
}

// jobRuns is whether the job b was booted under is still the process running at its pid.
func (b *Booted) jobRuns() bool {
	p, ok := peer.Lookup(b.Job)
	return ok && p.Start == b.JobStart
}

// InUse is a boot refused because another holder has the device.
type InUse struct {
	Name   string
	Holder string
	held   *Booted // nil when the hold could not be read
}

func (e *InUse) Error() string { return e.Name + " is in use by " + e.Holder }

// Env is where this runs and what it calls.
type Env struct {
	Home string
	// Run runs a program and gives back its output, stdout and stderr together; nil is exec. It is how tests stand in for Xcode and adb.
	Run func(name string, args ...string) ([]byte, error)
	// Job is the pid of the background job (hl detach) this runs under, 0 for none: a boot under it is held until the job ends.
	Job int
	// Session is when the agent's session this runs in began, zero when it cannot be told. A device found running that booted since is
	// the session's own (its build booted it) and ends with its use; one running from before (a person's) is left running.
	Session time.Time
	// Spawn starts a program in the background, outliving this process, and gives its pid; nil is exec in its own session. It is how tests
	// stand in for a recording.
	Spawn func(log string, name string, args ...string) (int, error)
}

// adopts is whether a boot of d leaves it running when the agent's use ends: it was running before the agent's session began.
func (e *Env) adopts(d Device) bool {
	return d.Booted && (e.Session.IsZero() || d.BootedAt.IsZero() || d.BootedAt.Before(e.Session.Truncate(time.Second)))
}

func (e *Env) run(name string, args ...string) ([]byte, error) {
	if e.Run != nil {
		return e.Run(name, args...)
	}
	var out bytes.Buffer
	cmd := exec.Command(name, args...)
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.Bytes(), err
}

// runStdout is a program's standard output alone, for output that is data (a screenshot).
func (e *Env) runStdout(name string, args ...string) ([]byte, error) {
	if e.Run != nil {
		return e.Run(name, args...)
	}
	return exec.Command(name, args...).Output()
}

// runOut is run's output, an error carrying it when the program failed.
func (e *Env) runOut(name string, args ...string) (string, error) {
	out, err := e.run(name, args...)
	if err != nil {
		return "", fmt.Errorf("%s %s: %v: %s", filepath.Base(name), strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

func (e *Env) dir(parts ...string) string {
	return filepath.Join(append([]string{e.Home, "sim"}, parts...)...)
}

func (e *Env) statePath(platform, id string) string {
	return e.dir("devices", platform+"-"+strings.NewReplacer("/", "_", ":", "_").Replace(id)+".json")
}

func (e *Env) save(b *Booted) error {
	if err := os.MkdirAll(e.dir("devices"), 0o755); err != nil {
		return err
	}
	data, _ := json.Marshal(b)
	return os.WriteFile(e.statePath(b.Platform, b.ID), data, 0o644)
}

// claim makes b's hold only when nobody holds its device, so of two boots at once one wins and the other is told who has it.
func (e *Env) claim(b *Booted) error {
	if err := os.MkdirAll(e.dir("devices"), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(e.statePath(b.Platform, b.ID), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, os.ErrExist) {
		var held Booted
		data, _ := os.ReadFile(e.statePath(b.Platform, b.ID))
		if json.Unmarshal(data, &held) != nil || held.Agent == "" {
			return &InUse{Name: b.Name, Holder: "another agent"}
		}
		return &InUse{Name: b.Name, Holder: held.Holder(), held: &held}
	}
	if err != nil {
		return err
	}
	data, _ := json.Marshal(b)
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		e.forget(b)
	}
	return err
}

// booting is whether b is a claim whose boot is still running.
func (b *Booted) booting() bool {
	if b.Booting <= 0 {
		return false
	}
	err := syscall.Kill(b.Booting, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

func (e *Env) forget(b *Booted) { _ = os.Remove(e.statePath(b.Platform, b.ID)) }

// forgetStale drops b's hold only if it is still the one read as stale, not a claim another boot made since.
func (e *Env) forgetStale(b *Booted) {
	var now Booted
	data, err := os.ReadFile(e.statePath(b.Platform, b.ID))
	if err == nil && json.Unmarshal(data, &now) == nil && now.Agent == b.Agent && now.Since == b.Since && now.Booting == b.Booting &&
		now.Job == b.Job {
		e.forget(b)
	}
}

// All is every device in use, by name. A hold made under a background job that has ended is let go here, its device shut down unless it
// was running before.
func (e *Env) All() []*Booted {
	files, _ := filepath.Glob(e.dir("devices", "*.json"))
	var out []*Booted
	for _, f := range files {
		var b Booted
		if data, err := os.ReadFile(f); err == nil && json.Unmarshal(data, &b) == nil && b.ID != "" {
			if b.Job > 0 && !b.jobRuns() {
				_, _ = e.EndRecording(&b)
				if !b.Adopted {
					_ = e.backend(b.Platform).shutdown(&b)
				}
				e.forgetStale(&b)
				continue
			}
			out = append(out, &b)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Pick is the device agent means: want by name or id, or its only one.
func (e *Env) Pick(agent, want string) (*Booted, error) {
	var mine []*Booted
	for _, b := range e.All() {
		if want != "" && (b.ID == want || b.Name == want || b.Serial == want) {
			if b.booting() {
				return nil, fmt.Errorf("%s is still booting for %s", b.Name, b.Holder())
			}
			return b, nil
		}
		if b.Agent == agent && !b.booting() {
			mine = append(mine, b)
		}
	}
	switch {
	case want != "":
		return nil, fmt.Errorf("no device %q is in use (hl sim boot %s)", want, want)
	case len(mine) == 1:
		return mine[0], nil
	case len(mine) == 0:
		return nil, errors.New("no device is booted for you: hl sim list, then hl sim boot <device>")
	}
	var names []string
	for _, b := range mine {
		names = append(names, b.Name)
	}
	return nil, fmt.Errorf("you have %d devices (%s): name one with --device", len(mine), strings.Join(names, ", "))
}

// Held is whether a device of agent stays when the agent's session is over: a running job holds it, or it was running before the
// agent took it.
func (e *Env) Held(agent string) bool {
	return slices.ContainsFunc(e.All(), func(b *Booted) bool { return b.Agent == agent && (b.Job > 0 || b.Adopted) })
}

// Holds is whether agent holds a booted device through hl sim.
func (e *Env) Holds(agent string) bool {
	return slices.ContainsFunc(e.All(), func(b *Booted) bool { return b.Agent == agent })
}

// Reap shuts down the devices agent booted; one that was running before its session began is left as it was, and one watched says a person is
// looking at, or one held by a job of the agent's still running, stays held.
func (e *Env) Reap(agent string, watched func(*Booted) bool) {
	for _, b := range e.All() {
		if b.Agent != agent || b.booting() || b.Job > 0 || (watched != nil && watched(b)) {
			continue
		}
		_ = e.Shutdown(b)
	}
}

// Backend is a platform's part of hl sim.
type backend interface {
	list() ([]Device, error)
	boot(d Device, agent string) (*Booted, error)
	install(b *Booted, path string) error
	launch(b *Booted, app string) error
	tree(b *Booted) (*Node, error)
	tap(b *Booted, x, y float64) error
	swipe(b *Booted, x1, y1, x2, y2 float64, p Pace) error
	typeText(b *Booted, text string) error
	button(b *Booted, name string) error
	rotate(b *Booted, to string) error
	screenshot(b *Booted, file string) error
	perPoint(b *Booted, file string) (float64, error)
	shutdown(b *Booted) error
	openURL(b *Booted, url string) error
	stopApp(b *Booted, app string) error
	uninstall(b *Booted, app string) error
	appearance(b *Booted, to string) error
	startRecord(b *Booted, file string) (*Recording, error)
	stopRecord(b *Booted, r *Recording) (note string, err error)
}

func (e *Env) backend(platform string) backend {
	if platform == "android" {
		return &android{e: e}
	}
	return &ios{e: e}
}

var platforms = []string{"ios", "android"}

// List is every device that can be booted, and why a platform has none when it cannot be used on this machine. A hold whose device is
// off now (shut down or quit outside hl sim, or the machine restarted) ends here, whoever held it.
func (e *Env) List() (devices []Device, missing []string) {
	holds := e.All() // before the devices are read: a hold saved while they are is for a device that may not show yet
	for _, p := range platforms {
		ds, err := e.backend(p).list()
		if err != nil {
			missing = append(missing, err.Error())
		}
		if err == nil || len(ds) > 0 { // a platform that could not be read at all says nothing about its devices
			for _, b := range holds {
				if b.Platform == p && !b.booting() && !slices.ContainsFunc(ds, b.On) {
					e.forgetStale(b)
				}
			}
		}
		devices = append(devices, ds...)
	}
	return devices, missing
}

// On is whether d is the running device b holds: an emulator hl sim started is listed by its adb serial and its AVD's name, or by the
// serial alone while it cannot say its name.
func (b *Booted) On(d Device) bool {
	if !d.Booted || d.Platform != b.Platform {
		return false
	}
	return d.ID == b.ID || (b.Serial != "" && d.ID == b.Serial && (d.Name == b.Name || d.Name == d.ID))
}

// Boot starts the device named want (a name or an id) for agent, under e.Job when that is set, and waits until an app can be driven on
// it.
func (e *Env) Boot(agent, want string) (*Booted, error) {
	d, err := e.Find(want)
	if err != nil {
		return nil, err
	}
	for _, b := range e.All() {
		if b.ID == d.ID || b.On(d) {
			switch {
			case b.Booting != 0 && !b.booting(): // its boot ended without a hold
				e.forgetStale(b)
				continue
			case b.Agent != agent:
				return nil, &InUse{Name: b.Name, Holder: b.Holder(), held: b}
			case b.Booting != 0:
				return nil, fmt.Errorf("%s is still booting for you", b.Name)
			}
			return b, nil
		}
	}
	var job int
	var jobStart string
	if e.Job > 0 {
		if p, ok := peer.Lookup(e.Job); ok {
			job, jobStart = e.Job, p.Start
		}
	}
	claim := &Booted{Platform: d.Platform, ID: d.ID, Name: d.Name, Agent: agent, Adopted: e.adopts(d), Booting: os.Getpid(), Job: job,
		JobStart: jobStart, Since: time.Now().Unix()}
	if err := e.claim(claim); err != nil {
		return nil, err
	}
	b, err := e.backend(d.Platform).boot(d, agent)
	if err != nil {
		if d.Booted && !claim.Adopted { // the session's own device ends with the boot that failed, as one it booted does
			_ = e.backend(d.Platform).shutdown(claim)
		}
		e.forget(claim)
		return nil, err
	}
	b.Adopted = claim.Adopted
	b.Job, b.JobStart, b.Since = job, jobStart, time.Now().Unix()
	if err := e.save(b); err != nil {
		_ = e.backend(b.Platform).shutdown(b)
		e.forget(claim)
		return nil, err
	}
	return b, nil
}

// Find is the one device want names, by name or id or part of a name.
func (e *Env) Find(want string) (Device, error) {
	devices, missing := e.List()
	var hit []Device
	for _, d := range devices {
		if d.ID == want || d.Name == want {
			hit = []Device{d}
			break
		}
		if want != "" && strings.Contains(strings.ToLower(d.Name), strings.ToLower(want)) {
			hit = append(hit, d)
		}
	}
	switch {
	case len(hit) == 0:
		why := "no device named " + want + ": hl sim list shows them"
		if len(missing) > 0 {
			why += "\n" + strings.Join(missing, "\n")
		}
		return Device{}, errors.New(why)
	case len(hit) > 1:
		return Device{}, fmt.Errorf("%q names %d devices: use a full name or an id (hl sim list)", want, len(hit))
	}
	return hit[0], nil
}

// Shutdown stops the device and forgets it once it is off, as it is when it was off already: a device that was running before the agent's session began is only let go.
func (e *Env) Shutdown(b *Booted) error {
	_, _ = e.EndRecording(b) // the file is kept
	if err := e.backend(b.Platform).shutdown(b); err != nil {
		if ds, lerr := e.backend(b.Platform).list(); lerr != nil || slices.ContainsFunc(ds, b.On) {
			return err
		}
	}
	e.forget(b)
	return nil
}

// Install puts the app at path on the device.
func (e *Env) Install(b *Booted, path string) error { return e.backend(b.Platform).install(b, path) }

// Launch starts app (a bundle id, a package name) and makes it the app the device is read and driven in.
func (e *Env) Launch(b *Booted, app string) error {
	if err := e.backend(b.Platform).launch(b, app); err != nil {
		return err
	}
	b.App = app
	return e.save(b)
}

// Tree is what is on the screen now.
func (e *Env) Tree(b *Booted) (*Node, error) { return e.backend(b.Platform).tree(b) }

// Target is what a tap lands on: the element sel names, or the point (x, y) when sel is empty, as a line and its frame (a point's is
// empty).
func (e *Env) Target(b *Booted, sel Selector, x, y float64) (string, Frame, error) {
	if sel.empty() {
		return fmt.Sprintf("point %.0f,%.0f", x, y), Frame{x, y, 0, 0}, nil
	}
	root, err := e.backend(b.Platform).tree(b)
	if err != nil {
		return "", Frame{}, err
	}
	n, ok := Find(root, sel)
	if !ok {
		return "", Frame{}, fmt.Errorf("nothing enabled on the screen matches %s (hl sim tree shows what is there)", sel.String())
	}
	return n.line(), n.Frame, nil
}

// Tap taps the centre of f.
func (e *Env) Tap(b *Booted, f Frame) error {
	x, y := f.Center()
	return e.backend(b.Platform).tap(b, x, y)
}

func (s Selector) String() string {
	switch {
	case s.Label != "":
		return fmt.Sprintf("label %q", s.Label)
	case s.ID != "":
		return fmt.Sprintf("id %q", s.ID)
	}
	return fmt.Sprintf("text %q", s.Text)
}

// Type types text where the keyboard focus is.
func (e *Env) Type(b *Booted, text string) error { return e.backend(b.Platform).typeText(b, text) }

// Button presses a hardware button: home on both, back, menu, volumeup, volumedown, power, enter on Android.
func (e *Env) Button(b *Booted, name string) error { return e.backend(b.Platform).button(b, name) }

// Rotate turns the device to portrait, upsidedown, left or right.
func (e *Env) Rotate(b *Booted, to string) error { return e.backend(b.Platform).rotate(b, to) }

// Shot is how a screenshot is saved: at one pixel per point unless DevicePixels.
type Shot struct{ DevicePixels bool }

// Screenshot saves what is on the screen to file as a PNG. One whose density cannot be read, or that cannot be shrunk, stays at device
// pixels: the picture is still worth more than nothing.
func (e *Env) Screenshot(b *Booted, file string, o Shot) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	be := e.backend(b.Platform)
	if err := be.screenshot(b, file); err != nil || o.DevicePixels {
		return err
	}
	if by, err := be.perPoint(b, file); err == nil {
		_ = shrink.File(file, by)
	}
	return nil
}
