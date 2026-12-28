package phone

import (
	"bytes"
	"errors"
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
	"github.com/handline/handline/go/internal/portpipe"
	"github.com/handline/handline/go/kit/joined"
)

func TestPagePortAuthorizesEachRequestBeforeOpeningTheDoor(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "")
	asset := bytes.Repeat([]byte("x"), 10<<20)
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := r.Cookie(pageCookie); err == nil {
			t.Error("the upstream received the view cookie")
		}
		if r.URL.Path == "/echo" {
			echoPageSocket(w, r)
			return
		}
		if cookie, err := r.Cookie("app"); err != nil || cookie.Value != "a" {
			t.Error("the proxy lost the page's own cookie")
		}
		w.Header().Set(pageErrorHeader, "unavailable")
		http.SetCookie(w, &http.Cookie{Name: pageCookie, Value: "upstream"})
		http.SetCookie(w, &http.Cookie{Name: "app", Value: "b"})
		_, _ = w.Write(asset)
	}))
	defer target.Close()

	addr := freeAddr(t)
	_, portString, _ := net.SplitHostPort(addr)
	port, _ := strconv.Atoi(portString)
	var opens atomic.Int32
	door := testPageDoor(t, target.Listener.Addr().String(), portString, &opens)
	defer door.Close()
	client := pageClient(t, strings.TrimPrefix(door.URL, "http://"))
	page, err := client.OpenPagePort(1, "machine", port)
	if err != nil {
		t.Fatal(err)
	}
	defer page.Close()
	if body, status := pageGet(t, addr, ""); status != http.StatusForbidden || opens.Load() != 0 {
		t.Fatalf("outside request reached the door: status %d, body %q, opens %d", status, body, opens.Load())
	}
	if body, status := pageGet(t, addr, page.CookieValue()); status != http.StatusOK || !bytes.Equal(body, asset) {
		t.Fatalf("asset status %d, bytes %d", status, len(body))
	}
	header := http.Header{"Cookie": {pageCookie + "=" + page.CookieValue()}}
	socket, response, err := websocket.DefaultDialer.Dial("ws://localhost:"+portString+"/echo", header)
	if response != nil {
		defer response.Body.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	_ = socket.SetReadDeadline(time.Now().Add(5 * time.Second))
	if err := socket.WriteMessage(websocket.TextMessage, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	if kind, got, err := socket.ReadMessage(); kind != websocket.TextMessage || string(got) != "hello" || err != nil {
		t.Fatalf("WebSocket echo %d %q %v", kind, got, err)
	}
	next, err := client.OpenPagePort(1, "machine", port)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	_ = socket.SetReadDeadline(time.Now().Add(2 * time.Second))
	var netErr net.Error
	if _, _, err := socket.ReadMessage(); err == nil {
		t.Fatal("the previous page's WebSocket remained open")
	} else if errors.As(err, &netErr) && netErr.Timeout() {
		t.Fatal("the previous page's WebSocket was not closed")
	}
	if _, status := pageGet(t, addr, page.CookieValue()); status != http.StatusForbidden || opens.Load() != 2 {
		t.Fatalf("previous page reached the door: status %d, opens %d", status, opens.Load())
	}
	if _, status := pageGet(t, addr, next.CookieValue()); status != http.StatusOK {
		t.Fatalf("new page status %d", status)
	}
}

func pageClient(t *testing.T, directAddr string) *Client {
	t.Helper()
	id := t.Name()
	if err := joined.Keep(id, joined.Master{Addrs: []string{directAddr}, Token: "fixture"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = joined.Forget(id) })
	client := newClient(&keychain{kept: map[string]string{}}, nil)
	if err := client.edit(func(_ []cluster) []cluster { return []cluster{{ID: id, Picked: true}} }); err != nil {
		t.Fatal(err)
	}
	current := &link{cluster: id, token: "fixture", way: direct, over: make(chan struct{})}
	current.ready.Store(true)
	client.links[1] = current
	return client
}

func testPageDoor(t *testing.T, target, port string, opens *atomic.Int32) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		opens.Add(1)
		if r.URL.Path != "/port" || r.URL.Query().Get("node") != "machine" || r.URL.Query().Get("port") != port ||
			r.Header.Get("Authorization") != "Bearer fixture" {
			http.Error(w, "bad fixture request", http.StatusBadRequest)
			return
		}
		upgrader := websocket.Upgrader{}
		socket, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		upstream, err := net.Dial("tcp", target)
		if err != nil {
			socket.Close()
			return
		}
		closer := portpipe.Closer(upstream, socket)
		portpipe.Splice(socket, upstream, closer, portpipe.Meter{})
	}))
}

func echoPageSocket(w http.ResponseWriter, r *http.Request) {
	upgrader := websocket.Upgrader{}
	socket, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer socket.Close()
	kind, body, err := socket.ReadMessage()
	if err == nil && socket.WriteMessage(kind, body) == nil {
		_, _, _ = socket.ReadMessage() // wait for the listener to close the stream
	}
}

func pageGet(t *testing.T, addr, key string) ([]byte, int) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, "http://"+addr+"/asset", nil)
	if err != nil {
		t.Fatal(err)
	}
	if key != "" {
		req.AddCookie(&http.Cookie{Name: pageCookie, Value: key})
		req.AddCookie(&http.Cookie{Name: "app", Value: "a"})
	}
	client := &http.Client{Timeout: 5 * time.Second}
	response, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusOK {
		cookies := response.Cookies()
		if response.Header.Get(pageErrorHeader) != "" || len(cookies) != 1 || cookies[0].Name != "app" || cookies[0].Value != "b" {
			t.Fatal("the proxy did not protect its response marker and cookie")
		}
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return body, response.StatusCode
}
