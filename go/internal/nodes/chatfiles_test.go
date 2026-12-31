package nodes

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/holder"
	"github.com/handline/handline/go/internal/chatrelay"
	"github.com/handline/handline/go/internal/homefiles"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

type chatTestRunners struct{ *Registry }

func (r chatTestRunners) Linked() []string { return []string{"n1"} }
func (r chatTestRunners) SessionsOn(string) (map[string]string, error) {
	return map[string]string{"bob": "bob"}, nil
}

func TestChatAttachmentsArriveBeforeTheLineAndRetryAfterSendFailure(t *testing.T) {
	master, err := os.MkdirTemp("", "chat-master")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(master) })
	runner := t.TempDir()
	r := registry(t)
	r.Home = master
	image := filepath.Join(master, "attachments", "image.png")
	if err := os.MkdirAll(filepath.Dir(image), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(image, []byte("image"), 0600); err != nil {
		t.Fatal(err)
	}

	server := rpc.NewServer(noAuth{}, "abc1234", 7, "local", t.Logf)
	captured := make(chan *rpc.Conn, 1)
	server.Register("test.capture", rpc.Method{Role: "anonymous", Handler: func(c *rpc.Conn, _ map[string]any) (any, error) {
		captured <- c.Root()
		return map[string]any{}, nil
	}})
	var fail atomic.Bool
	var writes atomic.Int32
	client, remote := net.Pipe()
	go func() { server.Serve(rpc.NewLineTransport(remote), 0); remote.Close() }()
	link := rpc.NewLink(rpc.NewLineTransport(client), func(method string, p map[string]any) (any, error) {
		switch method {
		case "runner.home":
			return map[string]any{"home": runner}, nil
		case "runner.chat.list":
			return map[string]any{"holders": []any{filepath.Base(paths.ChatSocket("", "bob"))}}, nil
		case "runner.files":
			if fail.Load() {
				return nil, errors.New("link unavailable")
			}
			files, err := homefiles.FromWire(p["files"])
			if err != nil {
				return nil, err
			}
			return map[string]any{}, homefiles.Apply(runner, files, nil)
		case "runner.chat.write":
			var line map[string]any
			if err := json.Unmarshal([]byte(p["line"].(string)), &line); err != nil {
				return nil, err
			}
			path := strings.TrimSuffix(line["text"].(string), "\nnext")
			data, err := os.ReadFile(path)
			if err != nil || string(data) != "image" {
				return nil, errors.New("attachment absent when line arrived")
			}
			writes.Add(1)
		}
		return map[string]any{}, nil
	})
	go func() { _ = link.Run(time.Minute) }()
	t.Cleanup(func() { client.Close() })
	for _, call := range []string{"hello", "test.capture"} {
		if _, err := link.Call(call, map[string]any{"client": "t/1", "protocol": 1, "key": "founder"}, 5*time.Second); err != nil {
			t.Fatal(err)
		}
	}
	r.links["n1"] = <-captured
	relays := &chatrelay.Relays{Home: master, Runners: chatTestRunners{r}}
	relays.Sync()
	socket := paths.ChatSocket(master, "bob")
	line, err := json.Marshal(map[string]any{"text": image + "\nnext"})
	if err != nil {
		t.Fatal(err)
	}
	fail.Store(true)
	if err := holder.Write(socket, line); err == nil {
		t.Fatal("send failure accepted the line")
	}
	if writes.Load() != 0 {
		t.Fatal("line written despite send failure")
	}
	fail.Store(false)
	if err := holder.Write(socket, line); err != nil {
		t.Fatal(err)
	}
	if writes.Load() != 1 {
		t.Fatal("line not delivered on retry")
	}
}
