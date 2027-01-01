// Package holdertest runs stand-ins for holders that do not answer Attach as a current one does, each in its own process: the test
// binary run again, so that the pid file names another process than the test's.
package holdertest

import (
	"bufio"
	"context"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/holder"
)

// What a stand-in does on Attach. Every one but Slow closes the connection, and every one serves plain reads.
const (
	Old      = "old"      // as a holder from before Attach: closes with no byte
	Ending   = "ending"   // closes its listener first
	Replaced = "replaced" // the pid file names another live process by then
	Partial  = "partial"  // closes after part of a line
	Slow     = "slow"     // never answers
)

const mode, at = "HOLDERTEST_MODE", "HOLDERTEST_SOCKET"

func init() {
	if m := os.Getenv(mode); m != "" {
		serve(m, os.Getenv(at))
		os.Exit(0)
	}
}

// Start serves a stand-in of that kind at socket until the test ends.
func Start(t testing.TB, socket, kind string) {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), mode+"="+kind, at+"="+socket)
	in, err := cmd.StdinPipe() // its end ends the stand-in, though the test is killed
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.Close(); _ = cmd.Wait() })
	for end := time.Now().Add(20 * time.Second); !holder.Alive(socket); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("no stand-in holder")
		}
	}
}

func serve(kind, socket string) {
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "unix", socket)
	if err != nil {
		return
	}
	ln.(*net.UnixListener).SetUnlinkOnClose(false)
	if os.WriteFile(holder.PidFile(socket), []byte(strconv.Itoa(os.Getpid())), 0o600) != nil {
		return
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go client(kind, socket, ln, c)
		}
	}()
	_, _ = io.Copy(io.Discard, os.Stdin)
}

func client(kind, socket string, ln net.Listener, c net.Conn) {
	line, err := bufio.NewReader(c).ReadString('\n')
	switch {
	case err != nil:
	case strings.HasPrefix(line, `{"read":`):
		_, _ = c.Write([]byte(`{"seq":1,"line":{"n":1}}` + "\n"))
		return // the connection stays, as a reader's does
	case strings.HasPrefix(line, `{"write":`):
		_, _ = c.Write([]byte("{}\n"))
	case kind == Slow:
		return
	case kind == Ending:
		ln.Close()
	case kind == Replaced:
		_ = os.WriteFile(holder.PidFile(socket), []byte(strconv.Itoa(os.Getppid())), 0o600)
	case kind == Partial:
		_, _ = c.Write([]byte(`{"holder":`))
	}
	c.Close()
}
