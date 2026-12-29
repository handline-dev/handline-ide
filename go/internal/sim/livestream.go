package sim

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // the size of a frame is read from its header
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/handline/handline/go/internal/screenpipe"
)

// The idb companion (facebook/idb, MIT) sends a touch into a simulator the moment it is told one, and its sim-video streams the
// simulator's own screen as it changes. The driver's XCTest gestures wait for the app to settle (a drag shows about two seconds after
// the person lets go) and its screenshots queue behind them. The agent's own taps and swipes stay on the driver, which finds by label.
const (
	companionTool = "idb_companion"
	videoTool     = "sim-video"
	// idleExit is how long a companion nobody talks to stays: it ends by itself when the daemon that started it is gone.
	idleExit = 15 * time.Minute
)

// idbTool finds an idb program: in the folder HANDLINE_SIM_IDB names when that is set, else under the home's idb folder, else on the PATH.
func (e *Env) idbTool(name string) (string, error) {
	if dir := os.Getenv("HANDLINE_SIM_IDB"); dir != "" {
		return exec.LookPath(filepath.Join(dir, name))
	}
	if p, err := exec.LookPath(filepath.Join(e.dir("idb"), name)); err == nil {
		return p, nil
	}
	return exec.LookPath(name)
}

// liveIOS is one simulator's streamed screen and touch, while it is watched.
type liveIOS struct {
	e         *Env
	b         *Booted
	video     *exec.Cmd
	videoIn   io.WriteCloser
	companion *exec.Cmd
	dir       string // holds the companion's socket
	sock      string
	ratio     float64 // frame pixels per point

	mu      sync.Mutex
	hid     *hidStream    // the touch stream, once it is warm
	exited  chan struct{} // closed when the companion has ended
	warming bool
	done    bool
}

// openLive starts the simulator's video and returns at once; frames come to frame until close, and ended is told once if the video
// ends first. The companion starts in the background: until it is up, touches are refused and the caller uses the driver's.
func (i *ios) openLive(b *Booted, frame func(screenpipe.Frame), ended func()) (*liveIOS, error) {
	video, err := i.e.idbTool(videoTool)
	if err == nil {
		_, err = i.e.idbTool(companionTool)
	}
	if err != nil {
		i.e.fetchIdbInBackground() // the driver's path serves until the tools are there
		return nil, err
	}
	got, err := i.call(b, map[string]any{"op": "frame", "max": 64.0}) // the screen's size in points, which touches are given in
	if err != nil {
		return nil, err
	}
	w, _ := got["width"].(float64)
	h, _ := got["height"].(float64)
	if max(w, h) <= 0 {
		return nil, errors.New("the driver said no screen size")
	}
	dir, err := os.MkdirTemp("", "hl-idb-")
	if err != nil {
		return nil, err
	}
	l := &liveIOS{e: i.e, b: b, dir: dir, sock: filepath.Join(dir, "c.sock")}
	home, _ := os.UserHomeDir()
	set := filepath.Join(home, "Library", "Developer", "CoreSimulator", "Devices")
	// The screen's long side in pixels is read from the first frame; scale takes it down to the size the watchers get.
	l.video = exec.CommandContext(context.Background(), video, "stream", "--set", set, "--udid", b.ID, "--encoding", "mjpeg", "--fps", fmt.Sprint(liveFPS),
		"--compression-quality", fmt.Sprint(castQuality), "--scale", fmt.Sprint(liveScale), "-")
	l.video.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	out, err := l.video.StdoutPipe()
	if err != nil {
		l.close()
		return nil, err
	}
	// The video ends when its stdin does, so its stdin stays open until close.
	if l.videoIn, err = l.video.StdinPipe(); err != nil {
		l.close()
		return nil, err
	}
	if err := l.video.Start(); err != nil {
		l.close()
		return nil, err
	}
	go l.frames(out, max(w, h), frame, ended)
	go l.warm()
	return l, nil
}

// liveScale is the share of the screen's pixels a streamed frame keeps: a phone's long side is 2532 or so, and watchers get about castMax.
const liveScale = 0.32

// liveFPS is the frame rate asked of the video: left to itself it sends a frame only when the screen reports a change, which a
// simulator with no window rarely does.
const liveFPS = 30

