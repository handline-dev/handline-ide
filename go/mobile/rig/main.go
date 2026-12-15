// Command rig is the iPhone trial's test cluster helper: `rig accounts` serves a test account server and its relay on loopback until
// killed and prints its address; `rig signin` signs the master of $HANDLINE_HOME in there;
// `rig call <method> <json>` calls its daemon as the founder.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/handline/handline/go/internal/accountsrv/accounttest"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/mobile/phone"
)

type recv chan string

func (r recv) Message(_ int64, data string) { r <- data }
func (r recv) Closed(_ int64, why string)   { r <- "closed: " + why }

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: rig accounts | rig signin")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "accounts":
		as := accounttest.Start()
		fmt.Println(as.URL)
		c := make(chan os.Signal, 1)
		signal.Notify(c, os.Interrupt)
		<-c
		as.Close()
	case "call": // rig call <method> <json params>
		var p map[string]any
		if err := json.Unmarshal([]byte(os.Args[3]), &p); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		r, err := hlclient.New().Call(os.Args[2], p)
		b, _ := json.Marshal(r)
		fmt.Println(string(b), err)
	case "phone": // rig phone <phone home> [<pairing link>]: join as the phone does, then connect and read the board as it would
		h := os.Args[2]
		if len(os.Args) > 3 {
			tok, err := phone.Join(h, os.Args[3], "rig-phone")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			_ = os.WriteFile(h+"/token", []byte(tok), 0o600)
		}
		tok, _ := os.ReadFile(h + "/token")
		phone.SetDirectDown(os.Getenv("DIRECT_DOWN") == "1")
		got := make(chan string, 16)
		t0 := time.Now()
		r, err := phone.Connect(h, string(tok), recv(got))
		fmt.Println("connect", r, err, time.Since(t0).Round(time.Millisecond))
		if err != nil {
			os.Exit(1)
		}
		var id int64
		fmt.Sscan(r, &id)
		t1 := time.Now()
		_ = phone.Send(id, `{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"ios","protocol":1}}`)
		fmt.Println("hello", (<-got)[:120], time.Since(t1).Round(time.Millisecond))
		t1 = time.Now()
		_ = phone.Send(id, `{"jsonrpc":"2.0","id":2,"method":"chat.messages","params":{"agent":"writer","limit":50}}`)
		m := <-got
		fmt.Println("chat.messages", len(m), "bytes", time.Since(t1).Round(time.Millisecond))
		phone.Close(id)
	case "listen": // rig listen <phone home>: prints what the master sends on the chat topic for 10 s
		tok, _ := os.ReadFile(os.Args[2] + "/token")
		got := make(chan string, 64)
		r, err := phone.Connect(os.Args[2], string(tok), recv(got))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		var id int64
		fmt.Sscan(r, &id)
		_ = phone.Send(id, `{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"ios","protocol":1}}`)
		<-got
		_ = phone.Send(id, `{"jsonrpc":"2.0","id":2,"method":"subscribe","params":{"topics":["agents","chat"]}}`)
		for end := time.After(10 * time.Second); ; {
			select {
			case m := <-got:
				fmt.Println(m[:min(len(m), 300)])
			case <-end:
				phone.Close(id)
				return
			}
		}
	case "signin":
		r, err := hlclient.New().Call("signin.start", map[string]any{"request_id": "rig-signin"})
		fmt.Println(r, err)
	}
}
