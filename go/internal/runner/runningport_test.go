package runner

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/handline/handline/go/internal/housekeeping"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/scheduler/procload"
)

func TestRunningOpenCarriesAStoppedAgentsServer(t *testing.T) {
	server, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	go func() {
		conn, err := server.Accept()
		if err == nil {
			defer conn.Close()
			_, _ = io.Copy(conn, conn)
		}
	}()
	port := server.Addr().(*net.TCPAddr).Port
	var reads atomic.Int32
	postRead := make(chan struct{})
	release := make(chan struct{})
	cleaner := &housekeeping.Orphans{}
	cleaner.Processes = func() ([]procload.Proc, bool) {
		return []procload.Proc{{PID: 111, PPID: 1, Start: 42, Agent: "a1", Mine: true}}, true
	}
	cleaner.ReadNetwork = func(context.Context) ([]procload.Listener, []procload.Raw, error) {
		if reads.Add(1) == 2 {
			close(postRead)
			<-release
		}
		listeners := []procload.Listener{{PID: 111, Addr: "127.0.0.1", Port: port}}
		identities := []procload.Raw{{PID: 111, PPID: 1, Start: 42}}
		return listeners, identities, nil
	}
	back := make(chan *websocket.Conn, 1)
	web := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(writer, request, nil)
		if err == nil {
			back <- conn
		}
	}))
	defer web.Close()
	stop := make(chan struct{})
	defer close(stop)
	r := &Runner{cleaner: cleaner, stop: stop, cfg: Config{Master: joined.Master{Token: "token"}, Log: func(string, ...any) {}}}
	result := make(chan error, 1)
	go func() {
		_, err := r.runningOpen(map[string]any{"id": "back", "thing": "111.42", "address": "127.0.0.1", "port": json.Number(strconv.Itoa(port)), "machine": "box"}, func(path string, header http.Header) (*websocket.Conn, error) {
			conn, response, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(web.URL, "http")+path, header)
			if response != nil {
				response.Body.Close()
			}
			return conn, err
		})
		result <- err
	}()
	select {
	case <-postRead:
	case err := <-result:
		close(release)
		t.Fatalf("open returned before post-connect read: %v", err)
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("post-connect read did not start")
	}
	select {
	case <-back:
		close(release)
		t.Fatal("back-dial started before verification")
	default:
	}
	close(release)
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	conn := <-back
	defer conn.Close()
	if err := conn.WriteMessage(websocket.BinaryMessage, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	_, message, err := conn.ReadMessage()
	if err != nil || string(message) != "hello" {
		t.Fatalf("message=%q error=%v", message, err)
	}
}
