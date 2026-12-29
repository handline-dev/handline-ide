package runner

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/boardcopy"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// The offline door: while the master cannot be reached, the app on this machine that dials the loopback relay door is answered here with
// a read of its own person's chat from the copy of their store this machine keeps (OfflineChat), as long as it is that person's own machine:
// the master's last word said it is not shared, and the only copy of a store here is the copy of its person. Anything on this machine's
// loopback is that person or their own agents, who can read that copy here already, so the door checks no token (the master that would
// is away). It writes nothing; every other call is told the main computer is offline. The master's return closes what it serves.

const offlineHelloWait = 10 * time.Second

// offlineError is what every call but a chat read is answered while the master is away.
func offlineError() *rpc.Error {
	return rpc.Refused("main computer offline", "master", "")
}

// offlinePerson is the person whose chat this machine may answer while the master is away; "" when it may answer none: the master's last
// word named no person or said the machine is shared, or this machine keeps no copy of a store, or more than one, or one that is not its
// person's. The joined record is the protected store, which no agent can write. (Another OS user on the same Mac could reach the loopback door, as they could the app's own.)
func (r *Runner) offlinePerson() string {
	m, ok := joined.Of(r.cfg.Home)
	if !ok || m.Person == "" || m.Shared || !safePerson(m.Person) {
		return ""
	}
	entries, err := os.ReadDir(paths.PeopleDir(r.cfg.Home))
	if err != nil {
		return ""
	}
	held := ""
	for _, e := range entries {
		if files, err := boardcopy.List(boardcopy.StoreDir(r.cfg.Home, e.Name())); err != nil || len(files) == 0 {
			continue
		}
		if held != "" {
			return ""
		}
		held = e.Name()
	}
	if held != m.Person {
		return ""
	}
	return held
}

// serveOffline answers the app on conn (an accepted connection of the relay door) from this machine's own copy, until the app ends it or
// the master is reached again. A connection made while the master is reached again is closed at once.
func (r *Runner) serveOffline(conn net.Conn) {
	door := &removedDoorConn{Conn: conn, done: make(chan struct{})}
	r.mu.Lock()
	if r.link != nil || r.stopped {
		r.mu.Unlock()
		_ = door.Close()
		return
	}
	if r.offline == nil {
		r.offline = map[net.Conn]struct{}{}
	}
	r.offline[door] = struct{}{}
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		delete(r.offline, door)
		r.mu.Unlock()
		_ = door.Close()
	}()
	up := websocket.Upgrader{CheckOrigin: func(req *http.Request) bool { return req.Header.Get("Origin") == "" }} // a native client; no web page
	mux := http.NewServeMux()
	mux.HandleFunc("/rpc", func(w http.ResponseWriter, req *http.Request) {
		ws, err := up.Upgrade(w, req, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		r.answerOffline(rpc.NewWSTransport(ws))
	})
	server := &http.Server{Handler: mux, ReadHeaderTimeout: offlineHelloWait}
	server.SetKeepAlivesEnabled(false)
	_ = server.Serve(door)
}

// closeOffline closes every connection served offline: the master is reached again, and the app dials through the door to it. The caller
// holds r.mu.
func (r *Runner) closeOffline() {
	for c := range r.offline {
		_ = c.Close()
	}
}

// answerOffline reads the app's calls from tr and answers each.
func (r *Runner) answerOffline(tr rpc.Transport) {
	for {
		raw, err := tr.ReadMessage(time.Hour)
		if err != nil {
			return
		}
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params map[string]any  `json:"params"`
		}
		if json.Unmarshal(raw, &req) != nil || len(req.ID) == 0 {
			continue // a notice, or not a call: nothing to answer
		}
		reply := map[string]any{"jsonrpc": "2.0", "id": req.ID}
		switch req.Method {
		case "hello":
			reply["result"] = map[string]any{
				"protocol": rpc.Protocol, "min_client": rpc.MinClient, "daemon": r.cfg.Sha, "version": r.cfg.Sha, "transport": "offline",
				"role": "member", "caller": map[string]any{"kind": "person", "key": r.offlinePerson()}, "capabilities": map[string]any{},
				"methods": []any{"chat.page"}, "offline": true,
			}
		case "chat.page":
			if result, failed := r.offlinePage(req.Params); failed != nil {
				reply["error"] = failed.Wire()
			} else {
				reply["result"] = result
			}
		default:
			reply["error"] = offlineError().Wire()
		}
		b, err := json.Marshal(reply)
		if err != nil || tr.WriteMessage(b) != nil {
			return
		}
	}
}

// offlinePage answers chat.page from the person's own copy: the person's messages with the agent and the agent's transcript rows, with
// the copy's age. Another person, or a machine that may answer none, gets the store-offline refusal.
func (r *Runner) offlinePage(params map[string]any) (any, *rpc.Error) {
	person := r.offlinePerson()
	agent, _ := params["agent"].(string)
	if person == "" {
		return nil, rpc.Refused("store offline", "store", "")
	}
	out, err := r.OfflineChat(person, agent)
	var refused *rpc.Error
	if errors.As(err, &refused) {
		return nil, refused
	}
	if err != nil {
		return nil, rpc.Refused("store offline", "store", "")
	}
	return out, nil
}
