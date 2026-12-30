// Package computeruse is the daemon's side of Handline Computer Use, the signed helper app that reads and acts inside another app's
// window. The helper holds the macOS grants (Accessibility, Screen Recording) under its own identifier and makes no decisions: the daemon
// is its one peer, starts it when something needs it, and decides what an agent may do.
package computeruse

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// HelperApp is the helper's folder name, in the folder of the daemon's own program (Resources/bin of the app).
	HelperApp = "Handline Computer Use.app"
	// idleFor is how long the helper is kept with nothing to do: its connection is closed then, which ends it.
	idleFor = 5 * time.Minute
	// startWait is how long a started helper has to open its socket.
	startWait = 20 * time.Second
	// callWait bounds one call: a window read can take a few seconds in a busy app.
	callWait = 90 * time.Second
)

// Error is what the helper refused or failed with: its code and a message worded for the agent.
type Error struct{ Code, Message string }

func (e *Error) Error() string { return e.Message }

// Client talks to the helper, starting it on the first call and again after it ended.
type Client struct {
	// App is the helper's app folder; "" is the one beside the daemon's own program (HelperApp), or HANDLINE_COMPUTER_USE_APP.
	App string
	// Start starts the helper app listening on sock and reading its token from tokenFile; nil starts App with open(1), as macOS grants
	// follow the app's own identity only when LaunchServices starts it.
	Start func(sock, tokenFile string) error

	mu    sync.Mutex
	conn  net.Conn
	read  *bufio.Reader
	token string
	dir   string
	next  int
	idle  *time.Timer
	// streams counts the open streams: the helper is not idle while one is.
	streams atomic.Int32
}

// NotInstalled is what a call says when the app carries no helper (a build without it, or one run from a checkout).
var NotInstalled = &Error{Code: "not_installed", Message: "this Handline carries no Handline Computer Use helper, so an app's window cannot be read or acted on here"}

func (c *Client) appPath() (string, error) {
	app := c.App
	if app == "" {
		app = os.Getenv("HANDLINE_COMPUTER_USE_APP")
	}
	if app == "" {
		exe, err := os.Executable()
		if err != nil {
			return "", err
		}
		app = filepath.Join(filepath.Dir(exe), HelperApp)
	}
	if st, err := os.Stat(app); err != nil || !st.IsDir() {
		return "", NotInstalled
	}
	return app, nil
}

// Call runs method on the helper with params and answers its result. A helper that is not running is started; one that went away
// since the last call is started again once.
func (c *Client) Call(method string, params map[string]any) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for try := 0; ; try++ {
		if c.conn == nil {
			if err := c.open(); err != nil {
				return nil, err
			}
		}
		out, err := c.roundTrip(c.conn, c.read, method, params)
		var refused *Error
		if err == nil || errors.As(err, &refused) || try > 0 {
			c.touch()
			return out, err
		}
		c.close() // the connection broke: the helper ended; start it again
	}
}

func (c *Client) roundTrip(conn net.Conn, read *bufio.Reader, method string, params map[string]any) (json.RawMessage, error) {
	c.next++
	req, err := json.Marshal(map[string]any{"id": c.next, "method": method, "params": params, "token": c.token})
	if err != nil {
		return nil, err
	}
	_ = conn.SetDeadline(time.Now().Add(callWait))
	if _, err := conn.Write(append(req, '\n')); err != nil {
		return nil, fmt.Errorf("the computer-use helper did not take the call: %w", err)
	}
	line, err := read.ReadBytes('\n')
	if err != nil {
		return nil, fmt.Errorf("the computer-use helper did not answer: %w", err)
	}
	var resp struct {
		OK     bool            `json:"ok"`
		Result json.RawMessage `json:"result"`
		Error  *Error          `json:"error"`
	}
	if err := json.Unmarshal(line, &resp); err != nil {
		return nil, fmt.Errorf("the computer-use helper answered what cannot be read: %w", err)
	}
	if !resp.OK {
		if resp.Error == nil {
			return nil, &Error{Code: "failed", Message: "the computer-use helper failed"}
		}
		return nil, resp.Error
	}
	return resp.Result, nil
}