// frames reads the video's JPEGs as it writes them and sends each; the video ending is the end of the source.
func (l *liveIOS) frames(out io.Reader, pointsLong float64, frame func(screenpipe.Frame), ended func()) {
	defer func() {
		if !l.closed() {
			ended()
		}
	}()
	var buf, previous []byte
	soi, eoi := []byte{0xff, 0xd8, 0xff}, []byte{0xff, 0xd9}
	chunk := make([]byte, 256<<10)
	for {
		n, err := out.Read(chunk)
		buf = append(buf, chunk[:n]...)
		for {
			start := bytes.Index(buf, soi)
			if start < 0 {
				buf = buf[:0]
				break
			}
			end := bytes.Index(buf[start:], eoi)
			if end < 0 {
				buf = buf[start:]
				break
			}
			jpeg := bytes.Clone(buf[start : start+end+2])
			buf = buf[start+end+2:]
			if bytes.Equal(jpeg, previous) { // a still screen is sent at the video's rate: not again
				continue
			}
			previous = jpeg
			if cfg, _, derr := image.DecodeConfig(bytes.NewReader(jpeg)); derr == nil {
				if l.ratio == 0 {
					l.ratio = float64(max(cfg.Width, cfg.Height)) / pointsLong
				}
				if !l.closed() {
					frame(screenpipe.Frame{JPEG: jpeg, Width: int(math.Round(float64(cfg.Width) / l.ratio)), Height: int(math.Round(float64(cfg.Height) / l.ratio))})
				}
			}
		}
		if err != nil {
			return
		}
	}
}

func (l *liveIOS) closed() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.done
}

// touch sends one touch event as it comes: action down, move or up at x, y in points. An error says the stream is not there (the
// companion is still starting, or gone) and the caller sends the gesture through the driver.
func (l *liveIOS) touch(action string, x, y float64) error {
	h, err := l.stream()
	if err != nil {
		return err
	}
	// The companion has two directions, down and up: a move is a down at the new place.
	dir := byte(0)
	if action == "up" {
		dir = 1
	}
	if err := h.send(hidTouch(x, y, dir)); err != nil {
		l.drop(h)
		return err
	}
	return nil
}

func (l *liveIOS) stream() (*hidStream, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	switch {
	case l.done:
		return nil, errors.New("the device is no longer watched")
	case l.hid == nil:
		return nil, errors.New("the touch stream is not up yet")
	}
	return l.hid, nil
}

// warmUp is how long the companion takes to attach to the simulator's input after its first message: a touch sent before that waits
// and then arrives all at once, which is no drag.
const warmUp = 1500 * time.Millisecond

// warm starts the companion when it is not running, opens the touch stream and holds touches back until the companion has had time to
// attach. It is tried again after the stream breaks.
func (l *liveIOS) warm() {
	l.mu.Lock()
	if l.done || l.warming {
		l.mu.Unlock()
		return
	}
	l.warming = true
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		l.warming = false
		l.mu.Unlock()
	}()
	if l.exited == nil || isClosed(l.exited) {
		if err := l.startCompanion(); err != nil {
			return
		}
	}
	var h *hidStream
	for range 100 { // the socket appears when the companion listens
		var err error
		if h, err = dialHID(l.sock); err == nil {
			break
		}
		if l.closed() {
			break
		}
		select {
		case <-l.exited:
			return
		case <-time.After(200 * time.Millisecond):
		}
	}
	if h == nil {
		return
	}
	if h.send(hidDelay(0)) != nil {
		h.close()
		return
	}
	time.Sleep(warmUp)
	l.mu.Lock()
	if l.done {
		l.mu.Unlock()
		h.close()
		return
	}
	l.hid = h
	l.warming = false // under the same lock, so a drop right after this starts the next warm
	l.mu.Unlock()
}

func isClosed(c chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

func (l *liveIOS) startCompanion() error {
	companion, err := l.e.idbTool(companionTool)
	if err != nil {
		return err
	}
	_ = os.Remove(l.sock)
	cmd := exec.CommandContext(context.Background(), companion, "--udid", l.b.ID, "--grpc-domain-sock", l.sock, "--idle-shutdown-time", fmt.Sprint(int(idleExit.Seconds())))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan struct{})
	l.mu.Lock()
	if l.done { // closed while it started: nothing else will end it
		l.mu.Unlock()
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		go func() { _ = cmd.Wait() }()
		return errors.New("the device is no longer watched")
	}
	l.companion, l.exited = cmd, exited
	l.mu.Unlock()
	go func() { _ = cmd.Wait(); close(exited) }()
	return nil
}

func (l *liveIOS) drop(h *hidStream) {
	l.mu.Lock()
	if l.hid == h {
		l.hid = nil
	}
	l.mu.Unlock()
	h.close()
	go l.warm()
}

// close ends the video and the companion and removes the companion's socket.
func (l *liveIOS) close() {
	l.mu.Lock()
	l.done = true
	h := l.hid
	l.hid = nil
	l.mu.Unlock()
	if h != nil {
		h.close()
	}
	l.mu.Lock()
	companion := l.companion
	l.mu.Unlock()
	if l.videoIn != nil {
		_ = l.videoIn.Close()
	}
	for _, c := range []*exec.Cmd{l.video, companion} {
		if c != nil && c.Process != nil {
			_ = syscall.Kill(-c.Process.Pid, syscall.SIGTERM)
		}
	}
	go func() { _ = l.video.Wait() }()
	_ = os.RemoveAll(l.dir)
}
