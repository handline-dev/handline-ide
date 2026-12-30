package computeruse

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

// fakeHelper listens where the client says and answers as the helper does: a line of JSON each way, the token checked.
func fakeHelper(t *testing.T, starts *atomic.Int32, reply func(method string, params map[string]any) (any, *Error)) func(sock, tokenFile string) error {
	t.Helper()
	return func(sock, tokenFile string) error {
		starts.Add(1)
		raw, err := os.ReadFile(tokenFile)
		if err != nil {
			return err
		}
		ln, err := net.Listen("unix", sock)
		if err != nil {
			return err
		}
		t.Cleanup(func() { ln.Close() })
		serve := func(conn net.Conn) {
			defer conn.Close()
			r := bufio.NewReader(conn)
			for {
				line, err := r.ReadBytes('\n')
				if err != nil {
					return
				}
				var req struct {
					ID     int            `json:"id"`
					Method string         `json:"method"`
					Params map[string]any `json:"params"`
					Token  string         `json:"token"`
				}
				_ = json.Unmarshal(line, &req)
				out := map[string]any{"id": req.ID, "ok": true}
				if req.Token != strings.TrimSpace(string(raw)) {
					out["ok"], out["error"] = false, map[string]any{"code": "permission_denied", "message": "bad token"}
				} else if result, e := reply(req.Method, req.Params); e != nil {
					out["ok"], out["error"] = false, e
				} else {
					out["result"] = result
				}
				b, _ := json.Marshal(out)
				b = append(b, '\n')
				if req.Method == "streamWindow" && out["ok"] == true {
					b = append(b, "a picture\n"...) // what follows may come in the same read as the answer
				}
				_, _ = conn.Write(b)
			}
		}
		go func() {
			for {
				conn, err := ln.Accept()
				if err != nil {
					return
				}
				go serve(conn)
			}
		}()
		return nil
	}
}

// A call starts the helper once, carries its token and params, answers the result, and tells a refusal with the helper's code.
func TestACallStartsTheHelperAndAnswersItsResultOrRefusal(t *testing.T) {
	var starts atomic.Int32
	c := &Client{Start: fakeHelper(t, &starts, func(method string, params map[string]any) (any, *Error) {
		if method == "click" {
			return nil, &Error{Code: "invalid_argument", Message: "no such element"}
		}
		return map[string]any{"method": method, "app": params["app"]}, nil
	})}
	defer c.Close()
	for range 2 {
		out, err := c.Call("listWindows", map[string]any{"app": "TextEdit"})
		if err != nil || !strings.Contains(string(out), `"app":"TextEdit"`) {
			t.Fatalf("%s %v", out, err)
		}
	}
	if starts.Load() != 1 {
		t.Fatalf("started %d times", starts.Load())
	}
	_, err := c.Call("click", nil)
	var refused *Error
	if !errors.As(err, &refused) || refused.Code != "invalid_argument" {
		t.Fatalf("%v", err)
	}
	if starts.Load() != 1 {
		t.Fatalf("a refusal started it again: %d", starts.Load())
	}
}

// A helper that ended since the last call is started again, once.
func TestAHelperThatEndedIsStartedAgain(t *testing.T) {
	var starts atomic.Int32
	c := &Client{Start: fakeHelper(t, &starts, func(string, map[string]any) (any, *Error) { return map[string]any{}, nil })}
	defer c.Close()
	if _, err := c.Call("listApps", nil); err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	c.conn.Close()
	c.mu.Unlock()
	if _, err := c.Call("listApps", nil); err != nil || starts.Load() != 2 {
		t.Fatalf("%v, started %d", err, starts.Load())
	}
}

// A stream has a connection of its own on the running helper, so calls go on beside it, and reads what follows the answer.
func TestAStreamReadsOnAConnectionOfItsOwn(t *testing.T) {
	var starts atomic.Int32
	c := &Client{Start: fakeHelper(t, &starts, func(string, map[string]any) (any, *Error) { return map[string]any{}, nil })}
	defer c.Close()
	s, err := c.Stream("streamWindow", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := c.Call("listApps", nil); err != nil || starts.Load() != 1 {
		t.Fatalf("%v, started %d", err, starts.Load())
	}
	if line, err := bufio.NewReader(s).ReadString('\n'); err != nil || line != "a picture\n" {
		t.Fatalf("%q %v", line, err)
	}
}

// With no helper app beside the program, a call says so.
func TestACallWithNoHelperAppSaysNotInstalled(t *testing.T) {
	c := &Client{App: t.TempDir() + "/none.app"}
	if _, err := c.Call("listApps", nil); !errors.Is(err, NotInstalled) {
		t.Fatalf("%v", err)
	}
}