// Stream runs method on a connection of its own, on which the helper keeps answering, a JSON line each, after it took the call. Closing
// the stream ends it. The helper stays while a stream is open.
func (c *Client) Stream(method string, params map[string]any) (io.ReadCloser, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		if err := c.open(); err != nil {
			return nil, err
		}
	}
	defer c.touch()
	conn, err := (&net.Dialer{}).DialContext(context.Background(), "unix", filepath.Join(c.dir, "s"))
	if err != nil {
		c.close() // the helper ended: the next try starts it again
		return nil, fmt.Errorf("the computer-use helper did not take the call: %w", err)
	}
	s := &stream{Conn: conn, read: bufio.NewReader(conn), open: &c.streams}
	if _, err := c.roundTrip(conn, s.read, method, params); err != nil {
		_ = conn.Close()
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	c.streams.Add(1)
	return s, nil
}

// stream is a connection the helper streams on; read holds what came with the first answer.
type stream struct {
	net.Conn
	read *bufio.Reader
	open *atomic.Int32
	once sync.Once
}

func (s *stream) Close() error {
	s.once.Do(func() { s.open.Add(-1) })
	return s.Conn.Close()
}

func (s *stream) Read(p []byte) (int, error) { return s.read.Read(p) }

// open starts the helper and connects to it.
func (c *Client) open() error {
	dir, err := os.MkdirTemp("", "hlcu-")
	if err != nil {
		return err
	}
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	c.token = hex.EncodeToString(raw)
	tokenFile, sock := filepath.Join(dir, "token"), filepath.Join(dir, "s")
	if err := os.WriteFile(tokenFile, []byte(c.token), 0o600); err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	c.dir = dir
	start := c.Start
	if start == nil {
		app, err := c.appPath()
		if err != nil {
			c.close()
			return err
		}
		start = func(sock, tokenFile string) error {
			out, err := exec.CommandContext(context.Background(), "open", "-n", "-g", "-a", app, "--args", "--agent", sock, "--token-file", tokenFile).CombinedOutput()
			if err != nil {
				return fmt.Errorf("could not start Handline Computer Use: %s", out)
			}
			return nil
		}
	}
	if err := start(sock, tokenFile); err != nil {
		c.close()
		return err
	}
	for end := time.Now().Add(startWait); ; time.Sleep(100 * time.Millisecond) {
		conn, err := (&net.Dialer{}).DialContext(context.Background(), "unix", sock)
		if err == nil {
			c.conn, c.read = conn, bufio.NewReader(conn)
			break
		}
		if time.Now().After(end) {
			c.close()
			return &Error{Code: "not_started", Message: "Handline Computer Use did not start: in System Settings > Privacy & Security, allow it under Accessibility and Screen & System Audio Recording"}
		}
	}
	if _, err := c.roundTrip(c.conn, c.read, "handshake", nil); err != nil {
		c.close()
		return err
	}
	return nil
}

// touch keeps the helper another idleFor.
func (c *Client) touch() {
	if c.conn == nil {
		return
	}
	if c.idle != nil {
		c.idle.Stop()
	}
	conn := c.conn
	c.idle = time.AfterFunc(idleFor, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		switch {
		case c.conn != conn:
		case c.streams.Load() > 0:
			c.touch()
		default:
			c.close()
		}
	})
}

// close ends the connection, which ends the helper, and clears its scratch folder; c.mu is held.
func (c *Client) close() {
	if c.idle != nil {
		c.idle.Stop()
		c.idle = nil
	}
	if c.conn != nil {
		_ = c.conn.Close()
		c.conn, c.read = nil, nil
	}
	if c.dir != "" {
		_ = os.RemoveAll(c.dir)
		c.dir = ""
	}
}

// Close ends the helper.
func (c *Client) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn != nil {
		_, _ = c.roundTrip(c.conn, c.read, "terminate", nil)
	}
	c.close()
}
