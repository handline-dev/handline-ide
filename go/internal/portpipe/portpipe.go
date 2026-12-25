// Package portpipe carries one TCP connection to an agent's server over WebSockets of binary frames: the door's /port on the master,
// and the runner's end of a relay through it.
package portpipe

import (
	"io"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/scheduler/procload"
)

// DialWait bounds the dial of an agent's server; relisten how long a miss waits for a fresh read of the sockets.
const (
	DialWait = 5 * time.Second
	relisten = 2 * procload.Every
)

// Find is the address to dial for the server an agent of t's home listens on at port, and that agent; on a miss the sockets are read
// again, so a server started since the last read opens. shadowed is whether another process listens on port at that address or at the
// agent's own, so the dial could reach it; one listening more generally is not: the agent's more specific socket answers. A program
// that begins listening after the last read is not seen.
func Find(t *procload.Tracker, port int) (agent, target string, shadowed, ok bool) {
	if t == nil {
		return "", "", false, false
	}
	agent, s, ok := t.ServerOn(port)
	if !ok && t.Relisten(relisten) {
		agent, s, ok = t.ServerOn(port)
	}
	if !ok {
		return "", "", false, false
	}
	host := s.Addr
	switch host {
	case "0.0.0.0":
		host = "127.0.0.1"
	case "::":
		host = "::1"
	}
	for _, l := range t.Others(agent, port) {
		if l.Addr == host || l.Addr == s.Addr {
			shadowed = true
			break
		}
	}
	return agent, net.JoinHostPort(host, strconv.Itoa(port)), shadowed, true
}

// Meter is told each message a pipe carries over a WebSocket end: In of n bytes that end sent, Out of n bytes sent to it. A nil func
// counts nothing.
type Meter struct{ In, Out func(n int) }

func tell(f func(n int), n int) {
	if f != nil && n > 0 {
		f(n)
	}
}

// Splice copies bytes both ways between ws and tcp until either end closes, then closes both, telling m of ws's messages. Each copy
// waits for its write, so a slow viewer slows the server instead of filling memory.
func Splice(ws *websocket.Conn, tcp net.Conn, closeBoth func(), m Meter) {
	go func() {
		defer closeBoth()
		buf := make([]byte, 32<<10)
		for {
			k, err := tcp.Read(buf)
			if k > 0 && ws.WriteMessage(websocket.BinaryMessage, buf[:k]) != nil {
				return
			}
			tell(m.Out, k)
			if err != nil {
				return
			}
		}
	}()
	defer closeBoth()
	for {
		kind, rd, err := ws.NextReader()
		if err != nil || kind != websocket.BinaryMessage {
			return
		}
		k, err := io.Copy(tcp, rd)
		tell(m.In, int(k))
		if err != nil {
			return
		}
	}
}

// Join copies each binary frame of a to b and of b to a, streamed as it comes, until either ends, then closes both, telling ma of a's
// messages and mb of b's.
func Join(a, b *websocket.Conn, closeBoth func(), ma, mb Meter) {
	go func() {
		defer closeBoth()
		pump(b, a, mb, ma)
	}()
	defer closeBoth()
	pump(a, b, ma, mb)
}

func pump(from, to *websocket.Conn, mFrom, mTo Meter) {
	for {
		kind, rd, err := from.NextReader()
		if err != nil || kind != websocket.BinaryMessage {
			return
		}
		wr, err := to.NextWriter(websocket.BinaryMessage)
		if err != nil {
			return
		}
		k, err := io.Copy(wr, rd)
		if err != nil {
			return
		}
		if wr.Close() != nil {
			return
		}
		tell(mFrom.In, int(k))
		tell(mTo.Out, int(k))
	}
}

// Closer is what closes each of cs once, a WebSocket with a normal close said first.
func Closer(cs ...io.Closer) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			for _, c := range cs {
				if ws, ok := c.(*websocket.Conn); ok {
					_ = ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second))
				}
				c.Close()
			}
		})
	}
}
